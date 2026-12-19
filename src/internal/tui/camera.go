package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"camera-control/internal/apiclient"
)

// cameraScreen is one camera's controls (the web's /cameras/:slug): PTZ,
// Presets, Image and Advanced tabs beside the live status.
type cameraScreen struct {
	base
	cam  apiclient.Camera
	tab  int
	ctrl *ptz

	status    *apiclient.Status
	statusErr error
	fetching  bool
	updated   time.Time
	pollGen   int
	shown     bool

	// presets
	presets   []apiclient.PresetRecord
	presetCur int // 0-15: quick presets 1-16
	last      int // last preset used, -1 for none
	lastDid   string

	// image
	imgCur     int
	backlight  *string
	expcomp    *string // not readable; what was last set here
	values     map[string]int
	valueErr   map[string]string
	imageReady bool

	// advanced
	advCur int
	rawHex string
	rawLog []rawEntry
}

type rawEntry struct {
	at, sent, reply, err string
}

var cameraTabs = []string{"PTZ", "Presets", "Image", "Advanced"}

func newCameraScreen(c apiclient.Camera) *cameraScreen {
	s := &cameraScreen{base: newBase(), cam: c, last: -1, rawHex: "81 09 04 00 FF",
		values: map[string]int{}, valueErr: map[string]string{}}
	s.ctrl = newPTZ(s)
	s.ctrl.slug = c.Slug
	return s
}

func (s *cameraScreen) title(a *App) string { return s.cam.Name }
func (s *cameraScreen) wantsAtem() bool     { return true }
func (s *cameraScreen) m(a *App) *apiclient.Cam {
	return a.c.Cam(s.cam.Slug)
}

func (s *cameraScreen) show(a *App) tea.Cmd {
	s.shown = true
	slug := s.cam.Slug
	cmds := []tea.Cmd{
		a.call(s, "camera", func(ctx context.Context) (any, error) { return a.c.Camera(ctx, slug) }),
		s.readStatus(a),
		s.readPresets(a),
	}
	if s.tab == 2 {
		cmds = append(cmds, s.readImage(a))
	}
	return tea.Batch(cmds...)
}

func (s *cameraScreen) hide(a *App) tea.Cmd {
	s.shown = false
	s.pollGen++
	return s.ctrl.stopAll()
}

// ---- reads

func (s *cameraScreen) readStatus(a *App) tea.Cmd {
	if s.fetching {
		return nil
	}
	s.fetching = true
	s.pollGen++
	m := s.m(a)
	return a.call(s, "status", func(ctx context.Context) (any, error) { return m.Status(ctx) })
}

func (s *cameraScreen) schedule(a *App) tea.Cmd {
	s.pollGen++
	if !s.shown || a.cfg.StatusRate <= 0 {
		return nil
	}
	return a.after(s, time.Duration(a.cfg.StatusRate)*time.Millisecond, "status", s.pollGen)
}

func (s *cameraScreen) readPresets(a *App) tea.Cmd {
	m := s.m(a)
	return a.call(s, "presets", func(ctx context.Context) (any, error) { return m.Presets(ctx) })
}

// readImage reads what the Image tab shows that /status doesn't: backlight
// and the 0-255 settings (each a camera round trip, so only on demand).
func (s *cameraScreen) readImage(a *App) tea.Cmd {
	s.imageReady = true
	m := s.m(a)
	cmds := []tea.Cmd{a.call(s, "backlight", func(ctx context.Context) (any, error) { return m.Backlight(ctx) })}
	for _, n := range apiclient.SettingNames {
		cmds = append(cmds, s.readSetting(a, n))
	}
	return tea.Batch(cmds...)
}

func (s *cameraScreen) readSetting(a *App, name string) tea.Cmd {
	m := s.m(a)
	return a.call(s, "setting:"+name, func(ctx context.Context) (any, error) { return m.Setting(ctx, name) })
}

// run sends a command and re-reads the given parts (nil: none).
func (s *cameraScreen) run(a *App, parts []string, fn func(ctx context.Context, m *apiclient.Cam) error) tea.Cmd {
	a.flash, a.info = "", ""
	return a.call(s, "part", thenRead(a.c, s.cam.Slug, parts, fn))
}

// ---- update

