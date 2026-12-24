package assessment

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/config"
)

// savePruneRun stores a capture of the named contexts, days old. A failed
// context name is suffixed "!", and one whose datastores failed "~".
func savePruneRun(t *testing.T, s *Store, days int, vms int, names ...string) int64 {
	t.Helper()
	ctx := context.Background()
	at := time.Now().UTC().AddDate(0, 0, -days)
	var contexts []*config.Context
	var results []ContextResult
	for _, spec := range names {
		name, state := spec, byte(0)
		if last := spec[len(spec)-1]; last == '!' || last == '~' {
			name, state = spec[:len(spec)-1], last
		}
		contexts = append(contexts, testContext(name))
		if state == '!' {
			results = append(results, ContextResult{Name: name, Status: "failed", Error: "unreachable"})
			continue
		}
		r := ContextResult{Name: name, VCenterID: "id-" + name, Status: "success"}
		for i := range vms {
			id := fmt.Sprintf("%s-%d", name, i)
			r.VMs = append(r.VMs, Observation{VCenterID: r.VCenterID, Context: name, VM: testVM(id, id, id, id, "esx-1")})
		}
		for _, kind := range []string{"snapshot", "host", "cluster", "datastore"} {
			status := "success"
			if kind == "datastore" && state == '~' {
				status = "failed"
			}
			r.Collections = append(r.Collections, CollectionResult{Kind: kind, Status: status})
		}
		results = append(results, r)
	}
	run, err := s.StartRun(ctx, "test", contexts, at)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if err := s.SaveContext(ctx, run.ID, r, at); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.FinishRun(ctx, run.ID, at); err != nil {
		t.Fatal(err)
	}
	return run.ID
}

func TestPruneKeepsLatestReadingsOfEachVCenter(t *testing.T) {
	t.Parallel()
	type capture struct {
		days  int
		names []string
	}
	for _, tc := range []struct {
		name     string
		captures []capture
		want     []int64 // surviving IDs, numbered from 1 in capture order
	}{
		{
			"a rarely captured vCenter keeps its only capture",
			[]capture{{200, []string{"quiet"}}, {120, []string{"busy"}}, {100, []string{"busy"}}, {1, []string{"busy"}}},
			[]int64{1, 4},
		},
		{
			"a failed attempt does not replace the last success",
			[]capture{{200, []string{"prod", "dr"}}, {150, []string{"prod", "dr"}}, {100, []string{"prod", "dr!"}}, {1, []string{"prod", "dr!"}}},
			[]int64{2, 4},
		},
		{
			"a capture without datastores does not replace the last one with them",
			[]capture{{200, []string{"prod"}}, {150, []string{"prod"}}, {1, []string{"prod~"}}},
			[]int64{2, 3},
		},
		{
			"an old export imported later does not replace a newer capture",
			[]capture{{100, []string{"prod"}}, {700, []string{"prod"}}},
			[]int64{1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			s, err := Open(filepath.Join(t.TempDir(), "history.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			for _, c := range tc.captures {
				savePruneRun(t, s, c.days, 1, c.names...)
			}
			res, err := s.Prune(ctx, 90*24*time.Hour, 0, true)
			if err != nil {
				t.Fatal(err)
			}
			runs, err := s.Runs(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var got []int64
			for _, r := range runs {
				got = append(got, r.ID)
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("captures left = %v, want %v (result %+v)", got, tc.want, res)
			}
			if len(res.Kept) != 1 || res.Kept[0].Run.ID != tc.want[0] {
				t.Errorf("kept = %+v, want only #%d explained", res.Kept, tc.want[0])
			}
		})
	}
}

func TestPruneShrinksTheDatabase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for days := 110; days >= 100; days-- {
		savePruneRun(t, s, days, 200, "prod")
	}
	savePruneRun(t, s, 1, 200, "prod")
	if _, err := s.checkpointedSize(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.Prune(context.Background(), 90*24*time.Hour, 0, true)
	if err != nil || res.ReclaimError != "" {
		t.Fatalf("prune = %+v, err %v", res, err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Eleven of the twelve equal captures went.
	if after.Size() > before.Size()/2 || res.FreedBytes == 0 {
		t.Errorf("database went from %d to %d bytes, reported %d freed", before.Size(), after.Size(), res.FreedBytes)
	}
}
