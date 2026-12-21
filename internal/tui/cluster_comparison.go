package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// Only a single vCenter has a shared sampling window. Fleet rows still
// open Trends against the selected row's vCenter.
func (m *Model) compareClusters() bool {
	return m.kind == vsphere.KindCluster && !m.allScope && m.current() != nil && m.clusterTrendsOffered()
}

func (m *Model) clusterPlotHeight() int {
	if m.width >= 80 && m.height >= 26 {
		return 2
	}
	return 1
}

func (m *Model) clusterReadingsReady() bool {
	p := &m.dashboard
	return m.canReadDashboardPerf(m.current()) && p.cc == m.current().cc && p.rng == perfRanges[p.index] && !p.asOf.IsZero()
}

func (m *Model) clusterComparisonHeader() string {
	p := &m.dashboard
	title := "  " + perfRanges[p.index].label + "  </> range"
	status := ""
	switch {
	case !m.canReadDashboardPerf(m.current()):
		status = "Host data unavailable"
	case p.err != nil && !m.clusterReadingsReady():
		status = "Read failed · r retry"
	case !m.clusterReadingsReady():
		status = "Loading…"
	default:
		status = "read " + p.asOf.Local().Format("15:04:05")
		if p.err != nil {
			status = "Refresh failed · " + status
		}
		for _, g := range p.data.Groups {
			if g.CPU.Partial > 0 || g.Memory.Partial > 0 {
				status += " · * partial coverage"
				break
			}
		}
	}
	return joinEnds(m.theme.accent.Render(title+"  "+status), m.theme.dim.Render("Enter summary · Enter then 3 trends"), m.width)
}

func (m *Model) clusterComparison(r row) []string {
	h := m.clusterPlotHeight()
	lines := make([]string, h)
	if r.cluster == nil || !m.clusterReadingsReady() {
		return lines
	}
	data := &m.dashboard.data
	for _, g := range data.Groups {
		if !matchesGroup(r.cluster, g.ComputeGroup) {
			continue
		}
		w := (m.width - 6) / 2
		metric := func(f chartFamily, u vsphere.HostUsage, at int) []string {
			ink := m.theme.metricInk(f)
			name := string(f)
			if m.width < 60 && f == memoryChart {
				name = "RAM"
			}
			labelWidth := 7
			if m.width < 60 {
				labelWidth = 4
			}
			label := ink.Render(pad(name, labelWidth, false)) + groupReading(u, at)
			if h == 2 {
				label = ink.Render(pad(name, 8, false))
			}
			width := ansi.StringWidth(label)
			chart := m.theme.styledChart(u.Values, w-width, h, 100, math.Inf(1), ink)
			chart[0] = label + chart[0]
			if h == 2 {
				chart[1] = groupReading(u, at) + " " + chart[1]
			}
			return chart
		}
		cpu := metric(cpuChart, g.CPU, latestReading(data.CPU.Values))
		mem := metric(memoryChart, g.Memory, latestReading(data.Memory.Values))
		for i := range lines {
			lines[i] = "   " + cpu[i] + m.theme.rule.Render(" │ ") + mem[i]
		}
		return lines
	}
	lines[0] = m.theme.dim.Render("   No matching hosts in this window")
	return lines
}

// Rank only readings from the same intervals as the dashboard's last
// values. Do not promote an older peak when a group stopped reporting.
func (p *dashboardPerf) busiest() (vsphere.ComputeGroup, chartFamily, float64, bool) {
	cpu, mem := latestReading(p.data.CPU.Values), latestReading(p.data.Memory.Values)
	var group vsphere.ComputeGroup
	var metric chartFamily
	best := -1.0
	for _, g := range p.data.Groups {
		consider := func(f chartFamily, u vsphere.HostUsage, i int) {
			if i >= 0 && i < len(u.Values) && u.Values[i] > best {
				group, metric, best = g.ComputeGroup, f, u.Values[i]
			}
		}
		consider(cpuChart, g.CPU, cpu)
		consider(memoryChart, g.Memory, mem)
	}
	return group, metric, best, best >= 0
}

func (m *Model) pressureLine() string {
	g, f, v, ok := m.dashboard.busiest()
	link := m.theme.accent.Render("[4] Clusters")
	if !ok {
		return joinEnds("  No cluster readings", link, m.width)
	}
	label := "Highest "
	if m.width < 60 {
		label = ""
	}
	name := g.Name
	if g.Standalone {
		name = "Host · " + name
	}
	bar := ""
	if m.width >= 80 {
		n := clamp(m.width/4, 10, 36)
		used := clamp(int(math.Round(v*float64(n)/100)), 0, n)
		bar = strings.Repeat("█", used) + strings.Repeat("·", n-used) + " "
	}
	value := m.theme.metricInk(f).Render(string(f) + " " + bar + fmtPct(v))
	left := "  " + label + value + "  "
	return joinEnds(left+truncate(name, max(1, m.width-14-ansi.StringWidth(left))), link, m.width)
}

func (m *Model) focusBusiest() {
	m.mode = modeBrowse
	m.selectKindByNumber("4")
	if !m.clusterReadingsReady() {
		return
	}
	group, _, _, ok := m.dashboard.busiest()
	if !ok {
		return
	}
	for i, r := range m.rows() {
		if r.cluster != nil && matchesGroup(r.cluster, group) {
			m.moveTo(i)
			return
		}
	}
}
