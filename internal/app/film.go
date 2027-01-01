package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggvd"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/video"
)

// openVideo opens the file of a video. Tests replace it.
var openVideo = func(ctx context.Context, url string) (video.File, error) {
	if strings.HasPrefix(url, "demo:") {
		return nil, errors.New("the demo has no such video")
	}
	return video.Fetch(ctx, imageClient, url)
}

// openPage opens an address in the browser. Tests replace it.
var openPage = func(url string) { _ = platform.OpenURL(url) }

const (
	// filmIdle is how long the pointer rests on a video that plays before
	// its bar goes.
	filmIdle = 3 * time.Second
	// filmStep is how far the buttons and the keys go in it.
	filmStep = 10 * time.Second
	// filmRest is how long a video that nothing shows any more is waited
	// for, as a row that is drawn anew is gone for a moment.
	filmRest = 200 * time.Millisecond
)

// film is a video of a message: where it is, and what plays it.
type film struct {
	m      *Model
	name   string
	url    string
	poster backend.Picture

	// begun is whether the player is there in the place of the poster, and
	// seen whether it has a picture to show.
	begun, seen *ggui.StateValue[bool]
	// on is whether it plays, ended whether it came to its end, and waiting
	// whether it waits for more of the file.
	on, ended, waiting *ggui.StateValue[bool]
	// heard is whether it has sound, and left whether the time that is left
	// is told and not the one that went by.
	heard, muted, left *ggui.StateValue[bool]
	// over and near are whether the pointer and the keyboard are at it, and
	// idle whether the pointer has rested for a while.
	over, near, idle *ggui.StateValue[bool]
	// open is whether one of its bar's popouts is, which keeps it up.
	open *ggui.StateValue[bool]
	// at is the place in it.
	at, length   *ggui.StateValue[time.Duration]
	loaded, rate *ggui.StateValue[float64]
	// pop counts how often it was played or held, which a mark tells of.
	pop *ggui.StateValue[int]
	// mark is what it shows: "play" or "pause".
	mark string
	// player plays it, or is nil.
	player *ggui.StateValue[*video.Player]
	last   *video.Player

	// mounts is how many views it has, and stirs how often the pointer has
	// moved over it.
	mounts, stirs int
	// held is whether its place is being dragged, and resume whether it
	// plays on after that.
	held, resume bool
	full         ggui.OverlayHandle
	isFull       *ggui.StateValue[bool]
}

func newFilm(m *Model, name, url string, poster backend.Picture, length time.Duration) *film {
	is := func() *ggui.StateValue[bool] { return ggui.State(false) }
	return &film{
		m: m, name: name, url: url, poster: poster,
		begun: is(), seen: is(), on: is(), ended: is(), waiting: is(), heard: is(), muted: is(), left: is(),
		over: is(), near: is(), idle: is(), open: is(), isFull: is(),
		at: ggui.State(time.Duration(0)), length: ggui.State(length),
		loaded: ggui.State(0.0), rate: ggui.State(1.0), pop: ggui.State(0),
		player: ggui.State[*video.Player](nil),
	}
}

// filmOf is the video at url, kept while its channel is shown.
func (m *Model) filmOf(msg backend.ID, name, url string, poster backend.Picture, length time.Duration) *film {
	key := filmKey{msg, url}
	if f, ok := m.films[key]; ok {
		return f
	}
	f := newFilm(m, name, url, poster, length)
	if m.films == nil {
		m.films = map[filmKey]*film{}
	}
	m.films[key] = f
	return f
}

// filmKey is what a video is known by: two messages may have the same.
type filmKey struct {
	msg backend.ID
	url string
}

// toggle plays the video, or holds it.
func (f *film) toggle(u ggui.UI) {
	if u.Peek(f.on) {
		f.mark = "pause"
		f.pause(u)
	} else {
		f.mark = "play"
		f.play(u)
	}
	u.Set(f.pop, u.Peek(f.pop)+1)
	f.stir(u)
}

func (f *film) pause(u ggui.UI) {
	u.Set(f.on, false)
	if p := u.Peek(f.player); p != nil {
		p.Pause()
	}
}

