package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// page collects a screen's lines top to bottom, and where its clickable
// buttons are, so a mouse click can be mapped back to a button id.
type page struct {
	width int
	lines []string
	hits  []hit
}

// hit is a clickable region: a button on line y, columns x0 to x1 (exclusive).
type hit struct {
	y, x0, x1 int
	id        string
}

// btn is a button to draw; id "" makes it not clickable.
type btn struct {
	id    string
	label string
	style lipgloss.Style
}

// add appends text, which may span several lines.
func (p *page) add(s string) {
	p.lines = append(p.lines, strings.Split(s, "\n")...)
}

// addf appends a blank line.
func (p *page) gap() { p.lines = append(p.lines, "") }

// buttons draws a row of buttons after a prefix (e.g. a row label), wrapping
// onto more lines (indented under the first button) when the row is too wide.
func (p *page) buttons(prefix string, items []btn) {
	indent := lipgloss.Width(prefix)
	line := prefix
	x := indent
	for i, b := range items {
		text := b.style.Render(" " + b.label + " ")
		w := lipgloss.Width(text)
		if i > 0 && p.width > 0 && x+1+w > p.width {
			p.lines = append(p.lines, line)
			line = strings.Repeat(" ", indent)
			x = indent
		} else if i > 0 {
			line += " "
			x++
		}
		if b.id != "" {
			p.hits = append(p.hits, hit{y: len(p.lines), x0: x, x1: x + w, id: b.id})
		}
		line += text
		x += w
	}
	p.lines = append(p.lines, line)
}

// grid draws columns side by side: each column is a heading plus a stack of
// buttons, padded to the widest column. Columns that don't fit wrap to a new
// band below.
func (p *page) grid(heads []string, cols [][]btn, colWidth int) {
	if colWidth < 8 {
		colWidth = 8
	}
	per := 1
	if p.width > 0 {
		per = max(1, (p.width+2)/(colWidth+2))
	}
	for start := 0; start < len(cols); start += per {
		end := min(start+per, len(cols))
		rows := 0
		for _, c := range cols[start:end] {
			rows = max(rows, len(c))
		}
		head := ""
		for i := start; i < end; i++ {
			head += pad(heads[i], colWidth) + "  "
		}
		p.add(strings.TrimRight(head, " "))
		for r := 0; r < rows; r++ {
			line := ""
			x := 0
			for i := start; i < end; i++ {
				cell := ""
				if r < len(cols[i]) {
					b := cols[i][r]
					cell = b.style.Width(colWidth).Render(" " + truncate(b.label, colWidth-2))
					if b.id != "" {
						p.hits = append(p.hits, hit{y: len(p.lines), x0: x, x1: x + colWidth, id: b.id})
					}
				}
				line += pad(cell, colWidth) + "  "
				x += colWidth + 2
			}
			p.lines = append(p.lines, strings.TrimRight(line, " "))
		}
		if end < len(cols) {
			p.gap()
		}
	}
}

// at returns the id of the button at x, y (relative to the page), or "".
func (p *page) at(x, y int) string {
	for _, h := range p.hits {
		if h.y == y && x >= h.x0 && x < h.x1 {
			return h.id
		}
	}
	return ""
}

func pad(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	return string(r[:w-1]) + "…"
}

// ---- styles

var (
	cRed    = lipgloss.Color("#e5484d")
	cGreen  = lipgloss.Color("#30a46c")
	cBlue   = lipgloss.Color("#3e63dd")
	cAmber  = lipgloss.Color("#f5a524")
	cMuted  = lipgloss.Color("244")
	cBtnBg  = lipgloss.Color("237")
	cBtnFg  = lipgloss.Color("252")
	cAccent = lipgloss.Color("#7c9cff")

	sTitle   = lipgloss.NewStyle().Bold(true)
	sMuted   = lipgloss.NewStyle().Foreground(cMuted)
	sError   = lipgloss.NewStyle().Foreground(cRed)
	sWarn    = lipgloss.NewStyle().Foreground(cAmber)
	sOK      = lipgloss.NewStyle().Foreground(cGreen)
	sAccent  = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sHead    = lipgloss.NewStyle().Bold(true).Foreground(cMuted)
	sKey     = lipgloss.NewStyle().Foreground(cAccent)
	sBtn     = lipgloss.NewStyle().Background(cBtnBg).Foreground(cBtnFg)
	sCursor  = lipgloss.NewStyle().Background(cAccent).Foreground(lipgloss.Color("0")).Bold(true)
	sProgram = lipgloss.NewStyle().Background(cRed).Foreground(lipgloss.Color("15")).Bold(true)
	sPreview = lipgloss.NewStyle().Background(cGreen).Foreground(lipgloss.Color("15")).Bold(true)
	sRecall  = lipgloss.NewStyle().Background(cGreen).Foreground(lipgloss.Color("15"))
	sStore   = lipgloss.NewStyle().Background(cBlue).Foreground(lipgloss.Color("15"))
	sClear   = lipgloss.NewStyle().Background(cRed).Foreground(lipgloss.Color("15"))
	sTabOn   = lipgloss.NewStyle().Bold(true).Underline(true).Foreground(cAccent)
	sTabOff  = lipgloss.NewStyle().Foreground(cMuted)
)

// cursorOr returns the cursor style when on, else s; a cursor over a
// coloured button keeps its colour but is underlined and bold.
func cursorOr(on bool, s lipgloss.Style) lipgloss.Style {
	if !on {
		return s
	}
	if s.GetBackground() == cBtnBg {
		return sCursor
	}
	return s.Underline(true).Bold(true)
}

// tally renders a camera's program/preview badge.
func tally(t string) string {
	switch t {
	case "program":
		return sProgram.Render(" LIVE ")
	case "preview":
		return sPreview.Render(" PVW ")
	}
	return ""
}

// tabs renders a tab bar and records each tab as clickable ("tab:<i>").
func (p *page) tabs(names []string, active int) {
	items := make([]btn, len(names))
	for i, n := range names {
		st := sTabOff
		if i == active {
			st = sTabOn
		}
		items[i] = btn{id: "tab:" + itoa(i), label: n, style: st}
	}
	p.buttons("", items)
}
