package tui

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
)

func TestDashboardPanelLayout(t *testing.T) {
	t.Parallel()
	monochrome(t)
	b := clusterHistoryFixture()
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.dashboardPage = performancePage
	press(t, m, "0")
	for _, size := range [][2]int{{60, 20}, {80, 24}, {120, 34}, {160, 45}} {
		m.width, m.height = size[0], size[1]
		view := ansi.Strip(m.View())
		// The Overview owns the gauges and the way into History.
		for _, gone := range []string{"[F]", "[D]", "┌─ Storage"} {
			if strings.Contains(view, gone) {
				t.Fatalf("%q is still on Performance at %v:\n%s", gone, size, view)
			}
		}
		if m.width >= 80 {
			if !strings.Contains(view, "CPU  last") {
				t.Fatal(view)
			}
			for _, line := range strings.Split(view, "\n") {
				if strings.Contains(line, "CPU  last") && !strings.Contains(line, "Memory  last") {
					t.Fatal(view)
				}
			}
		}
	}
}

func TestSparseDashboardSeries(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.dashboardPage = performancePage
	press(t, m, "0")
	u := m.dashboard.data.CPU
	for i := 1; i < len(u.Values); i++ {
		u.Values[i] = math.NaN()
	}
	u.Values[0] = 10
	lines := m.dashboardSeries(dash{m: m, w: 50, rng: perfRanges[0]}, "CPU", u, 1, 10, true)
	if len(lines) != 5 || !strings.Contains(lines[2], "·") || !strings.Contains(lines[1], "insufficient samples") {
		t.Fatal(lines)
	}
}
