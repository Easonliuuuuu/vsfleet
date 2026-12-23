package tui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/perf"
)

func TestContentionPanel(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 3, 1, 9, 0, 0, 0, time.Local)
	check := func(name string, peak, warnAt float64) metric {
		values := make([]float64, 181)
		values[90] = peak
		return metric{name: name, family: cpuChart, values: values, format: fmtPct, warnAt: warnAt}
	}
	unread := metric{name: "Balloon", missing: "not collected", format: fmtMem, warnAt: 1}
	sparse := metric{name: "Swap-in", values: append([]float64{0}, repeatNaN(180)...), format: fmtRate, warnAt: 1}
	exempt := metric{name: "CPU limited", missing: "no CPU limit set", exempt: true}
	for _, tc := range []struct {
		name    string
		checks  []metric
		want    []string
		notWant []string
	}{
		{"clear", []metric{check("CPU ready", 2.5, 5), exempt}, []string{"clear", "2.5%", "5% " + glyphCheckOK, "no CPU limit set"}, []string{glyphCheckWarn}},
		{"over", []metric{check("CPU ready", 9, 5), check("Co-stop", 1, 3)}, []string{"1 over", "9.0%", glyphCheckWarn + " at 09:30"}, []string{"clear"}},
		{"unread is not clear", []metric{check("CPU ready", 1, 5), unread, sparse}, []string{"1 of 3 read", "not collected", string(perf.StatusInsufficient)}, []string{"clear"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModel(t, twoHealthy(), Options{})
			for _, w := range []int{47, 72, 87, 150} {
				d := dash{m: m, w: w, rng: perfRanges[0], set: perf.SeriesSet{WindowStart: start, WindowEnd: start.Add(time.Hour)}}
				lines := d.contentionPanel(tc.checks, 11)
				if len(lines) != 11 {
					t.Errorf("at %d columns the panel is %d lines, want the 11 of its neighbor", w, len(lines))
				}
				for _, line := range lines {
					if got := ansi.StringWidth(line); got != w {
						t.Errorf("line is %d cells, want %d: %q", got, w, ansi.Strip(line))
					}
				}
				view := ansi.Strip(strings.Join(lines, "\n"))
				for _, want := range tc.want {
					if w == 47 && strings.Contains(want, " at ") {
						want = glyphCheckWarn
					}
					if !strings.Contains(view, want) {
						t.Errorf("at %d columns missing %q in\n%s", w, want, view)
					}
				}
				for _, no := range tc.notWant {
					if strings.Contains(view, no) {
						t.Errorf("at %d columns unexpected %q in\n%s", w, no, view)
					}
				}
			}
		})
	}
}

// A peak just under the level must not look like one that reached it.
func TestContentionBarFillsOnlyAtTheWarningLevel(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{})
	d := dash{m: m, w: 87, rng: perfRanges[0]}
	for peak, full := range map[float64]bool{4.99: false, 5: true} {
		values := make([]float64, 180)
		values[3] = peak
		mt := metric{name: "CPU ready", family: cpuChart, values: values, format: fmtPct, warnAt: 5}
		row := ansi.Strip(d.contentionPanel([]metric{mt}, 0)[2])
		if got := !strings.Contains(row, "·"); got != full {
			t.Errorf("peak %v fills the bar = %v, want %v: %q", peak, got, full, row)
		}
	}
}

func repeatNaN(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}
