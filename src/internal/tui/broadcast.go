package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"camera-control/internal/apiclient"
)

// broadcastScreen is a broadcast (the web's /broadcasts/:id): the switcher,
// the shot buttons, and (shown with v) the camera tiles and shared controls.
type broadcastScreen struct {
	base
	summary apiclient.BroadcastSummary
	b       *apiclient.Broadcast
	loadErr error

	area int // 0 switcher, 1 buttons, 2 controls

	// switcher cursor: row 0 live, 1 preview; col into atemInputs
	swRow, swCol int

	// buttons cursor: column (cameras, then scenes), row in it
	btCol, btRow int
	selected     map[string]selection // by group: camera slug or sceneGroup
	busy         string
	failures     []string
	presets      map[string][]apiclient.PresetRecord

	// cameras & controls
	showCams bool
	active   string
	ctrl     *ptz
	live     map[string]*apiclient.Status
	liveErr  map[string]error
	fetching map[string]bool
	pollGen  int
	shown    bool
}

type selection struct{ key, action string }

const sceneGroup = "\x00scene"

func newBroadcastScreen(sum apiclient.BroadcastSummary) *broadcastScreen {
	s := &broadcastScreen{base: newBase(), summary: sum, area: 1,
		selected: map[string]selection{}, presets: map[string][]apiclient.PresetRecord{},
		live: map[string]*apiclient.Status{}, liveErr: map[string]error{}, fetching: map[string]bool{}}
	s.ctrl = newPTZ(s)
	return s
}

func (s *broadcastScreen) title(a *App) string {
	if s.b != nil {
		return s.b.Name
	}
	return s.summary.Name
}

func (s *broadcastScreen) atemSwitcher() int64 {
	if s.b == nil || s.b.AtemSwitcher == nil {
		return 0
	}
	return s.b.AtemSwitcher.ID
}

func (s *broadcastScreen) show(a *App) tea.Cmd {
	s.shown = true
	id := s.summary.ID
	cmds := []tea.Cmd{a.call(s, "broadcast", func(ctx context.Context) (any, error) { return a.c.Broadcast(ctx, id) })}
	if s.b != nil {
		cmds = append(cmds, s.readAll(a), s.readPresets(a))
	}
	return tea.Batch(cmds...)
}

func (s *broadcastScreen) hide(a *App) tea.Cmd {
	s.shown = false
	s.pollGen++
	return s.ctrl.stopAll()
}

func (s *broadcastScreen) camName(slug string) string {
	if s.b != nil {
		for _, c := range s.b.Cameras {
			if c.Slug == slug {
				return c.Name
			}
		}
	}
	return slug
}

// ---- reads

// readAll re-reads every tile's pan/tilt/zoom/focus (only while shown).
func (s *broadcastScreen) readAll(a *App) tea.Cmd {
	if !s.showCams || s.b == nil {
		return nil
	}
	s.pollGen++
	var cmds []tea.Cmd
	for _, c := range s.b.Cameras {
		cmds = append(cmds, s.readLive(a, c.Slug))
	}
	return tea.Batch(cmds...)
}

func (s *broadcastScreen) readLive(a *App, slug string) tea.Cmd {
	if s.fetching[slug] {
		return nil
	}
	s.fetching[slug] = true
	m := a.c.Cam(slug)
	return a.call(s, "live:"+slug, func(ctx context.Context) (any, error) { return m.Parts(ctx, apiclient.PTZFParts...) })
}

func (s *broadcastScreen) schedule(a *App) tea.Cmd {
	s.pollGen++
	if !s.shown || !s.showCams || a.cfg.StatusRate <= 0 {
		return nil
	}
	return a.after(s, time.Duration(a.cfg.StatusRate)*time.Millisecond, "live", s.pollGen)
}

func (s *broadcastScreen) readPresets(a *App) tea.Cmd {
	if s.b == nil || !a.cfg.IncludePresets {
		return nil
	}
	var cmds []tea.Cmd
	for _, c := range s.b.Cameras {
		cmds = append(cmds, s.readCamPresets(a, c.Slug))
	}
	return tea.Batch(cmds...)
}

