package tui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/perf"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// Keep only the current chart pair. Changing range or vCenter invalidates
// both the in-flight read and its scheduled refresh.
type dashboardPerf struct {
	capacity   bool
	index      int
	cc         *config.Context
	rng        perfRange
	generation uint64
	cancel     context.CancelFunc
	armed      bool
	data       vsphere.HostHistory
	asOf       time.Time
	err        error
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
	return ok && m.mode == modeDashboard && !m.allScope && m.current() != nil && !m.dashboard.capacity
}

func (m *Model) canReadDashboardPerf() bool {
	st := m.current()
	return m.dashboardCharts() && !m.quitting && !st.loggedOut && !st.credentialsRequired() && st.inv != nil && st.kind(vsphere.KindHost).loaded
}

func (m *Model) ensureDashboardPerf(force bool) tea.Cmd {
	p := &m.dashboard
	st := m.current()
	if !m.canReadDashboardPerf() {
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
		*p = dashboardPerf{index: p.index, cc: st.cc, rng: rng, generation: p.generation + 1}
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
		hosts = append(hosts, vsphere.HistoryHost{ID: h.ID, MHz: h.TotalCPU(), MemoryMB: h.MemoryMB})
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
	if msg.generation != p.generation || !m.canReadDashboardPerf() || p.cc != m.current().cc {
		return nil
	}
	p.cancel = nil
	p.err = msg.err
	if msg.err == nil {
		p.data, p.asOf = msg.data, msg.asOf
	}
	return m.armDashboardTick(p.rng.every())
}

func (m *Model) dashboardPerformance(st *contextState) []string {
	p, t := &m.dashboard, m.theme
	rng := perfRanges[p.index]
	source := rng.source
	if !m.liveRefresh() {
		source = strings.TrimPrefix(source, "live · ")
	}
	lines := []string{t.title.Render("[Performance]  Capacity") + "    " + t.accent.Render(rng.label) + " · " + t.dim.Render(source)}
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
			lines = append(lines, t.dim.Render(fmt.Sprintf("  vCenter · %s · read %s", countWord(p.data.Hosts, "host", "hosts"), p.asOf.Local().Format("Jan 02 15:04:05"))))
			d := dash{m: m, rng: rng, w: m.width, set: perf.SeriesSet{WindowStart: p.asOf.Add(-rng.window), WindowEnd: p.asOf}}
			height := clamp((m.bodyHeight()-len(lines)-6)/2, 0, chartRows)
			for _, item := range []struct {
				name  string
				usage vsphere.HostUsage
			}{{"CPU", p.data.CPU}, {"Memory", p.data.Memory}} {
				values := item.usage.Values
				missing, last := 0, -1
				for i, v := range values {
					if math.IsNaN(v) {
						missing++
					} else {
						last = i
					}
				}
				if last < 0 {
					lines = append(lines, item.name+" · no samples for this range")
					continue
				}
				title := item.name + "  last " + fmtPct(values[last])
				stats := "insufficient samples"
				if s, ok := statsOf(values); ok {
					stats = "avg " + fmtPct(s.avg) + " · peak " + fmtPct(s.peak)
				}
				lines = append(lines, joinEnds(t.title.Render(title), t.dim.Render(stats), m.width))
				if height > 0 {
					lines = append(lines, m.blockChart(values, m.width, height, 100, math.Inf(1))...)
					lines = append(lines, d.axis(len(values)))
				}
				if missing > 0 || item.usage.Partial > 0 {
					lines = append(lines, t.warn.Render(fmt.Sprintf("  %d missing · %d partial intervals", missing, item.usage.Partial)))
				} else {
					lines = append(lines, "")
				}
			}
		}
	}
	for i, line := range lines {
		lines[i] = truncate(line, m.width)
	}
	return scrollLines(lines, 0, m.bodyHeight())
}
