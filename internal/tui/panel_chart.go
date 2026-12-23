package tui

import (
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const (
	// panelMinCols and panelMinLines are the smallest terminal that gets
	// bordered panels. Below it the compact block charts keep more readings
	// on screen, and a shorter plot would draw a warning level on top of the
	// half-scale gridline.
	panelMinCols  = 120
	panelMinLines = 36
	// panelRows is odd so the middle gridline sits exactly at half scale.
	panelRows      = 7
	panelAxisWidth = 9
)

// panels reports whether metrics draw as bordered time-series panels.
func (d dash) panels() bool {
	return d.m.width >= panelMinCols && d.m.height >= panelMinLines && d.w >= dashChartMinWidth
}

// panel draws one metric as a bordered panel: name and latest reading in the
// border, a line over a labelled value scale, time ticks, and the statistics.
func (d dash) panel(mt metric) []string {
	t := d.m.theme
	inner := d.w - 4
	reason := mt.emptyReason()
	st, ok := statsOf(mt.values)
	top, stretched := mt.top()
	if stretched {
		mt.unit = strings.TrimPrefix(mt.unit+" · top "+mt.format(top), " · ")
	}

	reading := ""
	if at := latestReading(mt.values); reason == "" && at >= 0 {
		style := t.metricInk(mt.family)
		if mt.values[at] >= mt.warnAt {
			style = t.warn
		}
		reading = style.Bold(true).Render(mt.format(mt.values[at]))
	}
	var body []string
	left := t.title.Render(mt.name)
	if mt.unit != "" {
		full := left + t.dim.Render("  "+mt.unit)
		if ansi.StringWidth(full)+ansi.StringWidth(reading)+8 <= d.w {
			left = full
		} else {
			// The denominator and fallback counter matter more than height.
			for _, line := range wrap(mt.unit, inner) {
				body = append(body, t.dim.Render(line))
			}
		}
	}

	switch {
	case reason != "":
		body = append(body, t.faint.Render("no samples: "+reason))
	case !ok:
		body = append(body, t.styledChart(mt.values, inner, 1, top, mt.warnAt, t.metricInk(mt.family))...)
		sparse := d
		sparse.w = inner
		body = append(body, sparse.axis(len(mt.values)), t.faint.Render("insufficient samples"))
	default:
		plotW := inner - panelAxisWidth - 1
		for i, line := range t.linePlot(mt.values, plotW, panelRows, top, mt.warnAt, mt.family) {
			label := ""
			switch i {
			case 0:
				label = mt.format(top)
			case panelRows / 2:
				label = mt.format(top / 2)
			case panelRows - 1:
				label = mt.format(0)
			}
			body = append(body, t.faint.Render(pad(label, panelAxisWidth, true))+" "+line)
		}
		body = append(body, strings.Repeat(" ", panelAxisWidth+1)+t.faint.Render(d.timeTicks(plotW)))
		body = append(body, strings.Repeat(" ", panelAxisWidth+1)+d.m.panelLegend(mt, st, plotW))
	}
	return t.panelBox(left, reading, body, d.w)
}

// panelLegend gives up the 95th percentile, then the average, before the
// peak and its warning.
func (m *Model) panelLegend(mt metric, st seriesStats, w int) string {
	t := m.theme
	warn := ""
	if st.peak >= mt.warnAt {
		warn = " " + t.warn.Render(glyphCheckWarn)
	}
	avg, peak := "avg "+mt.format(st.avg), "peak "+mt.format(st.peak)
	variants := []string{avg + " · " + peak, peak}
	if st.hasP95 {
		variants = append([]string{avg + " · p95 " + mt.format(st.p95) + " · " + peak}, variants...)
	}
	for _, v := range variants {
		if ansi.StringWidth(v)+ansi.StringWidth(warn) <= w {
			return t.dim.Render(v) + warn
		}
	}
	return truncate(t.dim.Render(peak)+warn, w)
}

func (t theme) panelBox(left, right string, body []string, w int) []string {
	if right != "" {
		right = " " + right + " "
	}
	left = " " + truncate(left, max(1, w-ansi.StringWidth(right)-6)) + " "
	fill := max(0, w-4-ansi.StringWidth(left)-ansi.StringWidth(right))
	out := []string{t.rule.Render("╭─") + left + t.rule.Render(strings.Repeat("─", fill)) + right + t.rule.Render("─╮")}
	for _, line := range body {
		out = append(out, t.rule.Render("│ ")+padStyled(truncate(line, w-4), w-4)+t.rule.Render(" │"))
	}
	return append(out, t.rule.Render("╰"+strings.Repeat("─", w-2)+"╯"))
}

// timeTicks labels the window's start and end, and evenly spaced times
// between them where there is room.
func (d dash) timeTicks(w int) string {
	start, span := d.set.WindowStart, d.set.WindowEnd.Sub(d.set.WindowStart)
	labelW := 0
	const samples = 8
	for i := 0; i <= samples; i++ {
		at := start.Add(span * time.Duration(i) / samples)
		labelW = max(labelW, len(at.Local().Format(d.rng.axis)))
	}
	n := 1
	for _, steps := range []int{4, 2} {
		if (steps+1)*(labelW+3) <= w {
			n = steps
			break
		}
	}
	line := []byte(strings.Repeat(" ", w))
	for i := 0; i <= n; i++ {
		label := start.Add(span * time.Duration(i) / time.Duration(n)).Local().Format(d.rng.axis)
		copy(line[clamp(i*(w-1)/n-len(label)/2, 0, max(0, w-len(label))):], label)
	}
	return string(line)
}

// linePlot renders values, oldest first, as a braille line w cells wide and h
// tall across the whole width. Each cell holds 2x4 dots. With more values
// than dots each dot column shows its bucket's largest value. A missing
// sample breaks the line and marks the baseline; it is never bridged.
func (t theme) linePlot(values []float64, w, h int, scale, warnAt float64, family chartFamily) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	cols := bucketMax(values, w*2)
	dotsW, dotsH := w*2, h*4
	level := func(v float64) int {
		if scale <= 0 {
			return 0
		}
		return clamp(int(math.Round(v/scale*float64(dotsH-1))), 0, dotsH-1)
	}
	// Bit for each dot of a cell, by column then height from the bottom.
	bits := [2][4]rune{{0x40, 0x04, 0x02, 0x01}, {0x80, 0x20, 0x10, 0x08}}
	dots := make([][]rune, h)
	for i := range dots {
		dots[i] = make([]rune, w)
	}
	warm := make([]bool, w)
	drawn := make([]bool, w)
	set := func(x, y int) {
		dots[h-1-y/4][x/2] |= bits[x%2][y%4]
		drawn[x/2] = true
	}
	at := func(i int) int {
		if len(cols) < 2 {
			return dotsW - 1
		}
		return int(math.Round(float64(i) * float64(dotsW-1) / float64(len(cols)-1)))
	}
	for i, v := range cols {
		if math.IsNaN(v) {
			continue
		}
		x, y := at(i), level(v)
		set(x, y)
		if v >= warnAt {
			warm[x/2] = true
		}
		if i == 0 || math.IsNaN(cols[i-1]) {
			continue
		}
		x0, y0 := at(i-1), level(cols[i-1])
		steps := max(x-x0, max(y-y0, y0-y))
		for s := 1; s < steps; s++ {
			f := float64(s) / float64(steps)
			set(x0+int(math.Round(f*float64(x-x0))), y0+int(math.Round(f*float64(y-y0))))
		}
	}

	limit := -1
	if scale > 0 && warnAt > 0 && warnAt <= scale {
		limit = h - 1 - level(warnAt)/4
	}
	ink := t.metricInk(family)
	out := make([]string, h)
	for row := range out {
		var b strings.Builder
		for x := 0; x < w; x++ {
			glyph, style := " ", t.rule
			switch {
			case dots[row][x] != 0:
				glyph, style = string(0x2800+dots[row][x]), ink
				if warm[x] {
					style = t.warn
				}
			case !drawn[x] && row == h-1:
				glyph, style = "·", t.faint
			case row == limit:
				glyph, style = "╌", t.warn
			case row == 0 || row == h/2 || row == h-1:
				glyph = "┈"
			}
			b.WriteString(style.Render(glyph))
		}
		out[row] = b.String()
	}
	return out
}