func (s *broadcastScreen) readCamPresets(a *App, slug string) tea.Cmd {
	m := a.c.Cam(slug)
	return a.call(s, "presets:"+slug, func(ctx context.Context) (any, error) { return m.Presets(ctx) })
}

// ---- the switcher

// atemInputs are the inputs a camera is on, then Black (input 0), as the web.
func (s *broadcastScreen) atemInputs(a *App) []apiclient.AtemInput {
	if a.atem == nil {
		return nil
	}
	var out []apiclient.AtemInput
	for _, in := range a.atem.Inputs {
		if in.Camera != nil {
			out = append(out, in)
		}
	}
	for _, in := range a.atem.Inputs {
		if in.Number == 0 {
			out = append(out, in)
		}
	}
	return out
}

func (s *broadcastScreen) inputLabel(in apiclient.AtemInput) string {
	if in.Camera != nil {
		return s.camName(*in.Camera)
	}
	if in.Name != "" {
		return in.Name
	}
	return strconv.Itoa(in.Number)
}

func (s *broadcastScreen) take(a *App, row, i int) tea.Cmd {
	ins := s.atemInputs(a)
	if a.atem == nil || !a.atem.Connected || i < 0 || i >= len(ins) {
		return nil
	}
	n := ins[i].Number
	if row == 0 {
		return a.atemCommand(func(ctx context.Context, id int64) (apiclient.AtemState, error) { return a.c.AtemProgram(ctx, id, n) })
	}
	return a.atemCommand(func(ctx context.Context, id int64) (apiclient.AtemState, error) { return a.c.AtemPreview(ctx, id, n) })
}

func (s *broadcastScreen) cut(a *App) tea.Cmd {
	if a.atem == nil || !a.atem.Connected {
		return nil
	}
	return a.atemCommand(a.c.AtemCut)
}

func (s *broadcastScreen) auto(a *App) tea.Cmd {
	if a.atem == nil || !a.atem.Connected || a.atem.InTransition {
		return nil
	}
	return a.atemCommand(a.c.AtemAuto)
}

func (s *broadcastScreen) switcherView(a *App, p *page) {
	head := sTitle.Render("Switcher " + s.b.AtemSwitcher.Name)
	if s.area == 0 {
		head = sAccent.Render("▸ Switcher " + s.b.AtemSwitcher.Name)
	}
	d := a.atem
	switch {
	case d == nil && a.atemErr != nil:
		head += "  " + sError.Render(a.atemErr.Error())
	case d == nil:
		head += "  " + sMuted.Render("loading…")
	case d.Connected:
		head += "  " + sMuted.Render(d.Product)
		if d.FrameRate > 0 {
			head += sMuted.Render(fmt.Sprintf(" · Auto %d frames (%.2fs)", d.MixRate, float64(d.MixRate)/d.FrameRate))
		}
	default:
		head += "  " + sError.Render("Not connected to "+d.Address)
	}
	p.add(head)
	if d == nil || !d.Connected {
		return
	}
	ins := s.atemInputs(a)
	hasCam := false
	for _, in := range ins {
		hasCam = hasCam || in.Camera != nil
	}
	if !hasCam {
		p.add(sMuted.Render("  No cameras are on this switcher's inputs. Set them on the switcher's page in the web UI."))
	}
	for row, label := range []string{"LIVE   ", "PREVIEW"} {
		var items []btn
		for i, in := range ins {
			st := sBtn
			if row == 0 && d.Program != nil && in.Number == *d.Program {
				st = sProgram
			}
			if row == 1 && d.Preview != nil && in.Number == *d.Preview {
				st = sPreview
			}
			items = append(items, btn{id: fmt.Sprintf("sw:%d:%d", row, i), label: s.inputLabel(in),
				style: cursorOr(s.area == 0 && s.swRow == row && s.swCol == i, st)})
		}
		p.buttons("  "+sHead.Render(label)+" ", items)
	}
	line := "  "
	items := []btn{{id: "sw:cut", label: "c Cut", style: sBtn}, {id: "sw:auto", label: "a Auto", style: sBtn}}
	if d.InTransition {
		items[1].style = sMuted
	}
	p.buttons(line, items)
	if d.InTransition {
		p.lines[len(p.lines)-1] += "  " + bar(d.Position/100, 24)
	}
}

