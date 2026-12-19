package tui

import (
	"fmt"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/humanize"
)

func auditMemory(mb int64) string {
	if mb == 0 {
		return "0"
	}
	return humanize.MBPrecise(mb)
}

func auditRatio(allocated, physical int64, missing bool, unit func(int64) string) string {
	if physical <= 0 || missing {
		return "—"
	}
	return fmt.Sprintf("%s / %s   %.2f×", unit(allocated), unit(physical), float64(allocated)/float64(physical))
}

func (m *Model) auditLines(a assessment.ResourceAudit) []string {
	h, t, w := a.History, m.theme, m.width
	n := len(a.Allocations)
	if n == 0 {
		return nil
	}
	last := a.Allocations[n-1]
	number := func(v int64) string { return fmt.Sprint(v) }
	lines := []string{t.dim.Render("  All VM power states · templates excluded"), "", t.header.Render("  ALLOCATED / PHYSICAL · last capture")}
	lines = append(lines, joinEnds("  vCPU / core", auditRatio(last.VCPU, a.Cores, last.MissingCPU, number), w),
		joinEnds("  Configured / physical memory", auditRatio(last.MemoryMB, a.PhysicalMB, last.MissingMemory, auditMemory), w))
	if a.Cores == 0 || a.PhysicalMB == 0 {
		lines = append(lines, t.warn.Render("  Physical host data incomplete"))
	}
	header := "FIRST → LAST"
	if n == 1 {
		header = "LAST"
	}
	lines = append(lines, "", t.header.Render(joinEnds("  CAPTURE HISTORY", header, w)))
	for _, metric := range []struct {
		label string
		value func(int) (int64, bool)
		unit  func(int64) string
	}{
		{"VMs", func(i int) (int64, bool) { return a.Allocations[i].VMs, true }, number},
		{"Allocated vCPU", func(i int) (int64, bool) { v := a.Allocations[i]; return v.VCPU, !v.MissingCPU }, number},
		{"Configured RAM", func(i int) (int64, bool) { v := a.Allocations[i]; return v.MemoryMB, !v.MissingMemory }, auditMemory},
		{"Storage used", func(i int) (int64, bool) { return h.Samples[i].StorageBytes, h.MatchedStores > 0 }, func(v int64) string {
			if v == 0 {
				return "0"
			}
			return humanize.Bytes(v)
		}},
	} {
		values := make([]float64, n)
		valid := true
		for i := range values {
			v, ok := metric.value(i)
			valid = valid && ok
			values[i] = float64(v)
		}
		label := "  " + pad(metric.label, 17, false)
		if !valid {
			lines = append(lines, joinEnds(label, t.warn.Render("incomplete"), w))
			continue
		}
		start, _ := metric.value(0)
		end, _ := metric.value(n - 1)
		text := metric.unit(end)
		if n > 1 {
			text = metric.unit(start) + " → " + text
			label += t.accent.Render(trendColumns(values, clamp(w-44, 0, 32)))
		}
		lines = append(lines, joinEnds(label, text, w))
	}
	lines = append(lines, t.dim.Render(fmt.Sprintf("  Storage · %d/%d datastores readable in every capture", h.MatchedStores, h.SeenStores)))
	if n < 2 {
		return append(lines, t.dim.Render("  Growth needs two usable captures"))
	}
	row := func(name, vm, cpu, mem string) string {
		return "  " + pad(name, max(8, w-34), false) + pad(vm, 9, true) + pad(cpu, 10, true) + pad(mem, 13, true)
	}
	lines = append(lines, "", t.header.Render(row("CLUSTER CHANGE", "VMs", "vCPU", "RAM")))
	for _, c := range a.Changes {
		name := c.Name
		if name == "" {
			name = "Unclustered"
		}
		cpu, mem := fmt.Sprintf("%+d", c.VCPU), "0"
		if c.MemoryMB > 0 {
			mem = "+" + auditMemory(c.MemoryMB)
		} else if c.MemoryMB < 0 {
			mem = "-" + auditMemory(-c.MemoryMB)
		}
		if c.MissingCPU {
			cpu = "—"
		}
		if c.MissingMemory {
			mem = "—"
		}
		lines = append(lines, row(name, fmt.Sprintf("%+d", c.VMs), cpu, mem))
	}
	if len(a.Changes) == 0 {
		lines = append(lines, t.dim.Render("  No net cluster changes"))
	}
	lines = append(lines, "", t.header.Render(joinEnds("  DATASTORE GROWTH", "USED SPACE", w)))
	for _, d := range h.StoreGrowth {
		lines = append(lines, joinEnds("  "+truncate(d.Name, max(8, w-18)), signedBytes(float64(d.Bytes)), w))
	}
	if len(h.StoreGrowth) == 0 {
		lines = append(lines, t.dim.Render("  No measured increases"))
	}
	return lines
}
