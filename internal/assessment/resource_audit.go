package assessment

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// ResourceAudit uses the Capacity page's qualifying captures. VM allocation
// includes powered-off machines but excludes templates. Hosts are installed
// hardware, including standalone hosts and hosts in maintenance.
type ResourceAudit struct {
	History           CapacityHistory
	Allocations       []Allocation
	Cores, PhysicalMB int64
	Changes           []ClusterGrowth
}

type Allocation struct {
	VMs, VCPU, MemoryMB       int64
	MissingCPU, MissingMemory bool
}

type ClusterGrowth struct {
	Name string
	Allocation
}

func (s *Service) ResourceAudit(ctx context.Context, name string, since, until time.Time) (ResourceAudit, error) {
	h, err := s.CapacityHistory(ctx, name, since, until)
	if err != nil || len(h.Samples) == 0 {
		return ResourceAudit{History: h}, err
	}
	a := ResourceAudit{History: h, Cores: h.Cores, PhysicalMB: h.PhysicalMB}
	var first, last map[string]Allocation
	for i, p := range h.Samples {
		total, groups := h.Latest, h.latestGroups
		if i < len(h.Samples)-1 {
			total, groups, err = s.Store.allocations(ctx, p.contextID, p.VMs)
			if err != nil {
				return ResourceAudit{}, err
			}
		}
		a.Allocations = append(a.Allocations, total)
		if i == 0 {
			first = groups
		}
		last = groups
	}
	if len(h.Samples) > 1 {
		a.Changes = clusterGrowth(first, last)
	}
	return a, nil
}

func (s *Store) physicalCapacity(ctx context.Context, id int64, h *CapacityHistory) error {
	// An incomplete host denominator would inflate the overcommit ratio.
	const hosts = `WITH hardware AS (
 SELECT c.item_count,r.moref,json_extract(r.payload,'$.cpu_cores') AS cores,json_extract(r.payload,'$.memory_mb') AS mb
 FROM context_collections c JOIN resource_observations r ON r.collection_id=c.id
 WHERE c.context_run_id=? AND c.kind='host' AND c.status='success' GROUP BY r.moref)
 SELECT CASE WHEN count(*)=max(item_count) AND count(*)=count(cores) AND min(cores)>0 THEN sum(cores) ELSE 0 END,
 CASE WHEN count(*)=max(item_count) AND count(*)=count(mb) AND min(mb)>0 THEN sum(mb) ELSE 0 END FROM hardware`
	if err := s.db.QueryRowContext(ctx, hosts, id).Scan(&h.Cores, &h.PhysicalMB); err != nil {
		return fmt.Errorf("read physical capacity: %w", err)
	}
	return nil
}

// Aggregate in SQLite so a year of captures never loads VM payloads into memory.
func (s *Store) allocations(ctx context.Context, id int64, expected int) (Allocation, map[string]Allocation, error) {
	const query = `WITH vms AS (
 SELECT coalesce(json_extract(payload,'$.cluster'),'') AS cluster,
 json_extract(payload,'$.cpu') AS cpu,json_extract(payload,'$.memory_mb') AS mb
 ,coalesce(json_extract(payload,'$.is_template'),0) AS template
 FROM vm_observations WHERE context_run_id=?)
 SELECT cluster,template,count(*),coalesce(sum(cpu),0),coalesce(sum(mb),0),
 count(cpu)<count(*) OR min(coalesce(cpu,0))<=0,count(mb)<count(*) OR min(coalesce(mb,0))<=0
 FROM vms GROUP BY cluster,template`
	var total Allocation
	rows, err := s.db.QueryContext(ctx, query, id)
	if err != nil {
		return total, nil, fmt.Errorf("read VM allocations: %w", err)
	}
	defer rows.Close()
	groups := map[string]Allocation{}
	for rows.Next() {
		var name string
		var template bool
		var v Allocation
		if err := rows.Scan(&name, &template, &v.VMs, &v.VCPU, &v.MemoryMB, &v.MissingCPU, &v.MissingMemory); err != nil {
			return total, nil, fmt.Errorf("scan VM allocation: %w", err)
		}
		expected -= int(v.VMs)
		if template {
			continue
		}
		groups[name] = v
		total.VMs += v.VMs
		total.VCPU += v.VCPU
		total.MemoryMB += v.MemoryMB
		total.MissingCPU = total.MissingCPU || v.MissingCPU
		total.MissingMemory = total.MissingMemory || v.MissingMemory
	}
	if err := rows.Err(); err != nil {
		return total, nil, fmt.Errorf("read VM allocations: %w", err)
	}
	if expected != 0 {
		return total, nil, fmt.Errorf("capture changed during audit, refresh to retry")
	}
	return total, groups, nil
}

func clusterGrowth(first, last map[string]Allocation) []ClusterGrowth {
	for k := range first {
		if _, ok := last[k]; !ok {
			last[k] = Allocation{}
		}
	}
	var changes []ClusterGrowth
	for k, b := range last {
		a := first[k]
		d := Allocation{VMs: b.VMs - a.VMs, VCPU: b.VCPU - a.VCPU, MemoryMB: b.MemoryMB - a.MemoryMB, MissingCPU: a.MissingCPU || b.MissingCPU, MissingMemory: a.MissingMemory || b.MissingMemory}
		if d.MissingCPU {
			d.VCPU = 0
		}
		if d.MissingMemory {
			d.MemoryMB = 0
		}
		if d != (Allocation{}) {
			changes = append(changes, ClusterGrowth{k, d})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		a, b := changes[i], changes[j]
		if a.VCPU != b.VCPU {
			return a.VCPU > b.VCPU
		}
		if a.MemoryMB != b.MemoryMB {
			return a.MemoryMB > b.MemoryMB
		}
		return a.Name < b.Name
	})
	return changes
}
