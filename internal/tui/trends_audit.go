package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
)

// auditState is the resource audit opened from Trends. It follows the pane's
// range and vCenter.
type auditState struct {
	open         bool
	loading      bool
	returnOffset int
	generation   uint64
	data         assessment.ResourceAudit
	err          error
}

type resourceAuditMsg struct {
	generation uint64
	data       assessment.ResourceAudit
	err        error
}

func (m *Model) canAudit() bool {
	return m.trends.history != nil && len(m.trends.history.Samples) > 0
}

// closeAudit also invalidates a read still in flight.
func (m *Model) closeAudit() {
	a := &m.trends.audit
	if a.open {
		m.hubOffset = a.returnOffset
	}
	*a = auditState{generation: a.generation + 1}
}

func (m *Model) loadAuditCmd() tea.Cmd {
	a := &m.trends.audit
	a.generation++
	a.data, a.err, a.loading = assessment.ResourceAudit{}, nil, true
	scope, now := m.historyScope(), m.now()
	if len(scope) != 1 {
		a.loading = false
		return nil
	}
	since := trendRanges[m.trends.index].since(now)
	generation, ctx, service := a.generation, m.ctx, m.assessment
	return func() tea.Msg {
		data, err := service.ResourceAudit(ctx, scope[0], since, now)
		return resourceAuditMsg{generation: generation, data: data, err: err}
	}
}

func (m *Model) viewResourceAudit() []string {
	t, a := m.theme, &m.trends.audit
	const title = "Trends / Resource audit"
	ranges := m.rangeTabs()
	if len(title)+2+ansi.StringWidth(ranges) > m.width {
		ranges = t.accent.Render("[" + trendRanges[m.trends.index].label + "]")
	}
	head := []string{joinEnds(t.title.Render(title), ranges, m.width)}
	label := "  " + m.historyScopeLabel()
	samples := a.data.History.Samples
	n := len(samples)
	switch {
	case a.loading:
		return append(head, t.dim.Render(label+" · loading…"))
	case a.err != nil:
		return append(head, t.warn.Render("  "+a.err.Error()))
	case n == 0 && !a.data.History.Earlier.IsZero():
		return append(append(head, t.dim.Render(label)), m.emptyRange(a.data.History.Earlier)...)
	case n == 0:
		return append(head, t.dim.Render(label+" · no usable captures"))
	}
	label += " · " + countWord(n, "run", "runs")
	if s := a.data.History.Skipped; s > 0 {
		label += fmt.Sprintf(" · %d skipped", s)
	}
	first, last := samples[0].At.Local(), samples[n-1].At.Local()
	span := last.Format("02 Jan 2006 15:04")
	if n > 1 {
		format := "02 Jan 2006"
		if last.Sub(first) < 24*time.Hour {
			format = "02 Jan 15:04"
		}
		span = first.Format(format) + " → " + last.Format(format)
	}
	head = append(head, m.splitEnds(label, span+" · "+captureAge(last, m.now()))...)
	return append(head, m.scrollHubLines(m.auditLines(a.data), m.bodyHeight()-len(head))...)
}

// splitEnds puts two dim facts on one line, or on two when they do not fit,
// so the capture's age is never what gets cut.
func (m *Model) splitEnds(left, right string) []string {
	if line := joinEnds(left, right, m.width); line != truncate(left, m.width) {
		return []string{m.theme.dim.Render(line)}
	}
	return []string{m.theme.dim.Render(truncate(left, m.width)), m.theme.dim.Render(truncate("  "+right, m.width))}
}

// allocationLines sets what the last capture's VMs are configured with
// against the hardware under them, and leads into the audit.
func (m *Model) allocationLines() []string {
	h, t := m.trends.history, m.theme
	if h == nil || len(h.Samples) == 0 {
		return nil
	}
	w := m.width - 2
	number := func(v int64) string { return fmt.Sprint(v) }
	open := padStyled(glyphCursor+" What grew, by cluster and datastore", w)
	if line := joinEnds(glyphCursor+" What grew, by cluster and datastore", "→ Resource audit", w); m.width >= 60 {
		open = line
	}
	return []string{
		t.header.Render("  ALLOCATED / PHYSICAL"),
		joinEnds("  vCPU / core", auditRatio(h.Latest.VCPU, h.Cores, h.Latest.MissingCPU, number), w),
		joinEnds("  Memory", auditRatio(h.Latest.MemoryMB, h.PhysicalMB, h.Latest.MissingMemory, auditMemory), w),
		t.focused.Render(open),
		"",
	}
}
