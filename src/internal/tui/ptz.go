package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"camera-control/internal/apiclient"
)

// ptz is the shared pan/tilt, zoom and focus controls of one (possibly
// changing) camera, as the web's PanTiltPanel and ZoomFocusPanel. The camera
// page's PTZ tab and the broadcast page's controls both use it.
type ptz struct {
	owner                 screen
	slug                  string
	panSpeed, tiltSpeed   int
	zoomSpeed, focusSpeed int
	stepping              bool // a zoom step is in flight
	pt, zoom, focus       *holder
}

func newPTZ(owner screen) *ptz {
	return &ptz{
		owner: owner, panSpeed: 12, tiltSpeed: 10, zoomSpeed: 3, focusSpeed: 3,
		pt: newHolder(owner), zoom: newHolder(owner), focus: newHolder(owner),
	}
}

// partial is a re-read of some parts of a camera's live state.
type partial struct {
	slug  string
	parts []string
	st    apiclient.Status
}

// merge copies the re-read parts into st.
func (p partial) merge(st *apiclient.Status) {
	for _, part := range p.parts {
		if _, failed := p.st.Unavailable[part]; failed {
			continue
		}
		switch part {
		case "power":
			st.Power = p.st.Power
		case "pantilt":
			st.Pan, st.Tilt = p.st.Pan, p.st.Tilt
		case "zoom":
			st.Zoom = p.st.Zoom
		case "focus":
			st.FocusMode, st.Focus = p.st.FocusMode, p.st.Focus
		case "exposure":
			st.AEMode = p.st.AEMode
		case "whitebalance":
			st.WBMode = p.st.WBMode
		case "image":
			st.Mirror, st.Flip = p.st.Mirror, p.st.Flip
		}
		if st.Unavailable != nil {
			delete(st.Unavailable, part)
		}
	}
}

// thenRead wraps a command so that, once it has run, the parts it changed are
// re-read; the result's value is a partial.
func thenRead(c *apiclient.Client, slug string, parts []string, fn func(ctx context.Context, m *apiclient.Cam) error) func(ctx context.Context) (any, error) {
	return func(ctx context.Context) (any, error) {
		m := c.Cam(slug)
		err := fn(ctx, m)
		if len(parts) == 0 {
			return nil, err
		}
		st, _ := m.Parts(ctx, parts...)
		return partial{slug: slug, parts: parts, st: st}, err
	}
}

// run sends a command to the current camera and re-reads parts afterwards.
func (p *ptz) run(a *App, parts []string, fn func(ctx context.Context, m *apiclient.Cam) error) tea.Cmd {
	a.flash, a.info = "", ""
	return a.call(p.owner, "part", thenRead(a.c, p.slug, parts, fn))
}

// setCamera switches the camera the controls drive, stopping any held move
// on the old one.
func (p *ptz) setCamera(a *App, slug string) tea.Cmd {
	if slug == p.slug {
		return nil
	}
	stop := p.stopAll()
	p.slug = slug
	return stop
}

// stopAll releases every held move.
func (p *ptz) stopAll() tea.Cmd {
	return tea.Batch(p.pt.release(), p.zoom.release(), p.focus.release())
}

var ptKeys = map[string]string{
	"up": "up", "k": "up", "down": "down", "j": "down", "left": "left", "h": "left", "right": "right", "l": "right",
	"y": "up-left", "u": "up-right", "b": "down-left", "n": "down-right",
}

func keyID(code rune) string { return "k:" + strconv.Itoa(int(code)) }

// startPT, startZoom and startFocus press the hold controls.
func (p *ptz) startPT(a *App, key string, timed bool, dir string) tea.Cmd {
	slug, ps, ts := p.slug, p.panSpeed, p.tiltSpeed
	c := a.c
	return p.pt.press(a, key, "pt:"+dir, timed,
		func(ctx context.Context) error { return c.Cam(slug).PanTiltMove(ctx, dir, ps, ts) },
		thenRead(c, slug, []string{"pantilt"}, func(ctx context.Context, m *apiclient.Cam) error { return m.PanTiltStop(ctx) }))
}

