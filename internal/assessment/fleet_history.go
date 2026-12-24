package assessment

import (
	"context"
	"errors"
	"slices"
	"time"
)

// FleetHistory is several vCenters' observations added together. Each vCenter
// counts from its own usable captures, so captures of one vCenter at a time
// add up, and one that cannot be reached leaves the others readable.
type FleetHistory struct {
	// Samples add every vCenter's reading at that time, or its last one
	// before it. They start once each vCenter has one, because a vCenter
	// joining the total part way would read as growth.
	Samples []CapacitySample
	Sites   []FleetSite
	// Runs is how many captures contributed, and Partial how many of those
	// failed to read some other vCenter.
	Runs, Partial int
	// Changes compare each capture with the previous one of the same vCenter.
	// Their VMCount is not set; Samples hold the totals.
	Changes []ChurnPoint
	// Capacity adds each vCenter's first and last capture in the window.
	Capacity   CapacityTrend
	Datastores []DatastoreCapacity
}

// FleetSite says what one vCenter contributed. First and Last are zero when it
// has no usable capture in the window; Earlier is then its newest before it.
type FleetSite struct {
	Name                 string
	First, Last, Earlier time.Time
}

type fleetRead struct {
	window  TrendOptions
	history CapacityHistory
}

// FleetHistory reads the named vCenters over a window. compare bounds how many
// of the newest captures are compared, since that reads every VM in each.
func (s *Service) FleetHistory(ctx context.Context, names []string, since, until time.Time, compare int) (FleetHistory, error) {
	var out FleetHistory
	var reads []fleetRead
	used := map[int64]Run{}
	for _, name := range names {
		window, coverage, err := s.ScopedTrendWindow(ctx, name, since, 0)
		if err != nil && !errors.Is(err, ErrUnknownStoredContext) {
			return out, err
		}
		site := FleetSite{Name: name, First: coverage.First, Last: coverage.Last, Earlier: coverage.Earlier}
		if coverage.Runs > 0 {
			history, err := s.CapacityHistory(ctx, name, since, until)
			if err != nil {
				return out, err
			}
			if len(history.Samples) == 0 {
				site.First, site.Last = time.Time{}, time.Time{}
			} else {
				reads = append(reads, fleetRead{window, history})
				for _, run := range window.selectedRuns {
					used[run.ID] = run
				}
			}
		}
		out.Sites = append(out.Sites, site)
	}
	if len(reads) == 0 {
		return out, nil
	}
	out.Runs = len(used)
	for _, run := range used {
		if run.Status == RunPartial {
			out.Partial++
		}
	}
	out.Samples = addSamples(reads)
	var err error
	if out.Changes, err = s.fleetChanges(ctx, reads, used, compare); err != nil {
		return out, err
	}
	if out.Capacity, err = s.fleetCapacity(ctx, reads); err != nil {
		return out, err
	}
	out.addDatastores(reads)
	return out, nil
}

// addSamples steps through every capture time, carrying each vCenter's last
// reading forward.
func addSamples(reads []fleetRead) []CapacitySample {
	var start time.Time
	var times []time.Time
	for _, r := range reads {
		if first := r.history.Samples[0].At; first.After(start) {
			start = first
		}
		for _, p := range r.history.Samples {
			times = append(times, p.At)
		}
	}
	slices.SortFunc(times, time.Time.Compare)
	times = slices.CompactFunc(times, time.Time.Equal)
	next := make([]int, len(reads))
	var out []CapacitySample
	for _, at := range times {
		total := CapacitySample{At: at}
		for i, r := range reads {
			samples := r.history.Samples
			for next[i] < len(samples) && !samples[next[i]].At.After(at) {
				next[i]++
			}
			if next[i] > 0 {
				p := samples[next[i]-1]
				total.VMs += p.VMs
				total.Snapshots += p.Snapshots
				total.Stale += p.Stale
			}
		}
		if !at.Before(start) {
			out = append(out, total)
		}
	}
	return out
}

