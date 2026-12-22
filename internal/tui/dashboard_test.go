package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestDashboardCapacityUsesMatchingInventory(t *testing.T) {
	b := twoHealthy()
	inv := b.inventories["prod"]
	inv.Hosts = []vsphere.Host{
		{ID: "small", Cluster: "compute", ConnectionState: "connected", TotalCPUMHz: 1000, CPUUsageMHz: 900, MemoryMB: 1024, MemoryUsageMB: 0, Datastores: []string{"nvme-01"}},
		{ID: "standalone", ConnectionState: "connected", TotalCPUMHz: 9000, CPUUsageMHz: 1800, MemoryMB: 3072, MemoryUsageMB: 2048, Datastores: []string{"nvme-01"}},
		{ID: "offline", ConnectionState: "disconnected", TotalCPUMHz: 5000, MemoryMB: 4096},
	}
	inv.Datastores = append(inv.Datastores, vsphere.Datastore{ID: "unavailable", CapacityBytes: 4 << 40})
	m := newTestModel(t, b, Options{Current: "prod"})
	m.dashboardPage = capacityPageID
	press(t, m, "0")
	c := capacityForDashboard(m.current())
	if c.cpu.percent() != "27%" || c.memory.percent() != "50%" || c.storage.total != 8<<40 || c.storage.percent() != "75%" {
		t.Fatalf("unexpected capacity: %+v", c)
	}
	for _, want := range []string{"27%", "50%", "75%", "2/3", "1/2"} {
		if !strings.Contains(m.View(), want) {
			t.Fatalf("missing %s:\n%s", want, m.View())
		}
	}
}

func TestDashboardScopeAndNavigation(t *testing.T) {
	b := twoHealthy()
	m := newTestModel(t, b, Options{Current: "prod", Assessment: &assessment.Service{Store: twoContextStore(t)}})
	press(t, m, "0", "H")
	if m.mode != modeChanges || m.historyPane != historyPaneTrends {
		t.Fatal("dashboard did not open stored trends")
	}
	press(t, m, "esc", "a")
	if m.mode != modeDashboard || !m.allScope || !strings.Contains(m.View(), "not loaded") || b.calls["customer-a"] != 0 {
		t.Fatalf("expected cache-only fleet:\n%s", m.View())
	}
	press(t, m, "up", "enter")
	if m.mode != modeDashboard || m.scopeName() != "customer-a" || m.allScope {
		t.Fatal("fleet selection did not open dashboard")
	}
	press(t, m, "c", "down", "enter")
	if m.mode != modeDashboard || m.scopeName() != "prod" {
		t.Fatal("context selection lost dashboard")
	}
	press(t, m, "?", "esc", "4")
	if m.mode != modeBrowse || m.kind != vsphere.KindCluster {
		t.Fatal("lost resource navigation")
	}
	press(t, m, "0", "esc")
	if m.mode != modeBrowse || m.kind != vsphere.KindCluster {
		t.Fatal("Esc lost previous resource tab")
	}
}

func TestDashboardCoverageAndLayout(t *testing.T) {
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	m.dashboardPage = capacityPageID
	press(t, m, "0")
	st := m.current()
	for _, k := range []vsphere.Kind{vsphere.KindHost, vsphere.KindDatastore} {
		st.kind(k).loadedAt = time.Date(2026, 1, 1, 8, 30, 0, 0, time.Local)
	}
	m.width, m.height = 80, 24
	if !strings.Contains(m.View(), "1 cluster · 1 host · 2 VMs · 1 datastore") {
		t.Fatalf("inventory counts missing:\n%s", m.View())
	}
	if !strings.Contains(m.View(), "0 Dashboard") {
		t.Fatal("dashboard key missing from tab bar")
	}
	st.kind(vsphere.KindHost).err = errors.New("synthetic failure")
	st.kind(vsphere.KindDatastore).loaded = false
	for _, want := range []string{"refresh failed", "2026-01-01 08:30:00", "not loaded", "stale"} {
		if !strings.Contains(m.View(), want) {
			t.Fatalf("missing %s:\n%s", want, m.View())
		}
	}
	if strings.Contains(m.View(), "75%") {
		t.Fatal("unloaded datastore contributed usage")
	}
	for _, all := range []bool{false, true} {
		m.allScope = all
		for _, size := range [][2]int{{40, 10}, {60, 20}, {80, 24}, {140, 40}} {
			m.width, m.height = size[0], size[1]
			lines := strings.Split(m.View(), "\n")
			if len(lines) != m.height {
				t.Fatalf("height %d, want %d", len(lines), m.height)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > m.width {
					t.Fatalf("overflow at %d: %q", m.width, line)
				}
			}
		}
	}
}

// Each page's keys sit under that page's heading, not general ones.
func TestDashboardHelpGroupsKeysByPage(t *testing.T) {
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.width, m.height = 80, 24
	press(t, m, "0", "?")
	view := ansi.Strip(m.View())
	section := func(title string) string {
		_, after, ok := strings.Cut(view, title)
		if !ok {
			t.Fatalf("no %s section:\n%s", title, view)
		}
		return after
	}
	for _, tt := range []struct{ title, want string }{
		{"Capacity", "resource audit"},
		{"Performance", "compare clusters"},
		{"Navigation", "contexts"},
	} {
		if !strings.Contains(section(tt.title), tt.want) {
			t.Errorf("%s section lacks %q:\n%s", tt.title, tt.want, view)
		}
	}
	if n := len(strings.Split(view, "\n")); n != m.height {
		t.Fatalf("help is %d lines at height %d:\n%s", n, m.height, view)
	}
}
