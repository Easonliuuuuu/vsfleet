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
