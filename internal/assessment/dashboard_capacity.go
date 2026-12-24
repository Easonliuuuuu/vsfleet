package assessment

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// CapacityHistory is a single vCenter's observations, oldest first. Skipped
// counts local coverage gaps, never observations of zero usage.
type CapacityHistory struct {
	Samples                   []CapacitySample
	Datastores                []DatastoreCapacity
	Skipped                   int
	MatchedStores, SeenStores int
	StoreGrowth               []StoreGrowth
	// Earlier is the newest capture before the window. It is set only when
	// the window holds no usable sample, so an empty range can say where
	// the evidence is.
	Earlier           time.Time
	Latest            Allocation
	Cores, PhysicalMB int64
	latestGroups      map[string]Allocation
}

type StoreGrowth struct {
	Name  string
	Bytes int64
}

type CapacitySample struct {
	At                    time.Time
	contextID             int64
	StorageBytes          int64
	VMs, Snapshots, Stale int
}

// CapacityHistory reads counts and datastore evidence without loading every
// VM payload or computing pairwise VM diffs for a year of captures. A failed
// peer does not invalidate a successful local collection.
func (s *Service) CapacityHistory(ctx context.Context, name string, since, until time.Time) (CapacityHistory, error) {
	const query = `WITH samples AS (
 SELECT r.id, c.id AS context_id, r.started_at, c.vcenter_id, c.vm_status, vc.status AS vm_collection, sc.status AS snapshots,
 dc.status AS datastores, dc.id AS collection,
 count(DISTINCT v.id) AS vms, count(sn.id) AS total,
 count(CASE WHEN sn.create_time <= c.finished_at - ? THEN 1 END) AS stale
 FROM runs r JOIN context_runs c ON c.run_id=r.id
 LEFT JOIN context_collections vc ON vc.context_run_id=c.id AND vc.kind='vm'
 LEFT JOIN context_collections sc ON sc.context_run_id=c.id AND sc.kind='snapshot'
 LEFT JOIN context_collections dc ON dc.context_run_id=c.id AND dc.kind='datastore'
 LEFT JOIN vm_observations v ON v.context_run_id=c.id
 LEFT JOIN snapshot_observations sn ON sn.vm_observation_id=v.id
 WHERE c.name=? COLLATE NOCASE AND r.started_at BETWEEN ? AND ? AND r.status IN (?,?,?)
 GROUP BY c.id
 )
 SELECT s.id,s.context_id,s.started_at,s.vcenter_id,s.vm_status,coalesce(s.vm_collection,s.vm_status),coalesce(s.snapshots,''),coalesce(s.datastores,''),
 s.vms,s.total,s.stale,ro.payload
 FROM samples s LEFT JOIN resource_observations ro ON ro.collection_id=s.collection
 ORDER BY s.started_at DESC,s.id DESC,ro.moref`
	rows, err := s.Store.db.QueryContext(ctx, query, (30 * 24 * time.Hour).Milliseconds(), name, since.UnixMilli(), until.UnixMilli(), RunComplete, RunPartial, RunFailed)
	if err != nil {
		return CapacityHistory{}, fmt.Errorf("read capacity history: %w", err)
	}
	defer rows.Close()
	var out CapacityHistory
	var prev, latest int64
	var vc string
	var usable bool
	// Avoid retaining file inventories or a full resource per sample.
	type reading struct {
		id             int64
		at             time.Time
		name           string
		capacity, free int64
		identity       []string
	}
	series := map[string][]reading{}
	seen := map[string]bool{}
	for rows.Next() {
		var id, at int64
		var site, vm, collection, snap, ds string
		var p CapacitySample
		var payload []byte
		if err := rows.Scan(&id, &p.contextID, &at, &site, &vm, &collection, &snap, &ds, &p.VMs, &p.Snapshots, &p.Stale, &payload); err != nil {
			return CapacityHistory{}, fmt.Errorf("read capacity sample: %w", err)
		}
		p.At = time.UnixMilli(at).UTC()
		if prev != id {
			prev = id
			usable = Successful(vm) && Successful(collection) && Successful(snap) && Successful(ds)
			if usable && len(out.Samples) == 0 {
				vc, latest = site, id
			}
			usable = usable && site == vc
			if usable {
				out.Samples = append(out.Samples, p)
			} else {
				out.Skipped++
			}
		}
		if !usable || len(payload) == 0 {
			continue
		}
		var d struct {
			ID            string                   `json:"id"`
			Name          string                   `json:"name"`
			Accessible    bool                     `json:"accessible"`
			CapacityBytes int64                    `json:"capacity_bytes"`
			FreeBytes     *int64                   `json:"free_bytes"`
			Backing       vsphere.DatastoreBacking `json:"backing"`
		}
		if err := json.Unmarshal(payload, &d); err != nil {
			return CapacityHistory{}, fmt.Errorf("decode captured datastore: %w", err)
		}
		seen[d.ID] = true
		if !d.Accessible || d.ID == "" || d.CapacityBytes <= 0 || d.FreeBytes == nil || *d.FreeBytes < 0 || *d.FreeBytes > d.CapacityBytes {
			continue
		}
		if entries := series[d.ID]; len(entries) > 0 && entries[len(entries)-1].id == id {
			continue
		}
		r := reading{id: id, at: p.At, name: d.Name, capacity: d.CapacityBytes, free: *d.FreeBytes}
		if id == latest {
			r.identity = DatastoreIdentity(vsphere.Datastore{Backing: d.Backing})
		}
		series[d.ID] = append(series[d.ID], r)
	}
	if err := rows.Err(); err != nil {
		return CapacityHistory{}, fmt.Errorf("scan capacity history: %w", err)
	}
	if len(out.Samples) == 0 {
		var at sql.NullInt64
		err := s.Store.db.QueryRowContext(ctx, `SELECT max(r.started_at) FROM runs r JOIN context_runs c ON c.run_id=r.id
 WHERE c.name=? COLLATE NOCASE AND r.started_at < ? AND r.status IN (?,?)`, name, since.UnixMilli(), RunComplete, RunPartial).Scan(&at)
		if err != nil {
			return CapacityHistory{}, fmt.Errorf("read earlier capture: %w", err)
		}
		if at.Valid {
			out.Earlier = time.UnixMilli(at.Int64).UTC()
		}
		return out, nil
	}
	slices.Reverse(out.Samples)
	// Only the latest qualifying capture needs an allocation summary here.
	// The full audit reuses this read and adds the older observations.
	last := out.Samples[len(out.Samples)-1]
	out.Latest, out.latestGroups, err = s.Store.allocations(ctx, last.contextID, last.VMs)
	if err != nil {
		return CapacityHistory{}, err
	}
	if err := s.Store.physicalCapacity(ctx, last.contextID, &out); err != nil {
		return CapacityHistory{}, err
	}
	out.SeenStores = len(seen)
	for id, readings := range series {
		if readings[0].id != latest {
			continue
		}
		if err := ctx.Err(); err != nil {
			return CapacityHistory{}, err
		}
		slices.Reverse(readings)
		if len(readings) == len(out.Samples) {
			out.MatchedStores++
			first, last := readings[0], readings[len(readings)-1]
			if delta := (last.capacity - last.free) - (first.capacity - first.free); delta > 0 {
				out.StoreGrowth = append(out.StoreGrowth, StoreGrowth{last.name, delta})
			}
			for i, r := range readings {
				out.Samples[i].StorageBytes += r.capacity - r.free
			}
		}
		points := make([]capacityPoint, len(readings))
		for i, r := range readings {
			points[i].run.StartedAt = r.at
			points[i].ds.ds = vsphere.Datastore{CapacityBytes: r.capacity, FreeBytes: r.free}
		}
		first, last := points[0], points[len(points)-1]
		d := DatastoreCapacity{Object: Object{Name: readings[len(readings)-1].name, ID: id}, Identity: readings[len(readings)-1].identity, SpanDays: last.run.StartedAt.Sub(first.run.StartedAt).Hours() / 24}
		d.CapacityBytes, d.FreeBytes = floatPtr(float64(last.ds.ds.CapacityBytes)), floatPtr(float64(last.ds.ds.FreeBytes))
		d.FreePercent = floatPtr(100 * float64(last.ds.ds.FreeBytes) / float64(last.ds.ds.CapacityBytes))
		if len(points) > 1 {
			d.UsedGrowthBytes = floatPtr(float64(last.ds.ds.UsedBytes() - first.ds.ds.UsedBytes()))
		}
		d.Projection = capacityProjection(points, CapacityThresholds{}, false, capacityChangedDuringWindow(points))
		if d.Projection.CrossesAt != nil && d.Projection.CrossesAt.Before(last.run.StartedAt) {
			d.Projection = unknownProjection("fill date outside supported range")
		}
		if (out.Skipped > 0 || len(points) < len(out.Samples)) && d.Projection.Confidence == ProjectionProjected {
			d.Projection.Confidence = ProjectionLow
			d.Projection.Reasons = append(d.Projection.Reasons, "missing observations")
		}
		out.Datastores = append(out.Datastores, d)
	}
	sort.Slice(out.StoreGrowth, func(i, j int) bool {
		a, b := out.StoreGrowth[i], out.StoreGrowth[j]
		if a.Bytes != b.Bytes {
			return a.Bytes > b.Bytes
		}
		return a.Name < b.Name
	})
	sort.Slice(out.Datastores, func(i, j int) bool {
		a, b := out.Datastores[i], out.Datastores[j]
		x, y := a.Projection.CrossesAt, b.Projection.CrossesAt
		if x == nil && y != nil {
			return false
		}
		if x != nil && y == nil {
			return true
		}
		if x != nil && !x.Equal(*y) {
			return x.Before(*y)
		}
		if x == nil {
			rate := func(ds DatastoreCapacity) float64 {
				if ds.UsedGrowthBytes == nil || ds.SpanDays < 1 {
					return math.Inf(-1)
				}
				return *ds.UsedGrowthBytes / ds.SpanDays
			}
			if rate(a) != rate(b) {
				return rate(a) > rate(b)
			}
		}
		if a.Object.Name == b.Object.Name {
			return a.Object.ID < b.Object.ID
		}
		return a.Object.Name < b.Object.Name
	})
	return out, nil
}
