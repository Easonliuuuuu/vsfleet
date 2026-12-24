package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/config"
)

// siteCapture is one stored capture: VMs by vCenter, where a negative count is
// a vCenter that could not be reached.
type siteCapture struct {
	daysAgo int
	vms     map[string]int
}

func fleetModel(t *testing.T, captures []siteCapture) *Model {
	t.Helper()
	store, err := assessment.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	for _, c := range captures {
		at := dashNow.AddDate(0, 0, -c.daysAgo)
		var contexts []*config.Context
		for name := range c.vms {
			contexts = append(contexts, &config.Context{Name: name})
		}
		run, err := store.StartRun(t.Context(), "test", contexts, at)
		if err != nil {
			t.Fatal(err)
		}
		for name, n := range c.vms {
			r := assessment.ContextResult{Name: name, VCenterID: "vc-" + name, Status: "success", Collections: allKindsCollected()}
			for i := range n {
				r.VMs = append(r.VMs, scopedVM(name, r.VCenterID, name+strings.Repeat("x", i)))
			}
			if n < 0 {
				r = assessment.ContextResult{Name: name, Status: "failed", Error: "unreachable"}
			}
			if err := store.SaveContext(t.Context(), run.ID, r, at); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := store.FinishRun(t.Context(), run.ID, at); err != nil {
			t.Fatal(err)
		}
	}
	b := &perfFakeBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{AllContexts: true, Assessment: &assessment.Service{Store: store}})
	m.backend = b
	return m
}

// Totals over all vCenters say what they are made of: they neither swing
// between sites nor pass off a missing or old reading as current.
func TestFleetTrendsNamesWhatItCovers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		captures []siteCapture
		want     []string
		reject   []string
	}{
		{
			"captured one at a time",
			[]siteCapture{{6, map[string]int{"prod": 9}}, {6, map[string]int{"customer-a": 2}}, {3, map[string]int{"prod": 9}}, {3, map[string]int{"customer-a": 2}}},
			[]string{"11 → 11", "last capture 3 days ago"},
			[]string{"Not included", "Older readings", "Estate charts start"},
		},
		{
			"one unreachable, last read before the range",
			[]siteCapture{{200, map[string]int{"prod": 9, "customer-a": 2}}, {5, map[string]int{"prod": 9, "customer-a": -1}}, {0, map[string]int{"prod": 8, "customer-a": -1}}},
			[]string{"9 → 8", "last capture today", "Not included: customer-a (last 200 days ago)"},
			[]string{"✓"},
		},
		{
			"one read later and less often",
			[]siteCapture{{40, map[string]int{"prod": 9}}, {20, map[string]int{"customer-a": 2}}, {0, map[string]int{"prod": 9}}},
			[]string{"11 → 11", "Older readings: customer-a 20 days ago", "Estate charts start", "first capture of customer-a"},
			[]string{"Not included"},
		},
		{
			"a context no longer configured",
			[]siteCapture{{9, map[string]int{"prod": 9, "old-name": 9}}, {0, map[string]int{"prod": 9, "customer-a": 2}}},
			[]string{"VMs"},
			[]string{"old-name", "18", "20"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := fleetModel(t, tc.captures)
			press(t, m, "0", "H")
			for _, size := range [][2]int{{60, 60}, {120, 60}} {
				m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				lines := strings.Split(ansi.Strip(strings.Join(m.viewHistoryTrends(), "\n")), "\n")
				for _, line := range lines {
					if ansi.StringWidth(line) > size[0] {
						t.Errorf("width %d: overflow %q", size[0], line)
					}
				}
				view := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
				for _, want := range tc.want {
					if !strings.Contains(view, want) {
						t.Errorf("width %d: missing %q:\n%s", size[0], want, strings.Join(lines, "\n"))
					}
				}
				for _, reject := range tc.reject {
					if strings.Contains(view, reject) {
						t.Errorf("width %d: unexpected %q:\n%s", size[0], reject, strings.Join(lines, "\n"))
					}
				}
			}
		})
	}
}

// With nothing usable stored, the pane says what a capture needs and offers
// the key only where it works.
func TestTrendsWithoutUsableCaptures(t *testing.T) {
	t.Parallel()
	m := fleetModel(t, []siteCapture{{1, map[string]int{"prod": -1, "customer-a": -1}}})
	press(t, m, "0", "H")
	expect := func(want, reject string) {
		t.Helper()
		view := strings.Join(m.viewHistoryTrends(), "\n")
		if !strings.Contains(view, "No usable captures in 1 stored") || !strings.Contains(view, want) || strings.Contains(view, reject) {
			t.Fatalf("want %q without %q:\n%s", want, reject, view)
		}
	}
	expect("capture a complete", "press n")
	m.demo = true
	expect("Demo history is fixed", "press n")
	m.demo = false
	m.assessment.Collector = &assessment.Collector{Store: m.assessment.Store}
	expect("press n", "Demo")
}
