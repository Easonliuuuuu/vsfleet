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
	if len(b.reads) != 4 || !strings.Contains(m.View(), "[Capacity]") {
		t.Fatalf("unexpected reads: %v", b.reads)
	}
	press(t, m, "tab", "a")
	if len(b.reads) != 4 {
		t.Fatal("fleet comparison launched a query")
	}
	press(t, m, "up", "enter")
	if len(b.reads) != 5 || b.reads[4] != "customer-a" {
		t.Fatalf("scope: %v", b.reads)
	}
}

func TestDashboardPerformanceRefresh(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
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
	press(t, m, "tab")
	drive(t, m, discard(m.Update(ticks[2])))
	if len(b.reads) != 3 || len(ticks) != 3 {
		t.Fatal("capacity view continued refreshing charts")
	}
}

func TestDashboardCancelsPendingRead(t *testing.T) {
	t.Parallel()
	b := &dashboardBackend{fakeBackend: twoHealthy()}
	m := newTestModel(t, b.fakeBackend, Options{Current: "prod"})
	m.backend = b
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
	press(t, m, "0")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "—*") || !strings.Contains(view, "Host · solo") {
		t.Fatal(view)
	}
	press(t, m, "down", "enter", ">")
	if view := ansi.Strip(m.View()); !strings.Contains(view, b.Path) || !strings.Contains(view, "last 70.0%") || !strings.Contains(view, "24h") {
		t.Fatal(view)
	}
	press(t, m, "left")
	if !strings.Contains(m.View(), a.Path) {
		t.Fatal(m.View())
	}
	press(t, m, "right", "esc")
	if len(backend.reads) != 2 || m.dashboard.selected != b || !strings.Contains(m.View(), "2/3") || !strings.Contains(m.View(), "24h") {
		t.Fatal(m.View(), backend.reads)
	}
	backend.groups = backend.groups[:1]
	press(t, m, "enter", "r")
	if m.dashboard.expanded || m.dashboard.selected != a {
		t.Fatal("missing cluster silently replaced")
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
			press(t, m, "0")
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
	press(t, m, "0")
	g := m.dashboard.data.Groups[0]
	g.Name = "second"
	m.dashboard.data.Groups = append(m.dashboard.data.Groups[:1], g)
	press(t, m, "down")
	rows := m.dashboardGroups(6)
	if len(rows) != 6 || !strings.Contains(ansi.Strip(rows[4]), "▸ second") || !strings.Contains(ansi.Strip(rows[5]), "host") {
		t.Fatal(rows)
	}
	for _, i := range []int{1, 4} {
		if !strings.Contains(rows[i], "CPU") || !strings.Contains(rows[i], "Memory") || ansi.StringWidth(rows[i]) != m.width {
			t.Fatal(rows)
		}
	}
	compact := m.dashboardGroups(4)
	if len(compact) != 4 || !strings.Contains(ansi.Strip(compact[3]), "▸ second") {
		t.Fatal(compact)
	}
}
