package tui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"camera-control/internal/apiclient"
)

// ---- a fake camops API

type fakeAPI struct {
	mu   sync.Mutex
	reqs []string
}

func (f *fakeAPI) log() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reqs)
}

// controls lists the requests that change something (not reads).
func (f *fakeAPI) controls() []string {
	var out []string
	for _, r := range f.log() {
		if !strings.HasPrefix(r, "GET ") {
			out = append(out, r)
		}
	}
	return out
}

func newFakeAPI(t *testing.T) (*apiclient.Client, *fakeAPI) {
	f := &fakeAPI{}
	one, two := "cam-1", "cam-2"
	cams := []map[string]any{
		{"slug": "cam-1", "name": "Stage Left", "host": "cam-1", "port": 52381, "framing": "ip", "address": 1},
		{"slug": "cam-2", "name": "Stage Right", "host": "cam-2", "port": 52381, "framing": "ip", "address": 1},
	}
	atem := map[string]any{"id": 7, "name": "Main", "connected": true, "product": "ATEM Mini", "program": 1, "preview": 2,
		"inputs": []map[string]any{{"number": 0, "name": "Black"}, {"number": 1, "name": "Cam1", "camera": one}, {"number": 2, "name": "Cam2", "camera": two}}}
	routes := map[string]any{
		"GET /api/v1/cameras":               cams,
		"GET /api/v1/cameras/cam-1":         cams[0],
		"GET /api/v1/cameras/cam-1/status":  map[string]any{"power": "on", "zoom": 0, "focus_mode": "auto", "focus": 100, "pan": 0, "tilt": 0},
		"GET /api/v1/cameras/cam-1/presets": []map[string]any{{"number": 3, "stored_at": "2026-12-01T10:00:00Z"}},
		"GET /api/v1/cameras/cam-1/pantilt": map[string]any{"pan": 5, "tilt": 6},
		"GET /api/v1/cameras/cam-2/pantilt": map[string]any{"pan": 7, "tilt": 8},
		"GET /api/v1/cameras/cam-1/zoom":    map[string]any{"position": 4096},
		"GET /api/v1/broadcasts":            []map[string]any{{"id": 4, "name": "Sunday", "camera_count": 2}, {"id": 5, "name": "Plain", "camera_count": 1}},
		"GET /api/v1/broadcasts/5":          map[string]any{"id": 5, "name": "Plain", "cameras": cams[:1], "buttons": []map[string]any{}},
		"GET /api/v1/broadcasts/4": map[string]any{"id": 4, "name": "Sunday", "atem_switcher": map[string]any{"id": 7, "name": "Main"}, "cameras": cams, "buttons": []map[string]any{
			{"id": 10, "name": "Pulpit", "position": 0, "shots": []map[string]any{{"camera": "cam-1", "preset": 1}}},
			{"id": 11, "name": "Wide both", "position": 1, "shots": []map[string]any{{"camera": "cam-1", "preset": 2}, {"camera": "cam-2", "preset": 2}}},
		}},
		"POST /api/v1/broadcasts/4/buttons/10/recall": map[string]any{"button": map[string]any{"id": 10}, "results": []map[string]any{{"camera": "cam-1"}}},
		"GET /api/v1/atem/switchers/7/state":          atem,
		"POST /api/v1/atem/switchers/7/cut":           atem,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		f.mu.Lock()
		f.reqs = append(f.reqs, key)
		f.mu.Unlock()
		if v, ok := routes[key]; ok {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(v)
			return
		}
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return apiclient.New(srv.URL), f
}

// ---- a harness that runs the app like Bubble Tea: commands run in
// goroutines, their messages come back through one loop.

type harness struct {
	t    *testing.T
	a    *App
	msgs chan tea.Msg
	quit bool
}

func newHarness(t *testing.T, releases bool) (*harness, *fakeAPI) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	c, f := newFakeAPI(t)
	h := &harness{t: t, a: newApp(context.Background(), c), msgs: make(chan tea.Msg, 256)}
	h.a.releases = releases
	h.send(tea.WindowSizeMsg{Width: 140, Height: 50})
	h.run(h.a.Init())
	h.settle()
	return h, f
}

