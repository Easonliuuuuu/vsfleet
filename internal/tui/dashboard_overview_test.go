package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/health"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

type alarmFake struct {
	*dashboardBackend
	list  vsphere.AlarmList
	err   error
	calls []string
}

func (b *alarmFake) ListAlarms(_ context.Context, cc *config.Context) (vsphere.AlarmList, error) {
	b.calls = append(b.calls, cc.Name)
	return b.list, b.err
}

func triggered(status, name, kind, id, entity string) vsphere.TriggeredAlarm {
	return vsphere.TriggeredAlarm{
		Alarm:    vsphere.Alarm{Name: name, Status: status, Entity: entity, EntityType: kind},
		EntityID: id, Since: dashNow,
	}
}

func overviewModel(t *testing.T, list vsphere.AlarmList) (*Model, *alarmFake) {
	t.Helper()
	b := &alarmFake{dashboardBackend: &dashboardBackend{fakeBackend: twoHealthy()}, list: list}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	return m, b
}

// Fifty alarms must not push anything else off the page, and a cut list still
// accounts for every one of them.
func TestOverviewGroupsManyAlarms(t *testing.T) {
	t.Parallel()
	var list vsphere.AlarmList
	for i := range 40 {
		list.Alarms = append(list.Alarms, triggered("red", "VM CPU usage", "VirtualMachine", fmt.Sprintf("vm-%d", i), fmt.Sprintf("app-%02d", i)))
	}
	for i := range 10 {
		list.Alarms = append(list.Alarms, triggered("yellow", fmt.Sprintf("Custom alarm %d", i), "HostSystem", "h", "esxi-01"))
	}
	m, _ := overviewModel(t, list)
	press(t, m, "0")
	for _, size := range [][2]int{{40, 10}, {60, 20}, {80, 24}, {120, 34}, {160, 45}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m.width, m.height = size[0], size[1]
			view := ansi.Strip(m.View())
			lines := strings.Split(view, "\n")
			if len(lines) != m.height {
				t.Fatalf("height %d, want %d:\n%s", len(lines), m.height, view)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > m.width {
					t.Fatalf("overflow: %q", line)
				}
			}
			want := []string{"VCENTER ALARMS", "40 red · 10 yellow", "VSFLEET CHECKS"}
			if m.height >= 20 {
				want = append(want, "VM CPU usage", "Storage")
			}
			for _, w := range want {
				if !strings.Contains(view, w) {
					t.Errorf("missing %q:\n%s", w, view)
				}
			}
			if m.height == 24 && !strings.Contains(view, "more problems,") {
				t.Errorf("cut list does not say so:\n%s", view)
			}
		})
	}
}

// An empty list may only claim health when the read could see everything.
func TestOverviewEmptyAlarmsWording(t *testing.T) {
	t.Parallel()
	acked := triggered("red", "Host TPM attestation alarm", "HostSystem", "h", "esxi-01")
	acked.Acknowledged = true
	for _, tt := range []struct {
		name string
		list vsphere.AlarmList
		err  error
		want string
	}{
		{"clear", vsphere.AlarmList{}, nil, "No triggered alarms"},
		{"hidden host", vsphere.AlarmList{HostsHidden: true}, nil, "this account can see"},
		{"acknowledged", vsphere.AlarmList{Alarms: []vsphere.TriggeredAlarm{acked}}, nil, "Every triggered alarm is acknowledged"},
		{"failed", vsphere.AlarmList{}, errors.New("permission denied"), "Alarms not read: permission denied"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, b := overviewModel(t, tt.list)
			b.err = tt.err
			press(t, m, "0")
			view := ansi.Strip(m.View())
			if !strings.Contains(view, tt.want) || (tt.name != "clear" && strings.Contains(view, "No triggered alarms")) {
				t.Fatalf("want %q:\n%s", tt.want, view)
			}
		})
	}
}

