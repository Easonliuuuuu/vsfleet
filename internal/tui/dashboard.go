package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// Each fraction uses the same set of objects on both sides. A host with
// missing CPU capacity can still contribute a valid memory reading.
type capacitySample struct {
	used, total    int64
	included, seen int
}

func (s *capacitySample) add(used, total int64, available bool) {
	s.seen++
	if !available || total <= 0 || used < 0 || used > total {
		return
	}
	s.used += used
	s.total += total
	s.included++
}

func (s capacitySample) percent() string {
	if s.total == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(s.used)/float64(s.total))
}

type dashboardCapacity struct{ cpu, memory, storage capacitySample }

// Read inventory objects once, including standalone hosts. A datastore
// mounted on several hosts contributes only its own inventory entry.
func capacityForDashboard(st *contextState) dashboardCapacity {
	var c dashboardCapacity
	if st.inv == nil {
		return c
	}
	if st.kind(vsphere.KindHost).loaded {
		for i := range st.inv.Hosts {
			h := &st.inv.Hosts[i]
			ok := h.ConnectionState == "connected" && h.PowerState != "poweredOff"
			c.cpu.add(h.CPUUsageMHz, h.TotalCPU(), ok)
			c.memory.add(h.MemoryUsageMB, h.MemoryMB, ok)
		}
	}
	if st.kind(vsphere.KindDatastore).loaded {
		for i := range st.inv.Datastores {
			d := &st.inv.Datastores[i]
			c.storage.add(d.CapacityBytes-d.FreeBytes, d.CapacityBytes, d.Accessible)
		}
	}
	return c
}

// An empty status means the inventory is current. Each view supplies its
// own timestamp for that case.
func dashboardStatus(st *contextState) string {
	switch {
	case st.inv == nil && st.loading:
		return "loading"
	case st.inv == nil && st.err != nil:
		return "unavailable"
	case st.inv == nil:
		return "not loaded"
	case st.loggedOut:
		return "cached · logged out"
	case st.err != nil || st.hasKindErrors():
		return "stale or incomplete"
	case st.loading:
		return "refreshing"
	default:
		return ""
	}
}

// Keep the page switch directly under its parent, on every page.
func (m *Model) dashboardTabs() string {
	t := m.theme
	out := strings.Repeat(" ", tabIndent) + t.rule.Render("└─ ")
	names := map[dashboardPage]string{overviewPage: "Overview", performancePage: "Performance"}
	if m.width < 55 {
		names[performancePage] = "Perf"
	}
	for i, p := range m.dashboardPages() {
		if i > 0 {
			out += " "
		}
		if p == m.dashboardPage {
			out += t.title.Render("[" + names[p] + "]")
		} else {
			out += t.dim.Render(" " + names[p] + " ")
		}
	}
	hint := "  ⇥ Tab"
	if m.width < 50 || len(m.dashboardPages()) == 1 {
		// The chart range beside the tabs matters more than the hint, which
		// the help also gives.
		hint = ""
	}
	return out + t.accent.Render(hint)
}

// pageHint puts Tab before the other hints when there is a page to turn to.
func (m *Model) pageHint(hints []key.Binding) []key.Binding {
	if len(m.dashboardPages()) == 1 {
		return hints
	}
	return append([]key.Binding{described(m.keys.NextPane, "tab", "page")}, hints...)
}

func (m *Model) viewDashboard() []string {
	t := m.theme
	if len(m.states) == 0 {
		return []string{t.dim.Render("No vCenters configured · c contexts")}
	}
	if m.allScope {
		return m.dashboardFleet()
	}
	st := m.current()
	if m.dashboardCharts() {
		return m.dashboardPerformance(st, nil)
	}
	return m.viewOverview(st)
}

