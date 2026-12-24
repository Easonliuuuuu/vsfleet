package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/config"
)

func TestPartialTrendsExplainsStoredCoverage(t *testing.T) {
	t.Parallel()
	store, err := assessment.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	ctx := context.Background()
	when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		run, err := store.StartRun(ctx, "synthetic", []*config.Context{{Name: "prod"}, {Name: "dr-site"}}, when)
		if err != nil {
			t.Fatal(err)
		}
		err = store.SaveContext(ctx, run.ID, assessment.ContextResult{Name: "prod", VCenterID: "vc-prod", Status: "success", VMs: []assessment.Observation{scopedVM("prod", "vc-prod", "billing")}, Collections: allKindsCollected()}, when)
		if err != nil {
			t.Fatal(err)
		}
		err = store.SaveContext(ctx, run.ID, assessment.ContextResult{Name: "dr-site", Status: "error", Error: "synthetic unreachable site"}, when)
		if err != nil {
			t.Fatal(err)
		}
		finished, err := store.FinishRun(ctx, run.ID, when)
		if err != nil || finished.Status != assessment.RunPartial {
			t.Fatalf("run not partial: %+v %v", finished, err)
		}
		when = when.Add(time.Hour)
	}
	service := &assessment.Service{Store: store}
	for _, all := range []bool{false, true} {
		m := newTestModel(t, twoHealthy(), Options{Current: "prod", AllContexts: all, Assessment: service})
		m.trends.index = len(trendRanges) - 1
		press(t, m, "H")
		m.historyPane = historyPaneHealth
		healthView := ansi.Strip(strings.Join(m.viewHistoryHealth(), "\n"))
		if m.historyHealth == nil || strings.Contains(healthView, "not collected: dr-site") != all {
			t.Fatalf("all=%v unexpected Health coverage:\n%s", all, healthView)
		}
		m.historyPane = historyPaneTrends
		for _, width := range []int{60, 80, 100, 140} {
			m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
			view := ansi.Strip(strings.Join(m.viewHistoryTrends(), "\n"))
			if want := "5 usable runs, 5 partial"; !strings.Contains(view, want) {
				t.Fatalf("all=%v width=%d missing %q:\n%s", all, width, want, view)
			}
			if strings.Contains(view, "dr-site") {
				t.Fatal("peer leaked into Trends")
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) > width {
					t.Fatalf("overflow: %q", line)
				}
			}
		}
	}
	if lines := readScopedTrends(ctx, service, "never-recorded", time.Time{}, time.Now()).emptyExplanation; len(lines) != 0 {
		t.Fatalf("unrelated partial runs explained an unknown scope: %v", lines)
	}
}

func TestScopedTrendGapsAndRefresh(t *testing.T) {
	t.Parallel()
	store, err := assessment.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	ctx := context.Background()
	service := &assessment.Service{Store: store}
	for i, site := range []string{"old", "vc-prod", "vc-prod", "vc-prod", "vc-prod"} {
		when := time.Unix(int64(i+1)*86400, 0)
		run, err := store.StartRun(ctx, "synthetic", []*config.Context{{Name: "prod"}}, when)
		if err != nil {
			t.Fatal(err)
		}
		result := assessment.ContextResult{Name: "prod", VCenterID: site, Status: "success", VMs: []assessment.Observation{scopedVM("prod", site, "billing")}, Collections: allKindsCollected()}
		if i == 2 {
			result.Collections[3].Status = "failed"
		}
		if i == 4 {
			result = assessment.ContextResult{Name: "prod", Status: "failed"}
		}
		if err := store.SaveContext(ctx, run.ID, result, when); err != nil {
			t.Fatal(err)
		}
		if _, err := store.FinishRun(ctx, run.ID, when); err != nil {
			t.Fatal(err)
		}
	}
	m := newTestModel(t, twoHealthy(), Options{Current: "prod", Assessment: service})
	m.trends.index = len(trendRanges) - 1
	press(t, m, "H")
	points := m.historyChurn.Points
	if len(points) != 2 || points[0].Run.ID != 2 || points[1].Run.ID != 4 || points[1].Vanished != 0 || points[1].VMCount != 1 {
		t.Fatalf("bad observations: %+v", points)
	}
	view := ansi.Strip(strings.Join(m.viewHistoryTrends(), "\n"))
	if !strings.Contains(view, "Local gaps skipped: 3") || !strings.Contains(view, "Current risk unknown") || strings.Contains(view, "No datastore fills") {
		t.Fatal(view)
	}
	old := m.loadHistoryTrendsCmd()
	current := m.loadHistoryTrendsCmd()
	drive(t, m, old)
	if m.historyChurn != nil {
		t.Fatal("stale response restored old trends")
	}
	drive(t, m, current)
	if m.historyChurn == nil {
		t.Fatal("current response dropped")
	}
}

func TestHistoryFillDateMeansZeroFreeSpace(t *testing.T) {
	t.Parallel()
	service := &assessment.Service{Store: twoContextStore(t)}
	result := readScopedTrends(t.Context(), service, "prod", time.Time{}, time.Now())
	if result.err != nil || len(result.churn.Points) != 2 {
		t.Fatalf("missing history: %v", result.err)
	}
	if got := result.capacityReport.Thresholds; got != (assessment.CapacityThresholds{}) {
		t.Fatalf("fill date targets a nonzero free-space reserve: %+v", got)
	}
}
