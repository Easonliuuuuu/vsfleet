package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/health"
)

// healthFixture is shaped like the demo estate that exposed the problem: a
// long run of informational findings stored ahead of the few critical ones,
// no finding carrying a confidence, and rule and object names as long as the
// real rules produce.
func healthFixture() *health.Report {
	var findings []health.Finding
	for i := 0; i < 30; i++ {
		findings = append(findings, health.Finding{
			Rule: "custom-resource-allocation", Category: health.CategoryMigration, Severity: health.SeverityInfo,
			Object:  health.Object{Kind: "vm", Name: fmt.Sprintf("app-%02d", i)},
			Message: "VM carries a custom resource allocation",
		})
	}
	for i := 0; i < 3; i++ {
		findings = append(findings, health.Finding{
			Rule: "cdrom-connected", Category: health.CategoryMigration, Severity: health.SeverityWarning,
			Object:  health.Object{Kind: "vm", Name: fmt.Sprintf("db-%02d", i)},
			Message: "CD-ROM is connected",
		})
	}
	findings = append(findings, health.Finding{
		Rule: "datastore-inaccessible", Category: health.CategoryCapacity, Severity: health.SeverityCritical,
		Object:  health.Object{Kind: "datastore", Name: "vsan-archive-01"},
		Message: "datastore is not accessible from any host",
	})
	return &health.Report{
		RunID:    12,
		Findings: findings,
		Counts:   health.Counts{Info: 30, Warning: 3, Critical: 1, Total: 34},
	}
}

func healthPaneModel(t *testing.T, width, height int) *Model {
	t.Helper()
	m := newTestModel(t, twoHealthy(), Options{})
	m.width, m.height = width, height
	m.mode, m.historyPane = modeChanges, historyPaneHealth
	m.historyHealth = healthFixture()
	return m
}

// TestHealthPaneListsCriticalFindingsFirst pins the sort: the stored report
// puts informational findings first, and the pane scrolls, so before this the
// one critical finding was a screen and a half below the fold.
func TestHealthPaneListsCriticalFindingsFirst(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 100, 30)
	var severities []string
	for _, line := range m.viewHistoryHealth() {
		fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(ansi.Strip(line)), glyphCursor))
		if len(fields) > 0 && (fields[0] == "critical" || fields[0] == "warning" || fields[0] == "info") {
			severities = append(severities, fields[0])
		}
	}
	if len(severities) < 5 {
		t.Fatalf("expected findings in the first screen, got %v", severities)
	}
	want := []string{"critical", "warning", "warning", "warning", "info"}
	for i, w := range want {
		if severities[i] != w {
			t.Fatalf("finding rows start %v, want %v", severities[:len(want)], want)
		}
	}
}

// TestHealthFindingsKeepReportOrderWithinASeverity is the stable half of the
// sort: ties keep the order the report was stored in.
func TestHealthFindingsKeepReportOrderWithinASeverity(t *testing.T) {
	t.Parallel()
	r := healthFixture()
	got := sortFindingsBySeverity(r.Findings)
	if r.Findings[0].Severity != health.SeverityInfo {
		t.Fatal("sorting reordered the model's own report")
	}
	var infos []string
	for _, f := range got {
		if f.Severity == health.SeverityInfo {
			infos = append(infos, f.Object.Name)
		}
	}
	for i, name := range infos {
		if want := fmt.Sprintf("app-%02d", i); name != want {
			t.Fatalf("info finding %d is %q, want %q (order within a severity must be stable)", i, name, want)
		}
	}
}