// ---- the buttons

type item struct {
	bt     *apiclient.Button // a named button
	slug   string            // or a column's preset
	preset int
}

func (it item) group() string {
	if it.bt != nil {
		if len(it.bt.Shots) > 1 {
			return sceneGroup
		}
		return it.bt.Shots[0].Camera
	}
	return it.slug
}

func (it item) key() string {
	if it.bt != nil {
		return "b" + strconv.Itoa(it.bt.ID)
	}
	return fmt.Sprintf("p%s:%d", it.slug, it.preset)
}

func (it item) cams() []string {
	if it.bt == nil {
		return []string{it.slug}
	}
	var out []string
	for _, sh := range it.bt.Shots {
		out = append(out, sh.Camera)
	}
	return out
}

// columns are the camera columns (named single-camera buttons, then presets
// if shown) and, if any, the scenes.
func (s *broadcastScreen) columns(a *App) (heads []string, cols [][]item) {
	if s.b == nil {
		return nil, nil
	}
	for _, c := range s.b.Cameras {
		var col []item
		named := map[int]bool{}
		for i := range s.b.Buttons {
			bt := &s.b.Buttons[i]
			if len(bt.Shots) == 1 && bt.Shots[0].Camera == c.Slug {
				col = append(col, item{bt: bt})
				if bt.Shots[0].Preset != nil {
					named[*bt.Shots[0].Preset] = true
				}
			}
		}
		if a.cfg.IncludePresets {
			known := map[int]bool{}
			for _, pr := range s.presets[c.Slug] {
				known[pr.Number] = true
			}
			if a.cfg.FullPresets {
				for n := 1; n <= 16; n++ {
					col = append(col, item{slug: c.Slug, preset: n})
				}
				for _, pr := range s.presets[c.Slug] {
					if pr.Number < 1 || pr.Number > 16 {
						col = append(col, item{slug: c.Slug, preset: pr.Number})
					}
				}
			} else {
				for _, pr := range s.presets[c.Slug] {
					if !named[pr.Number] {
						col = append(col, item{slug: c.Slug, preset: pr.Number})
					}
				}
			}
		}
		heads = append(heads, strings.ToUpper(c.Name)+" "+tally(a.tally(c.Slug)))
		cols = append(cols, col)
	}
	var scenes []item
	for i := range s.b.Buttons {
		if len(s.b.Buttons[i].Shots) > 1 {
			scenes = append(scenes, item{bt: &s.b.Buttons[i]})
		}
	}
	if len(scenes) > 0 {
		heads = append(heads, "SCENES")
		cols = append(cols, scenes)
	}
	return heads, cols
}

func (s *broadcastScreen) current(a *App) (item, bool) {
	_, cols := s.columns(a)
	if s.btCol < len(cols) && s.btRow < len(cols[s.btCol]) {
		return cols[s.btCol][s.btRow], true
	}
	return item{}, false
}

func (s *broadcastScreen) clampCursor(a *App) {
	_, cols := s.columns(a)
	s.btCol = clamp(s.btCol, 0, max(0, len(cols)-1))
	if s.btCol < len(cols) {
		s.btRow = clamp(s.btRow, 0, max(0, len(cols[s.btCol])-1))
	} else {
		s.btRow = 0
	}
}

// selectItem marks it as its group's current shot, as the web: a scene
// clears its cameras' column shots, and a column shot breaks a scene that
// uses its camera.
func (s *broadcastScreen) selectItem(it item, action string) {
	g := it.group()
	if g == sceneGroup {
		for _, c := range it.cams() {
			delete(s.selected, c)
		}
	} else if sc, ok := s.selected[sceneGroup]; ok && s.b != nil {
		for _, bt := range s.b.Buttons {
			if "b"+strconv.Itoa(bt.ID) != sc.key {
				continue
			}
			for _, sh := range bt.Shots {
				if sh.Camera == g {
					delete(s.selected, sceneGroup)
				}
			}
		}
	}
	s.selected[g] = selection{key: it.key(), action: action}
}

type runDone struct {
	it    item
	run   *apiclient.ButtonRun
	store bool
}

