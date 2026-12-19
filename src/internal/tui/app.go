// Package tui is camops' terminal edition: the web UI's control screens
// (cameras, camera control, broadcasts, the ATEM switcher) as a full-screen
// Bubble Tea app. It talks only to the camops REST API, through apiclient.
package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"camera-control/internal/apiclient"
)

// Run starts the terminal app against the API at c and blocks until it quits.
func Run(ctx context.Context, c *apiclient.Client) error {
	a := newApp(ctx, c)
	_, err := tea.NewProgram(a, tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil
	}
	return err
}

// screen is one page of the app (a web route). Screens are pointers; the app
// calls them only from its Update, so they can keep state without locking.
type screen interface {
	// title is shown in the header.
	title(a *App) string
	// keys is the one-line key hint for the footer; helpText the full list for ?.
	keys(a *App) string
	helpText(a *App) []string
	// update handles a message meant for this screen.
	update(a *App, msg tea.Msg) tea.Cmd
	// view draws the screen.
	view(a *App, p *page)
	// show runs when the screen comes to the top (load, start polling);
	// hide when it is covered or closed (stop any held move).
	show(a *App) tea.Cmd
	hide(a *App) tea.Cmd
	// atemSwitcher is the switcher whose state the app should keep fresh;
	// 0 for none.
	atemSwitcher() int64
	// id routes results back to this screen.
	sid() int
}

// base gives a screen its id.
type base struct{ id int }

func (b *base) sid() int { return b.id }

var nextID int

func newBase() base {
	nextID++
	return base{id: nextID}
}

// App is the root Bubble Tea model.
type App struct {
	ctx      context.Context
	c        *apiclient.Client
	stack    []screen
	w, h     int
	cfg      settings
	releases bool // the terminal reports key releases (kitty keyboard protocol)

	// Switcher state, shared by every screen (tally badges, ATEM panel).
	atem      *apiclient.AtemState
	atemErr   error
	atemGen   int  // bumps to cancel a scheduled poll
	atemBusy  bool // a switcher command is in flight
	atemFetch bool // a read is in flight

	flash   string // last command error, shown until the next command
	flashAt time.Time
	info    string // last notice (e.g. "stored")

	help    bool
	confirm *confirmBox
	prompt  *promptBox

	content page // last rendered screen, for mouse hits
	top     int  // row the content starts on
}

type confirmBox struct {
	text string
	yes  func() tea.Cmd
}

type promptBox struct {
	label string
	value []rune
	done  func(string) tea.Cmd
}

func newApp(ctx context.Context, c *apiclient.Client) *App {
	a := &App{ctx: ctx, c: c, cfg: loadSettings()}
	a.stack = []screen{newHome()}
	return a
}

func (a *App) topScreen() screen { return a.stack[len(a.stack)-1] }

// Init loads the first screen and the switcher.
func (a *App) Init() tea.Cmd {
	return tea.Batch(a.topScreen().show(a), a.readAtem())
}

// ---- messages

// result is the outcome of an API call, routed to the screen that asked.
type result struct {
	to  int
	tag string
	val any
	err error
}

// call runs fn off the UI loop and delivers its result to screen s as tag.
func (a *App) call(s screen, tag string, fn func(ctx context.Context) (any, error)) tea.Cmd {
	to := s.sid()
	ctx := a.ctx
	return func() tea.Msg {
		v, err := fn(ctx)
		return result{to: to, tag: tag, val: v, err: err}
	}
}

// command is call for an action the user took: it clears the last error
// first, and the result's error is shown in the footer.
func (a *App) command(s screen, tag string, fn func(ctx context.Context) error) tea.Cmd {
	a.flash = ""
	a.info = ""
	return a.call(s, tag, func(ctx context.Context) (any, error) { return nil, fn(ctx) })
}

// fail shows an error in the footer.
func (a *App) fail(err error) {
	if err == nil {
		return
	}
	a.flash = err.Error()
	a.flashAt = time.Now()
}

// tick is a poll timer for screen to; stale ones (gen moved on) are ignored.
type tick struct {
	to, gen int
	what    string
}