// TestHealthPaneKeepsObjectAndCriticalCountAt80Columns pins the layout at the
// smallest terminal the interface is designed for: OBJECT must stay, the
// empty CONFIDENCE column must not be drawn, and the summary must not be cut
// before the critical count.
func TestHealthPaneKeepsObjectAndCriticalCountAt80Columns(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 80, 24)
	view := ansi.Strip(m.View())
	for _, line := range strings.Split(view, "\n") {
		if w := ansi.StringWidth(line); w > 80 {
			t.Fatalf("line is %d columns wide: %q", w, line)
		}
	}
	for _, want := range []string{"OBJECT", "datastore/vsan-archive-0", "1 critical", "3 warning"} {
		if !strings.Contains(view, want) {
			t.Errorf("80x24 health pane is missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "CONFIDENCE") {
		t.Errorf("a column with no values is still drawn:\n%s", view)
	}
}

// TestHealthColumnsShrinkBeforeObjectGoes walks the column ladder directly.
func TestHealthColumnsShrinkBeforeObjectGoes(t *testing.T) {
	t.Parallel()
	findings := healthFixture().Findings
	findings[0].Confidence = health.ConfidenceVerified
	titles := func(width int) string {
		var out []string
		for _, c := range healthColumns(findings, width) {
			out = append(out, c.title)
		}
		return strings.Join(out, " ")
	}
	if got := titles(160); !strings.Contains(got, "CONFIDENCE") || !strings.Contains(got, "CATEGORY") {
		t.Errorf("a wide terminal should draw every column, got %q", got)
	}
	for _, width := range []int{60, 70, 80, 100} {
		got := titles(width)
		if !strings.Contains(got, "OBJECT") || !strings.Contains(got, "MESSAGE") {
			t.Errorf("width %d lost OBJECT or MESSAGE: %q", width, got)
		}
	}
	if got := titles(80); strings.Contains(got, "CONFIDENCE") || strings.Contains(got, "CATEGORY") {
		t.Errorf("80 columns should drop CONFIDENCE and CATEGORY first, got %q", got)
	}
}

// scrollHealth presses key n times, rendering after each press the way the
// Bubble Tea runtime does, so the offset the view settles on carries into the
// next key.
func scrollHealth(t *testing.T, m *Model, key string, n int) string {
	t.Helper()
	var view string
	for range n {
		press(t, m, key)
		view = ansi.Strip(m.View())
	}
	return view
}

// TestHealthPaneScrollStopsAtTheEnd pins issue #467: "j" past the last
// finding kept counting while the screen stood still, so "k" then did
// nothing for as many presses; "G" did not jump; and the column header
// scrolled away with the rows.
func TestHealthPaneScrollStopsAtTheEnd(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 100, 20)
	m.View()

	end := scrollHealth(t, m, "G", 1)
	if !strings.Contains(end, "app-29") {
		t.Fatalf("G did not reach the last finding:\n%s", end)
	}
	if !strings.Contains(end, "SEVERITY") || !strings.Contains(end, "1 critical") {
		t.Fatalf("scrolling took the summary or column header off screen:\n%s", end)
	}
	if overshot := scrollHealth(t, m, "j", 50); overshot != end {
		t.Fatalf("j past the end changed the view:\n%s", overshot)
	}
	if back := scrollHealth(t, m, "k", 1); back == end {
		t.Fatal("one k after scrolling past the end did not move the view")
	}
}

// TestHistoryScrollLeavesTheBrowseTableAlone pins issue #466: the Health and
// Trends panes scrolled the browse table's own offset, so after Esc the table
// was scrolled past its rows and the cursor was off screen.
func TestHistoryScrollLeavesTheBrowseTableAlone(t *testing.T) {
	t.Parallel()
	monochrome(t)
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	m.width, m.height = 100, 20
	before := onlyCursorLine(t, m.View())

	press(t, m, "H")
	m.historyPane = historyPaneHealth
	m.historyHealth, m.historyHealthErr = healthFixture(), nil
	scrollHealth(t, m, "j", 40)
	press(t, m, "esc")

	if after := onlyCursorLine(t, m.View()); after != before {
		t.Fatalf("browse cursor row after History is %q, want %q", after, before)
	}
}

// TestHealthNamesTheVCenterOfEachFinding checks that two findings about
// same-named objects on two vCenters say which vCenter each is on
// (issue #476).
func TestHealthNamesTheVCenterOfEachFinding(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 140, 30)
	for i, ctx := range []string{"prod-vc", "edge-vc"} {
		m.historyHealth.Findings[30+i].Object.Name = "DVS-Production"
		m.historyHealth.Findings[30+i].Object.Context = ctx
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"VCENTER", "prod-vc", "edge-vc"} {
		if !strings.Contains(view, want) {
			t.Fatalf("health pane lacks %q:\n%s", want, view)
		}
	}
}

