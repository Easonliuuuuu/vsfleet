package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// charts pairs neighboring metrics only when each retains the minimum
// readable chart width. Keep all sample windows aligned across the row.
func (d dash) charts(metrics ...metric) []string {
	var lines []string
	half := (d.w - ansi.StringWidth(dashRule)) / 2
	for len(metrics) > 0 {
		if half < dashChartMinWidth || len(metrics) == 1 {
			lines = append(lines, d.draw(metrics[0])...)
			metrics = metrics[1:]
			continue
		}
		pair := d
		pair.w = half
		if d.panels() {
			pair.w = (d.w - 1) / 2
			lines = append(lines, joinPanels(pair.panel(metrics[0]), pair.panel(metrics[1]), pair.w)...)
			lines = append(lines, "")
			metrics = metrics[2:]
			continue
		}
		a, b := pair.chart(metrics[0]), pair.chart(metrics[1])
		lines = append(lines, joinSideBySide(d.m.theme, a, b, half, half, max(len(a), len(b))-1)...)
		lines = append(lines, "")
		metrics = metrics[2:]
	}
	return lines
}

// draw is one full-width metric, as a panel where the terminal has room.
func (d dash) draw(mt metric) []string {
	if d.panels() {
		return append(d.panel(mt), "")
	}
	return d.chart(mt)
}

// joinPanels sets two panels side by side, each w cells wide.
func joinPanels(a, b []string, w int) []string {
	out := make([]string, max(len(a), len(b)))
	for i := range out {
		var left, right string
		if i < len(a) {
			left = a[i]
		}
		if i < len(b) {
			right = b[i]
		}
		out[i] = padStyled(left, w) + " " + right
	}
	return out
}

// styledChart renders values, oldest first, as h rows of eighth-block glyphs
// w cells wide, newest at the right edge. When there are more values than
// cells each cell shows its bucket's largest value, so a short peak is never
// averaged away; a cell with no samples at all draws a faint dot on the
// baseline instead of a zero.
func (t theme) styledChart(values []float64, w, h int, scale, warnAt float64, ink lipgloss.Style) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	cols := bucketMax(values, w)
	lead := w - len(cols)
	glyphs := []rune(" ▁▂▃▄▅▆▇█")
	out := make([]string, h)
	for row := 0; row < h; row++ {
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", lead))
		var run strings.Builder
		var runStyle *lipgloss.Style
		flush := func() {
			if run.Len() == 0 {
				return
			}
			b.WriteString(runStyle.Render(run.String()))
			run.Reset()
		}
		for _, v := range cols {
			style := &ink
			var g string
			switch {
			case math.IsNaN(v):
				style, g = &t.faint, " "
				if row == h-1 {
					g = "·"
				}
			default:
				if v >= warnAt {
					style = &t.warn
				}
				level := 0
				if scale > 0 {
					level = int(math.Round(v / scale * float64(h*8)))
				}
				level = clamp(level, 0, h*8)
				if v > 0 && level == 0 {
					level = 1
				}
				fill := clamp(level-(h-1-row)*8, 0, 8)
				g = string(glyphs[fill])
				if row == h-1 && fill == 0 {
					// The bottom row keeps a faint baseline, so a reading
					// of zero still shows the series was there, unlike a
					// gap, which draws a dot.
					style, g = &t.faint, string(glyphs[1])
				}
			}
			if runStyle != style {
				flush()
				runStyle = style
			}
			run.WriteString(g)
		}
		flush()
		out[row] = b.String()
	}
	return out
}