func (s *cameraScreen) update(a *App, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case result:
		return s.result(a, m)
	case tick:
		if m.gen == s.pollGen && m.what == "status" {
			return s.readStatus(a)
		}
	case rateChanged:
		if !s.fetching {
			return s.schedule(a)
		}
	case releaseAll:
		return s.ctrl.stopAll()
	case tea.KeyReleaseMsg:
		return s.ctrl.release(m)
	case mouseUp:
		return s.ctrl.mouseUp()
	case clickMsg:
		return s.click(a, m.id)
	case tea.KeyPressMsg:
		return s.key(a, m)
	}
	return nil
}

func (s *cameraScreen) result(a *App, m result) tea.Cmd {
	switch {
	case m.tag == "camera":
		if m.err == nil {
			s.cam = m.val.(apiclient.Camera)
		}
	case m.tag == "status":
		s.fetching = false
		s.statusErr = m.err
		if m.err == nil {
			st := m.val.(apiclient.Status)
			s.status = &st
			s.updated = time.Now()
		}
		return s.schedule(a)
	case m.tag == "part" || m.tag == "hold" || m.tag == "zoomstep":
		if m.tag == "zoomstep" {
			s.ctrl.stepping = false
		}
		a.fail(m.err)
		if p, ok := m.val.(partial); ok && p.slug == s.cam.Slug {
			if s.status == nil {
				s.status = &apiclient.Status{}
			}
			p.merge(s.status)
		}
	case m.tag == "presets":
		if m.err == nil {
			s.presets = m.val.([]apiclient.PresetRecord)
		}
	case m.tag == "preset":
		a.fail(m.err)
		if p, ok := m.val.(partial); ok && s.status != nil {
			p.merge(s.status)
		}
		return s.readPresets(a)
	case m.tag == "backlight":
		if m.err == nil {
			v := m.val.(string)
			s.backlight = &v
		}
	case strings.HasPrefix(m.tag, "setting:"):
		name := strings.TrimPrefix(m.tag, "setting:")
		if m.err != nil {
			delete(s.values, name)
			s.valueErr[name] = m.err.Error()
		} else {
			s.values[name] = m.val.(int)
			delete(s.valueErr, name)
		}
	case strings.HasPrefix(m.tag, "set:"):
		// A settings command: show its error, then re-read the value.
		a.fail(m.err)
		return s.readSetting(a, strings.TrimPrefix(m.tag, "set:"))
	case m.tag == "backlight-set":
		a.fail(m.err)
		m2 := s.m(a)
		return a.call(s, "backlight", func(ctx context.Context) (any, error) { return m2.Backlight(ctx) })
	case m.tag == "full":
		a.fail(m.err)
		return s.readStatus(a)
	case m.tag == "raw":
		e := m.val.(rawEntry)
		if m.err != nil {
			e.err = m.err.Error()
		}
		s.rawLog = append([]rawEntry{e}, s.rawLog...)
		if len(s.rawLog) > 50 {
			s.rawLog = s.rawLog[:50]
		}
	case m.tag == "done":
		a.fail(m.err)
		if m.err == nil {
			a.info = "Sent."
		}
	}
	return nil
}

// full runs a command, then re-reads the whole status (as the web's default).
func (s *cameraScreen) full(a *App, fn func(ctx context.Context, m *apiclient.Cam) error) tea.Cmd {
	m := s.m(a)
	return a.command(s, "full", func(ctx context.Context) error { return fn(ctx, m) })
}

func (s *cameraScreen) setTab(a *App, t int) tea.Cmd {
	if t == s.tab {
		return nil
	}
	var cmds []tea.Cmd
	if s.tab == 0 {
		cmds = append(cmds, s.ctrl.stopAll())
	}
	s.tab = t
	if t == 2 && !s.imageReady {
		cmds = append(cmds, s.readImage(a))
	}
	if t == 1 {
		cmds = append(cmds, s.readPresets(a))
	}
	return tea.Batch(cmds...)
}

