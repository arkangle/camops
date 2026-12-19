package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"camera-control/internal/apiclient"
)

// home is the first screen: the cameras and broadcasts lists, as tabs (the
// web's /cameras and /broadcasts).
type home struct {
	base
	tab        int // 0 cameras, 1 broadcasts
	cameras    []apiclient.Camera
	broadcasts []apiclient.BroadcastSummary
	camErr     error
	bcErr      error
	loaded     [2]bool
	cur        [2]int
}

func newHome() *home { return &home{base: newBase()} }

func (s *home) title(a *App) string { return [...]string{"Cameras", "Broadcasts"}[s.tab] }
func (s *home) wantsAtem() bool     { return s.tab == 0 }

func (s *home) show(a *App) tea.Cmd {
	return tea.Batch(
		a.call(s, "cameras", func(ctx context.Context) (any, error) { return a.c.Cameras(ctx) }),
		a.call(s, "broadcasts", func(ctx context.Context) (any, error) { return a.c.Broadcasts(ctx) }),
	)
}

func (s *home) hide(a *App) tea.Cmd { return nil }

func (s *home) keys(a *App) string {
	return hints(sKey.Render("tab"), "cameras / broadcasts", sKey.Render("↑↓"), "choose", sKey.Render("enter"), "open", sKey.Render("r"), "reload")
}

func (s *home) helpText(a *App) []string {
	return []string{
		kh("tab / shift+tab", "switch between Cameras and Broadcasts"),
		kh("↑ ↓ / j k", "choose") + "   " + kh("enter", "open") + "   " + kh("r", "reload the lists"),
		sMuted.Render("Adding and editing cameras, broadcasts and the ATEM switcher is done in the web UI."),
	}
}

func (s *home) count() int {
	if s.tab == 0 {
		return len(s.cameras)
	}
	return len(s.broadcasts)
}

func (s *home) open(a *App, i int) tea.Cmd {
	if s.tab == 0 && i < len(s.cameras) {
		return a.push(newCameraScreen(s.cameras[i]))
	}
	if s.tab == 1 && i < len(s.broadcasts) {
		return a.push(newBroadcastScreen(s.broadcasts[i]))
	}
	return nil
}

func (s *home) update(a *App, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case result:
		switch m.tag {
		case "cameras":
			s.loaded[0] = true
			s.camErr = m.err
			if m.err == nil {
				s.cameras = m.val.([]apiclient.Camera)
			}
		case "broadcasts":
			s.loaded[1] = true
			s.bcErr = m.err
			if m.err == nil {
				s.broadcasts = m.val.([]apiclient.BroadcastSummary)
			}
		}
		s.cur[0] = clamp(s.cur[0], 0, max(0, len(s.cameras)-1))
		s.cur[1] = clamp(s.cur[1], 0, max(0, len(s.broadcasts)-1))
	case clickMsg:
		if t, ok := strings.CutPrefix(m.id, "tab:"); ok {
			s.tab, _ = strconv.Atoi(t)
			return tea.Batch(a.scheduleAtem(), a.readAtem())
		}
		if r, ok := strings.CutPrefix(m.id, "row:"); ok {
			i, _ := strconv.Atoi(r)
			s.cur[s.tab] = i
			return s.open(a, i)
		}
	case tea.KeyPressMsg:
		switch m.String() {
		case "tab", "shift+tab", "left", "right":
			s.tab = 1 - s.tab
			return tea.Batch(a.scheduleAtem(), a.readAtem())
		case "up", "k":
			s.cur[s.tab] = max(0, s.cur[s.tab]-1)
		case "down", "j":
			s.cur[s.tab] = clamp(s.cur[s.tab]+1, 0, max(0, s.count()-1))
		case "home", "g":
			s.cur[s.tab] = 0
		case "end", "G":
			s.cur[s.tab] = max(0, s.count()-1)
		case "enter", "space", "o":
			return s.open(a, s.cur[s.tab])
		case "r":
			return tea.Batch(s.show(a), a.readAtem())
		}
	}
	return nil
}

func (s *home) view(a *App, p *page) {
	p.tabs([]string{"Cameras", "Broadcasts"}, s.tab)
	p.gap()
	row := func(i int, text string) {
		st := lipgloss.NewStyle()
		if i == s.cur[s.tab] {
			st = sCursor
		}
		p.buttons("", []btn{{id: "row:" + itoa(i), label: pad(text, max(20, p.width-4)), style: st}})
	}
	if s.tab == 0 {
		switch {
		case s.camErr != nil:
			p.add(sError.Render("Could not load the cameras: " + s.camErr.Error()))
		case !s.loaded[0]:
			p.add(sMuted.Render("Loading…"))
		case len(s.cameras) == 0:
			p.add(sMuted.Render("No cameras yet. Add them in the web UI."))
		}
		if len(s.cameras) > 0 {
			p.add(sHead.Render(fmt.Sprintf(" %-24s %-16s %-22s %-6s %s", "NAME", "SLUG", "HOST", "ATEM", "")))
		}
		for i, c := range s.cameras {
			atem := "—"
			if c.AtemInput > 0 {
				atem = strconv.Itoa(c.AtemInput)
			}
			row(i, fmt.Sprintf("%-24s %-16s %-22s %-6s %s", truncate(c.Name, 24), truncate(c.Slug, 16),
				truncate(fmt.Sprintf("%s:%d", c.Host, c.Port), 22), atem, tally(a.tally(c.Slug))))
		}
		if a.atemErr != nil {
			p.gap()
			p.add(sMuted.Render("Switcher: " + a.atemErr.Error()))
		}
		return
	}
	switch {
	case s.bcErr != nil:
		p.add(sError.Render("Could not load the broadcasts: " + s.bcErr.Error()))
	case !s.loaded[1]:
		p.add(sMuted.Render("Loading…"))
	case len(s.broadcasts) == 0:
		p.add(sMuted.Render("No broadcasts yet. Add them in the web UI."))
	}
	if len(s.broadcasts) > 0 {
		p.add(sHead.Render(fmt.Sprintf(" %-30s %-8s %s", "NAME", "CAMERAS", "DESCRIPTION")))
	}
	for i, b := range s.broadcasts {
		row(i, fmt.Sprintf("%-30s %-8d %s", truncate(b.Name, 30), b.CameraCount, truncate(b.Description, 40)))
	}
}
