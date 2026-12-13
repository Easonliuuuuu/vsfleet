package report

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/health"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

//go:embed assessment.html
var assessmentHTML string

type htmlCluster struct {
	Context, Name string
	Hosts         int
	CPU, Memory   int64
}

type htmlSection struct {
	ID, Title, Detail string
	Count             int
	Groups            []*htmlGroup
}

type htmlGroup struct {
	Rule        string
	Severity    health.Severity
	Description string
	Findings    []health.Finding
}

type htmlReport struct {
	Summary                assessment.AssessmentReport
	Sample, Sizing, Masked bool
	Contexts               []string
	Gaps                   []string
	Clusters               []htmlCluster
	Sections               []htmlSection
	Unresolved             []string
}

// WriteHTML renders only selected evidence. Free-form messages can contain
// arbitrary inventory strings, so masked reports use static rule descriptions.
func WriteHTML(w io.Writer, summary assessment.AssessmentReport, data assessment.ExportData, opts ShareOptions, sample bool) error {
	if summary.Run.ID != data.Run.ID {
		return fmt.Errorf("capture and report IDs differ")
	}
	page := htmlReport{Summary: summary, Sample: sample, Sizing: opts.Profile == ProfileSizingSummary, Masked: opts.Pseudonymize}
	name := func(_, s string) string { return s }
	if opts.Pseudonymize {
		if len(opts.Key) < MinShareKeyBytes {
			return fmt.Errorf("pseudonymization needs a key of at least %d bytes", MinShareKeyBytes)
		}
		name = newPseudonymizer(opts.Key, shareScope(data, opts)).token
	}
	page.addCoverage(data.Contexts, name)
	for _, r := range data.Resources {
		if r.Kind != "cluster" {
			continue
		}
		var cluster vsphere.Cluster
		if err := json.Unmarshal(r.Payload, &cluster); err != nil {
			page.Gaps = append(page.Gaps, name(kindContext, r.Context)+" · unreadable cluster record")
			continue
		}
		page.Clusters = append(page.Clusters, htmlCluster{
			Context: name(kindContext, r.Context), Name: name(kindCluster, cmp.Or(cluster.Name, r.Name)),
			Hosts: cluster.Hosts, CPU: cluster.TotalCPUMHz, Memory: cluster.TotalMemoryMB,
		})
	}
	if !page.Sizing {
		page.addFindings(health.Evaluate(data, health.Options{Thresholds: health.DefaultThresholds()}), name)
	}
	t, err := template.New("assessment").Funcs(template.FuncMap{
		"count":    groupedInteger[int],
		"capacity": groupedInteger[int64],
	}).Parse(assessmentHTML)
	if err != nil {
		return fmt.Errorf("parse HTML report: %w", err)
	}
	if err := t.Execute(w, page); err != nil {
		return fmt.Errorf("render HTML report: %w", err)
	}
	return nil
}

// Keep long capacities readable in both the browser and printed copies.
func groupedInteger[T int | int64](value T) string {
	digits := fmt.Sprint(value)
	for i := len(digits) - 3; i > 0 && digits[i-1] != '-'; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

func (p *htmlReport) addFindings(h health.Report, name func(string, string) string) {
	readiness := health.Readiness(h)
	p.Sections = []htmlSection{
		{ID: "migration", Title: "Migration blockers", Detail: fmt.Sprintf("%d migration checks have incomplete evidence.", len(readiness.Unresolved))},
		{ID: "storage", Title: "Storage risks", Detail: "Datastore findings under the default health rules."},
		{ID: "snapshots", Title: "Old snapshots", Detail: fmt.Sprintf("%d of %d recorded snapshots were at least 30 days old. Health checks exclude templates.", p.Summary.SnapshotStale, p.Summary.SnapshotTotal)},
		{ID: "other", Title: "Other findings", Detail: "Includes migration advisories and other health checks."},
	}
	descriptions := map[string]string{}
	for _, r := range health.Rules() {
		descriptions[r.ID] = r.Summary
	}
	// Preserve evaluation order while grouping repeated findings for print.
	type groupKey struct {
		Section  int
		Rule     string
		Severity health.Severity
	}
	groups := map[groupKey]*htmlGroup{}
	add := func(section int, f health.Finding) {
		if p.Masked {
			kind := f.Object.Kind
			if kind == "datastore" {
				kind = kindDatastore
			}
			f.Object.Name = name(kind, cmp.Or(f.Object.Name, f.Object.ID))
			f.Object.Context = name(kindContext, f.Object.Context)
			f.Message = ""
		}
		s := &p.Sections[section]
		s.Count++
		key := groupKey{section, f.Rule, f.Severity}
		group := groups[key]
		if group == nil {
			group = &htmlGroup{Rule: f.Rule, Severity: f.Severity, Description: descriptions[f.Rule]}
			groups[key] = group
			s.Groups = append(s.Groups, group)
		}
		group.Findings = append(group.Findings, f)
	}
	for _, f := range readiness.Blockers {
		add(0, f)
	}
	for _, f := range h.Findings {
		switch {
		case f.Category == health.CategoryMigration && f.Severity != health.SeverityInfo:
			continue
		case f.Object.Kind == "datastore":
			add(1, f)
		case f.Rule == "snapshot-age":
			add(2, f)
		default:
			add(3, f)
		}
	}
	for _, rule := range h.Rules {
		if rule.Result != "unknown" && rule.Result != "skip" && len(rule.Blind) == 0 && len(rule.Partial) == 0 {
			continue
		}
		var details []string
		for _, c := range rule.Blind {
			details = append(details, name(kindContext, c))
		}
		for _, c := range rule.Partial {
			details = append(details, fmt.Sprintf("%s (%d of %d VMs excluded)", name(kindContext, c.Context), c.Unevaluated, c.Total))
		}
		if !p.Masked && rule.Reason != "" {
			details = append(details, rule.Reason)
		}
		p.Unresolved = append(p.Unresolved, rule.Rule+" · "+cmp.Or(strings.Join(details, ", "), rule.Result))
	}
}

func (p *htmlReport) addCoverage(contexts []assessment.ContextRun, name func(string, string) string) {
	for _, c := range contexts {
		context := name(kindContext, c.Name)
		p.Contexts = append(p.Contexts, context)
		seen := map[string]bool{}
		for _, col := range c.Collections {
			seen[col.Kind] = true
			if !assessment.Successful(col.Status) {
				gap := context + " · " + col.Kind + " · " + col.Status
				if !p.Masked && !p.Sizing && col.Error != "" {
					gap += " — " + col.Error
				}
				p.Gaps = append(p.Gaps, gap)
			}
		}
		if !seen["vm"] && !assessment.Successful(c.VMStatus) {
			p.Gaps = append(p.Gaps, context+" · vm · "+c.VMStatus)
		}
		for _, kind := range []string{"host", "cluster", "datastore", "snapshot"} {
			if !seen[kind] && assessment.Successful(c.VMStatus) {
				p.Gaps = append(p.Gaps, context+" · "+kind+" · not recorded")
			}
		}
	}
}