func (s *cameraScreen) key(a *App, m tea.KeyPressMsg) tea.Cmd {
	switch k := m.String(); k {
	case "tab":
		return s.setTab(a, (s.tab+1)%len(cameraTabs))
	case "shift+tab":
		return s.setTab(a, (s.tab+len(cameraTabs)-1)%len(cameraTabs))
	case "r":
		cmds := []tea.Cmd{s.readStatus(a), s.readPresets(a), a.readAtem()}
		if s.tab == 2 {
			cmds = append(cmds, s.readImage(a))
		}
		return tea.Batch(cmds...)
	case "P":
		if s.status == nil || s.status.Power == nil {
			a.fail(fmt.Errorf("power state unknown; refresh with r"))
			return nil
		}
		to := "on"
		if *s.status.Power == "on" {
			to = "off"
		}
		label := map[string]string{"on": "Power the camera on?", "off": "Put the camera in standby?"}[to]
		return a.askAlways(label, func() tea.Cmd {
			return s.full(a, func(ctx context.Context, m *apiclient.Cam) error { return m.SetPower(ctx, to) })
		})
	}
	switch s.tab {
	case 0:
		_, cmd := s.ctrl.key(a, m, s.status, true)
		return cmd
	case 1:
		return s.presetKey(a, m)
	case 2:
		return s.imageKey(a, m)
	case 3:
		return s.advancedKey(a, m)
	}
	return nil
}

func (s *cameraScreen) click(a *App, id string) tea.Cmd {
	kind, arg, _ := strings.Cut(id, ":")
	switch kind {
	case "tab":
		t, _ := strconv.Atoi(arg)
		return s.setTab(a, t)
	case "preset":
		n, _ := strconv.Atoi(arg)
		if n >= 1 && n <= 16 {
			s.presetCur = n - 1
		}
		return s.recall(a, n)
	case "img":
		i, _ := strconv.Atoi(arg)
		s.imgCur = i
		return s.imageAct(a, "enter")
	case "adv":
		i, _ := strconv.Atoi(arg)
		s.advCur = i
		return s.advancedAct(a)
	}
	_, cmd := s.ctrl.click(a, id)
	return cmd
}

// ---- presets tab

func (s *cameraScreen) known(n int) *apiclient.PresetRecord {
	for i := range s.presets {
		if s.presets[i].Number == n {
			return &s.presets[i]
		}
	}
	return nil
}

func (s *cameraScreen) recall(a *App, n int) tea.Cmd {
	s.last, s.lastDid = n, "recall"
	a.flash, a.info = "", ""
	return a.call(s, "preset", thenRead(a.c, s.cam.Slug, apiclient.PTZFParts, func(ctx context.Context, m *apiclient.Cam) error {
		return m.PresetRecall(ctx, n)
	}))
}

func (s *cameraScreen) store(a *App, n int) tea.Cmd {
	return a.ask(fmt.Sprintf("Store preset %d? Saves the camera's current position, zoom and focus.", n), func() tea.Cmd {
		s.last, s.lastDid = n, "store"
		a.flash, a.info = "", ""
		return a.call(s, "preset", thenRead(a.c, s.cam.Slug, nil, func(ctx context.Context, m *apiclient.Cam) error {
			return m.PresetStore(ctx, n)
		}))
	})
}

func (s *cameraScreen) clearPreset(a *App, n int) tea.Cmd {
	return a.ask(fmt.Sprintf("Clear preset %d?", n), func() tea.Cmd {
		s.last, s.lastDid = n, "clear"
		a.flash, a.info = "", ""
		return a.call(s, "preset", thenRead(a.c, s.cam.Slug, nil, func(ctx context.Context, m *apiclient.Cam) error {
			return m.PresetClear(ctx, n)
		}))
	})
}

