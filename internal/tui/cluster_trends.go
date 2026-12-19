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

// A dashboard drill-down follows the comparison order. Leave the underlying
// resource tab, filters and cursor alone so Esc can restore them.
func (m *Model) dashboardClusterRow() (row, bool) {
	st := m.current()
	if st != nil && st.cc == m.dashboard.cc && st.inv != nil {
		for _, r := range st.rowsFor(vsphere.KindCluster, false) {
			if r.cluster != nil && matchesGroup(r.cluster, m.dashboard.selected) {
				return r, true
			}
		}
	}
	return row{}, false
}

func (m *Model) openDashboardCluster() {
	if r, ok := m.dashboardClusterRow(); ok {
		m.detailFrom, m.mode = modeDashboard, modeDetail
		m.detailCursor, m.detailY = 0, 0
		m.cl = &clusterView{key: r.key, page: clusterTrendsPage}
		return
	}
	// Host history can arrive before the cluster inventory.
	m.dashboard.expanded = true
}

// In the all-vCenter table the row can belong to a different vCenter
// from the one selected in the context picker.
func (m *Model) performanceState() *contextState {
	if m.dashboardCharts() {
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
