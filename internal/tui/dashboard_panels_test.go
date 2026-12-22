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
	at := dashNow.AddDate(0, 0, -44)
	m.insights.summary = dashboardSummary{
		findings: "partial · 0 critical · 17 warnings · 0 info", healthSource: "#24 · 07 Nov 2026", healthAt: at,
		changes: "0 VMs · 0 snapshots · 2 resources", diffSource: "#23 → #24 · 07 Nov 2026", diffAt: at,
	}
	for _, size := range [][2]int{{60, 20}, {80, 24}, {120, 34}, {160, 45}} {
		m.width, m.height = size[0], size[1]
		view := ansi.Strip(m.View())
		for _, want := range []string{"17 warnings", "2 resources", "[F] Health", "[D] "} {
			if strings.Count(view, want) != 1 {
				t.Fatalf("want one %q at %v:\n%s", want, size, view)
			}
		}
		if strings.Count(view, "44 days ago") != 2 {
			t.Fatal(view)
		}
		if m.width >= 80 {
			if !strings.Contains(view, "┌─ Storage") {
				t.Fatal(view)
			}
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

func TestAllocationPanelScale(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	m.width = 80
	lines := m.allocationPanels(assessment.CapacityHistory{Cores: 2, PhysicalMB: 512, Latest: assessment.Allocation{VCPU: 7, MissingMemory: true}})
	if !strings.Contains(lines[1], "›") || !strings.Contains(lines[1], "3.50×") || !strings.Contains(lines[2], "—") {
		t.Fatal(lines)
	}
}
