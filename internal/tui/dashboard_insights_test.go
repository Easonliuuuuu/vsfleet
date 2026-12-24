package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestDashboardInsightsNavigation(t *testing.T) {
	t.Parallel()
	b := clusterHistoryFixture()
	b.groups = append(b.groups, vsphere.GroupHistory{ComputeGroup: vsphere.ComputeGroup{Name: "solo", Standalone: true}})
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.width, m.height = 80, 24
	m.dashboardPage = performancePage
	press(t, m, "0", "down")
	gen := m.insights.generation
	press(t, m, ">")
	if m.insights.generation != gen {
		t.Fatal("range change reloaded stored captures")
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"[Performance]", "24h", "[4] Clusters"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in %s", want, view)
		}
	}
	press(t, m, "C")
	if m.historyPane != historyPaneRuns || !strings.Contains(ansi.Strip(m.View()), "all vCenters, newest first") {
		t.Fatal(m.View())
	}
	press(t, m, "esc", "F")
	if m.mode != modeChanges || m.historyPane != historyPaneHealth || m.historyHealth == nil || m.historyHealth.RunID != 2 {
		t.Fatal(m.View())
	}
	press(t, m, "esc", "D")
	if m.mode != modeChanges || m.historyPane != historyPaneChanges || m.baseRun != 1 || m.targetRun != 2 || len(m.scopeRows()) != 0 {
		t.Fatal(m.View())
	}
	press(t, m, "esc")
	if got := ansi.Strip(m.View()); got != view {
		t.Fatal("dashboard changed on return", got)
	}
	press(t, m, "a")
	if strings.Contains(m.View(), "[F] Health findings") {
		t.Fatal("fleet showed single-site findings")
	}
	press(t, m, "up", "enter")
	if !strings.Contains(ansi.Strip(m.View()), "1 VM ") || !strings.HasPrefix(m.insights.summary.changes, "1 VM ·") || m.insights.name != "customer-a" {
		t.Fatal(m.View())
	}
	press(t, m, "D")
	if rows := m.scopeRows(); len(rows) != 1 || rows[0].object != "cust-doomed" {
		t.Fatal(rows)
	}
}

func TestDashboardInsightsMissingEvidence(t *testing.T) {
	t.Parallel()
	store, err := assessment.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := &assessment.Service{Store: store}
	ctx := t.Context()
	empty := readDashboardSummary(ctx, svc, "prod")
	if empty.findings != "No stored capture" || empty.changes != "Need two comparable captures" {
		t.Fatal(empty)
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, status := range []string{"success", "failed"} {
		at = at.Add(time.Hour)
		run, err := store.StartRun(ctx, "test", []*config.Context{{Name: "prod", Endpoint: "https://prod"}}, at)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SaveContext(ctx, run.ID, assessment.ContextResult{Name: "prod", VCenterID: "vc-prod", Status: status, Collections: allKindsCollected()}, at); err != nil {
			t.Fatal(err)
		}
		if _, err := store.FinishRun(ctx, run.ID, at); err != nil {
			t.Fatal(err)
		}
		summary := readDashboardSummary(ctx, svc, "prod")
		if summary.changes != empty.changes || summary.healthSource == "" {
			t.Fatal(summary)
		}
		if i == 1 && summary.findings != "Collection incomplete" {
			t.Fatal(summary)
		}
	}
}

func TestDashboardInsightsIgnoreLateResult(t *testing.T) {
	t.Parallel()
	b := clusterHistoryFixture()
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.mode = modeDashboard
	pending := m.ensureDashboardInsights(false)
	if pending == nil {
		t.Fatal("missing read")
	}
	old := pending()
	press(t, m, "a", "up", "enter")
	m.Update(old)
	if m.insights.name != "customer-a" || !strings.Contains(m.insights.summary.changes, "1 VM ·") {
		t.Fatal(m.insights)
	}
}

func TestDashboardSharedNavigation(t *testing.T) {
	t.Parallel()
	b := clusterHistoryFixture()
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.width, m.height = 100, 30
	m.dashboardPage = performancePage
	press(t, m, "0")
	for i, page := range []string{"[Performance]", "[Overview]"} {
		view := strings.Split(ansi.Strip(m.View()), "\n")
		if strings.Index(view[1], "0 Dashboard") != strings.Index(view[2], "└─") || !strings.Contains(view[2], page) || !strings.Contains(view[2], "Tab") {
			t.Fatal(m.View())
		}
		for _, dest := range []struct{ key, title string }{{"F", "Health"}, {"D", "Changes"}} {
			press(t, m, dest.key)
			names := strings.Split(ansi.Strip(m.View()), "\n")[2]
			if !strings.Contains(names, "["+dest.title+"]") {
				t.Fatal(names)
			}
			press(t, m, "esc")
			if !strings.Contains(m.View(), page) {
				t.Fatal(m.View())
			}
		}
		if i == 0 {
			press(t, m, "shift+tab")
		}
	}
}