func (a *App) after(s screen, d time.Duration, what string, gen int) tea.Cmd {
	to := s.sid()
	return tea.Tick(d, func(time.Time) tea.Msg { return tick{to: to, gen: gen, what: what} })
}

// ---- switcher state

type atemResult struct {
	id  int64 // the switcher asked
	st  apiclient.AtemState
	err error
	cmd bool // from a command (not a poll)
}

type atemTick struct{ gen int }

// readAtem reads the top screen's switcher, forgetting the state of any
// other one.
func (a *App) readAtem() tea.Cmd {
	id := a.topScreen().atemSwitcher()
	if a.atem != nil && a.atem.ID != id {
		a.atem, a.atemErr = nil, nil
	}
	if id == 0 {
		a.atemErr = nil
		return nil
	}
	if a.atemFetch {
		return nil
	}
	a.atemFetch = true
	ctx, c := a.ctx, a.c
	return func() tea.Msg {
		st, err := c.Atem(ctx, id)
		return atemResult{id: id, st: st, err: err}
	}
}

// atemCommand runs a command on the switcher in a.atem; its reply is the new
// state.
func (a *App) atemCommand(fn func(ctx context.Context, id int64) (apiclient.AtemState, error)) tea.Cmd {
	a.flash, a.info = "", ""
	a.atemBusy = true
	ctx, id := a.ctx, a.atem.ID
	return func() tea.Msg {
		st, err := fn(ctx, id)
		return atemResult{id: id, st: st, err: err, cmd: true}
	}
}

// scheduleAtem plans the next switcher read, as the web UI does: every 100ms
// while a transition runs, else at the chosen rate (Off: no polling), and no
// only for a screen with a switcher.
func (a *App) scheduleAtem() tea.Cmd {
	a.atemGen++
	if a.topScreen().atemSwitcher() == 0 {
		return nil
	}
	var d time.Duration
	switch {
	case a.atem != nil && a.atem.InTransition:
		d = 100 * time.Millisecond
	case a.cfg.AtemRate <= 0:
		return nil
	default:
		d = time.Duration(a.cfg.AtemRate) * time.Millisecond
	}
	gen := a.atemGen
	return tea.Tick(d, func(time.Time) tea.Msg { return atemTick{gen: gen} })
}

// tally is a camera's program/preview state.
func (a *App) tally(slug string) string { return a.atem.Tally(slug) }

// ---- navigation

// push opens a screen over the current one.
func (a *App) push(s screen) tea.Cmd {
	hide := a.topScreen().hide(a)
	a.stack = append(a.stack, s)
	return tea.Batch(hide, s.show(a), a.readAtem())
}

// pop closes the top screen; at the root it quits.
func (a *App) pop() tea.Cmd {
	if len(a.stack) == 1 {
		return a.quit()
	}
	hide := a.topScreen().hide(a)
	a.stack = a.stack[:len(a.stack)-1]
	a.flash, a.info = "", ""
	return tea.Batch(hide, a.topScreen().show(a), a.readAtem())
}