func TestOverviewAlarmReads(t *testing.T) {
	t.Parallel()
	list := vsphere.AlarmList{Alarms: []vsphere.TriggeredAlarm{triggered("red", "Host CPU usage", "HostSystem", "h", "esxi-01")}}
	m, b := overviewModel(t, list)
	press(t, m, "0", "down", "up")
	if len(b.calls) != 1 {
		t.Fatalf("reads = %v, want one per inventory load", b.calls)
	}
	b.list, b.err = vsphere.AlarmList{}, errors.New("timed out")
	press(t, m, "r")
	view := ansi.Strip(m.View())
	if len(b.calls) != 2 || !strings.Contains(view, "Host CPU usage") || !strings.Contains(view, "refresh failed") {
		t.Fatalf("failed refresh lost the last list (%v):\n%s", b.calls, view)
	}
	stale := alarmsMsg{cc: m.current().cc, generation: m.current().alarms.generation - 1, at: dashNow}
	m.Update(stale)
	if len(m.current().alarms.list.Alarms) != 1 {
		t.Fatal("accepted a late reply")
	}
	b.err = nil
	press(t, m, "a")
	for _, name := range b.calls {
		if name != "prod" {
			t.Fatalf("all-vCenters view read alarms from unloaded %s", name)
		}
	}
}

func TestOverviewOpensAffectedObjects(t *testing.T) {
	t.Parallel()
	m, b := overviewModel(t, vsphere.AlarmList{})
	inv := b.inventories["prod"]
	base := inv.VMs[0]
	inv.VMs = nil
	for i := range 4 {
		vm := base
		vm.ID, vm.Name = fmt.Sprintf("vm-%d", i), fmt.Sprintf("app-%d", i)
		inv.VMs = append(inv.VMs, vm)
	}
	b.list.Alarms = []vsphere.TriggeredAlarm{
		triggered("red", "Memory Exhaustion", "Folder", "group-d1", "vCenter"),
		triggered("red", "VM CPU usage", "VirtualMachine", "vm-1", "app-1"),
		triggered("red", "VM CPU usage", "VirtualMachine", "vm-3", "app-3"),
	}
	press(t, m, "0", "r", "enter")
	if m.mode != modeDashboard || !strings.Contains(m.message, "no resource tab lists vCenter") {
		t.Fatalf("mode %v, message %q", m.mode, m.message)
	}
	press(t, m, "down", "enter")
	if rows := m.rows(); m.mode != modeBrowse || m.kind != vsphere.KindVM || len(rows) != 2 || rows[0].vm.Name != "app-1" || rows[1].vm.Name != "app-3" {
		t.Fatalf("mode %v kind %v:\n%s", m.mode, m.kind, m.View())
	}
	press(t, m, "esc")
	if m.mode != modeDashboard || m.jump != nil || !strings.Contains(ansi.Strip(m.View()), "▸ ✕ VM CPU usage") {
		t.Fatalf("esc did not return to the same row:\n%s", m.View())
	}
	press(t, m, "A", "end", "enter")
	if rows := m.rows(); m.mode != modeBrowse || len(rows) != 1 || rows[0].vm.Name != "app-3" {
		t.Fatalf("alarm list opened the wrong object:\n%s", m.View())
	}
	press(t, m, "esc", "esc")
	if m.mode != modeDashboard || m.overview.listed {
		t.Fatal("esc did not close the alarm list first")
	}
}

// A finding vCenter already reports is dropped; one whose alarm fires on
// another object, or under a custom name, stays.
func TestCheckProblemsSkipAlarmedFindings(t *testing.T) {
	t.Parallel()
	finding := func(rule, kind, id string) health.Finding {
		return health.Finding{Rule: rule, Severity: health.SeverityCritical, Object: health.Object{Kind: kind, ID: id, Name: id}}
	}
	st := newContextState(&config.Context{Name: "prod"})
	st.inv = &vsphere.Inventory{Clusters: []vsphere.Cluster{{ID: "domain-c1", Name: "compute"}}}
	st.alarms.list.Alarms = []vsphere.TriggeredAlarm{
		triggered("yellow", "Datastore usage on disk", "Datastore", "ds-1", "ds-1"),
		triggered("red", "Our disk alarm", "Datastore", "ds-2", "ds-2"),
		triggered("red", "Insufficient vSphere HA failover resources", "ClusterComputeResource", "domain-c1", "compute"),
	}
	warning := finding("datastore-space-low", "datastore", "ds-4")
	warning.Severity = health.SeverityWarning
	byName := finding("ha-failover-capacity-low", "cluster", "")
	byName.Object.Name = "compute"
	got := checkProblems(st, []health.Finding{
		finding("datastore-space-low", "datastore", "ds-1"),
		finding("datastore-space-low", "datastore", "ds-2"),
		finding("datastore-space-low", "datastore", "ds-3"),
		warning, byName,
		finding("vm-inaccessible", "vm", "vm-1"),
		finding("vm-orphaned", "vm", "vm-2"),
		finding("vm-orphaned", "vm", "vm-1"),
	})
	var rows []string
	for _, p := range got {
		var ids []string
		for _, o := range p.objects {
			ids = append(ids, o.id)
		}
		rows = append(rows, p.name+": "+strings.Join(ids, ","))
	}
	want := "Datastore space low: ds-2,ds-3|VM inaccessible, invalid or orphaned: vm-1,vm-2"
	if strings.Join(rows, "|") != want {
		t.Fatalf("got %q, want %q", rows, want)
	}
}

