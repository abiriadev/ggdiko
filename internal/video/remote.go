package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// blockSize is how much of a file is asked for at a time.
	blockSize = 1 << 20
	// ahead is how many blocks are asked for before they are needed.
	ahead = 3
	// kept is how many blocks are held of a file.
	kept = 48
	// wholeMost is the largest file that is taken whole, from a server that
	// gives no parts of one.
	wholeMost = 64 << 20
	// tries is how often a block is asked for.
	tries = 3
)

// Remote is a file on a server, of which only the parts that are read are
// asked for. It takes calls from several goroutines at once.
type Remote struct {
	ctx    context.Context
	cancel context.CancelFunc
	client *http.Client
	url    string
	size   int64
	// all is the file when it came whole.
	all []byte

	mu     sync.Mutex
	blocks map[int64]*block
	clock  int64
	// front is the block that was read last.
	front int64
}

// block is a part of the file, once done is closed.
type block struct {
	done chan struct{}
	data []byte
	err  error
	used int64
}

// Fetch opens the file at url. The client is used for all of its parts, so
// it has a limit for the time of one request, if it has any. The file is
// read until ctx ends or Close is called.
func Fetch(ctx context.Context, client *http.Client, url string) (*Remote, error) {
	ctx, cancel := context.WithCancel(ctx)
	r := &Remote{ctx: ctx, cancel: cancel, client: client, url: url, blocks: map[int64]*block{}}
	data, size, err := r.ask(0, blockSize)
	if err != nil {
		cancel()
		return nil, err
	}
	r.size = size
	if int64(len(data)) == size {
		r.all = data
		return r, nil
	}
	first := &block{done: make(chan struct{}), data: data}
	close(first.done)
	r.blocks[0] = first
	return r, nil
}

// ask gets n bytes of the file from a place on, or less at its end, and the
// size of the file.
func (r *Remote) ask(from, n int64) (data []byte, size int64, err error) {
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, from+n-1))
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusPartialContent:
		_, total, _ := strings.Cut(resp.Header.Get("Content-Range"), "/")
		if size, err = strconv.ParseInt(total, 10, 64); err != nil || size <= from {
			return nil, 0, errors.New("load video: a part of a file of no size")
		}
		data = make([]byte, min(n, size-from))
		_, err = io.ReadFull(resp.Body, data)
		return data, size, err
	case resp.StatusCode == http.StatusOK && from == 0:
		data, err = io.ReadAll(io.LimitReader(resp.Body, wholeMost+1))
		if err == nil && len(data) > wholeMost {
			err = errors.New("load video: it is too large")
		}
		return data, int64(len(data)), err
	}
	return nil, 0, fmt.Errorf("load video: %s", resp.Status)
}

// Size is how many bytes the file has.
func (r *Remote) Size() int64 { return r.size }

// Close ends what is being asked for. Reads fail from then on.
func (r *Remote) Close() error {
	r.cancel()
	return nil
}

// block is a block of the file that is here or on its way. r.mu is held.
func (r *Remote) block(i int64) *block {
	r.clock++
	b, ok := r.blocks[i]
	if !ok {
		b = &block{done: make(chan struct{})}
		r.blocks[i] = b
		go r.load(i, b)
		r.tidy(i)
	}
	b.used = r.clock
	return b
}

// tidy lets go of the blocks that were not used for the longest time, but
// for block i. r.mu is held.
func (r *Remote) tidy(i int64) {
	for len(r.blocks) > kept {
		oldest, found := int64(0), false
		for j, b := range r.blocks {
			if j != i && (!found || b.used < r.blocks[oldest].used) {
				oldest, found = j, true
			}
		}
		delete(r.blocks, oldest)
	}
}

func (r *Remote) load(i int64, b *block) {
	defer close(b.done)
	for try := 1; ; try++ {
		b.data, _, b.err = r.ask(i*blockSize, blockSize)
		if b.err == nil {
			return
		}
		if try == tries || r.ctx.Err() != nil {
			break
		}
		select {
		case <-time.After(time.Duration(try) * 300 * time.Millisecond):
		case <-r.ctx.Done():
		}
	}
	// It is asked for anew when it is read again.
	r.mu.Lock()
	if r.blocks[i] == b {
		delete(r.blocks, i)
	}
	r.mu.Unlock()
}

// ReadAt implements io.ReaderAt.
func (r *Remote) ReadAt(p []byte, at int64) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if at < 0 || at >= r.size {
		return 0, io.EOF
	}
	if r.all != nil {
		n := copy(p, r.all[at:])
		if n < len(p) {
			return n, io.EOF
		}
		return n, nil
	}
	n := 0
	for n < len(p) && at < r.size {
		i := at / blockSize
		r.mu.Lock()
		b := r.block(i)
		// What follows is asked for only where the file is read on, and
		// not where its index is looked at.
		if r.front == i || r.front == i-1 {
			for j := i + 1; j <= i+ahead && j*blockSize < r.size; j++ {
				r.block(j)
			}
		}
		r.front = i
		r.mu.Unlock()
		select {
		case <-b.done:
		case <-r.ctx.Done():
			return n, r.ctx.Err()
		}
		if b.err != nil {
			return n, b.err
		}
		took := copy(p[n:], b.data[min(at-i*blockSize, int64(len(b.data))):])
		if took == 0 {
			return n, io.ErrUnexpectedEOF
		}
		n += took
		at += int64(took)
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// Loaded is how much of the file is here without a gap from where it was
// read last, as a share of the whole from 0 to 1.
func (r *Remote) Loaded() float64 {
	if r.all != nil {
		return 1
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.front
	for {
		b, ok := r.blocks[i]
		if !ok {
			break
		}
		select {
		case <-b.done:
		default:
			ok = false
		}
		if !ok || b.err != nil {
			break
		}
		i++
	}
	return min(float64(i*blockSize)/float64(r.size), 1)
}
