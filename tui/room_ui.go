package main

// Drawing primitives for the workspace: titled cards on one painted canvas, a hit map for the
// mouse, and the small helpers they need. Everything here returns exact-size blocks of lines, so
// a layout is arithmetic on widths and heights and a click is arithmetic on the same numbers.

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// hit is a clickable rectangle in screen cells.
type hit struct {
	x, y, w, h int
	act        string
	arg        int
}

// hitMap is shared by every copy of the model: View records where things are drawn, and Update
// reads the same rectangles when the mouse moves.
type hitMap struct{ list []hit }

func (h *hitMap) reset() {
	if h != nil {
		h.list = h.list[:0]
	}
}

func (h *hitMap) add(x, y, w, ht int, act string, arg int) {
	if h == nil || w <= 0 || ht <= 0 {
		return
	}
	h.list = append(h.list, hit{x, y, w, ht, act, arg})
}

// at returns the topmost rectangle under a cell.
func (h *hitMap) at(x, y int) (hit, bool) {
	if h == nil {
		return hit{}, false
	}
	for i := len(h.list) - 1; i >= 0; i-- {
		r := h.list[i]
		if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
			return r, true
		}
	}
	return hit{}, false
}

func (m Model) hovered(x, y, w, h int) bool {
	return m.hoverX >= x && m.hoverX < x+w && m.hoverY >= y && m.hoverY < y+h
}

// blendHex mixes two colours; t=0 is a, t=1 is b.
func blendHex(a, b lipgloss.Color, t float64) lipgloss.Color {
	ar, ag, ab, okA := parseHex(string(a))
	br, bg, bb, okB := parseHex(string(b))
	if !okA || !okB {
		return a
	}
	return lipgloss.Color(toHex(ar+(br-ar)*t, ag+(bg-ag)*t, ab+(bb-ab)*t))
}

// selectedBg is the tint behind the selected row; hoverBg the fainter one under the pointer.
func selectedBg() lipgloss.Color { return blendHex(colPaper, colAccent, 0.14) }
func hoverBg() lipgloss.Color    { return blendHex(colPaper, colAccent, 0.06) }

// fitPad cuts a styled string to w cells and pads it with spaces to exactly w.
func fitPad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = fitLine(s, w)
	if d := w - lipgloss.Width(s); d > 0 {
		s += strings.Repeat(" ", d)
	}
	return s
}

// spread puts left and right at the two ends of a w-wide line, dropping the left's tail first.
func spread(left, right string, w int) string {
	rw := lipgloss.Width(right)
	if rw >= w {
		return fitPad(right, w)
	}
	left = fitLine(left, max(0, w-rw-1))
	gap := w - lipgloss.Width(left) - rw
	return left + strings.Repeat(" ", max(0, gap)) + right
}

// wrapText breaks plain text into lines of at most w cells, on spaces. Words longer than a line
// are cut. The input must not contain escape sequences.
func wrapText(s string, w int) []string {
	w = max(4, w)
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		current := ""
		for _, word := range words {
			for lipgloss.Width(word) > w {
				runes := []rune(word)
				cut := min(w, len(runes))
				if current != "" {
					lines = append(lines, current)
					current = ""
				}
				lines = append(lines, string(runes[:cut]))
				word = string(runes[cut:])
			}
			switch {
			case current == "":
				current = word
			case lipgloss.Width(current)+1+lipgloss.Width(word) <= w:
				current += " " + word
			default:
				lines = append(lines, current)
				current = word
			}
		}
		if current != "" {
			lines = append(lines, current)
		}
	}
	return lines
}

// card is a titled box drawn on the panel surface.
type card struct {
	title   string
	right   string
	focused bool
	hl      map[int]lipgloss.Color // content row -> background
}

// render draws the card exactly w x h. Content rows are fitted to the inner width.
func (c card) render(w, h int, lines []string) []string {
	w, h = max(6, w), max(2, h)
	inner := w - 4
	edge := colLine
	if c.focused {
		edge = colAccent
	}
	border := lipgloss.NewStyle().Foreground(edge).Background(colPaper)
	titleStyle := lipgloss.NewStyle().Foreground(colMuted).Background(colPaper).Bold(true)
	if c.focused {
		titleStyle = titleStyle.Foreground(colAccent)
	}

	head := border.Render("╭")
	used := 2
	if c.title != "" {
		t := fitLine(strings.ToUpper(c.title), max(1, w-8))
		seg := border.Render("─ ") + titleStyle.Render(t) + border.Render(" ")
		head += seg
		used += lipgloss.Width(seg)
	}
	right := ""
	if c.right != "" {
		r := fitLine(c.right, max(1, w-used-4))
		right = border.Render(" ") + lipgloss.NewStyle().Foreground(colMuted).Background(colPaper).Render(r) + border.Render(" ─")
	}
	fill := w - used - lipgloss.Width(right)
	if fill < 0 {
		right, fill = "", w-used
	}
	head += border.Render(strings.Repeat("─", max(0, fill))) + right + border.Render("╮")

	rows := make([]string, 0, h)
	rows = append(rows, head)
	for i := 0; i < h-2; i++ {
		content := ""
		if i < len(lines) {
			content = lines[i]
		}
		bg := colPaper
		if v, ok := c.hl[i]; ok {
			bg = v
		}
		body := lipgloss.NewStyle().Background(bg).Foreground(colInk).Render(paintOn(" "+fitPad(content, inner)+" ", bg, colInk))
		rows = append(rows, border.Render("│")+body+border.Render("│"))
	}
	rows = append(rows, border.Render("╰"+strings.Repeat("─", w-2)+"╯"))
	return rows
}

// hjoin lays blocks side by side with a gap. Blocks are expected to have equal heights.
func hjoin(gap int, cols ...[]string) []string {
	height := 0
	for _, c := range cols {
		height = max(height, len(c))
	}
	space := strings.Repeat(" ", gap)
	out := make([]string, height)
	for i := 0; i < height; i++ {
		var b strings.Builder
		for ci, c := range cols {
			if ci > 0 {
				b.WriteString(space)
			}
			if i < len(c) {
				b.WriteString(c[i])
			} else if len(c) > 0 {
				b.WriteString(strings.Repeat(" ", lipgloss.Width(c[0])))
			}
		}
		out[i] = b.String()
	}
	return out
}

// blank returns h empty lines w wide.
func blank(w, h int) []string {
	out := make([]string, max(0, h))
	for i := range out {
		out[i] = strings.Repeat(" ", max(0, w))
	}
	return out
}

// paintCanvas gives every line the canvas colour and pads it to the full width, then pads the
// screen to its full height. Without it, every gap between panels shows the terminal's own
// background, and a theme whose canvas differs from the terminal looks torn.
func paintCanvas(lines []string, width, height int) string {
	canvas := lipgloss.NewStyle().Background(colField).Foreground(colPale)
	out := make([]string, 0, height)
	for _, line := range lines {
		if len(out) == height {
			break
		}
		line = fitLine(line, width)
		if d := width - lipgloss.Width(line); d > 0 {
			line += strings.Repeat(" ", d)
		}
		out = append(out, canvas.Render(paintOn(line, colField, colPale)))
	}
	for len(out) < height {
		out = append(out, canvas.Render(strings.Repeat(" ", width)))
	}
	return strings.Join(out, "\n")
}
