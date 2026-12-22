package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

var capacityWindows = []struct {
	label       string
	years, days int
}{{"7d", 0, 7}, {"30d", 0, 30}, {"90d", 0, 90}, {"1y", 1, 0}}

type capacityHistoryState struct {
	index, offset, returnOffset int
	pageSize                    int
	auditing                    bool
	audit                       assessment.ResourceAudit
	name                        string
	generation                  uint64
	cancel                      context.CancelFunc
	data                        assessment.CapacityHistory
	err                         error
}

type capacityHistoryMsg struct {
	audit      assessment.ResourceAudit
	generation uint64
	data       assessment.CapacityHistory
	err        error
}

func (m *Model) showsCapacityHistory() bool {
	return !m.quitting && m.mode == modeDashboard && !m.allScope && m.dashboardPage == capacityPageID && m.current() != nil && m.hasDashboardHistory()
}

// Only read the local store when entering Capacity, changing scope/window
// or explicitly refreshing. Invalidate late replies even on a quick return.
func (m *Model) ensureCapacityHistory(force bool) tea.Cmd {
	h := &m.capacityHistory
	name := ""
	if m.showsCapacityHistory() {
		name = m.current().cc.Name
	}
	if !force && h.name == name {
		return nil
	}
	if h.cancel != nil {
		h.cancel()
	}
	if name != h.name {
		h.returnOffset = 0
	}
	audit := h.auditing && h.name == name && name != ""
	*h = capacityHistoryState{auditing: audit, returnOffset: h.returnOffset, index: h.index, generation: h.generation + 1, name: name}
	if name == "" {
		return nil
	}
	now := m.now()
	window := capacityWindows[h.index]
	since := now.AddDate(-window.years, 0, -window.days)
	ctx, cancel := context.WithCancel(m.ctx)
	h.cancel = cancel
	gen, service := h.generation, m.assessment
	return func() tea.Msg {
		defer cancel()
		if audit {
			a, err := service.ResourceAudit(ctx, name, since, now)
			return capacityHistoryMsg{generation: gen, audit: a, data: a.History, err: err}
		}
		data, err := service.CapacityHistory(ctx, name, since, now)
		return capacityHistoryMsg{generation: gen, data: data, err: err}
	}
}

func (m *Model) capacityHistoryKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	h, k := &m.capacityHistory, m.keys
	switch {
	case !h.auditing && key.Matches(msg, k.Open):
		if len(h.data.Samples) == 0 {
			// Nothing to audit: the range holds no usable capture.
			return nil, true
		}
		h.auditing, h.returnOffset = true, h.offset
		return m.ensureCapacityHistory(true), true
	case h.auditing && key.Matches(msg, k.Back):
		h.auditing = false
		if h.cancel != nil || h.err != nil {
			return m.ensureCapacityHistory(true), true
		}
		h.offset, h.returnOffset = h.returnOffset, 0
		h.audit = assessment.ResourceAudit{}
		return nil, true
	case key.Matches(msg, k.ShorterRange, k.LongerRange):
		delta := 1
		if key.Matches(msg, k.ShorterRange) {
			delta = -1
		}
		next := clamp(h.index+delta, 0, len(capacityWindows)-1)
		if next != h.index {
			h.index = next
			return m.ensureCapacityHistory(true), true
		}
	case key.Matches(msg, k.Up):
		h.offset--
	case key.Matches(msg, k.Down):
		h.offset++
	case key.Matches(msg, k.PageUp):
		h.offset -= max(1, h.pageSize)
	case key.Matches(msg, k.PageDown):
		h.offset += max(1, h.pageSize)
	case key.Matches(msg, k.Home):
		h.offset = 0
	case key.Matches(msg, k.End):
		h.offset = 1 << 30
	case key.Matches(msg, k.Reload, k.ReloadAll):
		return tea.Batch(m.handleBrowseKey(msg), m.ensureCapacityHistory(true), m.ensureDashboardInsights(true)), true
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) capacityPage(lines []string) []string {
	h := &m.capacityHistory
	if m.showsCapacityHistory() {
		windows := make([]string, len(capacityWindows))
		for i, w := range capacityWindows {
			windows[i] = w.label
		}
		windows[h.index] = "[" + windows[h.index] + "]"
		if h.auditing {
			lines = []string{m.theme.title.Render("Capacity / Resource audit") + "  " + m.theme.dim.Render(h.name)}
		}
		window := strings.Join(windows, " ")
		if m.width < 55 {
			window = windows[h.index]
		}
		lines[0] = joinEnds(lines[0], m.theme.accent.Render(window), m.width)
		lines = append(lines, m.capturedGrowth()...)
		if !h.auditing && m.current().inv != nil && m.current().kind(vsphere.KindDatastore).loaded {
			lines = append(lines, m.inventoryStores(m.current())...)
		}
	}
	for i, line := range lines {
		lines[i] = truncate(line, m.width)
	}
	head := []string{lines[0]}
	if m.showsCapacityHistory() && !h.auditing {
		head = append(head, m.dashboardInsightLines()...)
		var actions []string
		if len(h.data.Samples) > 0 {
			actions = append(actions, "Enter audit")
		}
		if len(lines)-1+len(head)+len(actions) > m.bodyHeight() {
			actions = append(actions, "↑↓ scroll")
		}
		if len(actions) > 0 {
			head = append(head, m.theme.dim.Render("  "+strings.Join(actions, " · ")))
		}
	}
	room := max(0, m.bodyHeight()-len(head))
	h.pageSize = room
	h.offset = clamp(h.offset, 0, max(0, len(lines)-1-room))
	return append(head, scrollLines(lines[1:], h.offset, room)...)
}

