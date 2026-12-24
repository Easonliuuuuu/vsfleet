package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
)

// readFleetTrends reads every configured vCenter from its own usable captures.
// Going by the configured names leaves out a removed or renamed context, whose
// last reading would otherwise be added to the total for good.
func readFleetTrends(ctx context.Context, service *assessment.Service, names []string, since, now time.Time) historyTrendsMsg {
	var msg historyTrendsMsg
	fleet, err := service.FleetHistory(ctx, names, since, now, churnRuns)
	if err != nil {
		msg.err = err
		return msg
	}
	msg.sites = fleet.Sites
	if len(fleet.Samples) == 0 {
		for _, site := range fleet.Sites {
			if site.Earlier.After(msg.coverage.Earlier) {
				msg.coverage.Earlier = site.Earlier
			}
		}
		if msg.coverage.Earlier.IsZero() {
			msg.emptyExplanation = trendEmptyExplanation(ctx, service)
		}
		return msg
	}
	msg.coverage.Runs, msg.coverage.Partial = fleet.Runs, fleet.Partial
	for _, site := range fleet.Sites {
		if site.Last.IsZero() {
			continue
		}
		if msg.coverage.First.IsZero() || site.First.Before(msg.coverage.First) {
			msg.coverage.First = site.First
		}
		if site.Last.After(msg.coverage.Last) {
			msg.coverage.Last = site.Last
		}
	}
	msg.setSamples(fleet.Samples)
	msg.churn.Points = fleet.Changes
	msg.capacity = fleet.Capacity
	msg.capacityReport.Datastores = fleet.Datastores
	return msg
}

func (msg *historyTrendsMsg) setSamples(samples []assessment.CapacitySample) {
	msg.samples = samples
	for _, s := range samples {
		msg.snapshots.Points = append(msg.snapshots.Points, assessment.SnapshotTrendPoint{Run: assessment.Run{StartedAt: s.At}, Total: s.Snapshots, Stale: s.Stale})
	}
}

// fleetNotes say what the all-vCenters totals leave out: vCenters with nothing
// to add, ones added from an older capture, and charts that start late because
// a vCenter did.
func (m *Model) fleetNotes() []string {
	var missing, old []string
	var newest, oldest, start time.Time
	for _, s := range m.trends.sites {
		if s.Last.IsZero() {
			continue
		}
		if s.Last.After(newest) {
			newest = s.Last
		}
		if oldest.IsZero() || s.First.Before(oldest) {
			oldest = s.First
		}
	}
	last := ""
	for _, s := range m.trends.sites {
		switch {
		case s.Last.IsZero() && s.Earlier.IsZero():
			missing = append(missing, s.Name+" (no usable capture)")
		case s.Last.IsZero():
			missing = append(missing, s.Name+" (last "+captureAge(s.Earlier, m.now())+")")
		case newest.Sub(s.Last) >= 24*time.Hour:
			old = append(old, s.Name+" "+captureAge(s.Last, m.now()))
		}
		if !s.Last.IsZero() && s.First.After(start) {
			start, last = s.First, s.Name
		}
	}
	var out []string
	note := func(lead string, items []string) {
		const most = 3
		if n := len(items); n > most {
			items = append(items[:most:most], fmt.Sprintf("%d more", n-most))
		}
		out = append(out, lead+strings.Join(items, ", "))
	}
	if len(missing) > 0 {
		note("Not included: ", missing)
	}
	if len(old) > 0 {
		note("Older readings: ", old)
	}
	if !oldest.IsZero() && start.Sub(oldest) >= 24*time.Hour {
		out = append(out, fmt.Sprintf("Estate charts start %s, the first capture of %s in this range", start.Local().Format("2 Jan"), last))
	}
	return out
}

// missingSites counts the vCenters the totals leave out.
func (m *Model) missingSites() int {
	n := 0
	for _, s := range m.trends.sites {
		if s.Last.IsZero() {
			n++
		}
	}
	return n
}
