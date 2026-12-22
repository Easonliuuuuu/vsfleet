package tui

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

type dashboardBackend struct {
	*fakeBackend
	groups []vsphere.GroupHistory
	reads  []string
	err    error
}

func (b *dashboardBackend) Now() time.Time { return dashNow }
func (b *dashboardBackend) HostPerfHistory(_ context.Context, cc *config.Context, hosts []vsphere.HistoryHost, window time.Duration, interval int, now time.Time) (vsphere.HostHistory, error) {
	b.reads = append(b.reads, cc.Name)
	data := vsphere.HostHistory{Groups: b.groups, Hosts: len(hosts)}
	for i := 0; i < int(window.Seconds())/interval; i++ {
		data.CPU.Values = append(data.CPU.Values, 25+float64(i%20))
		data.Memory.Values = append(data.Memory.Values, 60)
	}
	data.CPU.Values[0] = math.NaN()
	data.Memory.Partial = 2
	return data, b.err
}

func TestDashboardPerformanceNavigation(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.dashboardPage = performancePage
	press(t, m, "0")
	for i, rng := range perfRanges {
		if i > 0 {
			press(t, m, ">")
		}
		for _, size := range [][2]int{{40, 10}, {60, 20}, {80, 24}, {140, 40}} {
			m.width, m.height = size[0], size[1]
			view := ansi.Strip(m.View())
			if !strings.Contains(view, rng.label) || !strings.Contains(view, "Memory") || !strings.Contains(view, "CPU") || len(strings.Split(view, "\n")) != m.height {
				t.Fatalf("bad dashboard:\n%s", view)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) > m.width {
					t.Fatalf("overflow: %s", line)
				}
			}
			if m.width >= 80 {
				for _, want := range []string{"peak 44.0%", "avg 60.0%", "1 missing", "2 partial", "prod"} {
					if !strings.Contains(view, want) {
						t.Fatalf("missing %s:\n%s", want, view)
					}
				}
			}
		}
	}
	press(t, m, "tab")
	if len(b.reads) != 5 || !strings.Contains(m.View(), "[Overview]") {
		t.Fatalf("unexpected reads: %v", b.reads)
	}
	press(t, m, "shift+tab")
	reads := len(b.reads)
	press(t, m, "a")
	if len(b.reads) != reads {
		t.Fatal("fleet comparison launched a query")
	}
	press(t, m, "up", "enter")
	if len(b.reads) != reads+1 || b.reads[reads] != "customer-a" {
		t.Fatalf("scope: %v", b.reads)
	}
}

func TestDashboardPerformanceRefresh(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.dashboardPage = performancePage
	press(t, m, "0")
	old := m.dashboard.generation
	b.err = errors.New("reading timed out")
	press(t, m, "r")
	if !strings.Contains(m.View(), "reading timed out") || !strings.Contains(m.View(), "peak 44.0%") {
		t.Fatalf("lost cached data: %s", m.View())
	}
	m.Update(dashboardPerfMsg{generation: old})
	if !errors.Is(m.dashboard.err, b.err) {
		t.Fatal("accepted stale response")
	}
	press(t, m, "a")
	m.Update(dashboardTick(old))
	if len(b.reads) != 2 {
		t.Fatal("refreshed while closed")
	}
}

func TestDashboardTimerFollowsVisibleRange(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.refreshInterval = DefaultRefreshInterval
	var ticks []tea.Msg
	var delays []time.Duration
	m.vmPerfAfter = func(wait time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		ticks = append(ticks, fn(dashNow))
		delays = append(delays, wait)
		return nil
	}
	m.dashboardPage = performancePage
	press(t, m, "0", ">")
	if len(delays) != 2 || delays[0] != 20*time.Second || delays[1] != 5*time.Minute {
		t.Fatalf("refresh cadence: %v", delays)
	}
	drive(t, m, discard(m.Update(ticks[0])))
	if len(b.reads) != 2 {
		t.Fatal("old range tick started a read")
	}
	drive(t, m, discard(m.Update(ticks[1])))
	if len(b.reads) != 3 || len(ticks) != 3 {
		t.Fatal("visible range did not refresh")
	}
	press(t, m, "a")
	drive(t, m, discard(m.Update(ticks[2])))
	if len(b.reads) != 3 || len(ticks) != 3 {
		t.Fatal("closed charts kept refreshing")
	}
}