// Capacity totals that leave objects out must say so at every width.
func TestOverviewKeepsCoverage(t *testing.T) {
	t.Parallel()
	m, b := overviewModel(t, vsphere.AlarmList{})
	inv := b.inventories["prod"]
	for i := range 1000 {
		inv.Datastores = append(inv.Datastores, vsphere.Datastore{ID: fmt.Sprint(i), Name: fmt.Sprintf("a-datastore-with-a-very-long-name-%d", i), Accessible: i > 0, CapacityBytes: 1 << 40, FreeBytes: 1 << 30})
	}
	press(t, m, "0", "r")
	for _, w := range []int{60, 80, 100, 110, 120, 160} {
		m.width, m.height = w, 30
		if view := ansi.Strip(m.View()); !strings.Contains(view, "1000/1001 ") {
			t.Errorf("width %d lost the datastore coverage:\n%s", w, view)
		}
	}
}

// Enter opens every line that shows where it leads, and Esc returns to it.
func TestOverviewHeadingsOpenLists(t *testing.T) {
	t.Parallel()
	b := &alarmFake{dashboardBackend: &dashboardBackend{fakeBackend: twoHealthy()}}
	b.list.Alarms = []vsphere.TriggeredAlarm{triggered("red", "Host CPU usage", "HostSystem", "h", "esxi-01")}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	m.width, m.height = 100, 30
	press(t, m, "0")
	cursor := func(want string) {
		t.Helper()
		for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
			if strings.HasPrefix(line, "▸") {
				if !strings.Contains(line, want) {
					t.Fatalf("cursor on %q, want %q", line, want)
				}
				return
			}
		}
		t.Fatalf("no cursor:\n%s", m.View())
	}
	cursor("Host CPU usage")

	press(t, m, "up")
	cursor("→ All alarms")
	press(t, m, "enter")
	if !m.overview.listed {
		t.Fatal("alarm heading did not open the list")
	}
	press(t, m, "esc")
	cursor("→ All alarms")

	for _, tt := range []struct {
		down int
		want string
		pane int
	}{{2, "→ Health", historyPaneHealth}, {1, "→ Trends", historyPaneTrends}, {1, "→ Changes", historyPaneChanges}} {
		for range tt.down {
			press(t, m, "down")
		}
		cursor(tt.want)
		press(t, m, "enter")
		if m.mode != modeChanges || m.historyPane != tt.pane {
			t.Fatalf("%s opened mode %v pane %v", tt.want, m.mode, m.historyPane)
		}
		press(t, m, "esc")
		cursor(tt.want)
	}

	// The letters still work without being on the page.
	view := ansi.Strip(m.View())
	for _, hint := range []string{"F all", "D all", "D changes", "A all"} {
		if strings.Contains(view, hint) {
			t.Errorf("page still advertises %q", hint)
		}
	}
	press(t, m, "F")
	if m.mode != modeChanges || m.historyPane != historyPaneHealth {
		t.Fatal("F stopped working")
	}
}

// Old evidence must not pass for current: the age outlasts everything else on
// a narrow heading.
func TestOverviewChecksKeepCaptureAge(t *testing.T) {
	t.Parallel()
	b := &alarmFake{dashboardBackend: &dashboardBackend{fakeBackend: twoHealthy()}}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	m.backend = b
	press(t, m, "0")
	m.insights.summary = dashboardSummary{healthSource: "#24 · 26 Jul 2026", healthAt: dashNow.AddDate(0, 0, -42), warnings: 1411}
	for _, w := range []int{40, 50, 60, 70, 80, 120} {
		m.width, m.height = w, 24
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "42 days ago") {
			t.Errorf("width %d lost the capture age:\n%s", w, view)
		}
		if w >= 60 && !strings.Contains(view, "1411 warn") {
			t.Errorf("width %d lost the warning count:\n%s", w, view)
		}
	}
}