func (m *Model) capturedGrowth() []string {
	h, t := &m.capacityHistory, m.theme
	samples := h.data.Samples
	n := len(samples)
	head := "  CAPTURES · " + capacityWindows[h.index].label
	if h.data.Skipped > 0 {
		head += fmt.Sprintf(" · %d skipped", h.data.Skipped)
	}
	switch {
	case h.cancel != nil || h.name != m.current().cc.Name:
		return []string{t.dim.Render(head + " · loading…")}
	case h.err != nil:
		return []string{t.warn.Render(head + " · " + h.err.Error())}
	case n == 0 && !h.data.Earlier.IsZero():
		// Name the evidence the range leaves out instead of looking empty.
		hint := "H history"
		if h.index < len(capacityWindows)-1 {
			hint = "> longer range"
		}
		earlier := h.data.Earlier.Local()
		return []string{t.dim.Render(head + " · none in range · latest " + earlier.Format("02 Jan 2006")), t.accent.Render("  " + hint + " · " + captureAge(earlier, m.now()))}
	case n == 0:
		return []string{t.dim.Render(head + " · no usable captures · H history")}
	}
	first, last := samples[0], samples[n-1]
	span := last.At.Local().Format("02 Jan 2006 15:04")
	if n > 1 {
		format := "02 Jan 2006"
		if last.At.Sub(first.At) < 24*time.Hour {
			format = "02 Jan 15:04"
		}
		span = first.At.Local().Format(format) + " → " + last.At.Local().Format(format)
	}
	span += " · " + captureAge(last.At, m.now())
	title := head + " · " + countWord(n, "run", "runs")
	header := joinEnds(title, span, m.width)
	lines := []string{t.header.Render(header)}
	if header == title {
		lines = append(lines, t.dim.Render("  "+span))
	}
	if h.auditing {
		return append(lines, m.auditLines(h.audit)...)
	}
	var due, passed int
	for _, d := range h.data.Datastores {
		switch {
		case forecastPassed(d, m.now()):
			passed++
		case projectedDays(d) != nil && *projectedDays(d) <= trendAttentionDays:
			due++
		}
	}
	if passed > 0 {
		lines = append(lines, t.warn.Render(fmt.Sprintf("  ▲ %s forecast full by now · check individual datastore", countWord(passed, "datastore", "datastores"))))
	}
	if due > 0 {
		lines = append(lines, t.warn.Render(fmt.Sprintf("  ▲ %s full within %d days of last capture", countWord(due, "datastore", "datastores"), trendAttentionDays)))
	}
	if last.Stale > first.Stale {
		lines = append(lines, t.warn.Render(fmt.Sprintf("  ▲ Stale snapshots rose from %d to %d (30+ days)", first.Stale, last.Stale)))
	}
	if h.data.Cores > 0 || h.data.PhysicalMB > 0 {
		lines = append(lines, m.allocationPanels(h.data)...)
	}
	for _, metric := range []struct {
		label string
		value func(assessment.CapacitySample) int
	}{
		{"VMs + templates", func(s assessment.CapacitySample) int { return s.VMs }},
		{"Snapshots", func(s assessment.CapacitySample) int { return s.Snapshots }},
		{"Stale snapshots", func(s assessment.CapacitySample) int { return s.Stale }},
	} {
		values := make([]float64, n)
		for i, p := range samples {
			values[i] = float64(metric.value(p))
		}
		counts := fmt.Sprint(metric.value(last))
		chart := ""
		if n > 1 {
			counts = fmt.Sprintf("%d → %d (%+d)", metric.value(first), metric.value(last), metric.value(last)-metric.value(first))
			chart = t.accent.Render(trendColumns(values, clamp(m.width-44, 0, 32)))
		}
		label := "  " + pad(metric.label, 17, false)
		line := joinEnds(label+chart, counts, m.width)
		if !strings.HasSuffix(line, counts) {
			line = joinEnds(label, fmt.Sprint(metric.value(last)), m.width)
		}
		lines = append(lines, line)
	}
	if n == 1 && due+passed == 0 {
		return append(lines, t.dim.Render("  One capture · growth needs 2 readings · forecasts need 3+"))
	}
	if len(h.data.Datastores) == 0 {
		return append(lines, t.dim.Render("  No usable datastore readings in the last capture"))
	}
	return append(lines, m.datastoreForecasts(h.data.Datastores, last.At, n < 3 || last.At.Sub(first.At) < 24*time.Hour)...)
}