// play plays the video from where it is, or from its start after its end.
func (f *film) play(u ggui.UI) {
	if f.m.unplayable[f.url] {
		openPage(f.url)
		return
	}
	if u.Peek(f.ended) {
		u.Set(f.ended, false)
		u.Set(f.at, 0)
	}
	u.Set(f.begun, true)
	u.Set(f.on, true)
	if p := u.Peek(f.player); p != nil {
		p.Play()
		return
	}
	f.start(u, false)
}

// start has a player at the place where the video is.
func (f *film) start(u ggui.UI, paused bool) {
	u.Set(f.waiting, true)
	url := f.url
	var p *video.Player
	var told atomic.Bool
	p = video.Open(context.Background(), func(ctx context.Context) (video.File, error) { return openVideo(ctx, url) }, video.Options{
		Engine: func() *ggau.Engine { return playEngine() },
		Volume: amplitude(u.Peek(f.m.mediaLevel())), Muted: u.Peek(f.muted),
		Rate: u.Peek(f.rate), From: u.Peek(f.at), Paused: paused,
		Changed: func() {
			// One word is enough for all that changes until it is heard.
			if !told.Swap(true) {
				f.m.port.Post(func(u ggui.UI) {
					told.Store(false)
					f.follow(u)
				})
			}
		},
	})
	playEngine().SetOutput(u.Peek(f.m.Sound).Speaker)
	f.last = p
	u.Set(f.player, p)
}

// follow takes over where the player is.
func (f *film) follow(u ggui.UI) {
	p := u.Peek(f.player)
	if p == nil {
		return
	}
	s := p.State()
	if s.Status == video.Failed {
		f.fail(u, s.Err)
		return
	}
	if s.Length > 0 {
		u.Set(f.length, s.Length)
	}
	u.Set(f.loaded, s.Loaded)
	u.Set(f.waiting, s.Waiting || s.Status == video.Loading)
	u.Set(f.heard, s.Sound)
	if f.held {
		return
	}
	u.Set(f.at, s.At)
	if s.Status != video.Loading {
		u.Set(f.seen, true)
	}
	if s.Status == video.Ended && u.Peek(f.on) {
		u.Set(f.on, false)
		u.Set(f.ended, true)
	}
}

// fail gives the video up. One in a format that nothing here decodes is for
// the browser, now and the next time.
func (f *film) fail(u ggui.UI, err error) {
	f.drop(u)
	if errors.Is(err, video.ErrFormat) || errors.Is(err, ggvd.ErrUnavailable) || errors.Is(err, ggvd.ErrUnsupported) {
		if f.m.unplayable == nil {
			f.m.unplayable = map[string]bool{}
		}
		f.m.unplayable[f.url] = true
		openPage(f.url)
		return
	}
	f.m.complain(u, cmp(f.name, "The video")+" cannot be played", err)
}

// drop ends the player, and has the poster back.
func (f *film) drop(u ggui.UI) {
	f.close(u)
	u.Set(f.begun, false)
	u.Set(f.on, false)
	u.Set(f.ended, false)
	u.Set(f.waiting, false)
	u.Set(f.at, 0)
}

// rest ends the player of a video that is out of sight. Its poster is there
// when it comes back, and plays from where it was.
func (f *film) rest(u ggui.UI) {
	f.close(u)
	u.Set(f.begun, false)
	u.Set(f.on, false)
	u.Set(f.waiting, false)
}

// restFilms has the videos of the listed messages rest that are not in view.
func (m *Model) restFilms(u ggui.UI, listed map[string]int, inView []string) {
	for key, f := range m.films {
		id := key.msg.String()
		if _, ok := listed[id]; ok && u.Peek(f.player) != nil && !slices.Contains(inView, id) {
			f.rest(u)
		}
	}
}

// close ends the player.
func (f *film) close(u ggui.UI) {
	if p := u.Peek(f.player); p != nil {
		p.Close()
		u.Set(f.player, nil)
	}
	u.Set(f.seen, false)
}

// seek goes to a place in the video.
func (f *film) seek(u ggui.UI, at time.Duration) {
	if length := u.Peek(f.length); length > 0 {
		at = min(at, length)
	}
	at = max(at, 0)
	u.Set(f.at, at)
	u.Set(f.ended, false)
	p := u.Peek(f.player)
	if p == nil {
		f.start(u, !u.Peek(f.on))
		return
	}
	p.Seek(at)
}