func TestDashboardCancelsPendingRead(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.dashboardPage = performancePage
	m.mode = modeDashboard
	pending := m.ensureDashboardPerf(false)
	if pending == nil || m.ensureDashboardPerf(true) != nil {
		t.Fatal("expected exactly one outstanding query")
	}
	press(t, m, "esc")
	m.Update(pending())
	if !m.dashboard.asOf.IsZero() || m.dashboard.cancel != nil {
		t.Fatal("closed chart accepted a late response")
	}
}

func TestDashboardClusterComparison(t *testing.T) {
	t.Parallel()
	a := computeGroup(&vsphere.Host{Location: vsphere.Location{Path: "/east/host/web/h1"}, Name: "h1", Cluster: "web"})
	b := computeGroup(&vsphere.Host{Location: vsphere.Location{Path: "/west/host/web/h2"}, Name: "h2", Cluster: "web"})
	if a == b || a.Path != "/east/host/web" {
		t.Fatalf("group identities %v %v", a, b)
	}
	backend := &dashboardBackend{fakeBackend: twoHealthy(), groups: []vsphere.GroupHistory{
		{ComputeGroup: a, Hosts: 2, VMs: 18, CPU: vsphere.HostUsage{Values: []float64{50, math.NaN()}, Partial: 1}},
		{ComputeGroup: b, Hosts: 1, VMs: 9, CPU: vsphere.HostUsage{Values: []float64{30, 70}}},
		{ComputeGroup: computeGroup(&vsphere.Host{Name: "solo", Location: vsphere.Location{Path: "/solo"}}), Hosts: 1},
	}}
	m := newTestModel(t, backend.fakeBackend, Options{Current: "prod"})
	m.backend = backend
	m.width, m.height = 80, 24
	m.dashboardPage = performancePage
	press(t, m, "0")
	m.dashboard.data.CPU.Values = []float64{60, 70}
	if g, f, v, ok := m.dashboard.busiest(); !ok || g != b || f != cpuChart || v != 70 {
		t.Fatal(g, f, v)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "[4] Clusters") || strings.Contains(view, "Enter trends") || strings.Contains(view, "Host · solo") {
		t.Fatal(view)
	}
	press(t, m, "down", "enter")
	if m.mode != modeDashboard {
		t.Fatal("dashboard still selects clusters")
	}
	backend.groups = backend.groups[:1]
	press(t, m, "r")
	if _, _, _, ok := m.dashboard.busiest(); ok {
		t.Fatal("reused old reading")
	}
}

func TestDashboardVMPlacement(t *testing.T) {
	t.Parallel()
	st := newContextState(&config.Context{Name: "prod"})
	st.inv = &vsphere.Inventory{
		Hosts: []vsphere.Host{{ID: "h1", Name: "same", Cluster: "east", VMCount: 2}, {ID: "h2", Name: "same", Cluster: "west"}},
		VMs:   []vsphere.VM{{RuntimeHostID: "h1"}, {RuntimeHostID: "h1", IsTemplate: true}, {RuntimeHostID: "gone"}},
	}
	p := dashboardPerf{}
	for i := range st.inv.Hosts {
		p.data.Groups = append(p.data.Groups, vsphere.GroupHistory{ComputeGroup: computeGroup(&st.inv.Hosts[i])})
	}
	p.updateVMCounts(st)
	if got := groupVMCount(p.data.Groups[0]); got != "—" {
		t.Fatal(got)
	}
	vm := st.kind(vsphere.KindVM)
	vm.loaded, vm.loadedAt = true, dashNow
	p.updateVMCounts(st)
	if p.data.Groups[0].VMs != 1 || p.data.Groups[1].VMs != 0 || p.unplaced != 1 {
		t.Fatal(p.data.Groups, p.unplaced)
	}
	vm.loadedAt = dashNow.Add(time.Second)
	st.inv.VMs[0].RuntimeHostID = "h2"
	p.updateVMCounts(st)
	if p.data.Groups[0].VMs != 0 || p.data.Groups[1].VMs != 1 {
		t.Fatal(p.data.Groups)
	}
}