func (s *cameraScreen) presetKey(a *App, m tea.KeyPressMsg) tea.Cmd {
	n := s.presetCur + 1
	switch m.String() {
	case "left", "h":
		s.presetCur = max(0, s.presetCur-1)
	case "right", "l":
		s.presetCur = min(15, s.presetCur+1)
	case "up", "k":
		if s.presetCur >= 4 {
			s.presetCur -= 4
		}
	case "down", "j":
		if s.presetCur < 12 {
			s.presetCur += 4
		}
	case "enter", "space":
		return s.recall(a, n)
	case "s":
		return s.store(a, n)
	case "x":
		return s.clearPreset(a, n)
	case "n", "N", "#":
		verb := map[string]string{"n": "Recall", "N": "Store", "#": "Clear"}[m.String()]
		init := ""
		if s.last >= 0 {
			init = strconv.Itoa(s.last)
		}
		return a.input(verb+" preset (0-254)", init, func(v string) tea.Cmd {
			p, err := strconv.Atoi(v)
			if err != nil || p < 0 || p > 254 {
				a.fail(fmt.Errorf("a preset is 0-254"))
				return nil
			}
			if p >= 1 && p <= 16 {
				s.presetCur = p - 1
			}
			switch verb {
			case "Store":
				return s.store(a, p)
			case "Clear":
				return s.clearPreset(a, p)
			}
			return s.recall(a, p)
		})
	}
	return nil
}

func (s *cameraScreen) presetsView(p *page) {
	p.add(sTitle.Render("Presets") + sMuted.Render("   • stored through camops"))
	for r := 0; r < 4; r++ {
		var row []btn
		for c := 0; c < 4; c++ {
			n := r*4 + c + 1
			label := fmt.Sprintf("%2d ", n)
			if s.known(n) != nil {
				label = fmt.Sprintf("%2d•", n)
			}
			st := sBtn
			if n == s.last {
				st = map[string]lipgloss.Style{"recall": sRecall, "store": sStore, "clear": sClear}[s.lastDid]
			}
			row = append(row, btn{id: "preset:" + itoa(n), label: label, style: cursorOr(n-1 == s.presetCur, st)})
		}
		p.buttons("  ", row)
	}
	var others []btn
	for _, pr := range s.presets {
		if pr.Number < 1 || pr.Number > 16 {
			st := sBtn
			if pr.Number == s.last {
				st = map[string]lipgloss.Style{"recall": sRecall, "store": sStore, "clear": sClear}[s.lastDid]
			}
			others = append(others, btn{id: "preset:" + itoa(pr.Number), label: "#" + itoa(pr.Number), style: st})
		}
	}
	if len(others) > 0 {
		p.gap()
		p.buttons(sMuted.Render("  others "), others)
	}
	p.gap()
	p.add("  " + describePreset(s.presetCur+1, s.known(s.presetCur+1)))
	if s.last >= 0 {
		p.add(sMuted.Render(fmt.Sprintf("  last: preset %d (%s)", s.last, s.lastDid)))
	}
}

func describePreset(n int, r *apiclient.PresetRecord) string {
	if r == nil {
		return sMuted.Render(fmt.Sprintf("Preset %d: not known to be set", n))
	}
	out := fmt.Sprintf("Preset %d · stored %s", n, r.StoredAt.Local().Format("2006-01-02 15:04:05"))
	if r.RecalledAt != nil {
		out += " · recalled " + r.RecalledAt.Local().Format("2006-01-02 15:04:05")
	}
	return out
}

// ---- image tab

// imageRows: exposure mode, backlight, exposure compensation, white balance,
// WB one-push, mirror, flip, then the settings.
const imgFixed = 7

func (s *cameraScreen) imageRows() int { return imgFixed + len(apiclient.SettingNames) }

func cycle(list []string, cur *string, by int) string {
	i := 0
	if cur != nil {
		i = slices.Index(list, *cur)
	}
	if i < 0 {
		i = 0
	}
	return list[(i+by+len(list))%len(list)]
}

func flipOnOff(v *string) string {
	if v != nil && *v == "on" {
		return "off"
	}
	return "on"
}

func (s *cameraScreen) imageKey(a *App, m tea.KeyPressMsg) tea.Cmd {
	switch k := m.String(); k {
	case "up", "k":
		s.imgCur = max(0, s.imgCur-1)
	case "down", "j":
		s.imgCur = min(s.imageRows()-1, s.imgCur+1)
	default:
		return s.imageAct(a, k)
	}
	return nil
}