// fleetChanges counts what changed in each of the newest captures. vCenters
// that share a pair of captures are compared together, so a capture of the
// whole fleet costs one comparison.
func (s *Service) fleetChanges(ctx context.Context, reads []fleetRead, used map[int64]Run, limit int) ([]ChurnPoint, error) {
	since := map[int64]map[int64][]string{} // capture, the one before it, vCenters
	for _, r := range reads {
		runs := r.window.selectedRuns
		for i := 1; i < len(runs); i++ {
			if since[runs[i].ID] == nil {
				since[runs[i].ID] = map[int64][]string{}
			}
			since[runs[i].ID][runs[i-1].ID] = append(since[runs[i].ID][runs[i-1].ID], r.window.Contexts...)
		}
	}
	runs := make([]Run, 0, len(used))
	for _, run := range used {
		runs = append(runs, run)
	}
	slices.SortFunc(runs, func(a, b Run) int {
		if c := a.StartedAt.Compare(b.StartedAt); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	runs = runs[max(0, len(runs)-limit):]
	points := make([]ChurnPoint, 0, len(runs))
	for _, run := range runs {
		point := ChurnPoint{Run: run}
		for before, names := range since[run.ID] {
			d, err := s.Store.DiffForContexts(ctx, before, run.ID, false, names)
			if err != nil {
				return nil, err
			}
			point.count(d.VMs)
		}
		points = append(points, point)
	}
	return points, nil
}

// fleetCapacity adds up the ends of each vCenter's window.
func (s *Service) fleetCapacity(ctx context.Context, reads []fleetRead) (CapacityTrend, error) {
	type ends struct{ first, last int64 }
	shared := map[ends]*TrendOptions{}
	var order []ends
	for _, r := range reads {
		window := r.window.Ends()
		runs := window.selectedRuns
		key := ends{runs[0].ID, runs[len(runs)-1].ID}
		if shared[key] == nil {
			shared[key] = &window
			order = append(order, key)
			continue
		}
		shared[key].Contexts = append(slices.Clone(shared[key].Contexts), window.Contexts...)
	}
	first, last := map[string]CapacityPoint{}, map[string]CapacityPoint{}
	grown := false
	kinds := []string{"host", "cluster", "datastore"}
	for _, key := range order {
		trend, err := s.Store.CapacityTrend(ctx, *shared[key], kinds)
		if err != nil {
			return CapacityTrend{}, err
		}
		for _, series := range trend.Series {
			if n := len(series.Points); series.Scope == "estate" && n > 0 {
				first[series.Kind] = addCapacity(first[series.Kind], series.Points[0])
				last[series.Kind] = addCapacity(last[series.Kind], series.Points[n-1])
				grown = grown || n > 1
			}
		}
	}
	out := CapacityTrend{Kinds: kinds}
	for _, kind := range kinds {
		points := []CapacityPoint{last[kind]}
		if grown {
			points = []CapacityPoint{first[kind], last[kind]}
		}
		out.Series = append(out.Series, CapacitySeries{Kind: kind, Scope: "estate", Points: points})
	}
	return out, nil
}

// addCapacity adds two readings. One that did not report a metric adds nothing
// to it, as within a single capture.
func addCapacity(a, b CapacityPoint) CapacityPoint {
	add := func(x, y *float64) *float64 {
		switch {
		case x == nil:
			return y
		case y == nil:
			return x
		}
		return floatPtr(*x + *y)
	}
	percent := func(used, capacity *float64) *float64 {
		if used == nil || capacity == nil || *capacity <= 0 {
			return nil
		}
		return floatPtr(*used / *capacity * 100)
	}
	out := CapacityPoint{
		CPUCapacity: add(a.CPUCapacity, b.CPUCapacity), CPUUsed: add(a.CPUUsed, b.CPUUsed),
		MemoryCapacity: add(a.MemoryCapacity, b.MemoryCapacity), MemoryUsed: add(a.MemoryUsed, b.MemoryUsed),
		StorageCapacity: add(a.StorageCapacity, b.StorageCapacity), StorageUsed: add(a.StorageUsed, b.StorageUsed),
		StorageFree: add(a.StorageFree, b.StorageFree),
	}
	out.CPUUtilization = percent(out.CPUUsed, out.CPUCapacity)
	out.MemoryUtilization = percent(out.MemoryUsed, out.MemoryCapacity)
	out.StorageUtilization = percent(out.StorageUsed, out.StorageCapacity)
	return out
}

// addDatastores lists each datastore once. Where two vCenters mount the same
// one, the vCenter read last describes it.
func (h *FleetHistory) addDatastores(reads []fleetRead) {
	newest := slices.Clone(reads)
	slices.SortStableFunc(newest, func(a, b fleetRead) int {
		return b.history.Samples[len(b.history.Samples)-1].At.Compare(a.history.Samples[len(a.history.Samples)-1].At)
	})
	seen := map[string]bool{}
	for _, r := range newest {
		var mine []string
		for _, ds := range r.history.Datastores {
			if slices.ContainsFunc(ds.Identity, func(id string) bool { return seen[id] }) {
				h.Capacity.dropStorage(ds)
				continue
			}
			mine = append(mine, ds.Identity...)
			ds.Object.Context = r.window.Contexts[0]
			h.Datastores = append(h.Datastores, ds)
		}
		for _, id := range mine {
			seen[id] = true
		}
	}
}

// dropStorage takes a datastore another vCenter already counted out of the
// storage totals. Only its used space is known at the start of the window.
func (c *CapacityTrend) dropStorage(ds DatastoreCapacity) {
	for i := range c.Series {
		if c.Series[i].Kind != "datastore" {
			continue
		}
		points := c.Series[i].Points
		last := &points[len(points)-1]
		if last.StorageCapacity == nil || last.StorageUsed == nil {
			return
		}
		used := *ds.CapacityBytes - *ds.FreeBytes
		duplicate := CapacityPoint{StorageCapacity: floatPtr(-*ds.CapacityBytes), StorageUsed: floatPtr(-used), StorageFree: floatPtr(-*ds.FreeBytes)}
		*last = addCapacity(*last, duplicate)
		if len(points) > 1 && points[0].StorageUsed != nil {
			if ds.UsedGrowthBytes != nil {
				used -= *ds.UsedGrowthBytes
			}
			points[0] = CapacityPoint{Run: points[0].Run, StorageUsed: floatPtr(*points[0].StorageUsed - used)}
		}
	}
}