func (m *Model) dashboardFleet() []string {
	t := m.theme
	_, alarms := m.backend.(alarmBackend)
	alarms = alarms && m.width >= 70
	nameWidth := clamp(m.width-50, 10, 36)
	if alarms {
		nameWidth = clamp(m.width-64, 10, 36)
	}
	format := func(name, red, yellow, cpu, mem, ds, status string) string {
		if alarms {
			name = pad(name, nameWidth, false) + " " + pad(red, 5, true) + " " + pad(yellow, 7, true)
			return truncate(fmt.Sprintf("%s %5s %6s %7s  %s", name, cpu, mem, ds, status), m.width-2)
		}
		if m.width < 54 {
			return truncate(fmt.Sprintf("%s %4s %4s %4s %s", pad(name, nameWidth, false), cpu, mem, ds, status), m.width-2)
		}
		return truncate(fmt.Sprintf("%s %5s %6s %7s  %s", pad(name, nameWidth, false), cpu, mem, ds, status), m.width-2)
	}
	header := format("VCENTER", "RED", "YELLOW", "CPU", "MEMORY", "STORAGE", "INVENTORY")
	if m.width < 54 {
		header = format("VCENTER", "", "", "CPU", "MEM", "DS", "INVENTORY")
	}
	lines := []string{t.title.Render("Capacity by vCenter"), "", t.header.Render("  " + header)}
	height := m.bodyHeight() - len(lines)
	problems := m.fleetProblems(height - len(m.states) - 1)
	height -= len(problems)
	start := max(0, m.ctxCursor-height+1)
	for i := start; i < min(len(m.states), start+height); i++ {
		st := m.states[i]
		c := capacityForDashboard(st)
		status := dashboardStatus(st)
		if status == "" {
			status = st.loadedAt.Local().Format("Jan 02 15:04")
			if c.cpu.included < c.cpu.seen || c.memory.included < c.memory.seen || c.storage.included < c.storage.seen {
				status = "partial · " + status
			}
		}
		red, yellow := "—", "—"
		if st.alarms.read() {
			n := tallyAlarms([]*contextState{st})
			red, yellow = fmt.Sprint(n.red), fmt.Sprint(n.yellow)
		}
		line := listCursor(i == m.ctxCursor) + " " + format(st.cc.Name, red, yellow, c.cpu.percent(), c.memory.percent(), c.storage.percent(), status)
		if i == m.ctxCursor {
			line = t.focused.Render(line)
		}
		lines = append(lines, line)
	}
	return append(lines, problems...)
}

// fleetProblems lists the alarms of every vCenter read so far under the
// comparison table, in at most height lines including the blank above them.
func (m *Model) fleetProblems(height int) []string {
	rows := alarmProblems(m.states)
	if len(rows) == 0 || height < 3 {
		return nil
	}
	lines := []string{"", m.alarmHeader(m.states, m.width)}
	visible := visibleProblems(rows, height-2)
	for _, p := range visible {
		lines = append(lines, m.problemLine(p, false, true))
	}
	if hidden := rows[len(visible):]; len(hidden) > 0 {
		lines = append(lines, m.theme.dim.Render("  "+hiddenProblems(hidden, len(visible) > 0)))
	}
	return lines
}

func (m *Model) handleDashboardKey(msg tea.KeyMsg) tea.Cmd {
	k := m.keys
	if !m.allScope && m.current() != nil && m.hasDashboardHistory() {
		switch {
		case key.Matches(msg, k.Captures):
			return m.openHistoryPane(historyPaneRuns)
		case key.Matches(msg, k.Findings):
			return m.openHistoryPane(historyPaneHealth)
		case key.Matches(msg, k.Changes):
			return m.enterChanges()
		}
	}
	if m.showsOverview() {
		if cmd, ok := m.handleOverviewKey(msg); ok {
			return cmd
		}
	}
	switch {
	case !m.allScope && key.Matches(msg, k.NextPane):
		m.cycleDashboardPage(1)
	case !m.allScope && key.Matches(msg, k.PrevPane):
		m.cycleDashboardPage(-1)
	case m.dashboardCharts() && key.Matches(msg, k.ShorterRange):
		m.dashboard.index = max(0, m.dashboard.index-1)
	case m.dashboardCharts() && key.Matches(msg, k.LongerRange):
		m.dashboard.index = min(len(perfRanges)-1, m.dashboard.index+1)
	case key.Matches(msg, k.Reload) && m.canReadDashboardPerf(m.performanceState()):
		return tea.Batch(m.ensureDashboardPerf(true), m.ensureDashboardInsights(true))
	case key.Matches(msg, k.Back), key.Matches(msg, k.Dashboard):
		m.mode = modeBrowse
	case key.Matches(msg, k.Kind):
		if msg.String() == "4" && m.dashboardCharts() {
			m.focusBusiest()
			return nil
		}
		m.mode = modeBrowse
		m.selectKindByNumber(msg.String())
	case key.Matches(msg, k.Contexts):
		m.openContexts()
	case key.Matches(msg, k.AllScope):
		m.ctxCursor = m.selected
		return m.handleBrowseKey(msg)
	case key.Matches(msg, k.NextTab):
		m.mode = modeBrowse
		m.selectKindByNumber("1")
	case key.Matches(msg, k.PrevTab):
		m.mode = modeBrowse
		m.selectKindByNumber("7")
	case key.Matches(msg, k.Reload), key.Matches(msg, k.ReloadAll):
		return m.handleBrowseKey(msg)
	case key.Matches(msg, k.History):
		return m.openHistoryPane(historyPaneTrends)
	case m.allScope && key.Matches(msg, k.Up):
		m.moveContext(-1)
	case m.allScope && key.Matches(msg, k.Down):
		m.moveContext(1)
	case m.allScope && key.Matches(msg, k.Open):
		m.contextsFrom = modeDashboard
		return m.useContext()
	}
	return nil
}