func (s *broadcastScreen) recall(a *App, it item) tea.Cmd {
	s.selectItem(it, "recall")
	s.busy, s.failures = it.key(), nil
	a.flash, a.info = "", ""
	id := s.b.ID
	if it.bt != nil {
		bid := it.bt.ID
		return a.call(s, "run", func(ctx context.Context) (any, error) {
			r, err := a.c.RecallButton(ctx, id, bid)
			return runDone{it: it, run: &r}, err
		})
	}
	m, n := a.c.Cam(it.slug), it.preset
	return a.call(s, "run", func(ctx context.Context) (any, error) {
		return runDone{it: it}, m.PresetRecall(ctx, n)
	})
}

func (s *broadcastScreen) store(a *App, it item) tea.Cmd {
	q := fmt.Sprintf("Store preset %d on %s? Saves the camera's current position, zoom and focus.", it.preset, s.camName(it.slug))
	if it.bt != nil {
		q = fmt.Sprintf("Store %s? Saves where each of its cameras is now.", it.bt.Name)
	}
	return a.ask(q, func() tea.Cmd {
		s.selectItem(it, "store")
		s.busy, s.failures = it.key(), nil
		a.flash, a.info = "", ""
		id := s.b.ID
		if it.bt != nil {
			bid := it.bt.ID
			return a.call(s, "run", func(ctx context.Context) (any, error) {
				r, err := a.c.StoreButton(ctx, id, bid)
				return runDone{it: it, run: &r, store: true}, err
			})
		}
		m, n := a.c.Cam(it.slug), it.preset
		return a.call(s, "run", func(ctx context.Context) (any, error) {
			return runDone{it: it, store: true}, m.PresetStore(ctx, n)
		})
	})
}

// afterRun re-reads what the run could have moved, and the preset records.
func (s *broadcastScreen) afterRun(a *App, d runDone) tea.Cmd {
	var cmds []tea.Cmd
	if d.run != nil {
		for _, r := range d.run.Results {
			if r.Error != "" {
				s.failures = append(s.failures, s.camName(r.Camera)+": "+r.Error)
			}
		}
		if d.store && s.b != nil {
			for i := range s.b.Buttons {
				if s.b.Buttons[i].ID == d.run.Button.ID {
					s.b.Buttons[i] = d.run.Button
				}
			}
		}
	}
	for _, c := range d.it.cams() {
		if !d.store && s.showCams {
			cmds = append(cmds, s.readLive(a, c))
		}
		if a.cfg.IncludePresets {
			cmds = append(cmds, s.readCamPresets(a, c))
		}
	}
	return tea.Batch(cmds...)
}

func (s *broadcastScreen) buttonsView(a *App, p *page) {
	head := sTitle.Render("Buttons")
	if s.area == 1 {
		head = sAccent.Render("▸ Buttons")
	}
	opts := []string{}
	if a.cfg.IncludePresets {
		opts = append(opts, "presets")
		if a.cfg.FullPresets {
			opts = append(opts, "all 16")
		}
	}
	if len(opts) > 0 {
		head += sMuted.Render("  (" + strings.Join(opts, ", ") + ")")
	}
	p.add(head)
	if s.b == nil {
		return
	}
	if len(s.b.Buttons) == 0 && !a.cfg.IncludePresets {
		p.add(sMuted.Render("  No buttons yet. Add them in the web UI (Edit Buttons), or press p to list each camera's presets."))
	}
	heads, cols := s.columns(a)
	var grid [][]btn
	w := 14
	for _, col := range cols {
		var bs []btn
		for _, it := range col {
			label := ""
			if it.bt != nil {
				label = it.bt.Name
				if len(it.bt.Shots) > 1 {
					var names []string
					for _, c := range it.cams() {
						names = append(names, s.camName(c))
					}
					label += sMuted.Render(" · " + strings.Join(names, ", "))
				}
			} else {
				label = fmt.Sprintf("Preset #%d", it.preset)
				if a.cfg.FullPresets && !s.knownPreset(it.slug, it.preset) {
					label = fmt.Sprintf("Preset  %d", it.preset)
				} else if a.cfg.FullPresets {
					label = fmt.Sprintf("Preset •%d", it.preset)
				}
			}
			w = max(w, min(lipgloss.Width(label)+2, 28))
			st := sBtn
			if sel, ok := s.selected[it.group()]; ok && sel.key == it.key() {
				st = map[string]lipgloss.Style{"recall": sRecall, "store": sStore}[sel.action]
			}
			if s.busy == it.key() {
				label += " …"
			}
			bs = append(bs, btn{id: "bt:" + it.key(), label: label, style: st})
		}
		grid = append(grid, bs)
	}
	// Mark the cursor.
	if s.area == 1 && s.btCol < len(grid) && s.btRow < len(grid[s.btCol]) {
		b := &grid[s.btCol][s.btRow]
		b.style = cursorOr(true, b.style)
	}
	for i, col := range grid {
		if len(col) == 0 {
			grid[i] = []btn{{label: "No buttons", style: sMuted}}
		}
	}
	p.grid(heads, grid, w)
	for _, f := range s.failures {
		p.add(sError.Render("  " + f))
	}
}

