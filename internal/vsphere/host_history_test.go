package vsphere

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/vmware/govmomi/vim25/types"
)

type timedHostPerf struct{ *fakePerf }

func (f timedHostPerf) query(ctx context.Context, specs []types.PerfQuerySpec) ([]types.BasePerfEntityMetricBase, error) {
	response, err := f.fakePerf.query(ctx, specs)
	for _, base := range response {
		entity := base.(*types.PerfEntityMetric)
		// One host skipped the oldest sample and reports slightly earlier.
		offsets := []int{2, 1, 0}
		if entity.Entity.Value == "large" {
			offsets = []int{1, 0}
		}
		for _, offset := range offsets {
			at := perfNow.Add(-time.Duration(offset) * 5 * time.Minute)
			if entity.Entity.Value == "large" {
				at = at.Add(-time.Second)
			}
			entity.SampleInfo = append(entity.SampleInfo, types.PerfSampleInfo{Timestamp: at, Interval: 300})
		}
	}
	return response, err
}

func TestHostHistoryAlignedWeights(t *testing.T) {
	t.Parallel()
	f := newFakePerf()
	f.data = func(id string, key int32, n int) []int64 {
		if id == "large" {
			return []int64{2000, 0}
		}
		if key == f.keys["cpu.usage.average"] {
			return []int64{-1, 9000, 0}
		}
		return []int64{4000, 8000, -1}
	}
	small := HistoryHost{ID: "small", MHz: 1, MemoryMB: 2, Group: ComputeGroup{Name: "a"}, VMs: 3}
	large := HistoryHost{ID: "large", MHz: 9, MemoryMB: 2, Group: ComputeGroup{Name: "b", Standalone: true}, VMs: 8}
	hosts := []HistoryHost{large, small, small}
	got, err := collectHostHistory(t.Context(), timedHostPerf{f}, hosts, 15*time.Minute, 300, perfNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Groups) != 2 || got.Groups[0].VMs != 3 || got.Groups[0].CPU.Values[1] != 90 || got.Groups[0].Memory.Partial != 0 || !math.IsNaN(got.Groups[0].Memory.Values[2]) || !got.Groups[1].Standalone || got.Groups[1].CPU.Values[1] != 20 || f.requests != 1 {
		t.Fatalf("groups: %+v", got.Groups)
	}
	if got.Hosts != 2 || !math.IsNaN(got.CPU.Values[0]) || got.CPU.Values[1] != 27 || got.CPU.Values[2] != 0 || got.CPU.Partial != 0 {
		t.Fatalf("CPU: %+v", got)
	}
	if got.Memory.Values[0] != 40 || got.Memory.Values[1] != 50 || got.Memory.Values[2] != 0 || got.Memory.Partial != 2 {
		t.Fatalf("memory: %+v", got)
	}
}

func TestHostHistoryBounds(t *testing.T) {
	t.Parallel()
	f := newFakePerf()
	f.data = constant(1000)
	f.fault = func(specs []types.PerfQuerySpec) error {
		if len(specs)*2 > DefaultMaxQueryMetrics {
			t.Fatal("oversized request")
		}
		for _, s := range specs {
			if s.Entity.Type != "HostSystem" || len(s.MetricId) != 2 || s.MetricId[0].Instance != "" || s.MetricId[1].Instance != "" || s.IntervalId != 300 || s.MaxSample != 288 {
				t.Fatalf("spec: %+v", s)
			}
		}
		return nil
	}
	hosts := make([]HistoryHost, 33)
	for i := range hosts {
		hosts[i] = HistoryHost{ID: fmt.Sprint(i), MHz: 1, MemoryMB: 1}
	}
	if _, err := collectHostHistory(t.Context(), f, hosts, 24*time.Hour, 300, perfNow); err != nil || f.requests != 2 {
		t.Fatalf("requests %d, error %v", f.requests, err)
	}
	if _, err := collectHostHistory(t.Context(), f, hosts, 24*time.Hour, 20, perfNow); err == nil || f.requests != 2 {
		t.Fatal("accepted excessive window")
	}
	sentinel := errors.New("synthetic query failure")
	f.fault = func([]types.PerfQuerySpec) error { return sentinel }
	if _, err := collectHostHistory(t.Context(), f, hosts, 24*time.Hour, 300, perfNow); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
}

func TestHostHistoryLatestSampleAndMissingCounter(t *testing.T) {
	t.Parallel()
	f := newFakePerf()
	delete(f.keys, "mem.usage.average")
	f.data = func(id string, key int32, n int) []int64 {
		if id == "large" {
			return []int64{2000, -1}
		}
		return []int64{1000, 3000, 2500}
	}
	data, err := collectHostHistory(t.Context(), timedHostPerf{f}, []HistoryHost{{ID: "small", MHz: 1, MemoryMB: 1}, {ID: "large", MHz: 9, MemoryMB: 9}}, 15*time.Minute, 300, perfNow)
	if err != nil {
		t.Fatal(err)
	}
	if data.CPU.CounterMissing || !data.Memory.CounterMissing || data.CPU.LatestHosts != 1 || !data.CPU.LatestAt.Equal(perfNow) || data.CPU.Values[2] != 25 || !data.Groups[0].Memory.CounterMissing {
		t.Fatalf("history: %+v", data)
	}
}
