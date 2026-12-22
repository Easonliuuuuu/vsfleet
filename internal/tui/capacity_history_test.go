package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
)

func TestCapacityHistoryNavigation(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.dashboardPage = performancePage
	press(t, m, "0", ">", "tab")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "[30d]") || !strings.Contains(view, "none in range · latest ") || !strings.Contains(view, "> longer range") {
		t.Fatal(view)
	}
	press(t, m, ">")
	old := m.capacityHistory.generation
	press(t, m, ">")
	m.Update(capacityHistoryMsg{generation: old})
	if view := ansi.Strip(m.View()); !strings.Contains(view, "1 → 1") || !strings.Contains(view, "2 runs") {
		t.Fatal(view)
	}
	press(t, m, "a", "up", "enter")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "2 → 1") || m.capacityHistory.name != "customer-a" {
		t.Fatal(view)
	}
	press(t, m, "shift+tab")
	if !strings.Contains(m.View(), "24h") || len(b.reads) != 3 {
		t.Fatal(b.reads, m.View())
	}
}

func TestCapacityHistoryCoverage(t *testing.T) {
	t.Parallel()
	b := &perfFakeBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.dashboardPage = capacityPageID
	m.mode = modeDashboard
	pending := m.ensureCapacityHistory(false)
	press(t, m, "esc")
	m.Update(pending())
	if m.capacityHistory.name != "" || m.capacityHistory.cancel != nil {
		t.Fatal("closed view accepted late read")
	}
	m.mode = modeDashboard
	m.capacityHistory.name = "prod"
	h := &m.capacityHistory.data
	h.Skipped = 1
	h.Samples = []assessment.CapacitySample{{At: dashNow.AddDate(0, 0, -7)}, {At: dashNow.AddDate(0, 0, -3)}, {At: dashNow, Stale: 5}}
	fill := dashNow.AddDate(0, 0, 5)
	days := 5.0
	h.Datastores = []assessment.DatastoreCapacity{{Object: assessment.Object{Name: "rapid"}, Projection: &assessment.CapacityProjection{CrossesAt: &fill, DaysRemaining: &days, Confidence: assessment.ProjectionLow}}}
	// Captures stopped while the clock moved on: the fill date is behind us.
	passed := dashNow.AddDate(0, 0, -1)
	h.Datastores = append(h.Datastores, assessment.DatastoreCapacity{Object: assessment.Object{Name: "overdue"}, Projection: &assessment.CapacityProjection{CrossesAt: &passed, DaysRemaining: &days, Confidence: assessment.ProjectionProjected}})
	for _, size := range [][2]int{{40, 10}, {60, 20}, {80, 24}, {140, 40}} {
		m.width, m.height = size[0], size[1]
		m.capacityHistory.offset = 0
		view := ansi.Strip(m.View())
		if size[0] >= 80 {
			for _, want := range []string{"1 skipped", "full within 30 days", "1 datastore forecast full by now", "date passed", "Stale snapshots rose", "▲ rapid", "low"} {
				if !strings.Contains(view, want) {
					t.Fatalf("missing %q: %s", want, view)
				}
			}
		}
		for range 25 {
			press(t, m, "down")
		}
		view = ansi.Strip(m.View())
		if !strings.Contains(view, "rapid") || len(strings.Split(view, "\n")) != m.height {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > m.width {
				t.Fatal(line)
			}
		}
	}
}

func TestAuditNavigationAndMissingData(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.dashboardPage = capacityPageID
	press(t, m, "0", "enter")
	view := func() string { return ansi.Strip(m.View()) }
	if v := view(); !strings.Contains(v, "none in range") || strings.Contains(v, "Resource audit") || strings.Contains(v, "enter audit") {
		t.Fatal("opened an audit of an empty range:", v)
	}
	press(t, m, ">", ">", "enter")
	if v := view(); !strings.Contains(v, "Resource audit") || !strings.Contains(v, "Physical host data incomplete") || strings.Contains(v, "×") {
		t.Fatal(v)
	}
	press(t, m, "esc")
	if v := view(); strings.Contains(v, "Resource audit") || !strings.Contains(v, "[1y]") {
		t.Fatal(v)
	}
	press(t, m, "enter", "a")
	if m.capacityHistory.auditing || len(m.capacityHistory.audit.Allocations) > 0 {
		t.Fatal("scope retained audit")
	}
	if got := auditRatio(8, 4, false, auditMemory); got != "8M / 4M   2.00×" {
		t.Fatal(got)
	}
	if got := auditRatio(8, 4, true, auditMemory); got != "—" {
		t.Fatal(got)
	}
}