func (s *broadcastScreen) knownPreset(slug string, n int) bool {
	for _, pr := range s.presets[slug] {
		if pr.Number == n {
			return true
		}
	}
	return false
}

// ---- cameras & controls

func (s *broadcastScreen) setActive(a *App, slug string) tea.Cmd {
	s.active = slug
	return s.ctrl.setCamera(a, slug)
}

func (s *broadcastScreen) toggleCams(a *App) tea.Cmd {
	s.showCams = !s.showCams
	if !s.showCams {
		if s.area == 2 {
			s.area = 1
		}
		s.pollGen++
		return s.ctrl.stopAll()
	}
	s.area = 2
	return s.readAll(a)
}

func (s *broadcastScreen) camerasView(a *App, p *page) {
	head := sTitle.Render("Cameras & controls")
	if s.area == 2 {
		head = sAccent.Render("▸ Cameras & controls")
	}
	p.add(head + sMuted.Render("   1-9 choose the camera"))
	var tiles []btn
	for i, c := range s.b.Cameras {
		st := s.live[c.Slug]
		info := ""
		if st != nil {
			zoom := "—"
			if st.Zoom != nil {
				zoom = fmt.Sprintf("%d%%", *st.Zoom*100/apiclient.ZoomMax)
			}
			info = fmt.Sprintf(" P%s T%s Z%s F%s", num(st, func(s *apiclient.Status) *int { return s.Pan }),
				num(st, func(s *apiclient.Status) *int { return s.Tilt }), zoom, str(st.FocusMode))
		}
		if s.liveErr[c.Slug] != nil {
			info = " ✕ unreachable"
		}
		label := fmt.Sprintf("%d %s%s", i+1, c.Name, info)
		if t := a.tally(c.Slug); t == "program" {
			label += " LIVE"
		} else if t == "preview" {
			label += " PVW"
		}
		style := sBtn
		if c.Slug == s.active {
			style = sCursor
		}
		tiles = append(tiles, btn{id: "cam:" + c.Slug, label: label, style: style})
	}
	p.buttons("  ", tiles)
	p.gap()
	if s.active != "" {
		p.add("Controlling " + sAccent.Render(s.camName(s.active)))
		s.ctrl.view(p, s.live[s.active], false)
	}
}

// ---- update