func (p *ptz) startZoom(a *App, key string, timed bool, dir string) tea.Cmd {
	slug, sp := p.slug, p.zoomSpeed
	c := a.c
	return p.zoom.press(a, key, "zoom:"+dir, timed,
		func(ctx context.Context) error { return c.Cam(slug).ZoomDrive(ctx, dir, sp) },
		thenRead(c, slug, []string{"zoom"}, func(ctx context.Context, m *apiclient.Cam) error { return m.ZoomStop(ctx) }))
}

// zoomStepSize is how far one = / - step moves: it grows with the zoom
// speed, from 256 (speed 0) to 2048 (speed 7) of the 16384 optical range.
func (p *ptz) zoomStepSize() int { return (p.zoomSpeed + 1) * 256 }

// zoomStep zooms one step in (by 1) or out (by -1): it stops a running zoom,
// reads where the zoom is, then sets it one step further. A step still in
// flight swallows further presses, so key repeat steps as fast as the camera
// answers.
func (p *ptz) zoomStep(a *App, by int) tea.Cmd {
	if p.stepping {
		return nil
	}
	p.stepping = true
	stop, stopped := p.zoom.releaseDone()
	slug, step := p.slug, p.zoomStepSize()*by
	a.flash, a.info = "", ""
	return tea.Batch(stop, a.call(p.owner, "zoomstep", thenRead(a.c, slug, []string{"zoom"}, func(ctx context.Context, m *apiclient.Cam) error {
		<-stopped
		st, err := m.Parts(ctx, "zoom")
		if err != nil {
			return err
		}
		cur := *st.Zoom
		next := cur + step
		if step > 0 {
			// Stop at the optical tele end, unless already past it (digital zoom).
			next = min(next, max(cur, apiclient.ZoomMax))
		}
		next = max(next, 0)
		if next == cur {
			return nil
		}
		return m.SetZoom(ctx, next)
	})))
}

func (p *ptz) startFocus(a *App, key string, timed bool, dir string) tea.Cmd {
	slug, sp := p.slug, p.focusSpeed
	c := a.c
	return p.focus.press(a, key, "focus:"+dir, timed,
		func(ctx context.Context) error { return c.Cam(slug).FocusDrive(ctx, dir, sp) },
		thenRead(c, slug, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.FocusStop(ctx) }))
}

