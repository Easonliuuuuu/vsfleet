package vsphere

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/vmware/govmomi/property"
	"github.com/vmware/govmomi/vim25/mo"
	"github.com/vmware/govmomi/vim25/types"
)

// TriggeredAlarm is an Alarm with what a list across a whole vCenter needs:
// names repeat between datacenters, so EntityID says which object it fired
// on, and Since says when.
type TriggeredAlarm struct {
	Alarm
	EntityID string
	Since    time.Time
}

// AlarmList is every triggered alarm the account can see. An empty list is
// only a clean bill of health when HostsHidden is false.
type AlarmList struct {
	Alarms []TriggeredAlarm
	// HostsHidden reports that a cluster or standalone compute resource has
	// hosts the account cannot see. vCenter drops their alarms from the list
	// without an error. Other hidden objects leave no trace to report.
	HostsHidden bool
}

// ListAlarms returns the red and yellow alarms in the context's scope, red
// first and the most recent first within a colour. One read is enough: vSphere
// lists every descendant's alarms on the object the scope is rooted at.
//
// Alarms on vCenter itself, such as its own memory running out, exist only on
// the root folder, so a context limited to one datacenter does not see them.
func (c *Client) ListAlarms(ctx context.Context, idx *Index) (AlarmList, error) {
	var root []mo.ManagedEntity
	refs := []types.ManagedObjectReference{idx.idx.root}
	if err := property.DefaultCollector(c.VIM()).Retrieve(ctx, refs, []string{"triggeredAlarmState"}, &root); err != nil {
		return AlarmList{}, fmt.Errorf("read triggered alarms: %w", err)
	}
	var compute []mo.ComputeResource
	if err := retrieve(ctx, c, idx.idx.root, computeResourceKinds, []string{"ComputeResource"}, []string{"host", "summary"}, &compute); err != nil {
		return AlarmList{}, fmt.Errorf("check which hosts are visible: %w", err)
	}

	var list AlarmList
	for i := range compute {
		cl := Cluster{Hosts: len(compute[i].Host)}
		applyComputeSummary(&cl, compute[i].Summary)
		if hidesHosts(idx.idx, compute[i].Host, cl.Hosts) {
			list.HostsHidden = true
			break
		}
	}
	for i := range root {
		states := root[i].TriggeredAlarmState
		names := c.alarmNames(ctx, [][]types.AlarmState{states})
		for _, st := range states {
			alarm, ok := triggeredAlarm(idx.idx, st, names)
			if !ok {
				continue
			}
			if st.Entity == c.VIM().ServiceContent.RootFolder {
				alarm.Entity = "vCenter"
			}
			list.Alarms = append(list.Alarms, TriggeredAlarm{Alarm: alarm, EntityID: st.Entity.Value, Since: st.Time})
		}
	}
	sort.SliceStable(list.Alarms, func(i, j int) bool {
		a, b := list.Alarms[i], list.Alarms[j]
		if a.Status != b.Status {
			return a.Status == "red"
		}
		return a.Since.After(b.Since)
	})
	return list, nil
}
