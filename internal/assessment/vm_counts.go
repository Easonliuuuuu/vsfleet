package assessment

import (
	"context"
	"fmt"
)

// VMCounts is how many VMs each run in a trend window recorded, keyed by run.
// It counts rows without reading them, so it suits a list of captures.
func (s *Store) VMCounts(ctx context.Context, opts TrendOptions) (map[int64]int, error) {
	runs, err := s.contributingTrendRuns(ctx, opts)
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	counts := make(map[int64]int, len(runs))
	first, last := runs[0].ID, runs[0].ID
	for _, run := range runs {
		counts[run.ID] = 0
		first, last = min(first, run.ID), max(last, run.ID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.run_id,c.name,c.vm_status,(SELECT count(*) FROM vm_observations v WHERE v.context_run_id=c.id)
 FROM context_runs c WHERE c.run_id BETWEEN ? AND ?`, first, last)
	if err != nil {
		return nil, fmt.Errorf("count captured VMs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name, status string
		var n int
		if err := rows.Scan(&id, &name, &status, &n); err != nil {
			return nil, fmt.Errorf("scan captured VM count: %w", err)
		}
		if _, ok := counts[id]; ok && Successful(status) && trendContextAllowed(name, opts.Contexts) {
			counts[id] += n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count captured VMs: %w", err)
	}
	return counts, nil
}
