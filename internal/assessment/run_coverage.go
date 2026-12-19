package assessment

import (
	"context"
	"fmt"
)

// RunCoverage reads just the context statuses for a contiguous range of
// capture IDs. Selecting a comparison should not hydrate all the VMs.
func (s *Store) RunCoverage(ctx context.Context, first, last int64) (map[int64]map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT run_id,name,vm_status FROM context_runs WHERE run_id BETWEEN ? AND ?`, first, last)
	if err != nil {
		return nil, fmt.Errorf("read run coverage: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]map[string]string)
	for rows.Next() {
		var id int64
		var name, status string
		if err := rows.Scan(&id, &name, &status); err != nil {
			return nil, fmt.Errorf("scan run coverage: %w", err)
		}
		if out[id] == nil {
			out[id] = make(map[string]string)
		}
		out[id][name] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read run coverage: %w", err)
	}
	return out, nil
}
