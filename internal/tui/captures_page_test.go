package tui

import (
	"context"
	"strings"
	"testing"
)

// capturesModel is the Captures page over three old captures: prod and
// edge-vc were read by all of them and dr by none. prod and
// customer-a are configured, so edge-vc is a vCenter only the store knows.
func capturesModel(t *testing.T, opts Options, width, height int) *Model {
	t.Helper()
	m := partialEstateModel(t, opts, width, height)
	press(t, m, "C")
	if m.shownPage() != capturesPage {
		t.Fatalf("C opened %v", m.shownPage())
	}
	return m
}

func storedRunIDs(t *testing.T, m *Model) []int64 {
	t.Helper()
	runs, err := m.assessment.Store.Runs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, len(runs))
	for _, r := range runs {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestCapturesPageShowsEachVCentersLastSuccess(t *testing.T) {
	t.Parallel()
	view := viewText(capturesModel(t, Options{AllContexts: true}, 120, 36))
	row := func(name string) string {
		for _, line := range strings.Split(view, "\n") {
			if strings.HasPrefix(line, "  "+name+" ") {
				return line
			}
		}
		t.Fatalf("no row for %s:\n%s", name, view)
		return ""
	}
	for name, want := range map[string][]string{
		"prod":       {"2026-01-01", "ago)", " 3"},
		"customer-a": {"never", " 0", "! no captures"},
		"edge-vc":    {" 3", "not in your config"},
	} {
		for _, w := range want {
			if got := row(name); !strings.Contains(got, w) {
				t.Errorf("%s row is %q, want %q in it", name, got, w)
			}
		}
	}
	if strings.Contains(view, "\n  dr ") {
		t.Errorf("a vCenter with no captures and no configuration has a row:\n%s", view)
	}
	if strings.Index(view, "\n  customer-a ") > strings.Index(view, "\n  prod ") {
		t.Errorf("a vCenter without captures is not listed first:\n%s", view)
	}
}

// TestCapturesPageKeepsTheListOnShortTerminals checks that the vCenters give
// way to the list and the selected run, not the other way round.
func TestCapturesPageKeepsTheListOnShortTerminals(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{60, 20}, {80, 24}, {100, 20}} {
		m := capturesModel(t, Options{AllContexts: true}, size[0], size[1])
		view := viewText(m)
		for _, want := range []string{"customer-a never", "#1 ", "#3 ", "STATUS "} {
			if !strings.Contains(view, want) {
				t.Errorf("%v lacks %q:\n%s", size, want, view)
			}
		}
		if n := strings.Count(view, "\n") + 1; n != size[1] {
			t.Errorf("%v draws %d lines", size, n)
		}
	}
}

func TestCaptureCleanup(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		demo bool
		keys []string
		left int
	}{
		{"the preview deletes nothing", false, []string{"x"}, 3},
		{"esc cancels", false, []string{"x", "esc"}, 3},
		{"n cancels", false, []string{"x", "n"}, 3},
		{"enter is not a confirmation", false, []string{"x", "enter"}, 3},
		{"y deletes what is listed", false, []string{"x", "y"}, 1},
		{"y without a preview does nothing", false, []string{"y"}, 3},
		{"the demo refuses", true, []string{"x", "y"}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := capturesModel(t, Options{AllContexts: true, Demo: tc.demo}, 100, 30)
			press(t, m, tc.keys...)
			if got := storedRunIDs(t, m); len(got) != tc.left || got[0] != 3 {
				t.Fatalf("captures left are %v, want %d with the newest among them (status %q)", got, tc.left, m.message)
			}
			if tc.left == 1 && (m.shownPage() != capturesPage || m.mode != modeChanges || len(m.runs) != 1 || !strings.Contains(m.message, "removed 2 captures")) {
				t.Fatalf("after deleting: mode %v, %d runs listed, status %q", m.mode, len(m.runs), m.message)
			}
		})
	}
}

func TestCaptureCleanupPreviewSaysWhatStaysAndWhy(t *testing.T) {
	t.Parallel()
	for _, width := range []int{60, 100} {
		m := capturesModel(t, Options{AllContexts: true}, width, 24)
		label := "keep-me"
		if _, err := m.assessment.Store.UpdateRunFields(context.Background(), "3", &label, nil, nil); err != nil {
			t.Fatal(err)
		}
		press(t, m, "x")
		view := viewText(m)
		for _, want := range []string{"90 days", "would delete 2 captures", "REMOVE", "KEEP, THOUGH OLDER", "newest readings for edge-vc, prod  k", "y delete these"} {
			if !strings.Contains(view, want) {
				t.Errorf("width %d lacks %q:\n%s", width, want, view)
			}
		}
	}
}

// TestCaptureCleanupIgnoresAnEarlierAgesPlan checks that a slow plan for the
// age before cannot replace the one on screen, which y would then delete.
func TestCaptureCleanupIgnoresAnEarlierAgesPlan(t *testing.T) {
	t.Parallel()
	m := capturesModel(t, Options{AllContexts: true}, 100, 30)
	slow := m.openCaptureCleanup()
	press(t, m, ">")
	want := m.captures.cleanup.plan
	m.Update(slow())
	if m.captures.cleanup.plan != want || want == nil {
		t.Fatal("a plan for another age replaced the one on screen")
	}
}

// TestCaptureCleanupReportsAFailure checks that a refused delete keeps the
// captures and says why, here because another process holds the writer lease.
func TestCaptureCleanupReportsAFailure(t *testing.T) {
	t.Parallel()
	m := capturesModel(t, Options{AllContexts: true}, 100, 30)
	press(t, m, "x")
	if _, err := m.assessment.Store.AcquireCaptureLease(context.Background(), m.now()); err != nil {
		t.Fatal(err)
	}
	press(t, m, "y")
	if view := viewText(m); !strings.Contains(view, "cleanup failed: ") || len(storedRunIDs(t, m)) != 3 {
		t.Fatalf("captures left %v:\n%s", storedRunIDs(t, m), view)
	}
	press(t, m, "y")
	if len(storedRunIDs(t, m)) != 3 {
		t.Fatal("y deleted without a preview on screen")
	}
}
