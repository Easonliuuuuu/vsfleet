package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/perf"
)

const (
	checkNameWidth  = 12
	checkValueWidth = 10
	checkBarMin     = 8
	checkBarMax     = 40
)

// panelOverview is the overview page on a terminal with room for panels: two
// columns when both stay readable, otherwise one with network as rows.
func (d dash) panelOverview(disk metric) []string {
	t := d.m.theme
	checks := []metric{d.cpuReady(), d.cpuCostop()}
	if d.limitless() {
		checks = append(checks, metric{name: "CPU limited", missing: "no CPU limit set", exempt: true})
	} else {
		checks = append(checks, d.cpuLimited())
	}
	checks = append(checks, d.memBalloon(), d.memSwapin(), d.netDropped())
	rx, tx := d.net("Received", perf.NetReceived), d.net("Transmitted", perf.NetTransmitted)

	out := d.charts(d.cpuUsage(), d.memActive())
	if (d.w-ansi.StringWidth(dashRule))/2 >= dashChartMinWidth {
		half := d
		half.w = (d.w - 1) / 2
		left := half.panel(disk)
		out = append(out, joinPanels(left, half.contentionPanel(checks, len(left)), half.w)...)
		out = append(out, "")
		out = append(out, d.charts(rx, tx)...)
	} else {
		out = append(out, d.draw(disk)...)
		out = append(out, d.contentionPanel(checks, 0)...)
		out = append(out, "", t.header.Render("NETWORK"), d.m.metricRow(rx, d.w), "", d.m.metricRow(tx, d.w), "")
	}
	return append(out, d.signalLines()...)
}

// contentionPanel lists the counters judged against a warning level, each
// with how close its peak came. A quiet counter's chart is a flat line, so
// the distance to the level says more than its shape; the shape stays on the
// counter's own page. The panel is at least height lines tall.
func (d dash) contentionPanel(checks []metric, height int) []string {
	t := d.m.theme
	inner := d.w - 4
	verdictW := len("Warns at")
	for _, mt := range checks {
		if mt.emptyReason() == "" {
			verdictW = max(max(verdictW, ansi.StringWidth("▲ at "+d.peakTime(mt))), ansi.StringWidth(d.warnLevel(mt)+" "+glyphCheckOK))
		}
	}
	bar := min(checkBarMax, inner-checkNameWidth-2*checkValueWidth-verdictW-4)
	head := pad("Check", checkNameWidth, false) + pad("Now", checkValueWidth, true) + pad("Peak", checkValueWidth, true) + "  "
	if bar >= checkBarMin {
		head += pad(truncate("Peak vs warning", bar), bar, false) + "  "
	}
	body := []string{t.faint.Render(head + "Warns at")}

	over, judged, applicable := 0, 0, 0
	for _, mt := range checks {
		if !mt.exempt {
			applicable++
		}
		name := pad(mt.name, checkNameWidth, false)
		reason := mt.emptyReason()
		if mt.exempt {
			reason = mt.missing
		}
		if reason != "" {
			body = append(body, name+t.faint.Render("  —  "+reason))
			continue
		}
		st, ok := statsOf(mt.values)
		if !ok {
			body = append(body, name+t.faint.Render("  —  "+string(perf.StatusInsufficient)))
			continue
		}
		judged++
		warned := st.peak >= mt.warnAt
		peak, ink := t.dim, t.metricInk(mt.family)
		verdict := t.dim.Render(d.warnLevel(mt)) + " " + t.ok.Render(glyphCheckOK)
		if warned {
			over++
			peak, ink = t.warn, t.warn
			verdict = t.warn.Render(glyphCheckWarn + " at " + d.peakTime(mt))
		}
		line := name + pad(mt.format(st.last), checkValueWidth, true) + peak.Render(pad(mt.format(st.peak), checkValueWidth, true)) + "  "
		if bar >= checkBarMin {
			used := clamp(int(math.Round(st.peak/mt.warnAt*float64(bar))), 0, bar)
			switch {
			case st.peak > 0 && used == 0:
				used = 1
			case !warned && used == bar:
				// Only a peak that reached the level fills the bar.
				used = bar - 1
			}
			line += ink.Render(strings.Repeat("█", used)) + t.faint.Render(strings.Repeat("·", bar-used)) + "  "
		}
		if warned && ansi.StringWidth(line)+ansi.StringWidth(verdict) > inner {
			verdict = t.warn.Render(glyphCheckWarn)
		}
		body = append(body, line+verdict)
	}

	status := t.ok.Bold(true).Render("clear")
	switch {
	case over > 0:
		status = t.warn.Bold(true).Render(fmt.Sprintf("%d over", over))
	case judged < applicable:
		// A counter nobody read is not a counter in the clear.
		status = t.faint.Render(fmt.Sprintf("%d of %d read", judged, applicable))
	}
	for len(body) < height-2 {
		body = append(body, "")
	}
	return t.panelBox(t.title.Render("Contention"), status, body, d.w)
}

// warnLevel is the level from which a metric warns, without a needless ".0".
func (d dash) warnLevel(mt metric) string {
	return strings.Replace(mt.format(mt.warnAt), ".0", "", 1)
}

// peakTime is when the first of a metric's highest samples was taken.
func (d dash) peakTime(mt metric) string {
	at, best := 0, math.Inf(-1)
	for i, v := range mt.values {
		if !math.IsNaN(v) && v > best {
			at, best = i, v
		}
	}
	span := d.set.WindowEnd.Sub(d.set.WindowStart)
	offset := time.Duration(float64(span) * float64(at) / float64(max(1, len(mt.values)-1)))
	return d.set.WindowStart.Add(offset).Local().Format(d.rng.axis)
}
