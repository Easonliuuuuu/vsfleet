package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/humanize"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// inventoryPanels uses the existing inventory cache. The two read times
// can differ from each other and from the latest performance sample.
func (m *Model) inventoryPanels(st *contextState) []string {
	t := m.theme
	c := capacityForDashboard(st)
	rows := make([]string, 4)
	for i, r := range []struct {
		label  chartFamily
		sample capacitySample
		unit   func(int64) string
		kind   vsphere.Kind
	}{
		{"CPU", c.cpu, humanize.MHz, vsphere.KindHost},
		{"Memory", c.memory, humanize.MBPrecise, vsphere.KindHost},
		{"Storage", c.storage, humanize.Bytes, vsphere.KindDatastore},
	} {
		w := (i+1)*m.width/3 - i*m.width/3
		s := r.sample
		coverage, amount, bar := "—", "—", "—"
		if st.kind(r.kind).loaded {
			coverage = fmt.Sprintf("%d/%d", s.included, s.seen)
		}
		if s.total > 0 {
			used := r.unit(s.used)
			if s.used == 0 {
				used = "0"
			}
			amount = used + " / " + r.unit(s.total)
			bar = capacityBar(s.used, s.total, w-9)
		}
		heading := truncate(string(r.label)+" "+coverage, w-5)
		rows[0] += t.rule.Render("┌─ ") + t.title.Render(heading) + t.rule.Render(" "+strings.Repeat("─", w-5-ansi.StringWidth(heading))+"┐")
		edge := t.rule.Render("│")
		rows[1] += edge + " " + t.metricInk(r.label).Render(pad(bar, w-4, false)) + " " + edge
		rows[2] += edge + " " + pad(amount, w-4, false) + " " + edge
		rows[3] += t.rule.Render("└" + strings.Repeat("─", w-2) + "┘")
	}
	return rows
}

func (m *Model) inventoryTimes(st *contextState) string {
	stamp := func(kind vsphere.Kind) string {
		k := st.kind(kind)
		if !k.loaded {
			return "not loaded"
		}
		at := k.loadedAt.Local().Format("2006-01-02 15:04:05")
		if k.err != nil {
			at += " · refresh failed"
		}
		return at
	}
	hosts, stores := stamp(vsphere.KindHost), stamp(vsphere.KindDatastore)
	if hosts == stores {
		return m.theme.dim.Render("Host and datastore inventory · " + hosts)
	}
	return m.theme.dim.Render("Hosts " + hosts + "   Datastores " + stores)
}

// A capture and a live inventory can have the same datastore names and
// managed object IDs on different vCenters. Keep each source separate.
func (m *Model) inventoryStores(st *contextState) []string {
	if len(st.inv.Datastores) == 0 {
		return nil
	}
	lines := []string{m.theme.header.Render(joinEnds("  DATASTORE · INVENTORY", st.kind(vsphere.KindDatastore).loadedAt.Local().Format("02 Jan 15:04"), m.width))}
	width := clamp(m.width/3, 8, 36)
	for i := range st.inv.Datastores {
		d := &st.inv.Datastores[i]
		bar := "—"
		if d.Accessible && d.FreeBytes >= 0 && d.FreeBytes <= d.CapacityBytes && d.CapacityBytes > 0 {
			bar = capacityBar(d.CapacityBytes-d.FreeBytes, d.CapacityBytes, width)
		}
		lines = append(lines, joinEnds("  "+truncate(d.Name, m.width-width-9), m.theme.metricInk(storageChart).Render(bar), m.width))
	}
	return lines
}

// The marker is installed capacity on a shared 0–3× scale. Keep
// the numeric ratio even when allocation exceeds the end of the bar.
func (m *Model) allocationPanels(h assessment.CapacityHistory) []string {
	a := h.Latest
	if m.width < 80 {
		ratio := func(n, d int64, missing bool) string {
			if d <= 0 || missing {
				return "—"
			}
			return fmt.Sprintf("%.2f×", float64(n)/float64(d))
		}
		return []string{fmt.Sprintf("  Last · vCPU/core %s · RAM %s", ratio(a.VCPU, h.Cores, a.MissingCPU), ratio(a.MemoryMB, h.PhysicalMB, a.MissingMemory))}
	}
	lines := []string{m.theme.header.Render("  ALLOCATED / PHYSICAL · last capture · │ 1×")}
	for _, r := range []struct {
		name        string
		family      chartFamily
		used, total int64
		missing     bool
	}{
		{"vCPU / core", cpuChart, a.VCPU, h.Cores, a.MissingCPU},
		{"RAM", memoryChart, a.MemoryMB, h.PhysicalMB, a.MissingMemory},
	} {
		value := "—"
		if r.total > 0 && !r.missing {
			ratio := float64(r.used) / float64(r.total)
			n := min(48, m.width-30)
			var bar strings.Builder
			for i := 0; i < n; i++ {
				switch {
				case i == n/3:
					bar.WriteRune('│')
				case i == n-1 && ratio > 3:
					bar.WriteRune('›')
				case float64(i) < ratio*float64(n)/3:
					bar.WriteRune('█')
				default:
					bar.WriteRune('·')
				}
			}
			value = m.theme.metricInk(r.family).Render(bar.String()) + fmt.Sprintf(" %5.2f×", ratio)
		}
		lines = append(lines, joinEnds("  "+r.name, value, m.width))
	}
	return lines
}
