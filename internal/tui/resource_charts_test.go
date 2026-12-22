package tui

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/perf"
)

func TestResourceChartPairs(t *testing.T) {
	t.Parallel()
	monochrome(t)
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	values := make([]float64, 180)
	for i := range values {
		values[i] = 63
	}
	cpu := metric{name: "CPU usage", family: cpuChart, unit: "% of 4 vCPU", values: values, format: fmtPct, scale: 100, warnAt: 60}
	mem := metric{name: "Memory active", family: memoryChart, unit: "% of 32G · from mem.usage.average", values: values, format: fmtPct, scale: 100, warnAt: 60}
	for _, tc := range []struct {
		name   string
		width  int
		paired bool
	}{
		{"stacked", 96, false}, {"two columns", 97, true}, {"wide", 140, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := dash{m: m, w: tc.width, rng: perfRanges[0]}
			rows := d.charts(cpu, mem)
			if strings.Contains(rows[0], mem.name) != tc.paired {
				t.Fatal(rows[0])
			}
			for _, line := range rows {
				if ansi.StringWidth(line) > tc.width {
					t.Fatalf("overflow %q", line)
				}
			}
			view := strings.Join(rows, "\n")
			for _, label := range []string{cpu.name, mem.name, cpu.unit, mem.unit, "peak 63.0%", glyphCheckWarn} {
				if !strings.Contains(view, label) {
					t.Fatalf("missing %q in %s", label, view)
				}
			}
		})
	}
}

func TestResourceChartCoverage(t *testing.T) {
	t.Parallel()
	monochrome(t)
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	d := dash{m: m, w: 50, rng: perfRanges[0]}
	mt := metric{name: "CPU ready", format: fmtPct, values: make([]float64, 180), scale: 100, warnAt: 5}
	for i := range mt.values {
		mt.values[i] = math.NaN()
	}
	if lines := d.chart(mt); len(lines) != 3 || !strings.Contains(lines[1], "no readings") {
		t.Fatal(lines)
	}
	if row := m.metricRow(mt, 50); !strings.Contains(row, "no readings") {
		t.Fatal(row)
	}
	mt.values[0] = 0
	sparse := d.chart(mt)
	if len(sparse) != 4 || !strings.Contains(sparse[0], string(perf.StatusInsufficient)) || !strings.Contains(sparse[1], "▁·") {
		t.Fatal(sparse)
	}
}
