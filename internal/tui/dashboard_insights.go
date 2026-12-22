package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/health"
)

type dashboardInsights struct {
	name       string
	generation uint64
	cancel     context.CancelFunc
	summary    dashboardSummary
}

// Only keep the counts and provenance needed for the two dashboard lines.
type dashboardSummary struct {
	generation             uint64
	findings, healthSource string
	changes, diffSource    string
	// healthAt and diffAt date the evidence, so its age is shown against
	// the current clock rather than frozen when the summary was read.
	healthAt, diffAt, baseAt time.Time
	// The Overview lists critical findings itself and only counts warnings.
	critical []health.Finding
	warnings int
	// uncaptured means the vCenter has no stored capture yet, incomplete
	// that the latest one failed.
	uncaptured, incomplete bool
}

func (m *Model) hasDashboardHistory() bool {
	return m.assessment != nil && m.assessment.Store != nil
}

// Stored results are independent of the chart range and its refresh timer.
// Keep them across dashboard pages and discard them on a scope change.
func (m *Model) ensureDashboardInsights(force bool) tea.Cmd {
	p := &m.insights
	name := ""
	if !m.quitting && m.hasDashboardHistory() && !m.allScope && m.current() != nil &&
		m.mode == modeDashboard {
		name = m.current().cc.Name
	}
	if !force && name == p.name {
		return nil
	}
	if p.cancel != nil {
		p.cancel()
	}
	*p = dashboardInsights{generation: p.generation + 1}
	if name == "" {
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	p.name, p.cancel = name, cancel
	service, gen := m.assessment, p.generation
	return func() tea.Msg {
		defer cancel()
		summary := readDashboardSummary(ctx, service, name)
		summary.generation = gen
		return summary
	}
}

func readDashboardSummary(ctx context.Context, service *assessment.Service, name string) dashboardSummary {
	scope := []string{name}
	var out dashboardSummary
	h := readHistoryHealth(ctx, service, scope)
	switch {
	case errors.Is(h.err, assessment.ErrUnknownStoredContext):
		out.findings, out.uncaptured = "No stored capture", true
	case h.err != nil:
		out.findings = "Unavailable · open Health for details"
	default:
		out.healthSource, out.healthAt = fmt.Sprintf("#%d · %s", h.report.RunID, h.capturedAt.Local().Format("02 Jan 2006")), h.capturedAt
		c := h.report.Counts
		out.warnings = c.Warning
		for _, f := range h.report.Findings {
			if f.Severity == health.SeverityCritical {
				out.critical = append(out.critical, f)
			}
		}
		out.findings = fmt.Sprintf("%d critical · %s · %d info", c.Critical, countWord(c.Warning, "warning", "warnings"), c.Info)
		if len(h.missed) > 0 {
			out.findings, out.incomplete = "Collection incomplete", true
		} else {
			for _, rule := range h.report.Rules {
				if incompleteRule(rule) || len(rule.Partial) > 0 {
					out.findings = "partial · " + out.findings
					break
				}
			}
		}
	}
	if ctx.Err() != nil {
		return out
	}
	out.changes = "Unavailable · open Changes for details"
	runs, err := service.Runs(ctx)
	if err != nil {
		return out
	}
	coverage, err := recentCoverage(ctx, service, runs)
	if err != nil {
		return out
	}
	base, target, _, ok := defaultSpan(runs, coverage, scope)
	if !ok {
		out.changes = "Need two comparable captures"
		return out
	}
	d, err := service.DiffForContexts(ctx, base, target, false, scope)
	if err != nil {
		return out
	}
	out.diffSource, out.diffAt = fmt.Sprintf("#%d → #%d · %s", base, target, d.Target.StartedAt.Local().Format("02 Jan 2006")), d.Target.StartedAt
	out.baseAt = d.Base.StartedAt
	out.changes = countWord(len(d.VMs), "VM", "VMs") + " · " + countWord(len(d.Snapshots), "snapshot", "snapshots") + " · " + countWord(len(d.Resources), "resource", "resources")
	if len(d.Coverage) > 0 || len(d.Warnings) > 0 {
		out.changes = "gaps · " + out.changes
	}
	return out
}

// Shorten the category names before cutting off a nonzero count.
var compactDashboardCounts = strings.NewReplacer(
	" · ", " ", "critical", "crit", "warnings", "warn", "warning", "warn",
	"snapshots", "snap", "snapshot", "snap", "resources", "res", "resource", "res",
)
