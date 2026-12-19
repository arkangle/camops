package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// How long a held key keeps a move going without a key release event: the
// first press must outlast the terminal's key-repeat delay, then each repeat
// renews it for a little longer than the repeat interval.
const (
	holdFirst  = 600 * time.Millisecond
	holdRepeat = 160 * time.Millisecond
)

// holder is one press-and-hold control (pan/tilt, zoom or focus), like the
// web's useHold: the move starts on press and stops once on release, however
// the press ends. The stop waits for the start to have been sent, so the
// camera never keeps moving because the two requests raced.
//
// Terminals that report key releases (kitty keyboard protocol) stop on the
// release. Others only send repeats, so a timed hold stops the move when the
// repeats stop (holdFirst / holdRepeat). Mouse holds always get a release.
type holder struct {
	owner   screen
	a       *App
	key     string // what holds it ("k:<code>" for a key, "m" for the mouse); "" when idle
	what    string // the button held, for highlighting
	gen     int
	started chan struct{}
	stop    func(ctx context.Context) (any, error)
}

type holdTimeout struct {
	h   *holder
	gen int
}

func newHolder(owner screen) *holder { return &holder{owner: owner} }

// held is the button being held, or "".
func (h *holder) held() string { return h.what }

// press starts a move for key; a press of the key already holding it renews a
// timed hold. stop runs on release, after start has been sent; its result is
// delivered to the owner as tag "hold".
func (h *holder) press(a *App, key, what string, timed bool,
	start func(ctx context.Context) error, stop func(ctx context.Context) (any, error)) tea.Cmd {
	h.a = a
	if h.key == key {
		if !timed {
			return nil // a repeat of a key we get the release of
		}
		h.gen++
		return h.timer(holdRepeat)
	}
	// Switching straight to another move: its start waits for the old
	// move's stop, which would otherwise stop the new move if it came later.
	var cmds []tea.Cmd
	var prev <-chan struct{} = closed
	if h.key != "" {
		var stopCmd tea.Cmd
		stopCmd, prev = h.releaseDone()
		cmds = append(cmds, stopCmd)
	}
	h.key, h.what, h.stop = key, what, stop
	h.gen++
	started := make(chan struct{})
	h.started = started
	a.flash, a.info = "", ""
	cmds = append(cmds, a.call(h.owner, "hold", func(ctx context.Context) (any, error) {
		defer close(started)
		<-prev
		return nil, start(ctx)
	}))
	if timed {
		cmds = append(cmds, h.timer(holdFirst))
	}
	return tea.Batch(cmds...)
}

func (h *holder) timer(d time.Duration) tea.Cmd {
	gen := h.gen
	return tea.Tick(d, func(time.Time) tea.Msg { return holdTimeout{h: h, gen: gen} })
}

func (h *holder) timeout(gen int) tea.Cmd {
	if gen != h.gen || h.key == "" {
		return nil
	}
	return h.release()
}

// releaseKey releases the hold if key holds it.
func (h *holder) releaseKey(key string) tea.Cmd {
	if h.key != key {
		return nil
	}
	return h.release()
}

// release stops the move, if one is held.
func (h *holder) release() tea.Cmd {
	cmd, _ := h.releaseDone()
	return cmd
}

// closed is a channel that is already closed.
var closed = func() chan struct{} { c := make(chan struct{}); close(c); return c }()

// releaseDone is release, also returning a channel closed once the stop has
// been sent.
func (h *holder) releaseDone() (tea.Cmd, <-chan struct{}) {
	if h.key == "" {
		return nil, closed
	}
	started, stop := h.started, h.stop
	h.key, h.what, h.stop = "", "", nil
	h.gen++
	done := make(chan struct{})
	return h.a.call(h.owner, "hold", func(ctx context.Context) (any, error) {
		defer close(done)
		<-started
		// Stop even if the screen's context is done (e.g. on quit).
		ctx = context.WithoutCancel(ctx)
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return stop(ctx)
	}), done
}
