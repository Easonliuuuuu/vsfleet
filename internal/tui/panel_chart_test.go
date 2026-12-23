package tui

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// panelText is the lines of the bordered panel whose title contains name,
// with whatever shares those lines.
func panelText(out, name string) string {
	lines := strings.Split(ansi.Strip(out), "\n")
	for i, line := range lines {
		if !strings.Contains(line, name) || !strings.Contains(line, "╭") {
			continue
		}
		for j := i; j < len(lines); j++ {
			if strings.Contains(lines[j], "╰") {
				return strings.Join(lines[i:j+1], "\n")
			}
		}
	}
	return ""
}

func TestPanelsOnlyOnLargeTerminals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		width, height int
		want          bool
	}{
		{"compact", 100, 30, false},
		{"wide but short", 200, 30, false},
		{"tall but narrow", 100, 50, false},
		{"large", 140, 40, true},
		{"larger", 200, 50, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModel(t, twoHealthy(), Options{})
			m.width, m.height = tc.width, tc.height
			d := dash{m: m, w: tc.width - dashLeftWidth - 3, rng: perfRanges[0]}
			mt := metric{name: "CPU usage", family: cpuChart, unit: "% of 2 vCPU", values: make([]float64, 180), format: fmtPct, scale: 100, warnAt: 60}
			for i := range mt.values {
				mt.values[i] = 40
			}
			mt.values[90] = 73
			lines := d.charts(mt)
			if got := strings.HasPrefix(ansi.Strip(lines[0]), "╭"); got != tc.want {
				t.Fatalf("panel = %v, want %v: %q", got, tc.want, lines[0])
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > d.w {
					t.Fatalf("overflow %q", line)
				}
			}
			view := ansi.Strip(strings.Join(lines, "\n"))
			for _, want := range []string{"% of 2 vCPU", "peak 73.0%", glyphCheckWarn} {
				if !strings.Contains(view, want) {
					t.Errorf("missing %q in\n%s", want, view)
				}
			}
		})
	}
}

func TestLinePlotKeepsPeaksAndBreaksAtGaps(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{})
	const w, h = 20, 7
	values := make([]float64, w*4)
	for i := range values {
		values[i] = 10
		if i >= 40 && i < 56 {
			values[i] = math.NaN()
		}
	}
	values[8] = 100
	rows := make([][]rune, h)
	for i, line := range m.theme.linePlot(values, w, h, 100, 60, cpuChart) {
		rows[i] = []rune(ansi.Strip(line))
	}
	dots := func(r rune) bool { return r > 0x2800 && r <= 0x28ff }
	if !dots(rows[0][2]) {
		t.Errorf("one full-scale sample should still reach the top row: %q", string(rows[0]))
	}
	for x := 10; x < 14; x++ {
		for y := range rows {
			if dots(rows[y][x]) {
				t.Fatalf("the line bridges the gap at column %d", x)
			}
		}
		if rows[h-1][x] != '·' {
			t.Errorf("gap column %d = %q, want a dot on the baseline", x, rows[h-1][x])
		}
	}
	if !strings.Contains(string(rows[2]), "╌") {
		t.Errorf("no warning line at 60%%: %q", string(rows[2]))
	}
}
