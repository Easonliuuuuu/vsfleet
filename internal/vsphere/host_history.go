package vsphere

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/vmware/govmomi/vim25/types"

	"github.com/easonliuuuuu/vsfleet/internal/perf"
)

// HistoryHost is the current inventory weight for a host's percentage samples.
type HistoryHost struct {
	ID            string
	MHz, MemoryMB int64
	Group         ComputeGroup
	VMs           int
}

// ComputeGroup distinguishes same-named clusters across inventory paths.
type ComputeGroup struct {
	Name, Path string
	Standalone bool
}

type GroupHistory struct {
	ComputeGroup
	CPU, Memory HostUsage
	Hosts, VMs  int
}

// HostHistory holds percentages in chronological order. NaN marks an empty
// interval. Partial counts intervals with some, but not all, hosts reporting.
type HostHistory struct {
	CPU, Memory HostUsage
	Hosts       int
	Groups      []GroupHistory
}

type HostUsage struct {
	Values  []float64
	Partial int
	// LatestAt is the newest sample in the last populated interval.
	LatestAt       time.Time
	LatestHosts    int
	CounterMissing bool
}

// HostPerfHistory reads only the two aggregate HostSystem counters.
func (c *Client) HostPerfHistory(ctx context.Context, hosts []HistoryHost, window time.Duration, interval int, now time.Time) (HostHistory, error) {
	return collectHostHistory(ctx, perfClient{c}, hosts, window, interval, now)
}

type hostBucket struct {
	weighted, capacity float64
	count              int
	latest             time.Time
}

type groupBuckets struct {
	cpu, mem   []hostBucket
	hosts, vms int
}

func mergeBuckets(total, group []hostBucket) {
	for i, b := range group {
		total[i].capacity += b.capacity
		total[i].weighted += b.weighted
		total[i].count += b.count
		if b.latest.After(total[i].latest) {
			total[i].latest = b.latest
		}
	}
}

func hostUsage(buckets []hostBucket, hosts int, available bool) HostUsage {
	out := HostUsage{CounterMissing: !available, Values: make([]float64, len(buckets))}
	for i, b := range buckets {
		if b.count == 0 {
			out.Values[i] = math.NaN()
			continue
		}
		out.Values[i] = b.weighted / b.capacity
		out.LatestAt, out.LatestHosts = b.latest, b.count
		if b.count < hosts {
			out.Partial++
		}
	}
	return out
}

func collectHostHistory(ctx context.Context, api perfAPI, hosts []HistoryHost, window time.Duration, interval int, now time.Time) (HostHistory, error) {
	step := time.Duration(interval) * time.Second
	if step <= 0 || window < step || window%step != 0 || window/step > DefaultPerfMaxSamples {
		return HostHistory{}, fmt.Errorf("invalid host history window %s at %ds", window, interval)
	}
	n := int(window / step)
	counters := []perf.Counter{}
	for _, c := range perf.Counters {
		if c.Metric == perf.CPUUsage || c.Metric == perf.MemUsage {
			counters = append(counters, c)
		}
	}
	keys, err := resolveCounterKeys(ctx, api, counters)
	if err != nil {
		return HostHistory{}, err
	}
	var ids []types.PerfMetricId
	for _, c := range counters {
		if key, ok := keys[c.Metric]; ok {
			ids = append(ids, types.PerfMetricId{CounterId: key})
		}
	}
	end := now.UTC()
	start := end.Add(-window)
	groups := map[ComputeGroup]*groupBuckets{}
	var order []ComputeGroup
	seen := make(map[string]bool)
	for len(hosts) > 0 {
		if err := ctx.Err(); err != nil {
			return HostHistory{}, err
		}
		batch := map[string]HistoryHost{}
		var specs []types.PerfQuerySpec
		for len(hosts) > 0 && len(specs) < DefaultMaxQueryMetrics/len(ids) {
			h := hosts[0]
			hosts = hosts[1:]
			if h.ID == "" || seen[h.ID] {
				continue
			}
			seen[h.ID] = true
			batch[h.ID] = h
			g := groups[h.Group]
			if g == nil {
				g = &groupBuckets{cpu: make([]hostBucket, n), mem: make([]hostBucket, n)}
				groups[h.Group] = g
				order = append(order, h.Group)
			}
			g.hosts++
			g.vms += h.VMs
			specs = append(specs, types.PerfQuerySpec{
				Entity:    types.ManagedObjectReference{Type: "HostSystem", Value: h.ID},
				StartTime: &start, EndTime: &end, MaxSample: int32(n), IntervalId: int32(interval),
				Format: string(types.PerfFormatNormal), MetricId: ids,
			})
		}
		if len(specs) == 0 {
			continue
		}
		response, err := api.query(ctx, specs)
		if err != nil {
			return HostHistory{}, fmt.Errorf("read host performance: %w", err)
		}
		for _, base := range response {
			entity, ok := base.(*types.PerfEntityMetric)
			if !ok {
				continue
			}
			h, ok := batch[entity.Entity.Value]
			if !ok {
				continue
			}
			delete(batch, h.ID)
			g := groups[h.Group]
			for _, value := range entity.Value {
				series, ok := value.(*types.PerfMetricIntSeries)
				if !ok || series.Id.Instance != "" {
					continue
				}
				switch series.Id.CounterId {
				case keys[perf.CPUUsage]:
					addHostSamples(g.cpu, entity.SampleInfo, series.Value, h.MHz, end, step)
				case keys[perf.MemUsage]:
					addHostSamples(g.mem, entity.SampleInfo, series.Value, h.MemoryMB, end, step)
				}
			}
		}
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].Name == order[j].Name {
			return order[i].Path < order[j].Path
		}
		return order[i].Name < order[j].Name
	})
	cpu, mem := make([]hostBucket, n), make([]hostBucket, n)
	_, cpuOK := keys[perf.CPUUsage]
	_, memOK := keys[perf.MemUsage]
	out := HostHistory{Hosts: len(seen)}
	for _, key := range order {
		g := groups[key]
		mergeBuckets(cpu, g.cpu)
		mergeBuckets(mem, g.mem)
		out.Groups = append(out.Groups, GroupHistory{ComputeGroup: key, Hosts: g.hosts, VMs: g.vms, CPU: hostUsage(g.cpu, g.hosts, cpuOK), Memory: hostUsage(g.mem, g.hosts, memOK)})
	}
	out.CPU, out.Memory = hostUsage(cpu, out.Hosts, cpuOK), hostUsage(mem, out.Hosts, memOK)
	return out, nil
}

// QueryPerf may omit intervals, and different hosts can finish a sample at
// different times. Bucket by the interval ending at each point on the axis.
func addHostSamples(buckets []hostBucket, info []types.PerfSampleInfo, values []int64, capacity int64, end time.Time, step time.Duration) {
	if capacity <= 0 {
		return
	}
	used := make([]bool, len(buckets))
	for i := min(len(info), len(values)) - 1; i >= 0; i-- {
		age := end.Sub(info[i].Timestamp)
		if age < 0 || age >= step*time.Duration(len(buckets)) || values[i] < 0 {
			continue
		}
		slot := len(buckets) - 1 - int(age/step)
		if used[slot] {
			continue
		}
		used[slot] = true
		b := &buckets[slot]
		b.weighted += float64(values[i]) / 100 * float64(capacity)
		b.capacity += float64(capacity)
		b.count++
		if info[i].Timestamp.After(b.latest) {
			b.latest = info[i].Timestamp
		}
	}
}