// imageAct applies a key to the current Image row: ←/→ change a mode or step
// a setting, enter/space toggles, runs or asks for a value, x resets.
func (s *cameraScreen) imageAct(a *App, k string) tea.Cmd {
	by := map[string]int{"left": -1, "h": -1, "right": 1, "l": 1}[k]
	act := k == "enter" || k == "space"
	st := s.status
	if st == nil {
		st = &apiclient.Status{}
	}
	switch s.imgCur {
	case 0:
		if by != 0 || act {
			mode := cycle(apiclient.AEModes, st.AEMode, dir(by))
			return s.run(a, []string{"exposure"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetExposureMode(ctx, mode) })
		}
	case 1:
		if act || by != 0 {
			to := flipOnOff(s.backlight)
			s.backlight = &to
			m := s.m(a)
			return a.command(s, "backlight-set", func(ctx context.Context) error { return m.SetBacklight(ctx, to) })
		}
	case 2:
		if act || by != 0 {
			to := flipOnOff(s.expcomp)
			s.expcomp = &to
			m := s.m(a)
			return a.command(s, "done", func(ctx context.Context) error { return m.SetExposureComp(ctx, to) })
		}
	case 3:
		if by != 0 || act {
			mode := cycle(apiclient.WBModes, st.WBMode, dir(by))
			return s.run(a, []string{"whitebalance"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetWBMode(ctx, mode) })
		}
	case 4:
		if act {
			return s.run(a, []string{"whitebalance"}, func(ctx context.Context, m *apiclient.Cam) error { return m.WBOnePush(ctx) })
		}
	case 5:
		if act || by != 0 {
			to := flipOnOff(st.Mirror)
			return s.run(a, []string{"image"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetMirror(ctx, to) })
		}
	case 6:
		if act || by != 0 {
			to := flipOnOff(st.Flip)
			return s.run(a, []string{"image"}, func(ctx context.Context, m *apiclient.Cam) error { return m.SetFlip(ctx, to) })
		}
	default:
		name := apiclient.SettingNames[s.imgCur-imgFixed]
		m := s.m(a)
		step := func(op string) tea.Cmd {
			return a.command(s, "set:"+name, func(ctx context.Context) error { return m.StepSetting(ctx, name, op) })
		}
		switch {
		case by < 0:
			return step("down")
		case by > 0:
			return step("up")
		case k == "x":
			return step("reset")
		case act:
			init := ""
			if v, ok := s.values[name]; ok {
				init = strconv.Itoa(v)
			}
			return a.input("Set "+name+" (0-255)", init, func(v string) tea.Cmd {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 255 {
					a.fail(fmt.Errorf("%s must be 0-255", name))
					return nil
				}
				return a.command(s, "set:"+name, func(ctx context.Context) error { return m.SetSetting(ctx, name, n) })
			})
		}
	}
	return nil
}

// dir is -1 for a step back (←), else 1 (→, enter).
func dir(by int) int {
	if by < 0 {
		return -1
	}
	return 1
}

var settingInfo = map[string]string{
	"iris":    "manual / iris priority",
	"shutter": "manual / shutter priority",
	"gain":    "manual",
	"bright":  "bright mode",
	"expcomp": "exposure compensation on",
	"rgain":   "manual white balance",
	"bgain":   "manual white balance",
}

func (s *cameraScreen) imageView(p *page) {
	st := s.status
	if st == nil {
		st = &apiclient.Status{}
	}
	row := func(i int, label, value, hint string) {
		style := sBtn
		p.buttons("", []btn{{id: "img:" + itoa(i), label: pad(label, 16) + pad(value, 12), style: cursorOr(i == s.imgCur, style)}})
		if hint != "" {
			p.lines[len(p.lines)-1] += "  " + sMuted.Render(hint)
		}
	}
	p.add(sTitle.Render("Exposure"))
	row(0, "Mode", str(st.AEMode), "←/→ change")
	row(1, "Backlight", str(s.backlight), "enter toggles")
	row(2, "Compensation", str(s.expcomp), "enter toggles (not readable)")
	p.gap()
	p.add(sTitle.Render("White balance"))
	row(3, "Mode", str(st.WBMode), "←/→ change")
	row(4, "One-push", "run", "enter: calibrate on a white target (one-push mode)")
	p.gap()
	p.add(sTitle.Render("Image"))
	row(5, "Mirror", str(st.Mirror), "enter toggles")
	row(6, "Flip", str(st.Flip), "enter toggles")
	p.gap()
	p.add(sTitle.Render("Settings") + sMuted.Render("   ←/→ step · enter set · x reset · r re-read"))
	for i, n := range apiclient.SettingNames {
		v := "—"
		if x, ok := s.values[n]; ok {
			v = strconv.Itoa(x)
		}
		hint := "takes effect in " + settingInfo[n]
		if e, ok := s.valueErr[n]; ok {
			hint = sError.Render(truncate(e, 50))
		}
		row(imgFixed+i, n, v, hint)
	}
}

