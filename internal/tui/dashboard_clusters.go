package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func computeGroup(h *vsphere.Host) vsphere.ComputeGroup {
	if h.Cluster == "" {
		return vsphere.ComputeGroup{Name: h.Name, Path: h.Path, Standalone: true}
	}
	parent := strings.TrimSuffix(h.Path, "/"+h.Name)
	if parent == "" {
		parent = h.Datacenter + "/" + h.Cluster
	}
	return vsphere.ComputeGroup{Name: h.Cluster, Path: parent}
}

func (p *dashboardPerf) groupIndex() int {
	for i, g := range p.data.Groups {
		if g.ComputeGroup == p.selected {
			return i
		}
	}
	return -1
}

func (p *dashboardPerf) moveGroup(delta int) {
	if n := len(p.data.Groups); n > 0 {
		p.selected = p.data.Groups[clamp(p.groupIndex()+delta, 0, n-1)].ComputeGroup
	}
}

func groupName(g vsphere.GroupHistory) string {
	if g.Standalone {
		return "Host · " + g.Name
	}
	return g.Name
}

// latestReading is the newest bucket with any reading, or -1. vCenter
// publishes samples late, so the final bucket of a window is often empty.
func latestReading(values []float64) int {
	for i := len(values) - 1; i >= 0; i-- {
		if !math.IsNaN(values[i]) {
			return i
		}
	}
	return -1
}

// The percentage is bucket at, the one the vCenter chart's last reading
// comes from, so every row compares the same interval. Never substitute an
// older sample for a missing one when comparing rows side by side.
func groupReading(u vsphere.HostUsage, at int) string {
	last := "—"
	if at >= 0 && at < len(u.Values) && !math.IsNaN(u.Values[at]) {
		last = fmtPct(u.Values[at])
	}
	marker := " "
	if u.Partial > 0 {
		marker = "*"
	}
	return pad(last, 6, true) + marker
}

// Show a two-row plot per cluster when the whole visible page fits.
// Keep the cursor on the name so chart colors never interrupt selection.
func (m *Model) clusterPlots(height, cpuAt, memAt int) []string {
	groups, cursor, t := m.dashboard.data.Groups, m.dashboard.groupIndex(), m.theme
	rows := (height + 1) / 3
	start := max(0, cursor-rows+1)
	name := clamp(m.width/4, 22, 38)
	plot := (m.width-name-6)/2 - 8
	divider := t.rule.Render(" │ ")
	lines := []string{}
	for i := start; i < min(len(groups), start+rows); i++ {
		g := groups[i]
		if i > start {
			lines = append(lines, t.rule.Render(strings.Repeat("─", m.width)))
		}
		label := listCursor(i == cursor) + " " + pad(groupName(g), name-2, false)
		if i == cursor {
			label = t.focused.Render(label)
		}
		pair := []string{label, t.dim.Render("  " + pad(groupScope(g), name-2, false))}
		add := func(family chartFamily, u vsphere.HostUsage, at int) {
			ink := t.metricInk(family)
			chart := t.styledChart(u.Values, plot, 2, 100, math.Inf(1), ink)
			pair[0] += divider + ink.Render(pad(string(family), 8, false)) + chart[0]
			pair[1] += divider + groupReading(u, at) + " " + chart[1]
		}
		add(cpuChart, g.CPU, cpuAt)
		add(memoryChart, g.Memory, memAt)
		lines = append(lines, pair...)
	}
	return lines
}

func (m *Model) dashboardGroups(height int) []string {
	groups := m.dashboard.data.Groups
	if height < 2 || len(groups) == 0 {
		return nil
	}
	cursor := m.dashboard.groupIndex()
	cpuAt, memAt := latestReading(m.dashboard.data.CPU.Values), latestReading(m.dashboard.data.Memory.Values)
	partial := false
	for _, g := range groups {
		partial = partial || g.CPU.Partial > 0 || g.Memory.Partial > 0
	}
	hint := fmt.Sprintf("  ↑↓ %d/%d · Enter trends", cursor+1, len(groups))
	legend := ""
	if partial {
		legend = m.theme.dim.Render("* partial coverage")
	}
	if m.width >= 80 && height >= 3*min(4, len(groups)) {
		return append([]string{joinEnds(m.theme.header.Render("  CLUSTERS")+hint, legend, m.width)}, m.clusterPlots(height-1, cpuAt, memAt)...)
	}
	metric := func(family chartFamily, u vsphere.HostUsage, at, w int) string {
		value := groupReading(u, at)
		if w == 0 {
			return value
		}
		return value + m.theme.styledChart(u.Values, w, 1, 100, math.Inf(1), m.theme.metricInk(family))[0]
	}
	spark := max(0, (m.width-32-max(18, m.width/4))/2)
	nameWidth := max(6, m.width-32-2*spark)
	format := func(hosts, vms, cpu, mem string) string {
		return " " + pad(hosts, 5, true) + " " + pad(vms, 5, true) + " " + cpu + " " + mem
	}
	header := pad("CLUSTER", nameWidth, false) + format("HOSTS", "VMS", pad("   CPU", 7+spark, false), " MEMORY")
	lines := []string{m.theme.header.Render("  " + header)}
	if height >= 3 {
		lines = append([]string{joinEnds(hint, legend, m.width)}, lines...)
	}
	rows := height - len(lines)
	start := max(0, cursor-rows+1)
	for i := start; i < min(len(groups), start+rows); i++ {
		g := groups[i]
		name := listCursor(i == cursor) + " " + pad(groupName(g), nameWidth, false)
		if i == cursor {
			name = m.theme.focused.Render(name)
		}
		line := name + format(fmt.Sprint(g.Hosts), groupVMCount(g), metric(cpuChart, g.CPU, cpuAt, spark), metric(memoryChart, g.Memory, memAt, spark))
		lines = append(lines, line)
	}
	return lines
}

// The HostSystem.vm list includes templates. Count actual VMs by their
// runtime host reference so duplicate host names cannot mix clusters.
// VM inventory can arrive after the performance query, or refresh separately.
func (p *dashboardPerf) updateVMCounts(st *contextState) {
	vm, hosts := st.kind(vsphere.KindVM), st.kind(vsphere.KindHost)
	if !p.vmRead.IsZero() && p.vmRead.Equal(vm.loadedAt) && p.hostRead.Equal(hosts.loadedAt) {
		return
	}
	p.unplaced = 0
	byHost := map[string]vsphere.ComputeGroup{}
	counts := map[vsphere.ComputeGroup]int{}
	for i := range st.inv.Hosts {
		h := &st.inv.Hosts[i]
		if h.ID != "" {
			byHost[h.ID] = computeGroup(h)
		}
	}
	if vm.loaded {
		for i := range st.inv.VMs {
			v := &st.inv.VMs[i]
			if v.IsTemplate {
				continue
			}
			if group, ok := byHost[v.RuntimeHostID]; ok {
				counts[group]++
			} else {
				p.unplaced++
			}
		}
	}
	for i := range p.data.Groups {
		g := &p.data.Groups[i]
		g.VMs = -1
		if vm.loaded {
			g.VMs = counts[g.ComputeGroup]
		}
	}
	p.vmRead, p.hostRead = vm.loadedAt, hosts.loadedAt
}

func groupVMCount(g vsphere.GroupHistory) string {
	if g.VMs < 0 {
		return "—"
	}
	return fmt.Sprint(g.VMs)
}

func groupScope(g vsphere.GroupHistory) string {
	return countWord(g.Hosts, "host", "hosts") + " · " + groupVMCount(g) + " " + plural("VM", g.VMs)
}