// skip goes some way on in the video, or back.
func (f *film) skip(by time.Duration) ggui.Action {
	return func(u ggui.UI) {
		f.stir(u)
		f.seek(u, u.Peek(f.at)+by)
	}
}

// move goes to a share of the video, which is being dragged.
func (f *film) move(u ggui.UI, share float64) {
	if length := u.Peek(f.length); length > 0 {
		f.seek(u, time.Duration(min(max(share, 0), 1)*float64(length)))
	}
}

// hold stops the video while its place is dragged.
func (f *film) hold(u ggui.UI) {
	f.held, f.resume = true, u.Peek(f.on)
	if p := u.Peek(f.player); p != nil {
		p.Pause()
	}
}

func (f *film) release(u ggui.UI) {
	f.held = false
	if p := u.Peek(f.player); p != nil && f.resume {
		p.Play()
	}
	f.stir(u)
}

// sound has the player as loud as chosen.
func (f *film) sound(u ggui.UI) {
	if p := u.Peek(f.player); p != nil {
		p.SetVolume(amplitude(u.Peek(f.m.mediaLevel())), u.Peek(f.muted))
	}
}

// hush silences the video, or has it heard again: not as silently as it
// was, if that was why.
func (f *film) hush(u ggui.UI) {
	now := !u.Peek(f.muted)
	u.Set(f.muted, now)
	if level := f.m.mediaLevel(); !now && u.Peek(level) <= 0 {
		u.Set(level, .3)
	}
	f.sound(u)
	f.stir(u)
}

func (f *film) pace(rate float64) ggui.Action {
	return func(u ggui.UI) {
		u.Set(f.rate, rate)
		if p := u.Peek(f.player); p != nil {
			p.SetRate(rate)
		}
	}
}

// stir has the bar up for as long as it stays after the pointer moved.
func (f *film) stir(u ggui.UI) {
	f.stirs++
	n := f.stirs
	u.Set(f.idle, false)
	time.AfterFunc(filmIdle, func() {
		f.m.port.Post(func(u ggui.UI) {
			if f.stirs == n {
				u.Set(f.idle, true)
			}
		})
	})
}

// shows counts a view of the video. When it has had none for a while, as
// its message is out of sight, nothing of it runs on.
func (f *film) shows(b ggui.Build) {
	f.mounts++
	b.OnCleanup(func() {
		f.mounts--
		if f.mounts > 0 {
			return
		}
		time.AfterFunc(filmRest, func() {
			f.m.port.Post(func(u ggui.UI) {
				if f.mounts == 0 && u.Peek(f.player) != nil {
					f.rest(u)
				}
			})
		})
	})
}

// key does what a key does where the video has the focus.
func (f *film) key(ev ggui.KeyEvent) bool {
	var do ggui.Action
	switch ev.Key {
	case ggui.KeySpace, ggui.KeyK:
		do = f.toggle
	case ggui.KeyJ, ggui.KeyArrowLeft:
		do = f.skip(-filmStep)
	case ggui.KeyL, ggui.KeyArrowRight:
		do = f.skip(filmStep)
	case ggui.KeyM:
		do = f.hush
	case ggui.KeyF:
		do = func(u ggui.UI) { f.fill(u, !u.Peek(f.isFull)) }
	}
	if do == nil || ev.Mods != (ggui.Mods{}) {
		return false
	}
	ggui.RunAction(do)
	return true
}

// fill has the video take the whole screen, or gives it back.
func (f *film) fill(u ggui.UI, on bool) {
	if on == u.Peek(f.isFull) {
		return
	}
	if w := ggui.CurrentWindow(); w != nil {
		w.SetFullscreen(on)
	}
	u.Set(f.isFull, on)
	if !on {
		f.full.Dismiss()
		return
	}
	if !u.Peek(f.begun) {
		f.play(u)
	}
	f.full = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true,
		OnDismiss: func() { f.m.port.Post(func(u ggui.UI) { f.fill(u, false) }) },
		Build:     func(func()) ggui.Widget { return filmFull(f) },
	}))
}

// endFilms ends all the videos of the shown channel.
func (m *Model) endFilms() {
	for _, f := range m.films {
		if f.last != nil {
			f.last.Close()
		}
	}
	clear(m.films)
}
