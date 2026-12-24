package assessment

import (
	"context"
	"fmt"
	"time"
)

// ContextCaptures is what the store holds for one vCenter context.
type ContextCaptures struct {
	Name string
	// LastSuccess is the start of the newest capture that read the vCenter,
	// zero when none did.
	LastSuccess time.Time
	// Kept is how many stored captures read it.
	Kept int
	// LastFailed is whether the newest attempt did not read it.
	LastFailed bool
}

// ContextCaptures summarizes the finished captures of every context the store
// has seen, by name.
func (s *Store) ContextCaptures(ctx context.Context) (map[string]ContextCaptures, error) {
	// By date, not ID: importing an old export stores it after newer captures.
	rows, err := s.db.QueryContext(ctx, `SELECT c.name,c.vm_status,r.started_at
 FROM context_runs c JOIN runs r ON r.id=c.run_id
 WHERE r.status<>'running' ORDER BY r.started_at DESC, r.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("read captures by vCenter: %w", err)
	}
	defer rows.Close()
	out := map[string]ContextCaptures{}
	for rows.Next() {
		var name, status string
		var started int64
		if err := rows.Scan(&name, &status, &started); err != nil {
			return nil, fmt.Errorf("scan captures by vCenter: %w", err)
		}
		c, seen := out[name]
		c.Name = name
		if !Successful(status) {
			c.LastFailed = c.LastFailed || !seen
		} else {
			if c.Kept++; c.Kept == 1 {
				c.LastSuccess = time.UnixMilli(started).UTC()
			}
		}
		out[name] = c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read captures by vCenter: %w", err)
	}
	return out, nil
}

// Size is how many bytes the database takes, including space deleted captures
// left behind.
func (s *Store) Size(ctx context.Context) (int64, error) {
	var pages, size int64
	if err := s.db.QueryRowContext(ctx, `SELECT page_count, page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&pages, &size); err != nil {
		return 0, fmt.Errorf("measure history database: %w", err)
	}
	return pages * size, nil
}
