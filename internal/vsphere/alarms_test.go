package vsphere_test

import (
	"context"
	"testing"
	"time"

	"github.com/vmware/govmomi/simulator"
	"github.com/vmware/govmomi/vim25/types"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestListAlarms(t *testing.T) {
	t.Parallel()
	model := simulator.VPX()
	model.ClusterHost = 2
	createSimModel(t, model)
	t.Cleanup(model.Remove)

	var hostAlarm types.ManagedObjectReference
	for _, ref := range model.Map().AllReference("Alarm") {
		if model.Map().Get(ref.Reference()).(*simulator.Alarm).Info.Name == "Host error" {
			hostAlarm = ref.Reference()
		}
	}
	if hostAlarm.Value == "" {
		t.Fatal("simulator has no default host error alarm")
	}
	cluster := model.Map().Any("ClusterComputeResource").(*simulator.ClusterComputeResource)
	host := model.Map().Get(cluster.Host[0]).(*simulator.HostSystem)
	folder := model.Map().Any("Folder").(*simulator.Folder)
	for _, ref := range model.Map().AllReference("Folder") {
		if f := model.Map().Get(ref.Reference()).(*simulator.Folder); f.Parent == nil {
			folder = f
		}
	}
	dc := model.Map().Any("Datacenter").(*simulator.Datacenter)

	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	// The simulator does not propagate alarms, so set what vCenter would
	// list on each ancestor.
	onHost := []types.AlarmState{
		{Key: "a1", Alarm: hostAlarm, Entity: host.Self, OverallStatus: types.ManagedEntityStatusYellow, Time: at.Add(2 * time.Hour)},
		{Key: "a2", Alarm: hostAlarm, Entity: host.Self, OverallStatus: types.ManagedEntityStatusRed, Time: at, Acknowledged: types.NewBool(true)},
		{Key: "a3", Alarm: hostAlarm, Entity: host.Self, OverallStatus: types.ManagedEntityStatusRed, Time: at.Add(time.Hour)},
		{Key: "a4", Alarm: hostAlarm, Entity: host.Self, OverallStatus: types.ManagedEntityStatusGray, Time: at},
	}
	dc.TriggeredAlarmState = onHost
	folder.TriggeredAlarmState = append(onHost[:len(onHost):len(onHost)], types.AlarmState{
		Key: "a5", Alarm: types.ManagedObjectReference{Type: "Alarm", Value: "alarm-gone"}, Entity: folder.Self,
		OverallStatus: types.ManagedEntityStatusYellow, Time: at,
	})
	_, endpoint := dialSimulator(t, model)

	alarm := func(status string, since time.Time, acknowledged bool) vsphere.TriggeredAlarm {
		return vsphere.TriggeredAlarm{
			Alarm:    vsphere.Alarm{Name: "Host error", Status: status, Entity: host.Name, EntityType: "HostSystem", Acknowledged: acknowledged},
			EntityID: host.Self.Value, Since: since,
		}
	}
	hostAlarms := []vsphere.TriggeredAlarm{
		alarm("red", at.Add(time.Hour), false),
		alarm("red", at, true),
		alarm("yellow", at.Add(2*time.Hour), false),
	}
	for _, tt := range []struct {
		name, datacenter string
		want             []vsphere.TriggeredAlarm
	}{
		{"whole vCenter", "", append(hostAlarms[:3:3], vsphere.TriggeredAlarm{
			Alarm:    vsphere.Alarm{Name: "alarm-gone", Status: "yellow", Entity: "vCenter", EntityType: "Folder"},
			EntityID: folder.Self.Value, Since: at,
		})},
		{"one datacenter", dc.Name, hostAlarms},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := clientFor(t, endpoint, tt.datacenter)
			idx, err := c.NewIndex(context.Background())
			if err != nil {
				t.Fatalf("NewIndex: %v", err)
			}
			got, err := c.ListAlarms(context.Background(), idx)
			if err != nil {
				t.Fatalf("ListAlarms: %v", err)
			}
			if got.HostsHidden {
				t.Error("HostsHidden = true, want every host visible")
			}
			if len(got.Alarms) != len(tt.want) {
				t.Fatalf("alarms = %+v, want %+v", got.Alarms, tt.want)
			}
			for i, want := range tt.want {
				a := got.Alarms[i]
				if a.Alarm != want.Alarm || a.EntityID != want.EntityID || !a.Since.Equal(want.Since) {
					t.Errorf("alarm %d = %+v, want %+v", i, a, want)
				}
			}
		})
	}

	t.Run("hidden host", func(t *testing.T) {
		c := clientFor(t, endpoint, "")
		idx, err := c.NewIndex(context.Background())
		if err != nil {
			t.Fatalf("NewIndex: %v", err)
		}
		// A member the index never saw is what an account without access
		// to the host leaves behind.
		cluster.Host = append(cluster.Host, types.ManagedObjectReference{Type: "HostSystem", Value: "host-hidden"})
		got, err := c.ListAlarms(context.Background(), idx)
		if err != nil {
			t.Fatalf("ListAlarms: %v", err)
		}
		if !got.HostsHidden {
			t.Error("HostsHidden = false, want the hidden member reported")
		}
	})
}

func TestListAlarmsReportsFailedRead(t *testing.T) {
	t.Parallel()
	c, _ := newSimulator(t, nil)
	idx, err := c.NewIndex(context.Background())
	if err != nil {
		t.Fatalf("NewIndex: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := c.ListAlarms(ctx, idx); err == nil {
		t.Fatalf("ListAlarms = %+v with no error, want a failed read to be reported", got)
	}
}