func (s *broadcastScreen) update(a *App, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case result:
		return s.result(a, m)
	case tick:
		if m.gen == s.pollGen && m.what == "live" {
			return s.readAll(a)
		}
	case rateChanged:
		return s.schedule(a)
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

func (s *broadcastScreen) result(a *App, m result) tea.Cmd {
	switch {
	case m.tag == "broadcast":
		s.loadErr = m.err
		if m.err != nil {
			return nil
		}
		first := s.b == nil
		b := m.val.(apiclient.Broadcast)
		s.b = &b
		s.clampCursor(a)
		ok := false
		for _, c := range b.Cameras {
			ok = ok || c.Slug == s.active
		}
		var cmds []tea.Cmd
		if !ok && len(b.Cameras) > 0 {
			cmds = append(cmds, s.setActive(a, b.Cameras[0].Slug))
		}
		if first {
			cmds = append(cmds, s.readPresets(a), s.readAll(a))
		}
		// The broadcast says which switcher (if any) to follow.
		cmds = append(cmds, a.readAtem())
		return tea.Batch(cmds...)
	case strings.HasPrefix(m.tag, "live:"):
		slug := strings.TrimPrefix(m.tag, "live:")
		s.fetching[slug] = false
		s.liveErr[slug] = m.err
		if m.err == nil {
			st := m.val.(apiclient.Status)
			s.live[slug] = &st
		}
		for _, f := range s.fetching {
			if f {
				return nil
			}
		}
		return s.schedule(a)
	case strings.HasPrefix(m.tag, "presets:"):
		if m.err == nil {
			s.presets[strings.TrimPrefix(m.tag, "presets:")] = m.val.([]apiclient.PresetRecord)
		}
	case m.tag == "run":
		s.busy = ""
		a.fail(m.err)
		if d, ok := m.val.(runDone); ok {
			return s.afterRun(a, d)
		}
	case m.tag == "part" || m.tag == "hold" || m.tag == "zoomstep":
		if m.tag == "zoomstep" {
			s.ctrl.stepping = false
		}
		a.fail(m.err)
		if p, ok := m.val.(partial); ok {
			if s.live[p.slug] == nil {
				s.live[p.slug] = &apiclient.Status{}
			}
			p.merge(s.live[p.slug])
		}
	}
	return nil
}

func (s *broadcastScreen) areas() int {
	if s.showCams {
		return 3
	}
	return 2
}

// nextArea moves to the next (dir 1) or previous (-1) area, skipping the
// switcher when the broadcast has none.
func (s *broadcastScreen) nextArea(dir int) {
	n := s.areas()
	s.area = (s.area + dir + n) % n
	if s.area == 0 && s.atemSwitcher() == 0 {
		s.area = (s.area + dir + n) % n
	}
}

func (s *broadcastScreen) key(a *App, m tea.KeyPressMsg) tea.Cmd {
	if s.b == nil {
		if m.String() == "r" {
			return s.show(a)
		}
		return nil
	}
	k := m.String()
	switch k {
	case "tab":
		s.nextArea(1)
		return s.ctrl.stopAll()
	case "shift+tab":
		s.nextArea(-1)
		return s.ctrl.stopAll()
	case "c":
		return s.cut(a)
	case "a":
		return s.auto(a)
	case "v":
		return s.toggleCams(a)
	case "p":
		a.cfg.IncludePresets = !a.cfg.IncludePresets
		a.cfg.save()
		s.clampCursor(a)
		return s.readPresets(a)
	case "P":
		a.cfg.FullPresets = !a.cfg.FullPresets
		if a.cfg.FullPresets {
			a.cfg.IncludePresets = true
		}
		a.cfg.save()
		s.clampCursor(a)
		return s.readPresets(a)
	case "r":
		return tea.Batch(s.show(a), a.readAtem())
	}
	if s.showCams && len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
		if i := int(k[0] - '1'); i < len(s.b.Cameras) {
			return s.setActive(a, s.b.Cameras[i].Slug)
		}
		return nil
	}
	switch s.area {
	case 0:
		n := len(s.atemInputs(a))
		switch k {
		case "left", "h":
			s.swCol = max(0, s.swCol-1)
		case "right", "l":
			s.swCol = clamp(s.swCol+1, 0, max(0, n-1))
		case "up", "k", "down", "j":
			s.swRow = 1 - s.swRow
		case "enter", "space":
			return s.take(a, s.swRow, s.swCol)
		}
	case 1:
		_, cols := s.columns(a)
		switch k {
		case "left", "h":
			s.btCol = max(0, s.btCol-1)
		case "right", "l":
			s.btCol = clamp(s.btCol+1, 0, max(0, len(cols)-1))
		case "up", "k":
			s.btRow = max(0, s.btRow-1)
		case "down", "j":
			s.btRow++
		case "enter", "space":
			if it, ok := s.current(a); ok {
				return s.recall(a, it)
			}
		case "s":
			if it, ok := s.current(a); ok {
				return s.store(a, it)
			}
		}
		s.clampCursor(a)
	case 2:
		_, cmd := s.ctrl.key(a, m, s.live[s.active], false)
		return cmd
	}
	return nil
}

