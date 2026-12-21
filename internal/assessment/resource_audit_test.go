package assessment

import (
	"testing"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestResourceAudit(t *testing.T) {
	t.Parallel()
	store := newTrendTestStore(t)
	service := Service{Store: store}
	ctx := t.Context()
	prod := trendCtx{name: "prod", vcenter: "vc1"}
	peer := trendCtx{name: "peer", vcenter: "vc2", vmStatus: "failed"}
	vm := vsphere.VM{ID: "vm1", CPU: 2, MemoryMB: 4096, Cluster: "east", PowerState: "poweredOff"}
	prod.vms = []vsphere.VM{vm, {ID: "template", IsTemplate: true, CPU: 100, MemoryMB: 100000}}
	prod.ds = []vsphere.Datastore{{ID: "shared", Name: "Shared", CapacityBytes: 1000, Accessible: true, FreeBytes: 500}, {ID: "offline", CapacityBytes: 500, Accessible: true, FreeBytes: 20}}
	saveTrendRun(t, store, day(1), prod, peer)
	saveTrendRun(t, store, day(2), trendCtx{name: "prod", vcenter: "vc1", vmStatus: "failed"})
	prod.vms[0].Cluster = "west"
	prod.vms[0].CPU = 8
	prod.ds[0].FreeBytes = 300
	prod.ds[1].Accessible = false
	run := saveTrendRun(t, store, day(3), prod, peer)
	// Add two physical hosts to the last capture, including a standalone host.
	var id int64
	if err := store.db.QueryRowContext(ctx, `UPDATE context_collections SET status='success',item_count=2 WHERE kind='host' AND context_run_id=(SELECT id FROM context_runs WHERE name='prod' AND run_id=?) RETURNING id`, run.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `INSERT INTO resource_observations(collection_id,kind,moref,name,payload) VALUES
 (?,'host','h1','a','{"cpu_cores":2,"memory_mb":1024,"cluster":"west"}'),
 (?,'host','h2','b','{"cpu_cores":4,"memory_mb":2048}')`, id, id); err != nil {
		t.Fatal(err)
	}
	a, err := service.ResourceAudit(ctx, "PROD", day(1), day(3))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Allocations) != 2 || a.History.Skipped != 1 || a.Allocations[1] != (Allocation{VMs: 1, VCPU: 8, MemoryMB: 4096}) || a.Cores != 6 || a.PhysicalMB != 3072 {
		t.Fatalf("allocation: %+v", a)
	}
	if len(a.Changes) != 2 || a.Changes[0].Name != "west" || a.Changes[0].VCPU != 8 || a.Changes[1].VMs != -1 {
		t.Fatal(a.Changes)
	}
	h := a.History
	if h.Latest != a.Allocations[1] || h.Cores != 6 || h.PhysicalMB != 3072 {
		t.Fatalf("dashboard allocation differs from audit: %+v", h)
	}
	if h.MatchedStores != 1 || h.SeenStores != 2 || h.Samples[0].StorageBytes != 500 || h.Samples[1].StorageBytes != 700 || len(h.StoreGrowth) != 1 || h.StoreGrowth[0].Bytes != 200 {
		t.Fatal(h)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE resource_observations SET payload='{"memory_mb":2048}' WHERE collection_id=? AND moref='h2'`, id); err != nil {
		t.Fatal(err)
	}
	one, err := service.ResourceAudit(ctx, "prod", day(3), day(3))
	if err != nil || one.Cores != 0 || one.PhysicalMB != 3072 || len(one.Changes) > 0 || len(one.History.StoreGrowth) > 0 {
		t.Fatal(one, err)
	}
	empty, err := service.ResourceAudit(ctx, "peer", day(1), day(3))
	if err != nil || len(empty.Allocations) != 0 || empty.History.Skipped != 2 {
		t.Fatal(empty, err)
	}
}
