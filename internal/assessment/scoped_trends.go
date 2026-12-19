package assessment

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// TrendCoverage describes the local evidence behind the History pane.
type TrendCoverage struct {
	Partial, Skipped int
	LatestSkipped    bool
}

// ScopedTrendWindow freezes one set of observations for churn, snapshots,
// capacity and forecasts. Apply the limit after excluding local gaps.
func (s *Service) ScopedTrendWindow(ctx context.Context, name string, limit int) (TrendOptions, TrendCoverage, error) {
	var coverage TrendCoverage
	name = strings.TrimSpace(name)
	opts := TrendOptions{Contexts: []string{name}, Limit: limit, selectedRuns: []Run{}}
	if name == "" || limit < 1 {
		return opts, coverage, fmt.Errorf("invalid scoped trend window")
	}
	runs, err := s.Runs(ctx)
	if err != nil {
		return opts, coverage, err
	}
	// Only read collection metadata while looking for qualifying runs.
	rows, err := s.Store.db.QueryContext(ctx, `SELECT c.run_id,c.vcenter_id,c.vm_status,coalesce(k.kind,''),coalesce(k.status,'')
 FROM context_runs c LEFT JOIN context_collections k ON k.context_run_id=c.id
 WHERE trim(c.name)=? COLLATE NOCASE`, name)
	if err != nil {
		return opts, coverage, fmt.Errorf("read trend coverage: %w", err)
	}
	defer rows.Close()
	type evidence struct {
		site, vm string
		statuses map[string]string
	}
	byRun := map[int64]*evidence{}
	for rows.Next() {
		var id int64
		var site, vm, kind, status string
		if err := rows.Scan(&id, &site, &vm, &kind, &status); err != nil {
			return opts, coverage, fmt.Errorf("scan trend coverage: %w", err)
		}
		e := byRun[id]
		if e == nil {
			e = &evidence{site, vm, map[string]string{}}
			byRun[id] = e
		}
		e.statuses[kind] = status
	}
	if err := rows.Err(); err != nil {
		return opts, coverage, fmt.Errorf("read trend coverage: %w", err)
	}
	slices.SortStableFunc(runs, func(a, b Run) int { return b.StartedAt.Compare(a.StartedAt) })
	var site string
	for _, run := range runs {
		e := byRun[run.ID]
		if e == nil || (run.Status != RunComplete && run.Status != RunPartial && run.Status != RunFailed) {
			continue
		}
		if site == "" && e.site != "" && len(opts.selectedRuns) == 0 {
			site = e.site
		}
		valid := run.Status != RunFailed && e.site == site && Successful(e.vm)
		for _, kind := range []string{"vm", "snapshot", "host", "cluster", "datastore"} {
			if _, recorded := e.statuses[kind]; kind == "vm" && !recorded {
				continue
			}
			valid = valid && Successful(e.statuses[kind])
		}
		if !valid {
			coverage.Skipped++
			if len(opts.selectedRuns) == 0 {
				coverage.LatestSkipped = true
			}
			continue
		}
		if run.Status == RunPartial {
			coverage.Partial++
		}
		opts.selectedRuns = append(opts.selectedRuns, run)
		if len(opts.selectedRuns) == limit {
			break
		}
	}
	if len(opts.selectedRuns) == 0 && coverage.Skipped == 0 {
		return opts, coverage, fmt.Errorf("%w: %s", ErrUnknownStoredContext, name)
	}
	slices.Reverse(opts.selectedRuns)
	return opts, coverage, nil
}