// ---- advanced tab

var advActions = []string{"Send raw VISCA…", "IF Clear", "Address Set", "Cancel Socket 1", "Cancel Socket 2", "Reset Sequence"}

func (s *cameraScreen) advancedKey(a *App, m tea.KeyPressMsg) tea.Cmd {
	switch m.String() {
	case "up", "k":
		s.advCur = max(0, s.advCur-1)
	case "down", "j":
		s.advCur = min(len(advActions)-1, s.advCur+1)
	case "enter", "space":
		return s.advancedAct(a)
	case "e":
		s.advCur = 0
		return s.advancedAct(a)
	}
	return nil
}

func (s *cameraScreen) advancedAct(a *App) tea.Cmd {
	m := s.m(a)
	sys := func(fn func(ctx context.Context) error) tea.Cmd { return a.command(s, "done", fn) }
	switch s.advCur {
	case 0:
		return a.input("VISCA message (hex, header through FF)", s.rawHex, func(v string) tea.Cmd {
			if v == "" {
				return nil
			}
			s.rawHex = v
			a.flash, a.info = "", ""
			return a.call(s, "raw", func(ctx context.Context) (any, error) {
				e := rawEntry{at: time.Now().Format("15:04:05"), sent: v}
				reply, err := m.Raw(ctx, v)
				e.reply = reply
				if reply == "" {
					e.reply = "(ack)"
				}
				return e, err
			})
		})
	case 1:
		return sys(m.IFClear)
	case 2:
		return sys(m.AddressSet)
	case 3:
		return sys(func(ctx context.Context) error { return m.Cancel(ctx, 1) })
	case 4:
		return sys(func(ctx context.Context) error { return m.Cancel(ctx, 2) })
	case 5:
		return sys(m.ResetSequence)
	}
	return nil
}

func (s *cameraScreen) advancedView(p *page) {
	p.add(sTitle.Render("Raw VISCA & system"))
	for i, l := range advActions {
		p.buttons("  ", []btn{{id: "adv:" + itoa(i), label: pad(l, 20), style: cursorOr(i == s.advCur, sBtn)}})
		if i == 0 {
			p.lines[len(p.lines)-1] += sMuted.Render("  last: " + s.rawHex + " · a second byte of 09 is sent as an inquiry")
			p.gap()
		}
	}
	if len(s.rawLog) > 0 {
		p.gap()
		p.add(sHead.Render("Raw log"))
		for _, e := range s.rawLog {
			line := sMuted.Render(e.at) + "  → " + e.sent + "  "
			if e.err != "" {
				line += sError.Render("✕ " + e.err)
			} else {
				line += sAccent.Render("← " + e.reply)
			}
			p.add("  " + line)
		}
	}
}

// ---- view

func (s *cameraScreen) statusLines(a *App) []string {
	st := s.status
	head := sTitle.Render("Live status")
	switch {
	case st != nil && st.Power != nil && *st.Power == "on":
		head += " " + sOK.Render("on")
	case st != nil && st.Power != nil:
		head += " " + sWarn.Render("standby")
	}
	if s.fetching {
		head += sMuted.Render(" ⟳")
	}
	out := []string{head}
	if s.statusErr != nil {
		out = append(out, sError.Render(truncate(s.statusErr.Error(), 40)))
	}
	if st != nil {
		zoom := "—"
		if st.Zoom != nil {
			zoom = fmt.Sprintf("%d (%d%%)", *st.Zoom, *st.Zoom*100/apiclient.ZoomMax)
		}
		rows := [][2]string{
			{"Zoom", zoom},
			{"Focus", str(st.FocusMode) + " · " + num(st, func(s *apiclient.Status) *int { return s.Focus })},
			{"Pan / Tilt", num(st, func(s *apiclient.Status) *int { return s.Pan }) + " / " + num(st, func(s *apiclient.Status) *int { return s.Tilt })},
			{"Exposure", str(st.AEMode)},
			{"White bal.", str(st.WBMode)},
			{"Mirror/Flip", str(st.Mirror) + " / " + str(st.Flip)},
		}
		for _, r := range rows {
			out = append(out, sMuted.Render(pad(r[0], 12))+r[1])
		}
		for part, e := range st.Unavailable {
			out = append(out, sWarn.Render(truncate(part+": "+e, 40)))
		}
	}
	if !s.updated.IsZero() {
		out = append(out, sMuted.Render("updated "+s.updated.Format("15:04:05")))
	}
	out = append(out, sMuted.Render("r refresh · R rate · P power"))
	return out
}

