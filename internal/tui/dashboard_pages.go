package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type dashboardPage int

// The Dashboard's pages, in the order Tab turns them.
const (
	overviewPage dashboardPage = iota
	performancePage
	trendsPage
	changesPage
	healthPage
	capturesPage
)

func (p dashboardPage) String() string {
	return [...]string{"Overview", "Performance", "Trends", "Changes", "Health", "Captures"}[p]
}

// pane is the History pane that draws a page of stored captures. The other
// pages read the live inventory and have none.
func (p dashboardPage) pane() (int, bool) {
	switch p {
	case trendsPage:
		return historyPaneTrends, true
	case changesPage:
		return historyPaneChanges, true
	case healthPage:
		return historyPaneHealth, true
	case capturesPage:
		return historyPaneRuns, true
	}
	return 0, false
}

// dashboardPages is what Tab turns through here. Performance charts one
// vCenter, so the all-vCenters view goes without it.
func (m *Model) dashboardPages() []dashboardPage {
	pages := []dashboardPage{overviewPage}
	if _, ok := m.backend.(hostHistoryBackend); ok && !m.allScope {
		pages = append(pages, performancePage)
	}
	if m.hasDashboardHistory() || m.mode == modeChanges {
		pages = append(pages, trendsPage, changesPage, healthPage, capturesPage)
	}
	return pages
}

// shownPage is the page on screen.
func (m *Model) shownPage() dashboardPage {
	if m.mode == modeChanges {
		for p := trendsPage; p <= capturesPage; p++ {
			if pane, _ := p.pane(); pane == m.historyPane {
				return p
			}
		}
	}
	if m.dashboardCharts() {
		return performancePage
	}
	return overviewPage
}

func (m *Model) cycleDashboardPage(delta int) tea.Cmd {
	pages := m.dashboardPages()
	at := 0
	for i, p := range pages {
		if p == m.shownPage() {
			at = i
		}
	}
	return m.openDashboardPage(pages[(at+delta+len(pages))%len(pages)])
}

// openDashboardPage shows a page from any screen. Esc on a page of stored
// captures goes back to the screen it was first opened from.
func (m *Model) openDashboardPage(p dashboardPage) tea.Cmd {
	pane, stored := p.pane()
	if !stored {
		if m.mode == modeChanges {
			m.exitHistory()
		}
		m.mode = modeDashboard
		m.dashboardPage = p
		m.overview.listed = false
		return nil
	}
	var cmd tea.Cmd
	if m.mode != modeChanges {
		cmd = m.enterChanges()
	}
	m.switchHistoryPane(pane)
	return cmd
}

// storedPageFor is the page a direct key opens, the same on every page.
func (m *Model) storedPageFor(msg tea.KeyMsg) (dashboardPage, bool) {
	k := m.keys
	switch {
	case key.Matches(msg, k.Captures):
		return capturesPage, true
	case key.Matches(msg, k.Findings):
		return healthPage, true
	case key.Matches(msg, k.Changes), key.Matches(msg, k.History):
		return changesPage, true
	}
	return 0, false
}

// handleStoredPageKey answers, on a page of stored captures, the keys that
// mean the same on every Dashboard page: the tab bar's numbers, Tab, the
// direct page keys and the scope keys.
func (m *Model) handleStoredPageKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k := m.keys
	if p, ok := m.storedPageFor(msg); ok && p != m.shownPage() {
		return m.openDashboardPage(p), true
	}
	switch {
	case key.Matches(msg, k.NextPane):
		return m.cycleDashboardPage(1), true
	case key.Matches(msg, k.PrevPane):
		return m.cycleDashboardPage(-1), true
	case key.Matches(msg, k.Dashboard):
		return m.openDashboardPage(overviewPage), true
	case key.Matches(msg, k.Kind):
		m.exitHistory()
		m.mode = modeBrowse
		m.selectKindByNumber(msg.String())
		return nil, true
	case key.Matches(msg, k.Contexts):
		m.openContexts()
		return nil, true
	case key.Matches(msg, k.AllScope):
		m.ctxCursor = m.selected
		return tea.Batch(m.handleBrowseKey(msg), m.refreshHistoryScope()), true
	}
	return nil, false
}

// historyScopeKey identifies what the stored pages were read for: the
// vCenters in scope, and the configured ones all-vCenters Trends adds up.
func (m *Model) historyScopeKey() string {
	names := make([]string, 0, len(m.states))
	for _, st := range m.states {
		names = append(names, st.cc.Name)
	}
	return strings.Join(m.historyScope(), "\x00") + "\x01" + strings.Join(names, "\x00")
}

// refreshHistoryScope rereads the stored pages when the scope changed under
// them, and does nothing on any other screen.
func (m *Model) refreshHistoryScope() tea.Cmd {
	if m.mode != modeChanges || m.historyScopeKey() == m.historyLoadedFor {
		return nil
	}
	return m.loadHistory()
}

// dashboardPageLine is the line under the tab bar: the page names on the left
// and, on the right, the longest of rights that fits. The names give way
// before the last of rights does, so a list ending in "" can be left out; the
// Tab hint comes before that kind of reading and after any other.
func (m *Model) dashboardPageLine(rights ...string) string {
	t := m.theme
	pages, shown := m.dashboardPages(), m.shownPage()
	need := 0
	if len(rights) > 0 {
		if need = ansi.StringWidth(rights[len(rights)-1]); need > 0 {
			need += 2
		}
	}
	lead := strings.Repeat(" ", tabIndent) + t.rule.Render("└─ ")
	names := func(short bool) string {
		out := lead
		for i, p := range pages {
			name := p.String()
			if short && p == performancePage {
				name = "Perf"
			}
			if p == shown {
				out += t.title.Render("[" + name + "]")
			} else {
				name = " " + name
				if i < len(pages)-1 {
					name += " "
				}
				out += t.dim.Render(name)
			}
		}
		return out
	}
	left := names(false)
	if ansi.StringWidth(left)+need > m.width {
		left = names(true)
	}
	if ansi.StringWidth(left)+need > m.width {
		at := 0
		for i, p := range pages {
			if p == shown {
				at = i + 1
			}
		}
		left = lead + t.title.Render("["+shown.String()+"]") + t.dim.Render(fmt.Sprintf(" %d of %d", at, len(pages)))
	}
	const hint = "  ⇥ Tab"
	hinted := left + t.accent.Render(hint)
	fits := func(left, right string) bool {
		return ansi.StringWidth(left)+ansi.StringWidth(right)+2 <= m.width
	}
	right := ""
	for _, r := range rights {
		if right = r; fits(left, r) && (need > 0 || r == "" || fits(hinted, r)) {
			break
		}
	}
	if len(pages) > 1 && fits(hinted, right) {
		left = hinted
	}
	return joinEnds(left, right, m.width)
}
