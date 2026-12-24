package assessment

import (
	"context"
	"fmt"
	"os"
	"slices"
)

// KeptCapture is a capture old enough to prune that is the newest reading of
// some vCenter.
type KeptCapture struct {
	Run      Run      `json:"run"`
	Contexts []string `json:"contexts"`
}

// latestReadings names, by run, the contexts whose newest reading of some
// inventory kind that run holds. It goes by kind because a later capture that
// reached a vCenter can still have failed to read its datastores.
func (s *Store) latestReadings(ctx context.Context, runs []Run) (map[int64][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.run_id,c.name,lower(trim(c.name)),c.vcenter_id,'vm'
 FROM context_runs c WHERE c.vm_status IN ('success','empty')
 UNION SELECT c.run_id,c.name,lower(trim(c.name)),c.vcenter_id,k.kind
 FROM context_runs c JOIN context_collections k ON k.context_run_id=c.id
 WHERE k.kind IN ('snapshot','host','cluster','datastore') AND k.status IN ('success','empty')`)
	if err != nil {
		return nil, fmt.Errorf("read latest captures: %w", err)
	}
	defer rows.Close()
	// Two contexts can read different datacenters of one vCenter, and one
	// context can be pointed at another vCenter, so neither alone is enough.
	type reading struct{ context, vcenter, kind string }
	type held struct {
		name string
		reading
	}
	byRun := map[int64][]held{}
	for rows.Next() {
		var id int64
		var h held
		if err := rows.Scan(&id, &h.name, &h.context, &h.vcenter, &h.kind); err != nil {
			return nil, fmt.Errorf("scan latest captures: %w", err)
		}
		byRun[id] = append(byRun[id], h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read latest captures: %w", err)
	}
	seen := map[reading]bool{}
	latest := map[int64][]string{}
	// By date, not ID: importing an old export stores it after newer captures.
	newest := slices.Clone(runs)
	slices.SortStableFunc(newest, func(a, b Run) int { return b.StartedAt.Compare(a.StartedAt) })
	for _, run := range newest {
		if run.Status != RunComplete && run.Status != RunPartial {
			continue
		}
		for _, h := range byRun[run.ID] {
			if seen[h.reading] {
				continue
			}
			seen[h.reading] = true
			if !slices.Contains(latest[run.ID], h.name) {
				latest[run.ID] = append(latest[run.ID], h.name)
			}
		}
		slices.Sort(latest[run.ID])
	}
	return latest, nil
}

// reclaim returns the pages deleted captures used to the filesystem, which
// SQLite otherwise keeps for later captures, and reports how many bytes the
// database shrank by.
func (s *Store) reclaim(ctx context.Context) (int64, error) {
	if s.path == "" || s.path == ":memory:" {
		return 0, nil
	}
	before, err := s.checkpointedSize(ctx)
	if err != nil {
		return 0, err
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM`); err != nil {
		return 0, fmt.Errorf("compact history database: %w", err)
	}
	after, err := s.checkpointedSize(ctx)
	if err != nil {
		return 0, err
	}
	return max(0, before-after), nil
}

// checkpointedSize is the database's size on disk, with the write-ahead log
// folded in first where no other process is reading it.
func (s *Store) checkpointedSize(ctx context.Context) (int64, error) {
	if _, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return 0, fmt.Errorf("checkpoint history database: %w", err)
	}
	var size int64
	for _, path := range []string{s.path, s.path + "-wal"} {
		info, err := os.Stat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("measure history database: %w", err)
		}
		size += info.Size()
	}
	return size, nil
}
