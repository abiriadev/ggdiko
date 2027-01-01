package video

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggau/codec/aac"
	"github.com/ggstaxx/ggau/codec/opus"
	"github.com/ggstaxx/ggvd/demux"
	"github.com/jfreymuth/vorbis"
)

// errNoSound is of a file whose sound cannot be decoded. It plays without.
var errNoSound = errors.New("no sound that can be played")

// soundOf opens the sound of a file.
func soundOf(in io.ReaderAt, size int64, file *demux.File) (ggau.Source, error) {
	track, ok := file.First(demux.Audio)
	if !ok {
		return nil, errNoSound
	}
	switch track.Codec {
	case "aac":
		// The decoder reads the file itself, which it does of an MP4.
		r, err := aac.NewReader(io.NewSectionReader(in, 0, size))
		if err != nil {
			return nil, err
		}
		return r, nil
	case "opus", "vorbis":
		p := &packed{file: file, track: track}
		if err := p.from(0); err != nil {
			return nil, err
		}
		return p, nil
	}
	return nil, fmt.Errorf("%w: %s", errNoSound, track.Codec)
}

// packed is the sound of a WebM file: packets of Opus or Vorbis. The decoder
// of Opus takes an Ogg file, so one is written for it as it is read. A seek
// begins another.
type packed struct {
	file  *demux.File
	track demux.Track
	dec   ggau.Source
	// skip is how many frames come before the one that was sought.
	skip int64
}

// settle is how long the decoder is given before the place that is sought.
const settle = 80 * time.Millisecond

// from begins at a frame.
func (p *packed) from(frame int64) error {
	r := p.file.Reader(p.track.ID)
	rate := int64(p.rate())
	at := time.Duration(frame) * time.Second / time.Duration(rate)
	if frame > 0 {
		if err := r.Seek(max(at-settle, 0)); err != nil {
			return err
		}
	}
	first, err := r.Next()
	if err != nil {
		return err
	}
	p.skip = 0
	if frame > 0 {
		p.skip = max(int64((at-first.PTS)*time.Duration(rate)/time.Second), 0)
	}
	head := append([]byte(nil), first.Data...)
	if p.track.Codec == "vorbis" {
		p.dec, err = newVorbis(r, p.track, head)
		return err
	}
	dec, err := opus.NewReader(&ogg{packets: r, config: p.track.Config, channels: p.track.Channels, first: head})
	if err != nil {
		return err
	}
	p.dec = dec
	return nil
}

func (p *packed) rate() int {
	if p.track.Codec == "opus" || p.track.SampleRate <= 0 {
		return 48000
	}
	return p.track.SampleRate
}

// Format implements ggau.Source.
func (p *packed) Format() ggau.Format { return p.dec.Format() }

// Frames implements ggau.Sized.
func (p *packed) Frames() (int64, bool) {
	return int64(p.track.Duration) * int64(p.rate()) / int64(time.Second), p.track.Duration > 0
}

// CanSeek implements ggau.Seeker.
func (p *packed) CanSeek() bool { return true }

// SeekFrame implements ggau.Seeker.
func (p *packed) SeekFrame(_ context.Context, frame int64) error {
	err := p.from(frame)
	if errors.Is(err, io.EOF) {
		p.dec = silent{p.dec.Format()} // beyond the last packet
		return nil
	}
	return err
}

// ReadFrames implements ggau.Source.
func (p *packed) ReadFrames(ctx context.Context, dst []float32) (int, error) {
	channels := p.dec.Format().Channels
	for p.skip > 0 {
		part := dst[:min(int64(len(dst)), p.skip*int64(channels))]
		n, err := p.dec.ReadFrames(ctx, part)
		p.skip -= int64(n)
		if err != nil {
			return 0, err
		}
	}
	return p.dec.ReadFrames(ctx, dst)
}

// silent is a sound that is over.
type silent struct{ format ggau.Format }

func (s silent) Format() ggau.Format                                { return s.format }
func (s silent) ReadFrames(context.Context, []float32) (int, error) { return 0, io.EOF }

// vorbisSource decodes packets of Vorbis.
type vorbisSource struct {
	packets demux.Reader
	dec     vorbis.Decoder
	first   []byte
	buf     []float32
	rest    []float32
}

func newVorbis(r demux.Reader, track demux.Track, first []byte) (ggau.Source, error) {
	heads, err := xiphHeads(track.Config)
	if err != nil {
		return nil, err
	}
	s := &vorbisSource{packets: r, first: first}
	for _, head := range heads {
		if err := s.dec.ReadHeader(head); err != nil {
			return nil, err
		}
	}
	if n := s.dec.Channels(); n < 1 || n > 2 {
		return nil, fmt.Errorf("%w: %d channels of Vorbis", errNoSound, n)
	}
	s.buf = make([]float32, s.dec.BufferSize())
	return s, nil
}

// Format implements ggau.Source.
func (s *vorbisSource) Format() ggau.Format {
	return ggau.Format{SampleRate: s.dec.SampleRate(), Channels: s.dec.Channels()}
}

// ReadFrames implements ggau.Source.
func (s *vorbisSource) ReadFrames(ctx context.Context, dst []float32) (int, error) {
	n, channels := 0, s.dec.Channels()
	dst = dst[:len(dst)/channels*channels]
	for n < len(dst) {
		if len(s.rest) == 0 {
			if err := s.more(ctx); err != nil {
				return n / channels, err
			}
			continue
		}
		took := copy(dst[n:], s.rest)
		s.rest, n = s.rest[took:], n+took
	}
	return n / channels, nil
}

