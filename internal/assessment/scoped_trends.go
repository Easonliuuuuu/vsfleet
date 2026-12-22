package assessment

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// TrendCoverage describes the local evidence behind the History pane.
type TrendCoverage struct {
	Partial, Skipped int
	LatestSkipped    bool
	// Runs, First and Last describe the captures used.
	Runs        int
	First, Last time.Time
	// Earlier is the newest usable capture before the window. It is set only
	// when the window holds none.
	Earlier time.Time
}

// Newest keeps the last n captures of a frozen window. Comparing captures
// pairwise reads every VM in each, so a long window has to be cut for it.
func (o TrendOptions) Newest(n int) TrendOptions {
	o.selectedRuns = o.selectedRuns[max(0, len(o.selectedRuns)-n):]
	return o
}

// Ends keeps the first and last captures of a frozen window.
func (o TrendOptions) Ends() TrendOptions {
	if n := len(o.selectedRuns); n > 2 {
		o.selectedRuns = []Run{o.selectedRuns[0], o.selectedRuns[n-1]}
	}
	return o
}

// ScopedTrendWindow freezes one set of observations for churn, snapshots,
// capacity and forecasts. Apply the limit after excluding local gaps. A zero
// since or limit leaves that side open.
func (s *Service) ScopedTrendWindow(ctx context.Context, name string, since time.Time, limit int) (TrendOptions, TrendCoverage, error) {
	var coverage TrendCoverage
	name = strings.TrimSpace(name)
	opts := TrendOptions{Contexts: []string{name}, Limit: limit, selectedRuns: []Run{}}
	if name == "" || limit < 0 {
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
	older := false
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
		if run.StartedAt.Before(since) {
			older = true
			if len(opts.selectedRuns) > 0 {
				break
			}
			if valid {
				coverage.Earlier = run.StartedAt
				break
			}
			continue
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
	if len(opts.selectedRuns) == 0 && coverage.Skipped == 0 && !older {
		return opts, coverage, fmt.Errorf("%w: %s", ErrUnknownStoredContext, name)
	}
	slices.Reverse(opts.selectedRuns)
	if n := len(opts.selectedRuns); n > 0 {
		coverage.Runs, coverage.First, coverage.Last = n, opts.selectedRuns[0].StartedAt, opts.selectedRuns[n-1].StartedAt
	}
	return opts, coverage, nil
}
