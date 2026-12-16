package report

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/health"
)

// Keep inventory strings on one line and inside a Markdown code span.
// Backticks in a name must not be able to close the span.
func digestValue(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	return "`" + strings.ReplaceAll(cmp.Or(value, "unknown"), "`", "ʼ") + "`"
}

type digestContext struct {
	coverage                    string
	gaps                        map[string]bool
	critical, warnings, changes map[string][]string
}

func writeDigestGroup(out *bytes.Buffer, title string, groups map[string][]string) {
	if len(groups) == 0 {
		return
	}
	fmt.Fprintf(out, "\n**%s**\n\n", title)
	for _, label := range slices.Sorted(maps.Keys(groups)) {
		values := groups[label]
		slices.Sort(values)
		fmt.Fprintf(out, "- %s (%d) — %s", label, len(values), strings.Join(values[:min(3, len(values))], ", "))
		if len(values) > 3 {
			fmt.Fprintf(out, " and %d more", len(values)-3)
		}
		out.WriteByte('\n')
	}
}

// MarkdownDigest summarizes target health independently of the diff. A zero
// baseline means the target has no predecessor, not that everything appeared.
func MarkdownDigest(data assessment.ExportData, h health.Report, d assessment.Diff) []byte {
	var out bytes.Buffer
	const stamp = "2006-01-02 15:04 UTC"
	fmt.Fprintln(&out, "# vsfleet health and drift")
	fmt.Fprintf(&out, "\nCapture #%d · %s · %s\n", data.Run.ID, data.Run.StartedAt.UTC().Format(stamp), data.Run.Status)
	if d.Base.ID == 0 {
		fmt.Fprintln(&out, "\nNo comparable baseline. Changes were not evaluated.")
	} else {
		fmt.Fprintf(&out, "\nBaseline #%d · %s · %s\n", d.Base.ID, d.Base.StartedAt.UTC().Format(stamp), d.Base.Status)
	}
	fmt.Fprintf(&out, "\nActive findings across recorded inventory — %d critical, %d warnings.\n", h.Counts.Critical, h.Counts.Warning)
	if n := h.Coverage.RulesUnknown + h.Coverage.RulesSkipped; n > 0 {
		fmt.Fprintf(&out, "\n%d health checks unknown or skipped.\n", n)
	}
	if d.Policy != nil {
		if d.Policy.Passed {
			fmt.Fprintln(&out, "\n**Policy passed.**")
		} else {
			fmt.Fprintln(&out, "\n**Policy failed.**")
			for _, v := range d.Policy.Violations {
				fmt.Fprintf(&out, "\n- %s — %s", v.Rule, digestValue(v.Message))
			}
			out.WriteByte('\n')
		}
	}
	for _, issue := range d.Coverage {
		if issue.Context == "" {
			fmt.Fprintf(&out, "\nCoverage gap — %s\n", digestValue(issue.Message))
		}
	}
	if d.Base.ID != 0 && d.Base.Source != d.Target.Source && (d.Base.Source == assessment.SourceRVToolsImport || d.Target.Source == assessment.SourceRVToolsImport) {
		fmt.Fprintln(&out, "\nAn RVTools import and a live capture can record the same field differently.")
	}
	contexts := groupDigest(data, h, d)
	for _, name := range slices.Sorted(maps.Keys(contexts)) {
		row := contexts[name]
		fmt.Fprintf(&out, "\n## %s\n\n%s.\n", digestValue(name), row.coverage)
		if len(row.gaps) > 0 {
			fmt.Fprintf(&out, "\n**Coverage gap** — %s.\n", strings.Join(slices.Sorted(maps.Keys(row.gaps)), ", "))
		}
		writeDigestGroup(&out, "Active critical findings", row.critical)
		writeDigestGroup(&out, "Active warnings", row.warnings)
		if d.Base.ID != 0 {
			if len(row.changes) > 0 {
				writeDigestGroup(&out, "Changes since baseline", row.changes)
			} else if len(row.gaps) == 0 && len(d.Coverage) == 0 {
				fmt.Fprintln(&out, "\nNo inventory changes.")
			} else {
				fmt.Fprintln(&out, "\nNo changes confirmed in comparable evidence.")
			}
		}
	}
	return out.Bytes()
}

func groupDigest(data assessment.ExportData, h health.Report, d assessment.Diff) map[string]*digestContext {
	contexts := map[string]*digestContext{}
	get := func(name string) *digestContext {
		if contexts[name] == nil {
			contexts[name] = &digestContext{
				coverage: "absent from target",
				gaps:     map[string]bool{},
				critical: map[string][]string{},
				warnings: map[string][]string{},
				changes:  map[string][]string{},
			}
		}
		return contexts[name]
	}
	for _, c := range data.Contexts {
		row := get(c.Name)
		row.coverage = "VM inventory " + digestValue(c.VMStatus)
		if !assessment.Successful(c.VMStatus) {
			row.gaps["target VM inventory"] = true
		}
		for _, col := range c.Collections {
			if col.Kind != "vm" && !assessment.Successful(col.Status) {
				row.gaps["target "+digestValue(col.Kind)] = true
			}
		}
	}
	// Collapse repeated warnings for the same missing site. Avoid forwarding
	// connection errors or endpoints to the notification channel.
	for _, issue := range d.Coverage {
		if issue.Context == "" {

			continue
		}
		get(issue.Context).gaps[issue.Scope+" comparison"] = true
	}
	for _, rule := range h.Rules {
		for _, name := range rule.Blind {
			get(name).gaps["limited health checks"] = true
		}
		for _, partial := range rule.Partial {
			get(partial.Context).gaps["limited health checks"] = true
		}
	}
	for _, f := range h.Findings {
		row := get(f.Object.Context)
		object := digestValue(cmp.Or(f.Object.Name, f.Object.ID))
		switch f.Severity {
		case health.SeverityCritical:
			row.critical[f.Rule] = append(row.critical[f.Rule], object)
		case health.SeverityWarning:
			row.warnings[f.Rule] = append(row.warnings[f.Rule], object)
		}
	}
	change := func(context, kind, name string, changes []string) {
		group := get(context).changes
		key := kind + " " + strings.Join(changes, ", ")
		group[key] = append(group[key], digestValue(name))
	}
	for _, v := range d.VMs {
		change(v.Context, "VM", v.Name, v.Changes)
	}
	for _, r := range d.Resources {
		change(r.Context, r.Kind, r.Name, r.Changes)
	}
	for _, s := range d.Snapshots {
		change(s.Context, "snapshot", s.VMName+"/"+s.Name, []string{s.Kind})
	}
	return contexts
}