// more decodes the next packet. One that is damaged may have the decoder
// panic.
func (s *vorbisSource) more(ctx context.Context) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	data := s.first
	if s.first = nil; data == nil {
		p, err := s.packets.Next()
		if err != nil {
			return err
		}
		data = p.Data
	}
	defer func() {
		if what := recover(); what != nil {
			err = fmt.Errorf("vorbis: %v", what)
		}
	}()
	s.rest, err = s.dec.DecodeInto(data, s.buf)
	return err
}

// xiphHeads are the three heads of Vorbis, which a WebM file has in one:
// how many there are less one, the sizes of the first two, in bytes up to
// one that is not 255, and the heads.
func xiphHeads(b []byte) ([][]byte, error) {
	if len(b) < 3 || b[0] != 2 {
		return nil, errNoSound
	}
	b = b[1:]
	var sizes [2]int
	for i := range sizes {
		for {
			if len(b) == 0 {
				return nil, errNoSound
			}
			v := b[0]
			b = b[1:]
			sizes[i] += int(v)
			if v != 255 {
				break
			}
		}
	}
	if sizes[0]+sizes[1] > len(b) {
		return nil, errNoSound
	}
	return [][]byte{b[:sizes[0]], b[sizes[0] : sizes[0]+sizes[1]], b[sizes[0]+sizes[1]:]}, nil
}

// ogg writes packets of Opus as an Ogg file (RFC 3533 and 7845), each on
// pages of its own.
type ogg struct {
	packets  demux.Reader
	config   []byte
	channels int
	// first is the packet that was read before the others.
	first []byte
	began bool
	over  bool
	page  uint32
	// granule is how many frames there are up to the packet written last.
	granule int64
	buf     []byte
}

// Read implements io.Reader.
func (o *ogg) Read(p []byte) (int, error) {
	for len(o.buf) == 0 {
		if o.over {
			return 0, io.EOF
		}
		if err := o.more(); err != nil {
			return 0, err
		}
	}
	n := copy(p, o.buf)
	o.buf = o.buf[n:]
	return n, nil
}

// more writes the next pages.
func (o *ogg) more() error {
	o.buf = o.buf[:0]
	if !o.began {
		o.began = true
		o.write(o.head(), 0, 2) // the first page of the stream
		o.write([]byte("OpusTags\x00\x00\x00\x00\x00\x00\x00\x00"), 0, 0)
		o.packet(o.first)
		return nil
	}
	p, err := o.packets.Next()
	if errors.Is(err, io.EOF) {
		o.over = true
		o.write(nil, o.granule, 4) // the last page of the stream
		return nil
	}
	if err != nil {
		return err
	}
	o.packet(p.Data)
	return nil
}

// head is what a stream of Opus begins with.
func (o *ogg) head() []byte {
	if len(o.config) >= 19 {
		return o.config
	}
	head := append([]byte("OpusHead\x01"), byte(max(o.channels, 1)))
	return append(head, 0, 0, 0x80, 0xbb, 0, 0, 0, 0, 0)
}

// packet writes a packet of sound.
func (o *ogg) packet(data []byte) {
	o.granule += opusFrames(data)
	o.write(data, o.granule, 0)
}

// opusFrames is how many frames of 48 kHz a packet of Opus has (RFC 6716,
// section 3.1).
func opusFrames(b []byte) int64 {
	if len(b) == 0 {
		return 0
	}
	config := b[0] >> 3
	var each int64
	switch {
	case config < 12:
		each = []int64{480, 960, 1920, 2880}[config&3]
	case config < 16:
		each = []int64{480, 960}[config&1]
	default:
		each = []int64{120, 240, 480, 960}[config&3]
	}
	switch b[0] & 3 {
	case 0:
		return each
	case 3:
		if len(b) < 2 {
			return 0
		}
		return each * int64(b[1]&63)
	}
	return 2 * each
}

// write puts a packet on as many pages as it takes.
func (o *ogg) write(data []byte, granule int64, kind byte) {
	for {
		// A page has up to 255 parts of up to 255 bytes, and a packet ends
		// with one that is less.
		n := min(len(data), 255*255)
		ends := n < 255*255
		at := len(o.buf)
		o.buf = append(o.buf, "OggS\x00"...)
		o.buf = append(o.buf, kind)
		if ends {
			o.buf = binary.LittleEndian.AppendUint64(o.buf, uint64(granule))
		} else {
			o.buf = binary.LittleEndian.AppendUint64(o.buf, ^uint64(0))
		}
		o.buf = binary.LittleEndian.AppendUint32(o.buf, 1)
		o.buf = binary.LittleEndian.AppendUint32(o.buf, o.page)
		o.buf = append(o.buf, 0, 0, 0, 0)
		o.page++
		if data == nil {
			o.buf = append(o.buf, 0)
		} else {
			parts := n / 255
			if ends {
				parts++
			}
			o.buf = append(o.buf, byte(parts))
			for range n / 255 {
				o.buf = append(o.buf, 255)
			}
			if ends {
				o.buf = append(o.buf, byte(n%255))
			}
			o.buf = append(o.buf, data[:n]...)
		}
		binary.LittleEndian.PutUint32(o.buf[at+22:], oggSum(o.buf[at:]))
		if ends {
			return
		}
		data = data[n:]
		kind = 1 // the packet goes on
	}
}

// oggSum is the checksum of a page: a CRC without the turning of bits and
// of the result that hash/crc32 does.
func oggSum(page []byte) uint32 {
	sum := uint32(0)
	for _, b := range page {
		sum = sum<<8 ^ oggTable[byte(sum>>24)^b]
	}
	return sum
}

var oggTable = func() (t [256]uint32) {
	for i := range t {
		v := uint32(i) << 24
		for range 8 {
			if v&(1<<31) != 0 {
				v = v<<1 ^ 0x04c11db7
			} else {
				v <<= 1
			}
		}
		t[i] = v
	}
	return t
}()