func (s *cameraScreen) view(a *App, p *page) {
	head := sTitle.Render(s.cam.Name) + " " + tally(a.tally(s.cam.Slug)) + "  " +
		sMuted.Render(fmt.Sprintf("%s · %s:%d · %s · addr %d", s.cam.Slug, s.cam.Host, s.cam.Port, s.cam.Framing, s.cam.Address))
	p.add(head)
	p.tabs(cameraTabs, s.tab)
	p.gap()

	// The status sits to the right on wide terminals, below otherwise.
	side := s.statusLines(a)
	const sideW = 42
	wide := p.width >= 110
	main := &page{width: p.width}
	if wide {
		main.width = p.width - sideW - 3
	}
	switch s.tab {
	case 0:
		s.ctrl.view(main, s.status, true)
	case 1:
		s.presetsView(main)
	case 2:
		s.imageView(main)
	case 3:
		s.advancedView(main)
	}
	top := len(p.lines)
	for _, h := range main.hits {
		h.y += top
		p.hits = append(p.hits, h)
	}
	if !wide {
		p.lines = append(p.lines, main.lines...)
		p.gap()
		p.lines = append(p.lines, side...)
		return
	}
	n := max(len(main.lines), len(side))
	for i := 0; i < n; i++ {
		l, r := "", ""
		if i < len(main.lines) {
			l = main.lines[i]
		}
		if i < len(side) {
			r = side[i]
		}
		p.lines = append(p.lines, pad(ansi.Truncate(l, main.width, "…"), main.width)+sMuted.Render(" │ ")+r)
	}
}

func (s *cameraScreen) keys(a *App) string {
	tab := sKey.Render("tab") + " next tab · "
	switch s.tab {
	case 0:
		return tab + hints(sKey.Render("arrows/hjkl"), "pan/tilt", sKey.Render("=/-"), "zoom step", sKey.Render("+/_"), "zoom", sKey.Render("[ ]"), "focus", sKey.Render("space"), "stop")
	case 1:
		return tab + hints(sKey.Render("arrows"), "choose", sKey.Render("enter"), "recall", sKey.Render("s"), "store", sKey.Render("x"), "clear", sKey.Render("n"), "any #")
	case 2:
		return tab + hints(sKey.Render("↑↓"), "choose", sKey.Render("←→"), "change", sKey.Render("enter"), "toggle/set", sKey.Render("x"), "reset")
	}
	return tab + hints(sKey.Render("↑↓"), "choose", sKey.Render("enter"), "run", sKey.Render("e"), "raw VISCA")
}

func (s *cameraScreen) helpText(a *App) []string {
	out := []string{
		kh("tab / shift+tab", "switch tab") + "   " + kh("r", "refresh status") + "   " + kh("P", "power on / standby"),
		"",
		sHead.Render("PTZ"),
	}
	out = append(out, ptzKeys(true)...)
	out = append(out, "",
		sHead.Render("Presets"),
		kh("arrows / hjkl", "choose 1-16")+"   "+kh("enter", "recall")+"   "+kh("s", "store")+"   "+kh("x", "clear"),
		kh("n / N / #", "recall / store / clear any preset 0-254"),
		"",
		sHead.Render("Image"),
		kh("↑ ↓", "choose a row")+"   "+kh("← →", "change mode / step a setting")+"   "+kh("enter", "toggle, run or set a value")+"   "+kh("x", "reset a setting"),
		"",
		sHead.Render("Advanced"),
		kh("enter", "run the chosen action")+"   "+kh("e", "send a raw VISCA message"),
	)
	return out
}
