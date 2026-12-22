package tui

import (
	"strings"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

const clusterTrendsPage = 3

func (m *Model) clusterTrendsOffered() bool {
	_, ok := m.backend.(hostHistoryBackend)
	return ok
}

// Standalone hosts are children of a ComputeResource with the host's name.
// A cluster name alone is ambiguous across folders and datacenters.
func matchesGroup(c *vsphere.Cluster, group vsphere.ComputeGroup) bool {
	if c.Name != group.Name || c.Standalone != group.Standalone {
		return false
	}
	if c.Path == group.Path {
		return true
	}
	return c.Standalone && c.Path != "" && strings.TrimSuffix(group.Path, "/"+group.Name) == c.Path
}

// In the all-vCenter table the row can belong to a different vCenter
// from the one selected in the context picker.
func (m *Model) performanceState() *contextState {
	if _, ok := m.backend.(hostHistoryBackend); (ok && m.showsOverview()) || m.dashboardCharts() || (m.mode == modeBrowse && m.compareClusters()) {
		return m.current()
	}
	if m.mode == modeDetail && m.cl != nil && m.cl.page == clusterTrendsPage && m.clusterTrendsOffered() {
		if r, ok := m.detailRow(); ok && r.cluster != nil {
			return m.byName[r.context]
		}
	}
	return nil
}

func (m *Model) clusterTrends(r row) []string {
	st := m.byName[r.context]
	if st == nil {
		return []string{"  vCenter unavailable"}
	}
	return m.dashboardPerformance(st, r.cluster)
}
