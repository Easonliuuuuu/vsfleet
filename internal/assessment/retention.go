package assessment

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"
)

// KeepReason is why pruning leaves a capture that is old enough to go.
type KeepReason string

const (
	KeepPinned   KeepReason = "pinned"
	KeepReadings KeepReason = "latest-readings"
	KeepNewest   KeepReason = "keep-last"
)

// KeptCapture is a capture old enough to prune that pruning leaves. Contexts
// names the vCenters whose newest readings it holds.
type KeptCapture struct {
	Run      Run        `json:"run"`
	Reason   KeepReason `json:"reason"`
	Contexts []string   `json:"contexts,omitempty"`
}

// PlanPrune works out what pruning at cutoff would delete and what it would
// leave, and deletes nothing.
func (s *Store) PlanPrune(ctx context.Context, cutoff time.Time, keepLast int) (PruneResult, error) {
	if keepLast < 0 {
		return PruneResult{}, fmt.Errorf("keep-last cannot be negative")
	}
	runs, err := s.Runs(ctx)
	if err != nil {
		return PruneResult{}, err
	}
	// Keep the newest completed runs regardless of age. Runs are returned
	// newest first, making this stable even when timestamps collide.
	newest := make(map[int64]bool)
	for _, run := range runs {
		if run.Status == RunComplete && len(newest) < keepLast {
			newest[run.ID] = true
		}
	}
	latest, err := s.latestReadings(ctx, runs)
	if err != nil {
		return PruneResult{}, err
	}
	result := PruneResult{Cutoff: cutoff, KeepLast: keepLast}
	for _, run := range runs {
		if run.Status == RunRunning || run.FinishedAt.IsZero() || !run.FinishedAt.Before(cutoff) {
			continue
		}
		kept := KeptCapture{Run: run, Contexts: latest[run.ID]}
		switch {
		case run.Pinned:
			kept.Reason = KeepPinned
		case len(kept.Contexts) > 0:
			kept.Reason = KeepReadings
		case newest[run.ID]:
			kept.Reason = KeepNewest
		default:
			result.Candidates = append(result.Candidates, PruneCandidate{Run: run, Bytes: s.runBytes(ctx, run.ID)})
			continue
		}
		result.Kept = append(result.Kept, kept)
	}
	if result.perfIDs, err = s.prunablePerfWindows(ctx, cutoff); err != nil {
		return result, err
	}
	result.PerfWindows = len(result.perfIDs)
	return result, nil
}

// ApplyPrune deletes what plan listed. The rules are checked again first, so
// a capture that has since been pinned, or become a vCenter's newest, stays;
// nothing the plan did not list is ever deleted.
func (s *Store) ApplyPrune(ctx context.Context, plan PruneResult) (PruneResult, error) {
	plan.Execute = true
	if len(plan.Candidates) == 0 && len(plan.perfIDs) == 0 {
		return plan, nil
	}
	lease, err := s.AcquireOperationLease(ctx, time.Now().UTC(), "prune")
	if err != nil {
		return plan, err
	}
	defer s.ReleaseCaptureLease(context.Background(), lease)
	result, err := s.PlanPrune(ctx, plan.Cutoff, plan.KeepLast)
	if err != nil {
		return plan, err
	}
	result.Execute = true
	result.Candidates = slices.DeleteFunc(result.Candidates, func(c PruneCandidate) bool {
		return !slices.ContainsFunc(plan.Candidates, func(p PruneCandidate) bool { return p.Run.ID == c.Run.ID })
	})
	result.perfIDs = slices.DeleteFunc(result.perfIDs, func(id int64) bool { return !slices.Contains(plan.perfIDs, id) })
	result.PerfWindows = len(result.perfIDs)
	if result.Deleted, result.PerfDeleted, err = s.deletePlanned(ctx, result); err != nil {
		return result, err
	}
	// The captures are gone either way, so a database that cannot be
	// compacted is reported rather than failing the prune.
	if result.FreedBytes, err = s.reclaim(ctx); err != nil {
		result.ReclaimError = err.Error()
	}
	return result, nil
}

// deletePlanned removes a plan's captures and performance collections, all or
// none of them.
func (s *Store) deletePlanned(ctx context.Context, plan PruneResult) (runs, windows int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("begin prune: %w", err)
	}
	defer tx.Rollback()
	remove := func(query string, id int64) (int, error) {
		res, err := tx.ExecContext(ctx, query, id)
		if err != nil {
			return 0, fmt.Errorf("prune: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("prune: %w", err)
		}
		return int(n), nil
	}
	for _, c := range plan.Candidates {
		n, err := remove(`DELETE FROM runs WHERE id=? AND pinned=0 AND status<>'running'`, c.Run.ID)
		if err != nil {
			return 0, 0, err
		}
		runs += n
	}
	for _, id := range plan.perfIDs {
		n, err := remove(`DELETE FROM perf_windows WHERE id=?`, id)
		if err != nil {
			return 0, 0, err
		}
		windows += n
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("commit prune: %w", err)
	}
	return runs, windows, nil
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