func TestDashboardLastSampleCoverage(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.width, m.height = 80, 24
	m.dashboardPage = performancePage
	press(t, m, "0", ">")
	data := &m.dashboard.data
	data.Hosts = 2
	at := dashNow.Add(-time.Hour)
	data.CPU = vsphere.HostUsage{Values: []float64{13, math.NaN()}, LatestAt: at, LatestHosts: 1, Partial: 1}
	data.Memory = vsphere.HostUsage{CounterMissing: true}
	view := ansi.Strip(m.View())
	for _, want := range []string{"last 13.0% · " + at.Local().Format("Jan 02 15:04") + " · 1/2 hosts", "Memory · counter unavailable", "1 missing · 1 partial interval"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q: %s", want, view)
		}
	}
}

// vCenter publishes samples late, so the final bucket is usually empty.
// Rows compare the bucket behind the vCenter's last reading instead.
func TestDashboardClusterRowsUseLatestReading(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	group := func(name string, cpu []float64, partial int) vsphere.GroupHistory {
		return vsphere.GroupHistory{
			ComputeGroup: computeGroup(&vsphere.Host{Name: name, Cluster: name, Location: vsphere.Location{Path: "/dc/host/" + name + "/h"}}),
			Hosts:        1,
			CPU:          vsphere.HostUsage{Values: cpu, Partial: partial},
			Memory:       vsphere.HostUsage{Values: []float64{nan, nan, nan}},
		}
	}
	tests := []struct {
		name         string
		groups       []vsphere.GroupHistory
		want, reject []string
	}{
		{
			name:   "rows read the vCenter's latest bucket",
			groups: []vsphere.GroupHistory{group("east", []float64{40, 55, nan}, 0), group("west", []float64{20, nan, nan}, 0)},
			want:   []string{"east", "55.0%"},
			reject: []string{"40.0%", "20.0%", "partial coverage"},
		},
		{
			name:   "legend appears with a partial row",
			groups: []vsphere.GroupHistory{group("east", []float64{40, 55, nan}, 1)},
			want:   []string{"55.0%*", "* partial coverage"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &dashboardBackend{fakeBackend: twoHealthy()}
			m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
			m.backend = b
			m.width, m.height = 100, 30
			inv := b.inventories["prod"]
			inv.Clusters[0].Name = "east"
			inv.Clusters[0].Path = tt.groups[0].Path
			press(t, m, "4")
			data := &m.dashboard.data
			data.CPU = vsphere.HostUsage{Values: []float64{30, 50, nan}}
			data.Memory = vsphere.HostUsage{Values: []float64{60, 60, nan}}
			data.Groups = tt.groups
			view := ansi.Strip(m.View())
			for _, want := range tt.want {
				if !strings.Contains(view, want) {
					t.Errorf("missing %q:\n%s", want, view)
				}
			}
			for _, reject := range tt.reject {
				if strings.Contains(view, reject) {
					t.Errorf("unexpected %q:\n%s", reject, view)
				}
			}
		})
	}
}

func TestClusterPlotLayout(t *testing.T) {
	t.Parallel()
	b := clusterHistoryFixture()
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
	m.width, m.height = 120, 34
	press(t, m, "4")
	for _, size := range [][3]int{{120, 34, 2}, {80, 24, 1}, {40, 10, 1}} {
		m.width, m.height = size[0], size[1]
		rows := m.clusterComparison(mustRow(t, m))
		if len(rows) != size[2] || !strings.Contains(rows[0], "CPU") {
			t.Fatal(rows)
		}
		for _, line := range rows {
			if ansi.StringWidth(line) > m.width {
				t.Fatal(line)
			}
		}
	}
}
