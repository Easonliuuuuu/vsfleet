package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
)

// trendRange is a calendar window over stored captures.
type trendRange struct {
	label       string
	years, days int // both zero reads everything stored
}

var trendRanges = []trendRange{{"7d", 0, 7}, {"30d", 0, 30}, {"90d", 0, 90}, {"1y", 1, 0}, {"all", 0, 0}}

// defaultTrendRange is long enough for the three captures a forecast needs
// when captures are weekly or monthly.
const defaultTrendRange = 2

// trendState is what the Trends pane is asked to show. The range outlives
// leaving History; the audit does not.
type trendState struct {
	index int
	// history is the selected vCenter's captures across the whole range. It
	// is nil for all vCenters, which have no single physical capacity.
	history *assessment.CapacityHistory
	// samples are the counts charted across the range, and sites what each
	// vCenter gave them when all vCenters are in view.
	samples []assessment.CapacitySample
	sites   []assessment.FleetSite
	audit   auditState
}

func (r trendRange) since(now time.Time) time.Time {
	if r.years == 0 && r.days == 0 {
		return time.Time{}
	}
	return now.AddDate(-r.years, 0, -r.days)
}

// rangeTabs lists the ranges with the current one bracketed.
func (m *Model) rangeTabs() string {
	t := m.theme
	out := make([]string, len(trendRanges))
	for i, r := range trendRanges {
		if i == m.trends.index {
			out[i] = t.accent.Render("[" + r.label + "]")
		} else {
			out[i] = t.dim.Render(r.label)
		}
	}
	return strings.Join(out, " ")
}

// emptyRange names the evidence the range leaves out instead of looking as
// if nothing was ever captured.
func (m *Model) emptyRange(earlier time.Time) []string {
	at := earlier.Local()
	return []string{
		m.theme.dim.Render("  No usable captures in this range"),
		m.theme.dim.Render("  Latest " + at.Format("2 Jan 2006") + " · " + captureAge(at, m.now())),
		m.theme.accent.Render("  > longer range"),
	}
}

func (m *Model) handleTrendsKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k, a := m.keys, &m.trends.audit
	switch {
	case key.Matches(msg, k.ShorterRange, k.LongerRange):
		delta := 1
		if key.Matches(msg, k.ShorterRange) {
			delta = -1
		}
		next := clamp(m.trends.index+delta, 0, len(trendRanges)-1)
		if next == m.trends.index {
			return nil, true
		}
		m.trends.index = next
		m.hubOffset, a.returnOffset = 0, 0
		return m.reloadTrends(), true
	case a.open && key.Matches(msg, k.Back):
		m.closeAudit()
		return nil, true
	case !a.open && key.Matches(msg, k.Open):
		if !m.canAudit() {
			return nil, true
		}
		*a = auditState{open: true, returnOffset: m.hubOffset, generation: a.generation}
		m.hubOffset = 0
		return m.loadAuditCmd(), true
	}
	return nil, m.scrollHubPane(msg)
}

// reloadTrends rereads the pane, and the audit when it is on screen.
func (m *Model) reloadTrends() tea.Cmd {
	if m.trends.audit.open {
		return tea.Batch(m.loadHistoryTrendsCmd(), m.loadAuditCmd())
	}
	return m.loadHistoryTrendsCmd()
}

// captureAge says how old a capture is in whole days.
func captureAge(at, now time.Time) string {
	switch days := int(now.Sub(at).Hours() / 24); {
	case days < 1:
		return "today"
	case days == 1:
		return "1 day ago"
	default:
		return countWord(days, "day", "days") + " ago"
	}
}
