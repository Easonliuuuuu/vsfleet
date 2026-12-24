package assessment

import (
	"fmt"
	"testing"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestFleetHistory(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return start.AddDate(0, 0, n) }
	vms := func(site string, n int) map[string][]vsphere.VM {
		var out []vsphere.VM
		for i := range n {
			id := fmt.Sprintf("%s-%d", site, i)
			out = append(out, vsphere.VM{ID: id, Name: id, InstanceUUID: id})
		}
		return map[string][]vsphere.VM{site: out}
	}
	store := func(id string, used int64, nas string) vsphere.Datastore {
		return vsphere.Datastore{ID: id, Name: id, Accessible: true, CapacityBytes: 1000, FreeBytes: 1000 - used, Backing: vsphere.DatastoreBacking{NASRemote: nas}}
	}
	one := func(site string) []capacityTestContext {
		return []capacityTestContext{{name: site, vcenter: "id-" + site}}
	}

	t.Run("captures of one vCenter at a time add up", func(t *testing.T) {
		t.Parallel()
		s := newCapacityTestStore(t)
		// Small loses one VM on day 4 and big gains two on day 3.
		for i, c := range []struct {
			site string
			n    int
		}{{"small", 10}, {"big", 90}, {"small", 10}, {"big", 92}, {"small", 9}} {
			saveCapacityRun(t, s, day(i), one(c.site), nil, vms(c.site, c.n), nil)
		}
		h, err := (&Service{Store: s}).FleetHistory(t.Context(), []string{"small", "big"}, time.Time{}, day(9), 30)
		if err != nil {
			t.Fatal(err)
		}
		// Day 0 is left out: only one of the two had been read by then.
		want := []int{100, 100, 102, 101}
		if len(h.Samples) != len(want) || !h.Samples[0].At.Equal(day(1)) {
			t.Fatalf("samples = %+v, want %v from day 1", h.Samples, want)
		}
		for i, p := range h.Samples {
			if p.VMs != want[i] {
				t.Errorf("sample %d counts %d VMs, want %d", i, p.VMs, want[i])
			}
		}
		appeared, vanished := 0, 0
		for _, c := range h.Changes {
			appeared, vanished = appeared+c.Appeared, vanished+c.Vanished
		}
		if len(h.Changes) != 5 || appeared != 2 || vanished != 1 {
			t.Errorf("%d comparisons found %d appeared and %d vanished, want 5, 2 and 1", len(h.Changes), appeared, vanished)
		}
	})

	t.Run("an unreachable vCenter does not hide the others", func(t *testing.T) {
		t.Parallel()
		s := newCapacityTestStore(t)
		both := append(one("up"), one("down")...)
		for i := range 4 {
			saveCapacityRun(t, s, day(i), both, nil, vms("up", 5+i), map[string]bool{"down": i > 0})
		}
		service := &Service{Store: s}
		h, err := service.FleetHistory(t.Context(), []string{"up", "down", "never"}, time.Time{}, day(9), 30)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(h.Samples); n != 4 || h.Samples[3].VMs != 8 || h.Runs != 4 || h.Partial != 3 {
			t.Fatalf("history = %+v, want four samples ending at 8 VMs", h)
		}
		if up, down, never := h.Sites[0], h.Sites[1], h.Sites[2]; !up.Last.Equal(day(3)) || !down.Last.Equal(day(0)) || !never.Last.IsZero() {
			t.Errorf("sites = %+v", h.Sites)
		}
		// Past its last reading, the vCenter is left out rather than carried on.
		h, err = service.FleetHistory(t.Context(), []string{"up", "down"}, day(2), day(9), 30)
		if err != nil {
			t.Fatal(err)
		}
		if down := h.Sites[1]; len(h.Samples) != 2 || !down.Last.IsZero() || !down.Earlier.Equal(day(0)) {
			t.Errorf("windowed history = %+v", h)
		}
	})

	t.Run("a datastore two vCenters mount counts once", func(t *testing.T) {
		t.Parallel()
		s := newCapacityTestStore(t)
		const nas = "nas.example:/shared"
		for i := range 2 {
			grown := int64(i) * 100
			saveCapacityRun(t, s, day(2*i), one("a"), map[string][]vsphere.Datastore{"a": {store("shared-a", 200+grown, nas), store("local-a", 300, "")}}, nil, nil)
			saveCapacityRun(t, s, day(2*i+1), one("b"), map[string][]vsphere.Datastore{"b": {store("shared-b", 200+grown, nas)}}, nil, nil)
		}
		h, err := (&Service{Store: s}).FleetHistory(t.Context(), []string{"a", "b"}, time.Time{}, day(9), 30)
		if err != nil {
			t.Fatal(err)
		}
		if len(h.Datastores) != 2 {
			t.Fatalf("datastores = %+v, want the shared one listed once", h.Datastores)
		}
		points := h.Capacity.Series[2].Points
		first, last := points[0], points[len(points)-1]
		if *last.StorageCapacity != 2000 || *last.StorageUsed != 600 || *last.StorageUtilization != 30 || *first.StorageUsed != 500 {
			t.Errorf("storage went from %v to %v used of %v, want 500 to 600 of 2000", *first.StorageUsed, *last.StorageUsed, *last.StorageCapacity)
		}
	})
}
