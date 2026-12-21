package tui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/perf"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// Keep only the current performance window. Changing range or vCenter invalidates
// both the in-flight read and its scheduled refresh.
type dashboardPerf struct {
	selected         vsphere.ComputeGroup
	expanded         bool
	index            int
	cc               *config.Context
	rng              perfRange
	generation       uint64
	cancel           context.CancelFunc
	armed            bool
	vmRead, hostRead time.Time
	unplaced         int
	data             vsphere.HostHistory
	asOf             time.Time
	err              error
}

type dashboardPerfMsg struct {
	generation uint64
	data       vsphere.HostHistory
	asOf       time.Time
	err        error
}
type dashboardTick uint64

func (m *Model) dashboardCharts() bool {
	_, ok := m.backend.(hostHistoryBackend)
	return ok && m.mode == modeDashboard && !m.allScope && m.current() != nil && !m.dashboardCapacityPage
}

func (m *Model) canReadDashboardPerf(st *contextState) bool {
	return st != nil && !m.quitting && !st.loggedOut && !st.credentialsRequired() && st.inv != nil && st.kind(vsphere.KindHost).loaded
}

func (m *Model) ensureDashboardPerf(force bool) tea.Cmd {
	p := &m.dashboard
	st := m.performanceState()
	if !m.canReadDashboardPerf(st) {
		if p.cancel != nil {
			p.cancel()
		}
		if p.armed || p.cancel != nil {
			p.generation++
			p.cancel = nil
			p.armed = false
		}
		p.err = nil
		return nil
	}
	rng := perfRanges[p.index]
	if p.cc != st.cc || p.rng != rng {
		if p.cancel != nil {
			p.cancel()
		}
		selected, expanded := p.selected, p.expanded
		if p.cc != st.cc {
			selected, expanded = vsphere.ComputeGroup{}, false
		}
		*p = dashboardPerf{selected: selected, expanded: expanded, index: p.index, cc: st.cc, rng: rng, generation: p.generation + 1}
	}
	if p.cancel != nil || (!force && (p.armed || p.err != nil)) {
		return nil
	}
	now := m.now()
	if !force && p.err == nil && !p.asOf.IsZero() {
		if !m.liveRefresh() {
			return nil
		}
		if wait := rng.every() - now.Sub(p.asOf); wait > 0 {
			return m.armDashboardTick(wait)
		}
	}
	hosts := make([]vsphere.HistoryHost, 0, len(st.inv.Hosts))
	for i := range st.inv.Hosts {
		h := &st.inv.Hosts[i]
		hosts = append(hosts, vsphere.HistoryHost{Group: computeGroup(h), ID: h.ID, MHz: h.TotalCPU(), MemoryMB: h.MemoryMB})
	}
	p.generation++
	p.armed = false
	gen, cc, b := p.generation, st.cc, m.backend.(hostHistoryBackend)
	ctx, cancel := context.WithCancel(m.ctx)
	p.cancel = cancel
	return func() tea.Msg {
		defer cancel()
		msg := dashboardPerfMsg{generation: gen, asOf: now}
		if len(hosts) == 0 {
			msg.err = fmt.Errorf("no hosts in inventory")
		} else {
			msg.data, msg.err = b.HostPerfHistory(ctx, cc, hosts, rng.window, rng.interval, now)
		}
		return msg
	}
}

func (m *Model) armDashboardTick(wait time.Duration) tea.Cmd {
	p := &m.dashboard
	if !m.liveRefresh() {
		return nil
	}
	p.armed = true
	token := dashboardTick(p.generation)
	after := m.vmPerfAfter
	if after == nil {
		after = tea.Tick
	}
	return after(wait, func(time.Time) tea.Msg { return token })
}

