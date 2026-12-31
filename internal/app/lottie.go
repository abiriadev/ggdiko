package app

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ggstaxx/gglottie"
	"github.com/ggstaxx/gglottie/lottieview"
	"github.com/ggstaxx/gglottie/thorvg"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// lottieEngine draws the Lottie stickers. It is started for the first one
// shown, on the goroutine that opens it, and runs as long as the client.
var lottieEngine = sync.OnceValues(func() (*thorvg.Engine, error) {
	// The compiled engine is kept for the next start.
	if dir, err := os.UserCacheDir(); err == nil {
		if e, err := thorvg.New(thorvg.Options{CacheDir: filepath.Join(dir, "ggdiko", "thorvg")}); err == nil {
			return e, nil
		}
	}
	return thorvg.New(thorvg.Options{})
})

// lottieFiles keeps the files of the stickers shown last: a row scrolled
// back into view opens its sticker again.
var lottieFiles = fileCache{limit: 32, load: loadLottie}

//go:embed teapot.json
var demoTeapot []byte

// lottieView plays a Lottie sticker. In its place is failed, where it
// cannot be loaded or drawn.
func lottieView(st backend.Sticker, size float64, failed ggui.Widget, paused bool) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		broken := ggui.State(false)
		return ggui.View(broken, func(is bool) ggui.Widget {
			if is {
				return failed
			}
			return widget.Box(lottieview.Load(func(ctx context.Context) (gglottie.Animation, error) {
				data, err := lottieFiles.get(ctx, st.URL)
				if err != nil {
					return nil, err
				}
				engine, err := lottieEngine()
				if err != nil {
					return nil, err
				}
				return engine.Open(data)
			}, lottieview.Options{
				Alt: st.Name,
				// Many come into the picture only after their start.
				Still:   time.Second,
				Paused:  paused,
				OnError: func(u ggui.UI, _ error) { u.Set(broken, true) },
			}, nil)).Size(size, size)
		})
	})
}

func loadLottie(ctx context.Context, url string) ([]byte, error) {
	if name, ok := strings.CutPrefix(url, "demo:"); ok {
		if name == "teapot" {
			return demoTeapot, nil
		}
		return nil, errors.New("the demo has no such animation")
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(io.LimitReader(body, maxImageBytes))
}

// fileCache keeps the files used last, limit of them. It may be used from
// any goroutine.
type fileCache struct {
	limit int
	load  func(ctx context.Context, url string) ([]byte, error)

	mu    sync.Mutex
	files map[string][]byte
	used  []string // the one used last at the end
}

// get is the file at url, which is not to be written to.
func (c *fileCache) get(ctx context.Context, url string) ([]byte, error) {
	c.mu.Lock()
	data, ok := c.files[url]
	if ok {
		c.use(url)
	}
	c.mu.Unlock()
	if ok {
		return data, nil
	}
	data, err := c.load(ctx, url)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.files == nil {
		c.files = map[string][]byte{}
	}
	c.files[url] = data
	c.use(url)
	if len(c.used) > c.limit {
		delete(c.files, c.used[0])
		c.used = c.used[1:]
	}
	return data, nil
}

// use marks url as the one used last.
func (c *fileCache) use(url string) {
	c.used = append(slices.DeleteFunc(c.used, func(u string) bool { return u == url }), url)
}