func (s *broadcastScreen) click(a *App, id string) tea.Cmd {
	kind, arg, _ := strings.Cut(id, ":")
	switch kind {
	case "sw":
		switch arg {
		case "cut":
			return s.cut(a)
		case "auto":
			return s.auto(a)
		}
		r, c, _ := strings.Cut(arg, ":")
		row, _ := strconv.Atoi(r)
		col, _ := strconv.Atoi(c)
		s.area, s.swRow, s.swCol = 0, row, col
		return s.take(a, row, col)
	case "bt":
		_, cols := s.columns(a)
		for ci, col := range cols {
			for ri, it := range col {
				if it.key() == arg {
					s.area, s.btCol, s.btRow = 1, ci, ri
					return s.recall(a, it)
				}
			}
		}
	case "cam":
		s.area = 2
		return s.setActive(a, arg)
	case "toggle":
		return s.toggleCams(a)
	}
	if s.showCams {
		if ok, cmd := s.ctrl.click(a, id); ok {
			s.area = 2
			return cmd
		}
	}
	return nil
}

// ---- view

func (s *broadcastScreen) view(a *App, p *page) {
	if s.b == nil {
		if s.loadErr != nil {
			p.add(sError.Render("Could not load the broadcast: " + s.loadErr.Error()))
		} else {
			p.add(sMuted.Render("Loading…"))
		}
		return
	}
	p.add(sTitle.Render(s.b.Name) + "  " + sMuted.Render(s.b.Description))
	p.gap()
	if len(s.b.Cameras) == 0 {
		p.add(sMuted.Render("This broadcast has no cameras. Add some in the web UI."))
		return
	}
	if s.atemSwitcher() != 0 {
		s.switcherView(a, p)
		p.gap()
	}
	s.buttonsView(a, p)
	p.gap()
	if s.showCams {
		s.camerasView(a, p)
	} else {
		p.buttons("", []btn{{id: "toggle", label: "v Show cameras & controls", style: sBtn}})
	}
}

func (s *broadcastScreen) keys(a *App) string {
	tab := sKey.Render("tab") + " switcher/buttons/controls · "
	if s.atemSwitcher() == 0 {
		tab = sKey.Render("tab") + " buttons/controls · "
	}
	switch s.area {
	case 0:
		return tab + hints(sKey.Render("←→"), "input", sKey.Render("↑↓"), "live/preview", sKey.Render("enter"), "take", sKey.Render("c"), "cut", sKey.Render("a"), "auto")
	case 1:
		return tab + hints(sKey.Render("arrows"), "choose", sKey.Render("enter"), "recall", sKey.Render("s"), "store", sKey.Render("p"), "presets", sKey.Render("v"), "cameras")
	}
	return tab + hints(sKey.Render("1-9"), "camera", sKey.Render("arrows/hjkl"), "pan/tilt", sKey.Render("=/-"), "zoom step", sKey.Render("+/_"), "zoom", sKey.Render("[ ]"), "focus", sKey.Render("space"), "stop")
}

func (s *broadcastScreen) helpText(a *App) []string {
	out := []string{
		kh("tab / shift+tab", "move between Switcher, Buttons and Cameras & controls"),
		kh("c", "cut") + "   " + kh("a", "auto (mix)") + "   " + kh("v", "show / hide cameras & controls") + "   " + kh("r", "reload"),
		"",
		sHead.Render("Switcher"),
		kh("← →", "choose an input") + "   " + kh("↑ ↓", "Live or Preview row") + "   " + kh("enter", "take: Live puts it on program now, Preview on preview"),
		"",
		sHead.Render("Buttons"),
		kh("arrows / hjkl", "choose") + "   " + kh("enter", "recall") + "   " + kh("s", "store where the cameras are now"),
		kh("p", "list each camera's stored presets") + "   " + kh("P", "all 16 preset slots"),
		sMuted.Render("Green: last recalled · blue: last stored. Editing buttons is done in the web UI."),
		"",
		sHead.Render("Cameras & controls"),
		kh("1-9", "choose the camera to drive"),
	}
	return append(out, ptzKeys(false)...)
}