// key handles a key press; full adds the position prompts and recalibrate
// (the camera page), which the broadcast controls leave out like the web.
func (p *ptz) key(a *App, m tea.KeyPressMsg, st *apiclient.Status, full bool) (bool, tea.Cmd) {
	if p.slug == "" {
		return false, nil
	}
	k := m.String()
	id := keyID(m.Code)
	timed := !a.releases
	if d, ok := ptKeys[k]; ok {
		return true, p.startPT(a, id, timed, d)
	}
	switch k {
	case "=":
		return true, p.zoomStep(a, 1)
	case "-":
		return true, p.zoomStep(a, -1)
	case "+":
		return true, p.startZoom(a, "latch:tele", false, "tele")
	case "_":
		return true, p.startZoom(a, "latch:wide", false, "wide")
	case "[":
		return true, p.startFocus(a, id, timed, "near")
	case "]":
		return true, p.startFocus(a, id, timed, "far")
	case "space":
		return true, p.stopAll()
	case "H":
		return true, p.run(a, []string{"pantilt"}, func(ctx context.Context, m *apiclient.Cam) error { return m.PanTiltHome(ctx) })
	case "<", ",":
		p.panSpeed, p.tiltSpeed = clamp(p.panSpeed-1, 1, 24), clamp(p.tiltSpeed-1, 1, 20)
		return true, nil
	case ">", ".":
		p.panSpeed, p.tiltSpeed = clamp(p.panSpeed+1, 1, 24), clamp(p.tiltSpeed+1, 1, 20)
		return true, nil
	case "{":
		p.zoomSpeed = clamp(p.zoomSpeed-1, 0, 7)
		return true, nil
	case "}":
		p.zoomSpeed = clamp(p.zoomSpeed+1, 0, 7)
		return true, nil
	case "(":
		p.focusSpeed = clamp(p.focusSpeed-1, 0, 7)
		return true, nil
	case ")":
		p.focusSpeed = clamp(p.focusSpeed+1, 0, 7)
		return true, nil
	case "f":
		return true, p.run(a, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetFocusMode(ctx, "toggle") })
	case "o":
		return true, p.run(a, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.FocusOnePush(ctx) })
	case "i":
		return true, p.run(a, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.FocusInfinity(ctx) })
	}
	if !full {
		return false, nil
	}
	switch k {
	case "g", "G":
		rel := k == "G"
		label, init := "Go to pan tilt", "0 0"
		if rel {
			label = "Move by pan tilt"
		} else if st != nil && st.Pan != nil && st.Tilt != nil {
			init = fmt.Sprintf("%d %d", *st.Pan, *st.Tilt)
		}
		ps, ts := p.panSpeed, p.tiltSpeed
		return true, a.input(label, init, func(s string) tea.Cmd {
			f := strings.Fields(s)
			if len(f) != 2 {
				a.fail(fmt.Errorf("give pan and tilt, e.g. -1200 300"))
				return nil
			}
			pan, err1 := strconv.Atoi(f[0])
			tilt, err2 := strconv.Atoi(f[1])
			if err1 != nil || err2 != nil {
				a.fail(fmt.Errorf("pan and tilt must be whole numbers"))
				return nil
			}
			return p.run(a, []string{"pantilt"}, func(ctx context.Context, m *apiclient.Cam) error {
				if rel {
					return m.PanTiltRelative(ctx, pan, tilt, ps, ts)
				}
				return m.PanTiltAbsolute(ctx, pan, tilt, ps, ts)
			})
		})
	case "z":
		init := ""
		if st != nil && st.Zoom != nil {
			init = strconv.Itoa(*st.Zoom)
		}
		return true, a.input(fmt.Sprintf("Zoom position (0 wide - %d tele)", apiclient.ZoomMax), init, func(s string) tea.Cmd {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 || n > 65535 {
				a.fail(fmt.Errorf("zoom position must be 0-65535"))
				return nil
			}
			return p.run(a, []string{"zoom"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetZoom(ctx, n) })
		})
	case "F":
		init := ""
		if st != nil && st.Focus != nil {
			init = strconv.Itoa(*st.Focus)
		}
		return true, a.input("Focus position (needs manual focus)", init, func(s string) tea.Cmd {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 || n > 65535 {
				a.fail(fmt.Errorf("focus position must be 0-65535"))
				return nil
			}
			return p.run(a, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetFocus(ctx, n) })
		})
	case "X":
		return true, a.askAlways("Recalibrate pan/tilt? The head sweeps its full range, then returns.", func() tea.Cmd {
			return p.run(a, []string{"pantilt"}, func(ctx context.Context, m *apiclient.Cam) error { return m.PanTiltReset(ctx) })
		})
	}
	return false, nil
}

// release handles a key release (kitty protocol).
func (p *ptz) release(m tea.KeyReleaseMsg) tea.Cmd {
	id := keyID(m.Code)
	return tea.Batch(p.pt.releaseKey(id), p.zoom.releaseKey(id), p.focus.releaseKey(id))
}

// click handles a click on one of the controls' buttons.
func (p *ptz) click(a *App, id string) (bool, tea.Cmd) {
	if p.slug == "" {
		return false, nil
	}
	kind, arg, _ := strings.Cut(id, ":")
	switch kind {
	case "pt":
		if arg == "home" {
			return true, p.run(a, []string{"pantilt"}, func(ctx context.Context, m *apiclient.Cam) error { return m.PanTiltHome(ctx) })
		}
		return true, p.startPT(a, "m", false, arg)
	case "zoom":
		return true, p.startZoom(a, "m", false, arg)
	case "focus":
		switch arg {
		case "near", "far":
			return true, p.startFocus(a, "m", false, arg)
		case "mode":
			return true, p.run(a, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetFocusMode(ctx, "toggle") })
		case "onepush":
			return true, p.run(a, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.FocusOnePush(ctx) })
		case "infinity":
			return true, p.run(a, []string{"focus"}, func(ctx context.Context, m *apiclient.Cam) error { return m.FocusInfinity(ctx) })
		}
	}
	return false, nil
}

