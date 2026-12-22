package demo

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// ListAlarms gathers the alarms already on the demo's clusters and
// datastores, so the dashboard and the resource pages always agree.
func (b *Backend) ListAlarms(_ context.Context, cc *config.Context) (vsphere.AlarmList, error) {
	inv := b.inventories[cc.Name]
	if inv == nil {
		return vsphere.AlarmList{}, fmt.Errorf("%s has no sample inventory", cc.Name)
	}
	ids := map[string]string{}
	for i := range inv.Hosts {
		ids["HostSystem/"+inv.Hosts[i].Name] = inv.Hosts[i].ID
	}
	for i := range inv.Clusters {
		ids["ClusterComputeResource/"+inv.Clusters[i].Name] = inv.Clusters[i].ID
	}
	for i := range inv.Datastores {
		ids["Datastore/"+inv.Datastores[i].Name] = inv.Datastores[i].ID
	}
	var list vsphere.AlarmList
	add := func(alarms []vsphere.Alarm) {
		for _, a := range alarms {
			list.Alarms = append(list.Alarms, vsphere.TriggeredAlarm{
				Alarm: a, EntityID: ids[a.EntityType+"/"+a.Entity],
				Since: demoNow.Add(-time.Duration(1+pickN(96, cc.Name, a.Name, a.Entity)) * time.Hour),
			})
		}
	}
	for i := range inv.Clusters {
		add(inv.Clusters[i].Alarms)
	}
	for i := range inv.Datastores {
		add(inv.Datastores[i].Alarms)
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