// quit stops any held move on every screen, waits for the stops to be sent,
// then exits.
func (a *App) quit() tea.Cmd {
	var stops []tea.Cmd
	for _, s := range a.stack {
		stops = append(stops, s.hide(a))
	}
	return func() tea.Msg {
		done := make(chan struct{})
		go func() { runSync(stops...); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		return tea.QuitMsg{}
	}
}

// runSync runs commands (and batches of them) one after another, dropping
// their messages; used on exit, when there is no UI loop to deliver them to.
func runSync(cmds ...tea.Cmd) {
	for _, c := range cmds {
		if c == nil {
			continue
		}
		if b, ok := c().(tea.BatchMsg); ok {
			runSync(b...)
		}
	}
}

// ---- update

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = m.Width, m.Height
		return a, nil

	case tea.KeyboardEnhancementsMsg:
		a.releases = m.SupportsEventTypes()
		return a, nil

	case tea.BlurMsg:
		// Like the web's window blur: never leave a camera moving.
		return a, a.topScreen().update(a, releaseAll{})

	case result:
		for _, s := range a.stack {
			if s.sid() == m.to {
				return a, s.update(a, m)
			}
		}
		return a, nil

	case tick:
		for _, s := range a.stack {
			if s.sid() == m.to {
				return a, s.update(a, m)
			}
		}
		return a, nil

	case holdTimeout:
		return a, m.h.timeout(m.gen)

	case atemResult:
		if m.cmd {
			a.atemBusy = false
		} else {
			a.atemFetch = false
		}
		if m.id != a.topScreen().atemSwitcher() {
			return a, a.scheduleAtem() // the screen moved on to another switcher
		}
		if m.err != nil {
			if m.cmd {
				a.fail(m.err)
				return a, tea.Batch(a.readAtem())
			}
			a.atemErr = m.err
		} else {
			st := m.st
			a.atem, a.atemErr = &st, nil
		}
		return a, a.scheduleAtem()

	case atemTick:
		if m.gen != a.atemGen {
			return a, nil
		}
		return a, a.readAtem()

	case tea.KeyPressMsg:
		return a, a.key(m)

	case tea.KeyReleaseMsg:
		return a, a.topScreen().update(a, m)

	case tea.MouseClickMsg:
		if a.prompt != nil || a.confirm != nil || a.help {
			return a, nil
		}
		mm := m.Mouse()
		if mm.Button != tea.MouseLeft {
			return a, nil
		}
		if id := a.content.at(mm.X, mm.Y-a.top); id != "" {
			return a, a.topScreen().update(a, clickMsg{id: id})
		}
		return a, nil

	case tea.MouseReleaseMsg:
		return a, a.topScreen().update(a, mouseUp{})
	}
	return a, a.topScreen().update(a, msg)
}

// clickMsg is a left click on a button; mouseUp is the button's release.
type clickMsg struct{ id string }
type mouseUp struct{}

// releaseAll asks a screen to stop every held move.
type releaseAll struct{}

func (a *App) key(m tea.KeyPressMsg) tea.Cmd {
	k := m.String()
	if k == "ctrl+c" {
		return a.quit()
	}
	if p := a.prompt; p != nil {
		switch k {
		case "esc":
			a.prompt = nil
		case "enter":
			a.prompt = nil
			return p.done(strings.TrimSpace(string(p.value)))
		case "backspace":
			if len(p.value) > 0 {
				p.value = p.value[:len(p.value)-1]
			}
		case "ctrl+u":
			p.value = nil
		case "space":
			p.value = append(p.value, ' ')
		default:
			if m.Text != "" {
				p.value = append(p.value, []rune(m.Text)...)
			}
		}
		return nil
	}
	if c := a.confirm; c != nil {
		a.confirm = nil
		if k == "y" || k == "Y" || k == "enter" {
			return c.yes()
		}
		return nil
	}
	if a.help {
		a.help = false
		return nil
	}
	switch k {
	case "?":
		a.help = true
		return nil
	case "q", "esc":
		return a.pop()
	case "R":
		a.cfg.StatusRate = nextRate(a.cfg.StatusRate)
		a.cfg.save()
		return a.topScreen().update(a, rateChanged{})
	case "T":
		a.cfg.AtemRate = nextRate(a.cfg.AtemRate)
		a.cfg.save()
		return tea.Batch(a.scheduleAtem(), a.readAtem())
	case "C":
		a.cfg.Confirm = !a.cfg.Confirm
		a.cfg.save()
		return nil
	}
	return a.topScreen().update(a, m)
}

// rateChanged tells a screen the status rate changed, to reschedule its poll.
type rateChanged struct{}

// ask shows a yes/no question; yes runs on y or enter. With confirm turned
// off (C), yes runs at once.
func (a *App) ask(text string, yes func() tea.Cmd) tea.Cmd {
	if !a.cfg.Confirm {
		return yes()
	}
	a.confirm = &confirmBox{text: text, yes: yes}
	return nil
}

// askAlways is ask, ignoring the confirm setting (for disruptive actions).
func (a *App) askAlways(text string, yes func() tea.Cmd) tea.Cmd {
	a.confirm = &confirmBox{text: text, yes: yes}
	return nil
}

// input asks for a line of text; done gets it on enter (esc cancels).
func (a *App) input(label, initial string, done func(string) tea.Cmd) tea.Cmd {
	a.prompt = &promptBox{label: label, value: []rune(initial), done: done}
	return nil
}

// ---- view

