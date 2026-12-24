package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/config"
)

// Trends keeps its range across History visits, says where the evidence is
// when the range has none, and opens the audit for the same range.
func TestTrendsRangeAndAudit(t *testing.T) {
	t.Parallel()
	b := &perfFakeBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	view := func() string { return ansi.Strip(m.View()) }
	expect := func(step string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(view(), want) {
				t.Fatalf("%s: missing %q:\n%s", step, want, view())
			}
		}
	}
	press(t, m, "0", "tab")
	expect("default", "[90d]", "No usable captures in this range", "Latest 1 Jan 2026", "> longer range")
	press(t, m, "enter")
	if m.trends.audit.open {
		t.Fatal("opened an audit of an empty range")
	}
	// Changes lists the same captures whatever range Trends is on.
	press(t, m, "tab")
	expect("changes", "1 VMs in #2")
	press(t, m, "shift+tab")
	press(t, m, ">")
	expect("year", "[1y]", "2 complete runs", "last capture ", "ALLOCATED / PHYSICAL", "→ Resource audit", "enter audit")
	press(t, m, "enter")
	expect("audit", "Trends / Resource audit", "prod · 2 runs", "Physical host data incomplete", "CLUSTER CHANGE", "esc trends")
	m.width = 40
	expect("narrow audit", "Trends / Resource audit", "[1y]")
	m.width = 140
	press(t, m, "<")
	expect("audit follows the range", "Trends / Resource audit", "[90d]", "No usable captures")
	press(t, m, ">", "esc")
	expect("back", "[1y]", "ESTATE OVER TIME")

	// A read that lands after the audit closed must not reopen or fill it.
	press(t, m, "enter")
	late := resourceAuditMsg{generation: m.trends.audit.generation, data: m.trends.audit.data}
	press(t, m, "tab")
	m.Update(late)
	if m.trends.audit.open || len(m.trends.audit.data.Allocations) > 0 {
		t.Fatal("closed audit accepted a late read")
	}
	press(t, m, "esc", "tab")
	expect("range survives leaving", "[1y]")

	press(t, m, "esc", "a", "tab")
	expect("all vCenters", "all vCenters", "2 complete runs")
	if strings.Contains(view(), "Resource audit") || strings.Contains(view(), "enter audit") {
		t.Fatal("offered one vCenter's audit for all of them")
	}
}

// Forecasts age with the clock: a passed date is called that, a reading of a
// full datastore stays a fact, and low confidence is marked.
func TestTrendsFillDates(t *testing.T) {
	t.Parallel()
	b := &perfFakeBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	run := assessment.Run{StartedAt: dashNow.AddDate(0, 0, -20)}
	m.historyChurn = &assessment.ChurnTrend{Points: []assessment.ChurnPoint{{Run: run}}}
	m.historySnapshots = &assessment.SnapshotTrend{}
	store := func(name string, in int, remaining float64, c assessment.ProjectionConfidence) assessment.DatastoreCapacity {
		at, growth := dashNow.AddDate(0, 0, in), 1e12
		return assessment.DatastoreCapacity{Object: assessment.Object{Name: name}, UsedGrowthBytes: &growth, SpanDays: 14,
			Projection: &assessment.CapacityProjection{CrossesAt: &at, DaysRemaining: &remaining, Confidence: c}}
	}
	m.historyCapacityReport = &assessment.CapacityReport{Datastores: []assessment.DatastoreCapacity{
		store("soon", 5, 25, assessment.ProjectionLow),
		store("overdue", -1, 19, assessment.ProjectionProjected),
		store("brimming", -20, 0, assessment.ProjectionProjected),
		store("later", 200, 220, assessment.ProjectionProjected),
	}}
	for _, w := range []int{40, 60, 80, 140} {
		m.width, m.height = w, 60
		view := ansi.Strip(strings.Join(m.viewHistoryTrends(), "\n"))
		for _, want := range []string{"soon fills in ~5 days", "~11 Sep 2026", "overdue was due to fill 5 Sep", "date passed", "brimming is full", "25 Mar 2027", "~ low confidence", "last capture 20 days ago"} {
			if !strings.Contains(view, want) {
				t.Errorf("width %d: missing %q:\n%s", w, want, view)
			}
		}
		if strings.Contains(view, "later fills") {
			t.Errorf("width %d: a distant date needs no attention", w)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > w {
				t.Errorf("width %d: overflow %q", w, line)
			}
		}
	}
}

// Comparing captures reads every VM in each, so a long range compares only
// the newest and says so, while the counts still cover all of it.
func TestTrendsBoundsComparedRuns(t *testing.T) {
	t.Parallel()
	store := dailyStore(t, churnRuns+5)
	b := &perfFakeBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: store}})
	m.backend = b
	m.width, m.height = 120, 60
	press(t, m, "0", "tab")
	if n := len(m.historyChurn.Points); n != churnRuns {
		t.Fatalf("compared %d runs, want %d", n, churnRuns)
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"35 complete runs", "last 30"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q:\n%s", want, view)
		}
	}
}

// dailyStore holds one complete capture of prod a day, up to dashNow.
func dailyStore(t *testing.T, days int) *assessment.Store {
	t.Helper()
	store, err := assessment.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	for i := range days {
		when := dashNow.AddDate(0, 0, i-days+1)
		run, err := store.StartRun(t.Context(), "test", []*config.Context{{Name: "prod"}}, when)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SaveContext(t.Context(), run.ID, assessment.ContextResult{Name: "prod", VCenterID: "vc-prod", Status: "success",
			VMs: []assessment.Observation{scopedVM("prod", "vc-prod", "billing")}, Collections: allKindsCollected()}, when); err != nil {
			t.Fatal(err)
		}
		if _, err := store.FinishRun(t.Context(), run.ID, when); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func TestAuditRatio(t *testing.T) {
	t.Parallel()
	if got := auditRatio(8, 4, false, auditMemory); got != "8M / 4M   2.00×" {
		t.Fatal(got)
	}
	if got := auditRatio(8, 4, true, auditMemory); got != "—" {
		t.Fatal(got)
	}
}