func (m *Model) applyDashboardPerf(msg dashboardPerfMsg) tea.Cmd {
	p := &m.dashboard
	st := m.performanceState()
	if msg.generation != p.generation || !m.canReadDashboardPerf(st) || p.cc != st.cc {
		return nil
	}
	p.cancel = nil
	p.err = msg.err
	if msg.err == nil {
		p.data, p.asOf = msg.data, msg.asOf
		p.vmRead, p.hostRead = time.Time{}, time.Time{}
		if p.groupIndex() < 0 {
			if m.mode == modeDetail && m.detailFrom == modeDashboard {
				m.mode = modeDashboard
			}
			p.expanded = false
			p.moveGroup(1)
		}
	}
	return m.armDashboardTick(p.rng.every())
}

func (m *Model) dashboardPerformance(st *contextState, cluster *vsphere.Cluster) []string {
	p, t := &m.dashboard, m.theme
	rng := perfRanges[p.index]
	source := rng.source
	if !m.liveRefresh() {
		source = strings.TrimPrefix(source, "live · ")
	}
	tabs := m.dashboardTabs()
	window := t.accent.Render(rng.label)
	if ansi.StringWidth(tabs)+ansi.StringWidth(rng.label+" · "+source)+2 <= m.width {
		window += " · " + t.dim.Render(source)
	}
	lines := []string{joinEnds(tabs, window, m.width)}
	if cluster != nil {
		lines = []string{m.clusterPageTabs(clusterTrendsPage), joinEnds(t.title.Render("Trends · "+truncate(cluster.Name, max(8, m.width-36))), rng.label+" · "+source, m.width), t.dim.Render("  " + cluster.Context + " · " + cluster.Path)}
	}
	const panelWidth = 80
	if cluster == nil && !p.expanded {
		lines = append(lines, m.dashboardInsightLines()...)
		if st.inv != nil && m.width >= panelWidth && m.bodyHeight() >= 19 {
			lines = append(lines, m.inventoryPanels(st)...)
			lines = append(lines, m.inventoryTimes(st))
		}
	}
	switch {
	case st.loggedOut || st.credentialsRequired():
		lines = append(lines, "  Connect to read performance history")
	case st.inv == nil || !st.kind(vsphere.KindHost).loaded:
		lines = append(lines, "  Host inventory unavailable · r reload")
	case p.cc != st.cc || p.rng != rng:
		lines = append(lines, "  Waiting for host inventory")
	default:
		if st.kind(vsphere.KindHost).err != nil || st.err != nil {
			lines = append(lines, t.warn.Render("  Using cached host capacities"))
		}
		if p.err != nil {
			lines = append(lines, t.warn.Render("  "+p.err.Error()))
		}
		if p.cancel != nil {
			lines = append(lines, "  Reading host performance…")
		}
		if !p.asOf.IsZero() {
			p.updateVMCounts(st)
			cpu, mem := p.data.CPU, p.data.Memory
			hosts := p.data.Hosts
			scope := "vCenter · " + countWord(p.data.Hosts, "host", "hosts")
			if p.unplaced > 0 {
				scope += " · " + countWord(p.unplaced, "VM", "VMs") + " unplaced"
			}
			reserve := 0
			comparison := cluster == nil && !p.expanded
			if cluster != nil {
				idx := -1
				for i, g := range p.data.Groups {
					if matchesGroup(cluster, g.ComputeGroup) {
						idx = i
						break
					}
				}
				if idx < 0 {
					lines = append(lines, "  No matching hosts in this performance window · r reload")
					break
				}
				g := p.data.Groups[idx]
				cpu, mem = g.CPU, g.Memory
				hosts = g.Hosts
				scope = groupScope(g)
			} else if idx := p.groupIndex(); p.expanded && idx >= 0 {
				g := p.data.Groups[idx]
				cpu, mem = g.CPU, g.Memory
				lines[0] = joinEnds(t.title.Render("Trends · "+groupName(g)), rng.label+" · "+source, m.width)
				lines = append(lines, t.dim.Render("  "+g.Path))
				hosts = g.Hosts
				scope = groupScope(g)
				lines = append(lines, "  ←/→ change cluster · Esc comparison")
			} else if len(p.data.Groups) > 0 && m.bodyHeight() >= 13 {
				// Leave room for a one-row plot and its axis on narrow screens.
				n := min(4, len(p.data.Groups))
				available := m.bodyHeight() - len(lines) - 9
				reserve = min(2+n, max(3, available))
				if m.width >= panelWidth && available >= 3*n {
					reserve = 3 * n
				}
			}
			lines = append(lines, t.dim.Render("  "+scope+" · read "+p.asOf.Local().Format("Jan 02 15:04:05")))
			d := dash{m: m, rng: rng, w: m.width, set: perf.SeriesSet{WindowStart: p.asOf.Add(-rng.window), WindowEnd: p.asOf}}
			room := m.bodyHeight() - len(lines) - reserve
			split := m.width >= panelWidth && room >= 5
			if split {
				d.w = (m.width - 3) / 2
				// Preserve sample times and partial host counts on the same line.
				if d.w < 56 && ((cpu.LatestHosts > 0 && cpu.LatestHosts < hosts) || (mem.LatestHosts > 0 && mem.LatestHosts < hosts)) {
					split = false
					d.w = m.width
				}
			}
			height := clamp((room-6)/2, 0, chartRows)
			if split {
				height = clamp(room-4, 1, 12)
			}
			left := m.dashboardSeries(d, cpuChart, cpu, hosts, height, split)
			right := m.dashboardSeries(d, memoryChart, mem, hosts, height, split)
			if split {
				lines = append(lines, joinSideBySide(t, left, right, d.w, d.w, max(len(left), len(right)))...)
			} else {
				lines = append(lines, left...)
				lines = append(lines, right...)
			}
			if comparison {
				lines = append(lines, m.dashboardGroups(m.bodyHeight()-len(lines))...)
			}
		}
	}
	for i, line := range lines {
		lines[i] = truncate(line, m.width)
	}
	return scrollLines(lines, 0, m.bodyHeight())
}

