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

// The percentage is the newest bucket. Never substitute an older sample
// for a missing one when comparing rows side by side.
func (m *Model) groupMetric(u vsphere.HostUsage, w int) string {
	last := "—"
	if n := len(u.Values); n > 0 && !math.IsNaN(u.Values[n-1]) {
		last = fmtPct(u.Values[n-1])
	}
	marker := " "
	if u.Partial > 0 {
		marker = "*"
	}
	value := pad(last, 6, true) + marker
	if w == 0 {
		return value
	}
	return value + m.blockChart(u.Values, w, 1, 100, math.Inf(1))[0]
}

func (m *Model) dashboardGroups(height int) []string {
	groups := m.dashboard.data.Groups
	if height < 2 || len(groups) == 0 {
		return nil
	}
	cursor := m.dashboard.groupIndex()
	spark := clamp((m.width-50)/2, 0, 20)
	nameWidth := max(6, m.width-32-2*spark)
	format := func(name, hosts, vms, cpu, mem string) string {
		return pad(name, nameWidth, false) + " " + pad(hosts, 5, true) + " " + pad(vms, 5, true) + " " + cpu + " " + mem
	}
	header := format("CLUSTER", "HOSTS", "VMS", pad("   CPU", 7+spark, false), " MEMORY")
	lines := []string{m.theme.header.Render("  " + header)}
	if height >= 3 {
		hint := fmt.Sprintf("  ↑↓ %d/%d · Enter trends", cursor+1, len(groups))
		lines = append([]string{joinEnds(hint, m.theme.dim.Render("* partial coverage"), m.width)}, lines...)
	}
	rows := height - len(lines)
	start := max(0, cursor-rows+1)
	for i := start; i < min(len(groups), start+rows); i++ {
		g := groups[i]
		line := listCursor(i == cursor) + " " + format(groupName(g), fmt.Sprint(g.Hosts), groupVMCount(g), m.groupMetric(g.CPU, spark), m.groupMetric(g.Memory, spark))
		if i == cursor {
			line = m.theme.focused.Render(line)
		}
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