func (a *App) View() tea.View {
	v := tea.NewView(a.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	v.KeyboardEnhancements.ReportEventTypes = true
	v.WindowTitle = "camops — " + a.topScreen().title(a)
	return v
}

func (a *App) render() string {
	s := a.topScreen()
	w := max(a.w, 40)

	// Header: breadcrumb, then rates and the switcher.
	var crumbs []string
	for _, x := range a.stack {
		crumbs = append(crumbs, x.title(a))
	}
	left := sAccent.Render("camops") + sMuted.Render(" › ") + strings.Join(crumbs, sMuted.Render(" › "))
	right := sMuted.Render("status ") + rateLabel(a.cfg.StatusRate) +
		sMuted.Render("  tally ") + rateLabel(a.cfg.AtemRate)
	if !a.cfg.Confirm {
		right += sWarn.Render("  no-confirm")
	}
	header := left + strings.Repeat(" ", max(1, w-lipgloss.Width(left)-lipgloss.Width(right))) + right

	// Footer: prompt / question / error, then key hints.
	var foot []string
	switch {
	case a.prompt != nil:
		foot = append(foot, sAccent.Render(a.prompt.label+": ")+string(a.prompt.value)+sCursor.Render(" "))
		foot = append(foot, sMuted.Render("enter ok · esc cancel · ctrl+u clear"))
	case a.confirm != nil:
		foot = append(foot, sWarn.Render(a.confirm.text)+"  "+sKey.Render("y")+sMuted.Render("/enter yes · any other key no"))
	default:
		if a.flash != "" {
			foot = append(foot, sError.Render("✕ "+truncate(a.flash, w-2)))
		} else if a.info != "" {
			foot = append(foot, sOK.Render(truncate(a.info, w)))
		}
		foot = append(foot, ansi.Truncate(s.keys(a)+sMuted.Render(" · ? help · q back"), w, "…"))
	}

	a.content = page{width: w}
	a.top = 2
	if a.help {
		a.content.add(sTitle.Render("Keys"))
		a.content.gap()
		for _, l := range s.helpText(a) {
			a.content.add("  " + l)
		}
		a.content.gap()
		a.content.add(sHead.Render("Everywhere"))
		for _, l := range globalHelp(a) {
			a.content.add("  " + l)
		}
		a.content.gap()
		a.content.add(sMuted.Render("Press any key to close."))
	} else {
		s.view(a, &a.content)
	}

	room := max(1, a.h-a.top-len(foot))
	lines := a.content.lines
	if a.h > 0 && len(lines) > room {
		lines = lines[:room]
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "…")
	}
	out := []string{header, ""}
	out = append(out, lines...)
	for a.h > 0 && len(out) < a.h-len(foot) {
		out = append(out, "")
	}
	out = append(out, foot...)
	return strings.Join(out, "\n")
}

func globalHelp(a *App) []string {
	hold := "hold keys move while held (this terminal reports key release)"
	if !a.releases {
		hold = "hold keys move while the key repeats, and stop shortly after it is let go; space stops at once"
	}
	return []string{
		kh("q / esc", "back (quit on the first screen)") + "   " + kh("ctrl+c", "quit"),
		kh("R", "cycle the camera status refresh rate") + "   " + kh("T", "cycle the switcher (tally) refresh rate"),
		kh("C", "toggle asking before store / clear"),
		kh("mouse", "click buttons; hold a move button to move"),
		sMuted.Render(hold),
	}
}

// kh formats a key and what it does.
func kh(key, what string) string { return sKey.Render(key) + " " + what }

// hints joins key hints for the footer.
func hints(pairs ...string) string {
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, pairs[i]+" "+pairs[i+1])
	}
	return strings.Join(out, " · ")
}

// ---- rates

var rates = []int{0, 1000, 2000, 5000, 10000, 30000}

func nextRate(ms int) int {
	for i, r := range rates {
		if r == ms {
			return rates[(i+1)%len(rates)]
		}
	}
	return rates[0]
}

func rateLabel(ms int) string {
	if ms <= 0 {
		return "off"
	}
	return fmt.Sprintf("%ds", ms/1000)
}

func itoa(i int) string { return strconv.Itoa(i) }