func (m *Model) datastoreForecasts(stores []assessment.DatastoreCapacity, last time.Time, sparse bool) []string {
	t := m.theme
	var lines []string
	if sparse {
		lines = append(lines, t.dim.Render("  Forecasts need 3+ readings over at least one day"))
	}
	w := max(8, m.width-41)
	row := func(name, growth, date, confidence string) string {
		if m.width < 50 {
			return "  " + pad(name, m.width-28, false) + " " + pad(growth, 12, true) + " " + pad(date, 11, true)
		}
		return "  " + pad(name, w, false) + " " + pad(growth, 12, true) + " " + pad(date, 11, true) + " " + pad(confidence, 12, true)
	}
	lines = append(lines, t.header.Render(row("DATASTORE", "GROWTH/WEEK", "FULL BY", "CONFIDENCE")))
	for _, ds := range stores {
		growth, date, confidence := "—", "—", "—"
		if ds.UsedGrowthBytes != nil && ds.SpanDays >= 1 {
			growth = signedBytes(*ds.UsedGrowthBytes * 7 / ds.SpanDays)
		}
		name := ds.Object.Name
		p := ds.Projection
		if p != nil && p.CrossesAt != nil {
			date = p.CrossesAt.Local().Format("02 Jan 2006")
			confidence = "standard"
			if p.Confidence == assessment.ProjectionLow {
				confidence = "low"
			}
			if p.DaysRemaining != nil && *p.DaysRemaining == 0 {
				confidence = "observed"
			} else if forecastPassed(ds, m.now()) {
				confidence = "date passed"
			}
			if !p.CrossesAt.After(last.Add(24 * time.Hour * trendAttentionDays)) {
				name = "▲ " + name
			}
		}
		lines = append(lines, row(name, growth, date, confidence))
	}
	return lines
}

// forecastPassed reports a projected fill date that is already behind us.
// Captures stop while time moves on, so the forecast no longer describes
// the datastore; an observed full reading is still a fact.
func forecastPassed(ds assessment.DatastoreCapacity, now time.Time) bool {
	p := ds.Projection
	if p == nil || p.CrossesAt == nil || p.DaysRemaining != nil && *p.DaysRemaining == 0 {
		return false
	}
	return p.CrossesAt.Before(now)
}

// captureAge says how old a capture is in whole days.
func captureAge(at, now time.Time) string {
	switch days := int(now.Sub(at).Hours() / 24); {
	case days < 1:
		return "today"
	case days == 1:
		return "1 day ago"
	default:
		return fmt.Sprintf("%d days ago", days)
	}
}
