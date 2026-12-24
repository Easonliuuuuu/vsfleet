package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func pagesModel(t *testing.T) *Model {
	t.Helper()
	b := clusterHistoryFixture()
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.width, m.height = 100, 30
	return m
}

// Tab reaches every page, and the tab bar and the page names stay on screen
// on all of them.
func TestDashboardPagesTurnWithTab(t *testing.T) {
	t.Parallel()
	m := pagesModel(t)
	press(t, m, "0")
	pages := []string{"Overview", "Performance", "Trends", "Changes", "Health", "Captures", "Overview"}
	check := func(want string) {
		t.Helper()
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		if len(lines) != m.height || !strings.Contains(lines[1], "0 Dashboard") || !strings.Contains(lines[2], "["+want+"]") {
			t.Fatalf("want page %s in %d lines, got %d:\n%s", want, m.height, len(lines), m.View())
		}
		for _, name := range pages {
			if !strings.Contains(lines[2], name) {
				t.Fatalf("%s page does not name %s: %q", want, name, lines[2])
			}
		}
	}
	for i, want := range pages {
		if i > 0 {
			press(t, m, "tab")
		}
		check(want)
	}
	for i := len(pages) - 2; i >= 0; i-- {
		press(t, m, "shift+tab")
		check(pages[i])
	}

	// "0" is the way back to the Overview from the charts too.
	press(t, m, "tab", "0")
	check("Overview")

	// Performance charts one vCenter, so the all-vCenters view skips it.
	press(t, m, "a", "tab")
	if line := strings.Split(ansi.Strip(m.View()), "\n")[2]; !strings.Contains(line, "[Trends]") || strings.Contains(line, "Performance") {
		t.Fatal(line)
	}
}

// However narrow the terminal, the line names the page and the time or range
// beside it survives.
func TestDashboardPageLineFits(t *testing.T) {
	t.Parallel()
	for _, width := range []int{minTermWidth, 55, 60, 70, 80, 100, 140} {
		m := pagesModel(t)
		m.width = width
		press(t, m, "0")
		for _, page := range m.dashboardPages() {
			m.openDashboardPage(page)
			line := ansi.Strip(m.dashboardPageLine("1h · live · 20 s samples", "1h"))
			name := page.String()
			if !strings.Contains(line, "["+name) && !strings.Contains(line, "[Perf]") {
				t.Errorf("%d columns: %s is not named: %q", width, name, line)
			}
			if !strings.Contains(line, "1h") || strings.Contains(line, "…") || ansi.StringWidth(line) > width {
				t.Errorf("%d columns: %q", width, line)
			}
			if width >= 60 && !strings.Contains(line, "Captures") {
				t.Errorf("%d columns: not every page is named: %q", width, line)
			}
		}
	}
}

// The numbers, the direct page keys and "c" and "a" mean the same on every
// page of stored captures as they do on the Overview.
func TestStoredPagesShareTheDashboardKeys(t *testing.T) {
	t.Parallel()
	for _, page := range []dashboardPage{trendsPage, changesPage, healthPage, capturesPage} {
		t.Run(page.String(), func(t *testing.T) {
			m := pagesModel(t)
			open := func() {
				t.Helper()
				press(t, m, "0")
				drive(t, m, m.openDashboardPage(page))
				if m.shownPage() != page {
					t.Fatalf("opened %s", m.shownPage())
				}
			}
			open()
			press(t, m, "3")
			if m.mode != modeBrowse || m.kind != vsphere.KindHost {
				t.Fatalf("3 left mode=%v kind=%v", m.mode, m.kind)
			}
			open()
			press(t, m, "0")
			if m.mode != modeDashboard || m.shownPage() != overviewPage {
				t.Fatalf("0 left mode=%v page=%s", m.mode, m.shownPage())
			}
			for key, want := range map[string]dashboardPage{"D": changesPage, "F": healthPage, "C": capturesPage} {
				open()
				if press(t, m, key); m.shownPage() != want {
					t.Fatalf("%s opened %s", key, m.shownPage())
				}
				press(t, m, "0", "esc")
			}
			open()
			press(t, m, "c")
			if m.mode != modeContexts {
				t.Fatalf("c left mode=%v", m.mode)
			}
			press(t, m, "esc", "a")
			if !m.allScope || m.shownPage() != page {
				t.Fatalf("a left allScope=%v page=%s", m.allScope, m.shownPage())
			}
		})
	}
}

// Esc returns to the line of the Overview the page was opened from, however
// many pages were turned in between.
func TestStoredPageReturnsToTheOverviewLine(t *testing.T) {
	t.Parallel()
	m := pagesModel(t)
	press(t, m, "0")
	stops := m.stops(m.planOverview(m.current()))
	m.overview.key = trendsList.stop().key
	before := m.overviewCursor(stops)
	press(t, m, "enter")
	if m.shownPage() != trendsPage {
		t.Fatalf("→ Trends opened %s", m.shownPage())
	}
	press(t, m, "tab", "tab", "esc")
	if m.shownPage() != overviewPage || m.overviewCursor(m.stops(m.planOverview(m.current()))) != before {
		t.Fatalf("esc left page=%s key=%q", m.shownPage(), m.overview.key)
	}
}

// Changing scope on a stored page rereads it, and an answer still on its way
// for the old scope cannot fill it.
func TestStoredPagesFollowTheScope(t *testing.T) {
	t.Parallel()
	m := pagesModel(t)
	press(t, m, "0", "D")
	if m.changeDiff == nil || len(m.scopeRows()) != 0 {
		t.Fatalf("prod has no changes, got %+v", m.scopeRows())
	}
	late := m.historyDiffCommand()()

	press(t, m, "c", "up", "enter")
	if m.scopeName() != "customer-a" || m.shownPage() != changesPage {
		t.Fatalf("scope %s, page %s", m.scopeName(), m.shownPage())
	}
	m.Update(late)
	if rows := m.scopeRows(); len(rows) != 1 || rows[0].object != "cust-doomed" {
		t.Fatalf("page still answers for prod: %+v", rows)
	}
	press(t, m, "a")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "all vCenters · ") {
		t.Fatalf("page does not cover all vCenters:\n%s", view)
	}

	// Looking at the list of vCenters is not a change of scope.
	press(t, m, "i", "c", "esc")
	if m.impactFilter == impactAll {
		t.Fatal("opening and closing Contexts reread the page")
	}
}

// The inventory filter waits outside, and a page's own filter does not follow
// the operator back to the table.
func TestStoredPagesKeepTheTableFilter(t *testing.T) {
	t.Parallel()
	m := pagesModel(t)
	press(t, m, "/")
	typeText(t, m, "app")
	press(t, m, "enter", "H")
	if m.filter.Value() != "" {
		t.Fatalf("Changes opened filtered by %q", m.filter.Value())
	}
	press(t, m, "/")
	typeText(t, m, "doomed")
	press(t, m, "enter", "esc")
	if m.mode != modeChanges || m.filter.Value() != "" {
		t.Fatalf("esc left mode=%v filter=%q, want the filter cleared first", m.mode, m.filter.Value())
	}
	press(t, m, "/")
	typeText(t, m, "doomed")
	press(t, m, "enter", "1")
	if m.mode != modeBrowse || m.filter.Value() != "app" {
		t.Fatalf("1 left mode=%v filter=%q", m.mode, m.filter.Value())
	}
}