func (h *harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if b, ok := msg.(tea.BatchMsg); ok {
			for _, c := range b {
				h.run(c)
			}
			return
		}
		if msg != nil {
			h.msgs <- msg
		}
	}()
}

func (h *harness) send(msg tea.Msg) {
	if _, ok := msg.(tea.QuitMsg); ok {
		h.quit = true
		return
	}
	_, cmd := h.a.Update(msg)
	h.run(cmd)
}

// pump handles messages for d.
func (h *harness) pump(d time.Duration) {
	end := time.After(d)
	for {
		select {
		case m := <-h.msgs:
			h.send(m)
		case <-end:
			return
		}
	}
}

// settle handles messages until none come for a short while.
func (h *harness) settle() {
	for {
		select {
		case m := <-h.msgs:
			h.send(m)
		case <-time.After(80 * time.Millisecond):
			return
		}
	}
}

func (h *harness) key(k string) {
	h.send(keyPress(k))
	h.settle()
}

func keyPress(k string) tea.KeyPressMsg {
	switch k {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

// openCamera opens the first camera from the home screen.
func (h *harness) openCamera() *cameraScreen {
	h.key("enter")
	s, ok := h.a.topScreen().(*cameraScreen)
	if !ok {
		h.t.Fatalf("top screen is %T, want the camera screen", h.a.topScreen())
	}
	return s
}

func wantControls(t *testing.T, f *fakeAPI, want ...string) {
	t.Helper()
	got := f.controls()
	if !slices.Equal(got, want) {
		t.Fatalf("control requests:\n got %q\nwant %q", got, want)
	}
}

// ---- tests

func TestHoldWithKeyRelease(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	h.send(keyPress("up"))
	h.send(tea.KeyPressMsg{Code: tea.KeyUp, IsRepeat: true})
	h.settle()
	wantControls(t, f, "POST /api/v1/cameras/cam-1/pantilt/move")
	h.send(tea.KeyReleaseMsg{Code: tea.KeyUp})
	h.settle()
	wantControls(t, f, "POST /api/v1/cameras/cam-1/pantilt/move", "POST /api/v1/cameras/cam-1/pantilt/stop")
	// The stop re-reads the position.
	if s := h.a.topScreen().(*cameraScreen); s.status == nil || s.status.Pan == nil || *s.status.Pan != 5 {
		t.Errorf("status after stop = %+v", s.status)
	}
}

func TestTimedHoldStopsWhenRepeatsStop(t *testing.T) {
	h, f := newHarness(t, false)
	h.openCamera()
	// Key repeats renew the move without sending it again.
	for i := 0; i < 5; i++ {
		h.send(keyPress("right"))
		h.pump(50 * time.Millisecond)
	}
	wantControls(t, f, "POST /api/v1/cameras/cam-1/pantilt/move")
	h.pump(holdRepeat + 150*time.Millisecond)
	wantControls(t, f, "POST /api/v1/cameras/cam-1/pantilt/move", "POST /api/v1/cameras/cam-1/pantilt/stop")
}

func TestOtherKeyReplacesHold(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	h.key("up")
	h.key("right")
	h.key(" ") // space: stop everything
	h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	h.settle()
	wantControls(t, f,
		"POST /api/v1/cameras/cam-1/pantilt/move",
		"POST /api/v1/cameras/cam-1/pantilt/stop",
		"POST /api/v1/cameras/cam-1/pantilt/move",
		"POST /api/v1/cameras/cam-1/pantilt/stop",
	)
}

func TestQuitStopsHeldMove(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	h.key("+")
	h.key("ctrl+c")
	if !h.quit {
		t.Fatal("did not quit")
	}
	wantControls(t, f, "POST /api/v1/cameras/cam-1/zoom/drive", "POST /api/v1/cameras/cam-1/zoom/stop")
}

func TestZoomStep(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	h.key("=")
	h.key("-")
	// Each step reads the zoom (4096 here), then sets it one step (speed 3:
	// 1024) further.
	wantControls(t, f, "PUT /api/v1/cameras/cam-1/zoom", "PUT /api/v1/cameras/cam-1/zoom")
	if n := strings.Count(strings.Join(f.log(), ","), "GET /api/v1/cameras/cam-1/zoom"); n < 4 {
		t.Errorf("zoom read %d times, want a read before and after each step", n)
	}
	if got := h.a.topScreen().(*cameraScreen).ctrl.stepping; got {
		t.Error("still stepping after the steps finished")
	}
}

func TestZoomStepSize(t *testing.T) {
	// The step size follows the zoom speed.
	p := newPTZ(nil)
	for speed, want := range map[int]int{0: 256, 3: 1024, 7: 2048} {
		p.zoomSpeed = speed
		if got := p.zoomStepSize(); got != want {
			t.Errorf("speed %d: step %d, want %d", speed, got, want)
		}
	}
}

func TestZoomLatch(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	// + keeps zooming after the key is let go, until space.
	h.key("+")
	h.send(tea.KeyReleaseMsg{Code: '='})
	h.send(tea.KeyReleaseMsg{Code: '+'})
	h.settle()
	wantControls(t, f, "POST /api/v1/cameras/cam-1/zoom/drive")
	// _ turns it round; a step stops it first.
	h.key("_")
	h.key("=")
	wantControls(t, f,
		"POST /api/v1/cameras/cam-1/zoom/drive",
		"POST /api/v1/cameras/cam-1/zoom/stop",
		"POST /api/v1/cameras/cam-1/zoom/drive",
		"POST /api/v1/cameras/cam-1/zoom/stop",
		"PUT /api/v1/cameras/cam-1/zoom",
	)
	h.key("+")
	h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	h.settle()
	got := f.controls()
	if got[len(got)-1] != "POST /api/v1/cameras/cam-1/zoom/stop" {
		t.Errorf("space did not stop the zoom: %q", got)
	}
}

func TestBackStopsHeldMove(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	h.key("[")
	h.key("q")
	if _, ok := h.a.topScreen().(*home); !ok {
		t.Fatalf("top screen is %T after q", h.a.topScreen())
	}
	wantControls(t, f, "POST /api/v1/cameras/cam-1/focus/drive", "POST /api/v1/cameras/cam-1/focus/stop")
}

func TestMouseHold(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	h.a.render()
	var at *hit
	for i, x := range h.a.content.hits {
		if x.id == "pt:up" {
			at = &h.a.content.hits[i]
		}
	}
	if at == nil {
		t.Fatal("no pt:up button on the PTZ tab")
	}
	h.send(tea.MouseClickMsg{X: at.x0 + 1, Y: at.y + h.a.top, Button: tea.MouseLeft})
	h.settle()
	h.send(tea.MouseReleaseMsg{X: at.x0 + 1, Y: at.y + h.a.top, Button: tea.MouseLeft})
	h.settle()
	wantControls(t, f, "POST /api/v1/cameras/cam-1/pantilt/move", "POST /api/v1/cameras/cam-1/pantilt/stop")
}

func TestPresetStoreAsksFirst(t *testing.T) {
	h, f := newHarness(t, true)
	h.openCamera()
	h.key("tab") // Presets
	h.key("s")
	wantControls(t, f)
	if h.a.confirm == nil {
		t.Fatal("store did not ask")
	}
	h.key("y")
	wantControls(t, f, "PUT /api/v1/cameras/cam-1/presets/1")
	h.key("enter")
	wantControls(t, f, "PUT /api/v1/cameras/cam-1/presets/1", "POST /api/v1/cameras/cam-1/presets/1/recall")
}

func TestBroadcastRecallAndCut(t *testing.T) {
	h, f := newHarness(t, true)
	h.key("tab") // Broadcasts
	h.key("enter")
	s, ok := h.a.topScreen().(*broadcastScreen)
	if !ok || s.b == nil {
		t.Fatalf("top screen is %T, broadcast not loaded", h.a.topScreen())
	}
	h.key("enter") // the first button: Pulpit
	h.key("c")
	wantControls(t, f, "POST /api/v1/broadcasts/4/buttons/10/recall", "POST /api/v1/atem/switchers/7/cut")
	if sel := s.selected["cam-1"]; sel.key != "b10" || sel.action != "recall" {
		t.Errorf("selection = %+v", s.selected)
	}
	// Controls: v shows them, 2 picks the second camera, arrows drive it.
	h.key("v")
	h.key("2")
	h.key("up")
	h.send(tea.KeyReleaseMsg{Code: tea.KeyUp})
	h.settle()
	wantControls(t, f, "POST /api/v1/broadcasts/4/buttons/10/recall", "POST /api/v1/atem/switchers/7/cut",
		"POST /api/v1/cameras/cam-2/pantilt/move", "POST /api/v1/cameras/cam-2/pantilt/stop")
	view := h.a.render()
	for _, want := range []string{"Pulpit", "Wide both", "LIVE", "Controlling"} {
		if !strings.Contains(view, want) {
			t.Errorf("broadcast view lacks %q", want)
		}
	}
}

// The camera list has no switcher, so no tally; nothing reads one.
func TestHomeHasNoTally(t *testing.T) {
	h, f := newHarness(t, true)
	view := h.a.render()
	for _, want := range []string{"Stage Left", "Stage Right"} {
		if !strings.Contains(view, want) {
			t.Errorf("home view lacks %q", want)
		}
	}
	if strings.Contains(view, "LIVE") || strings.Contains(view, "PVW") {
		t.Errorf("home view shows a tally:\n%s", view)
	}
	for _, r := range f.log() {
		if strings.Contains(r, "/atem") {
			t.Errorf("home read the switcher: %s", r)
		}
	}
}

// A broadcast without a switcher shows no switcher section, and c does nothing.
func TestBroadcastWithoutSwitcher(t *testing.T) {
	h, f := newHarness(t, true)
	h.key("tab") // Broadcasts
	h.key("down")
	h.key("enter")
	s, ok := h.a.topScreen().(*broadcastScreen)
	if !ok || s.b == nil || s.b.Name != "Plain" {
		t.Fatalf("top screen is %T, broadcast not loaded", h.a.topScreen())
	}
	h.key("c")
	h.key("shift+tab")
	if s.area == 0 {
		t.Errorf("tab moved to the missing switcher")
	}
	view := h.a.render()
	if strings.Contains(view, "Switcher") {
		t.Errorf("broadcast view shows a switcher:\n%s", view)
	}
	for _, r := range f.log() {
		if strings.Contains(r, "/atem") {
			t.Errorf("read the switcher: %s", r)
		}
	}
}

func TestPageHits(t *testing.T) {
	p := page{width: 20}
	p.add("title")
	p.buttons("> ", []btn{{id: "a", label: "aaaa", style: sBtn}, {id: "b", label: "bbbb", style: sBtn}, {id: "c", label: "cccc", style: sBtn}})
	// "> " + " aaaa " + " " + " bbbb " = 15 wide; " cccc " wraps.
	if p.at(3, 1) != "a" || p.at(10, 1) != "b" || p.at(8, 1) != "" {
		t.Errorf("hits = %+v", p.hits)
	}
	if len(p.lines) != 3 || p.at(3, 2) != "c" {
		t.Errorf("wrap: lines %q hits %+v", p.lines, p.hits)
	}
}