func (m *Model) dashboardSeries(d dash, family chartFamily, u vsphere.HostUsage, hosts, height int, split bool) []string {
	t := m.theme
	name := string(family)
	var lines []string
	if u.CounterMissing {
		return []string{name + " · counter unavailable"}
	}
	values := u.Values
	missing, last := 0, -1
	for i, v := range values {
		if math.IsNaN(v) {
			missing++
		} else {
			last = i
		}
	}
	if last < 0 {
		return []string{name + " · no samples for this range"}
	}
	title := name + "  last " + fmtPct(values[last])
	if !u.LatestAt.IsZero() {
		layout := "15:04:05"
		if d.rng.window > time.Hour {
			layout = "Jan 02 15:04"
		}
		title += " · " + u.LatestAt.Local().Format(layout)
	}
	if k := u.LatestHosts; k > 0 && k < hosts {
		title += fmt.Sprintf(" · %d/%d hosts", k, hosts)
	}
	stats := "insufficient samples"
	s, sufficient := statsOf(values)
	if sufficient {
		stats = "avg " + fmtPct(s.avg) + " · peak " + fmtPct(s.peak)
	}
	if split {
		lines = append(lines, t.title.Render(title), t.dim.Render(stats))
	} else {
		lines = append(lines, joinEnds(t.title.Render(title), t.dim.Render(stats), d.w))
	}
	if !sufficient {
		height = min(1, height)
	}
	if height > 0 {
		lines = append(lines, t.styledChart(values, d.w, height, 100, math.Inf(1), t.metricInk(family))...)
		lines = append(lines, d.axis(len(values)))
	}
	if missing > 0 || u.Partial > 0 {
		lines = append(lines, t.warn.Render(fmt.Sprintf("  %d missing · %s", missing, countWord(u.Partial, "partial interval", "partial intervals"))))
	} else {
		lines = append(lines, "")
	}
	return lines
}
