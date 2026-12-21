package assessment

import (
	"testing"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestCapacityHistoryWindow(t *testing.T) {
	t.Parallel()
	store := newCapacityTestStore(t)
	service := Service{Store: store}
	sites := []capacityTestContext{{name: "prod", vcenter: "vc-1"}, {name: "edge", vcenter: "vc-2"}}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for i := 0; i < 6; i++ {
		at := start.Add(time.Duration(i) * 2 * day)
		ds := vsphere.Datastore{ID: "ds", Name: "fast", Accessible: true, CapacityBytes: 1000, FreeBytes: 500 - int64(i)*50}
		old := vsphere.Datastore{ID: "old", Name: "offline", Accessible: i < 5, CapacityBytes: 1000, FreeBytes: 10}
		vm := vsphere.VM{ID: "vm", Name: "billing", Snapshots: []vsphere.VMSnapshot{{ID: "old", CreateTime: at.Add(-31 * day)}, {ID: "new", CreateTime: at}}}
		saveCapacityRun(t, store, at, sites, map[string][]vsphere.Datastore{"prod": {ds, old}}, map[string][]vsphere.VM{"prod": {vm}}, map[string]bool{"edge": true, "prod": i == 1})
	}
	for _, tc := range []struct {
		name, site               string
		since, until, n, skipped int
		confidence               ProjectionConfidence
		earlier                  int // day of the newest earlier capture, or -1
	}{
		{"peer failed", "prod", 4, 10, 4, 0, ProjectionLow, -1},
		{"local gap", "prod", 0, 10, 5, 1, ProjectionLow, -1},
		{"one capture", "prod", 10, 10, 1, 0, ProjectionUnknown, -1},
		{"before window", "prod", 11, 14, 0, 0, "", 10},
		{"failed site", "edge", 0, 10, 0, 6, "", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := service.CapacityHistory(t.Context(), tc.site, start.Add(time.Duration(tc.since)*day), start.Add(time.Duration(tc.until)*day))
			if err != nil {
				t.Fatal(err)
			}
			if len(h.Samples) != tc.n || h.Skipped != tc.skipped {
				t.Fatalf("samples %+v skipped %d", h.Samples, h.Skipped)
			}
			if want := start.Add(time.Duration(tc.earlier) * day); tc.earlier < 0 && !h.Earlier.IsZero() || tc.earlier >= 0 && !h.Earlier.Equal(want) {
				t.Fatalf("earlier capture %v, want day %d", h.Earlier, tc.earlier)
			}
			if tc.n == 0 {
				if len(h.Datastores) != 0 {
					t.Fatal("leaked datastores")
				}
				return
			}
			if p := h.Samples[0]; p.VMs != 1 || p.Snapshots != 2 || p.Stale != 1 || !p.At.Equal(start.Add(time.Duration(tc.since)*day)) {
				t.Fatal(p)
			}
			if len(h.Datastores) != 1 || h.Datastores[0].Object.Name != "fast" {
				t.Fatal(h.Datastores)
			}
			d := h.Datastores[0]
			if d.Projection.Confidence != tc.confidence {
				t.Fatal(d.Projection)
			}
			if tc.n > 1 {
				if d.Projection.CrossesAt == nil || !d.Projection.CrossesAt.Equal(start.Add(20*day)) || *d.UsedGrowthBytes != 25*d.SpanDays {
					t.Fatal(d)
				}
			} else if d.UsedGrowthBytes != nil || d.Projection.CrossesAt != nil {
				t.Fatal("invented growth")
			}
		})
	}
}