// TestHealthEnterOpensTheWholeFinding checks that Enter shows the selected
// finding's full message, evidence and fix, and Esc returns to the list on
// the same finding (issue #476).
func TestHealthEnterOpensTheWholeFinding(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 80, 24)
	long := "datastore is not accessible from any host in the cluster, so its VMs cannot be migrated until it is remounted"
	m.historyHealth.Findings[33].Message = long
	m.historyHealth.Findings[33].Object.Context = "prod-vc"
	m.historyHealth.Findings[33].Evidence = []health.Evidence{{Field: "accessible", Observed: "false", Expected: "true"}}
	m.historyHealth.Findings[33].Recommendation = "Remount the datastore."
	m.View()
	press(t, m, "enter")
	view := strings.Join(strings.Fields(ansi.Strip(m.View())), " ")
	for _, want := range []string{long, "prod-vc", "accessible false · expected true", "Remount the datastore.", "datastore-inaccessible"} {
		if !strings.Contains(view, want) {
			t.Fatalf("finding detail lacks %q:\n%s", want, ansi.Strip(m.View()))
		}
	}
	press(t, m, "esc")
	if m.mode != modeChanges || m.historyPane != historyPaneHealth || m.healthCursor != 0 {
		t.Fatalf("esc left the detail for mode %v pane %d cursor %d", m.mode, m.historyPane, m.healthCursor)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "SEVERITY") {
		t.Fatalf("esc did not return to the findings:\n%s", view)
	}
}

// TestHealthFilterNarrowsTheFindings checks that / narrows the findings,
// counts what it kept, stays in History on Tab, and that Esc clears it
// before it leaves History (issue #476).
func TestHealthFilterNarrowsTheFindings(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 100, 30)
	press(t, m, "/", "c", "d", "r", "o", "m", "tab")
	if m.mode != modeChanges || m.historyPane != historyPaneHealth {
		t.Fatalf("tab in the filter left the Health pane for mode %v", m.mode)
	}
	view := ansi.Strip(m.View())
	if strings.Contains(view, "app-0") || !strings.Contains(view, "db-02") || !strings.Contains(view, "3 of 34 findings") {
		t.Fatalf("filter did not keep just the CD-ROM findings:\n%s", view)
	}
	press(t, m, "esc")
	if m.mode != modeChanges || m.filter.Value() != "" {
		t.Fatalf("esc left mode %v with filter %q, want the filter cleared first", m.mode, m.filter.Value())
	}
}

// TestHealthCoverageSitsBesideTheSummary checks that the vCenters Health
// could not read and its unevaluated rules are named next to the verdict,
// above the findings (issue #476).
func TestHealthCoverageSitsBesideTheSummary(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 100, 30)
	m.healthMissed = []string{"dr-site"}
	m.historyHealth.Rules = []health.RuleStatus{{Rule: "datastore-zombie-vmdk", Status: "not-evaluated", Result: "unknown", Reason: "orphan coverage is incomplete"}}
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	coverage, header := -1, -1
	for i, line := range lines {
		if coverage < 0 && strings.Contains(line, "not collected: dr-site") && strings.Contains(line, "1 rule not evaluated") {
			coverage = i
		}
		if header < 0 && strings.Contains(line, "SEVERITY") {
			header = i
		}
	}
	if coverage < 0 || header < 0 || coverage > header {
		t.Fatalf("coverage line at %d, findings header at %d:\n%s", coverage, header, strings.Join(lines, "\n"))
	}
}

func TestHistorySeparatesOperationalAndMigrationEvidence(t *testing.T) {
	t.Parallel()
	m := healthPaneModel(t, 80, 24)
	full := *m.historyHealth
	full.Rules = []health.RuleStatus{{Rule: "cdrom-connected", Result: "unknown", Reason: "missing devices"}, {Rule: "datastore-inaccessible", Result: "fail"}}
	ops, migration := splitHealth(full)
	m.historyHealth, m.migrationHealth = &ops, &migration
	m.migrationVerdict = health.Readiness(full).Verdict
	view := func() string { return ansi.Strip(m.View()) }
	if ops.Counts.Total != 1 || migration.Counts.Total != 33 || len(ops.Rules) != 1 || len(migration.Rules) != 1 || len(full.Findings) != 34 {
		t.Fatal(ops.Counts, migration.Counts)
	}
	if v := view(); !strings.Contains(v, "1 critical") || strings.Contains(v, "BLOCKED") || strings.Contains(v, "not evaluated") || strings.Contains(v, "cdrom-connected") {
		t.Fatal(v)
	}
	press(t, m, "M")
	if v := view(); !strings.Contains(v, "Migration · BLOCKED") || !strings.Contains(v, "1 rule not evaluated") || !strings.Contains(v, "cdrom-connected") || strings.Contains(v, "vsan-archive") {
		t.Fatal(v)
	}
	press(t, m, "enter", "esc", "esc")
	if m.showMigration || m.healthDetail || m.historyPane != historyPaneHealth || !strings.Contains(view(), "Health · Operations") {
		t.Fatal(view())
	}
	press(t, m, "M", "tab")
	if m.showMigration || m.historyPane != historyPaneChanges {
		t.Fatal(view())
	}
}