// mouseUp ends a mouse hold.
func (p *ptz) mouseUp() tea.Cmd {
	return tea.Batch(p.pt.releaseKey("m"), p.zoom.releaseKey("m"), p.focus.releaseKey("m"))
}

// view draws the controls.
func (p *ptz) view(pg *page, st *apiclient.Status, full bool) {
	held := func(id string) bool {
		return p.pt.held() == id || p.zoom.held() == id || p.focus.held() == id
	}
	b := func(id, label string) btn { return btn{id: id, label: label, style: cursorOr(held(id), sBtn)} }

	pg.add(sTitle.Render("Pan / Tilt") + sMuted.Render(fmt.Sprintf("   speed %d / %d   ", p.panSpeed, p.tiltSpeed)) +
		"pan " + num(st, func(s *apiclient.Status) *int { return s.Pan }) +
		"  tilt " + num(st, func(s *apiclient.Status) *int { return s.Tilt }))
	pg.buttons("  ", []btn{b("pt:up-left", "↖"), b("pt:up", "↑"), b("pt:up-right", "↗")})
	pg.buttons("  ", []btn{b("pt:left", "←"), b("pt:home", "⌂"), b("pt:right", "→")})
	pg.buttons("  ", []btn{b("pt:down-left", "↙"), b("pt:down", "↓"), b("pt:down-right", "↘")})
	pg.gap()

	zoom := "—"
	if st != nil && st.Zoom != nil {
		pct := *st.Zoom * 100 / apiclient.ZoomMax
		zoom = fmt.Sprintf("%d (%d%%) %s", *st.Zoom, pct, bar(pct, 20))
	}
	pg.buttons(sTitle.Render("Zoom ")+" ", []btn{b("zoom:wide", "− wide"), b("zoom:tele", "+ tele")})
	pg.add(sMuted.Render(fmt.Sprintf("      speed %d · step %d   ", p.zoomSpeed, p.zoomStepSize())) + zoom)
	pg.gap()

	mode, pos := "—", "—"
	if st != nil && st.FocusMode != nil {
		mode = *st.FocusMode
	}
	if st != nil && st.Focus != nil {
		pos = strconv.Itoa(*st.Focus)
	}
	pg.buttons(sTitle.Render("Focus")+" ", []btn{
		b("focus:near", "[ near"), b("focus:far", "] far"),
		b("focus:mode", "f "+mode), b("focus:onepush", "o one-push AF"), b("focus:infinity", "i ∞"),
	})
	line := sMuted.Render(fmt.Sprintf("      speed %d   ", p.focusSpeed)) + "position " + pos
	if mode == "auto" {
		line += sMuted.Render("   (near/far need manual focus: f)")
	}
	pg.add(line)
}

// ptzKeys are the controls' help lines.
func ptzKeys(full bool) []string {
	out := []string{
		kh("arrows / h j k l", "pan and tilt while held") + "   " + kh("y u b n", "diagonals") + "   " + kh("H", "home"),
		kh("= / -", "zoom in / out one step") + "   " + kh("+ / _", "zoom in / out until space"),
		kh("[ / ]", "focus near / far while held"),
		kh("space", "stop all motion"),
		kh("< >", "pan/tilt speed") + "   " + kh("{ }", "zoom speed and step") + "   " + kh("( )", "focus speed"),
		kh("f", "toggle auto / manual focus") + "   " + kh("o", "one-push AF") + "   " + kh("i", "focus infinity"),
	}
	if full {
		out = append(out,
			kh("g", "go to pan/tilt")+"   "+kh("G", "move by pan/tilt")+"   "+kh("z", "set zoom")+"   "+kh("F", "set focus"),
			kh("X", "recalibrate pan/tilt"),
		)
	}
	return out
}

func num(st *apiclient.Status, f func(*apiclient.Status) *int) string {
	if st == nil || f(st) == nil {
		return "—"
	}
	return strconv.Itoa(*f(st))
}

func str(v *string) string {
	if v == nil {
		return "—"
	}
	return *v
}

func bar(pct, w int) string {
	n := clamp(pct*w/100, 0, w)
	return sAccent.Render(strings.Repeat("█", n)) + sMuted.Render(strings.Repeat("░", w-n))
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }
