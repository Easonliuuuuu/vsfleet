package vsphere

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/vmware/govmomi/vim25/types"

	"github.com/easonliuuuuu/vsfleet/internal/perf"
)

// HistoryHost is the current inventory weight for a host's percentage samples.
type HistoryHost struct {
	ID            string
	MHz, MemoryMB int64
}

// HostHistory holds percentages in chronological order. NaN marks an empty
// interval. Partial counts intervals with some, but not all, hosts reporting.
type HostHistory struct {
	CPU, Memory HostUsage
	Hosts       int
}

type HostUsage struct {
	Values  []float64
	Partial int
}

// HostPerfHistory reads only the two aggregate HostSystem counters.
func (c *Client) HostPerfHistory(ctx context.Context, hosts []HistoryHost, window time.Duration, interval int, now time.Time) (HostHistory, error) {
	return collectHostHistory(ctx, perfClient{c}, hosts, window, interval, now)
}

type hostBucket struct {
	weighted, capacity float64
	count              int
}

func hostUsage(buckets []hostBucket, hosts int) HostUsage {
	out := HostUsage{Values: make([]float64, len(buckets))}
	for i, b := range buckets {
		if b.count == 0 {
			out.Values[i] = math.NaN()
			continue
		}
		out.Values[i] = b.weighted / b.capacity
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
	cpu, mem := make([]hostBucket, n), make([]hostBucket, n)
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
			for _, value := range entity.Value {
				series, ok := value.(*types.PerfMetricIntSeries)
				if !ok || series.Id.Instance != "" {
					continue
				}
				switch series.Id.CounterId {
				case keys[perf.CPUUsage]:
					addHostSamples(cpu, entity.SampleInfo, series.Value, h.MHz, end, step)
				case keys[perf.MemUsage]:
					addHostSamples(mem, entity.SampleInfo, series.Value, h.MemoryMB, end, step)
				}
			}
		}
	}
	count := len(seen)
	return HostHistory{CPU: hostUsage(cpu, count), Memory: hostUsage(mem, count), Hosts: count}, nil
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
	}
}
