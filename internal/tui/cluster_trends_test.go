package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func clusterHistoryFixture() *dashboardBackend {
	return &dashboardBackend{fakeBackend: twoHealthy(), groups: []vsphere.GroupHistory{
		{ComputeGroup: vsphere.ComputeGroup{Name: "compute", Path: "/Taipei/host/compute"}, Hosts: 1, VMs: 41, CPU: vsphere.HostUsage{Values: []float64{42, 74}}},
	}}
}

func TestClusterTrendsFromDashboard(t *testing.T) {
	t.Parallel()
	b := clusterHistoryFixture()
	inv := b.inventories["prod"]
	other := inv.Clusters[0]
	other.ID = "prod-cl-2"
	other.Path = "/Taipei/host/folder/compute"
	inv.Clusters = append(inv.Clusters, other)
	b.groups = append(b.groups, vsphere.GroupHistory{ComputeGroup: vsphere.ComputeGroup{Name: other.Name, Path: other.Path}, CPU: vsphere.HostUsage{Values: []float64{11, 15}}})
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.dashboardPage = performancePage
	press(t, m, "0", "4", "enter", "3")
	if view := ansi.Strip(m.View()); m.mode != modeDetail || !strings.Contains(view, "[3 Trends]") || !strings.Contains(view, "last 74.0%") {
		t.Fatal(view)
	}
	press(t, m, "0", "right", "2", "3")
	if view := ansi.Strip(m.View()); !strings.Contains(view, other.Path) || !strings.Contains(view, "last 15.0%") || len(b.reads) != 1 {
		t.Fatal(view, b.reads)
	}
	press(t, m, ">", "esc")
	if m.mode != modeBrowse || mustRow(t, m).cluster.Path != other.Path || !strings.Contains(m.View(), "24h") || len(b.reads) != 2 {
		t.Fatal(m.View(), b.reads)
	}
	press(t, m, "0")
	if !strings.Contains(m.View(), "24h") {
		t.Fatal(m.View())
	}
}

func TestDashboardFocusesHighestCluster(t *testing.T) {
	b := clusterHistoryFixture()
	inv := b.inventories["prod"]
	other := inv.Clusters[0]
	other.Name, other.Path, other.ID = "west", "/Taipei/host/west", "prod-cl-2"
	inv.Clusters = append(inv.Clusters, other)
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.width, m.height = 100, 30
	m.dashboardPage = performancePage
	press(t, m, "0")
	data := &m.dashboard.data
	data.CPU.Values = []float64{60, 30}
	data.Memory.Values = []float64{50, 65}
	data.Groups = append(data.Groups, vsphere.GroupHistory{
		ComputeGroup: vsphere.ComputeGroup{Name: other.Name, Path: other.Path},
		Memory:       vsphere.HostUsage{Values: []float64{91, 82}},
	})
	if v := ansi.Strip(m.View()); !strings.Contains(v, "82.0%  west") || strings.Contains(v, "91.0%") {
		t.Fatal(v)
	}
	press(t, m, "4")
	if m.kind != vsphere.KindCluster || mustRow(t, m).cluster.Path != other.Path || len(b.reads) != 1 {
		t.Fatal(m.View(), b.reads)
	}
	press(t, m, ">")
	if !strings.Contains(m.View(), "24h") || len(b.reads) != 2 || strings.Contains(m.View(), "82.0%") {
		t.Fatal(m.View(), b.reads)
	}
}

func TestClusterTrendsFollowsFleetRow(t *testing.T) {
	t.Parallel()
	b := clusterHistoryFixture()
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	press(t, m, "R", "a", "4", "enter")
	if len(b.reads) != 0 {
		t.Fatal("summary started a query")
	}
	press(t, m, "3")
	first := mustRow(t, m).context
	if len(b.reads) != 1 || b.reads[0] != first {
		t.Fatal(first, b.reads)
	}
	press(t, m, ">", "right")
	second := mustRow(t, m).context
	if second == first || len(b.reads) != 3 || b.reads[2] != second || !strings.Contains(m.View(), "24h") {
		t.Fatal(first, second, b.reads, m.View())
	}
	b.groups = nil
	press(t, m, "r")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "No matching hosts") || strings.Contains(view, "last 74.0%") {
		t.Fatal(view)
	}
	press(t, m, "esc")
	if !m.allScope || m.mode != modeBrowse {
		t.Fatal("lost fleet scope")
	}
}

func TestClusterTrendsAvailability(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	press(t, m, "4", "enter", "3")
	if m.cl.page != 0 || strings.Contains(m.View(), "3 Trends") {
		t.Fatal(m.View())
	}
	host := vsphere.ComputeGroup{Name: "solo", Standalone: true, Path: "/dc/host/solo/solo"}
	c := &vsphere.Cluster{Name: "solo", Standalone: true, Location: vsphere.Location{Path: "/dc/host/solo"}}
	if !matchesGroup(c, host) {
		t.Fatal("standalone host missing")
	}
	c.Path = "/other/host/solo"
	if matchesGroup(c, host) {
		t.Fatal("matched another datacenter")
	}
}
