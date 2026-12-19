package tui

import (
	"strings"

	"github.com/easonliuuuuu/vsfleet/internal/health"
)

// Keep the evaluation intact for readiness. The dashboard and Health share
// the operational section, including its own coverage warnings.
func splitHealth(r health.Report) (health.Report, health.Report) {
	operations := health.Report{RunID: r.RunID, Coverage: health.Coverage{Contexts: r.Coverage.Contexts, CompleteContexts: r.Coverage.CompleteContexts, BlindContexts: r.Coverage.BlindContexts}}
	migration := operations
	migrationRules := map[string]bool{}
	for _, rule := range health.Rules() {
		migrationRules[rule.ID] = rule.Category == health.CategoryMigration
	}
	for _, rule := range r.Rules {
		section := &operations
		if migrationRules[rule.Rule] {
			section = &migration
		}
		section.Rules = append(section.Rules, rule)
	}
	for _, f := range r.Findings {
		section := &operations
		if f.Category == health.CategoryMigration {
			section = &migration
		}
		section.Findings = append(section.Findings, f)
		section.Counts.Total++
		switch f.Severity {
		case health.SeverityCritical:
			section.Counts.Critical++
		case health.SeverityWarning:
			section.Counts.Warning++
		case health.SeverityInfo:
			section.Counts.Info++
		}
	}
	return operations, migration
}

func incompleteRule(rule health.RuleStatus) bool {
	return rule.Status == "not-evaluated" || rule.Result == "unknown" || rule.Result == "skip" || len(rule.Blind) > 0
}

func (m *Model) activeHealth() *health.Report {
	if m.showMigration {
		return m.migrationHealth
	}
	return m.historyHealth
}

func (m *Model) setMigration(on bool) {
	m.showMigration = on
	m.healthCursor, m.hubOffset, m.healthDetail = 0, 0, false
	m.filter.SetValue("")
}

// Name the observed event in the default stream. The numeric filters still
// use migration impact, including changes to firmware and devices.
func (r scopeRow) operation() string {
	row := r.lead()
	switch {
	case row.kind == "snapshot":
		return "snap"
	case strings.Contains(row.change, "vanished"):
		return "removed"
	case strings.Contains(row.change, "appeared"):
		return "added"
	case r.impact == impactSizing:
		return "sizing"
	case strings.Contains(row.change, "moved"):
		return "moved"
	case strings.Contains(row.change, "renamed"):
		return "renamed"
	default:
		return "changed"
	}
}
