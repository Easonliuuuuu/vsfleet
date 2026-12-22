package report

import (
	"strings"
	"testing"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/health"
)

func TestDigestGroupsEvidence(t *testing.T) {
	t.Parallel()
	data := assessment.ExportData{Run: assessment.Run{ID: 2}, Contexts: []assessment.ContextRun{{Name: "west", VMStatus: "success"}, {Name: "east", VMStatus: "success"}}}
	diff := assessment.Diff{Base: assessment.Run{ID: 1}, Target: data.Run,
		Resources: []assessment.ResourceChange{{Context: "west", Kind: "host", Name: "esx-2", Changes: []string{"modified"}}},
		Snapshots: []assessment.SnapshotChange{{Context: "east", Kind: "created", VMName: "vm-1", Name: "before`\n# note"}}}
	for _, name := range []string{"d", "b", "c", "a"} {
		diff.VMs = append(diff.VMs, assessment.VMChange{Context: "west", Name: name, Changes: []string{"appeared"}})
	}
	out := string(MarkdownDigest(data, health.Report{}, diff))
	east, west, ok := strings.Cut(out, "## `west`")
	if !ok || !strings.Contains(east, "snapshot created (1) — `vm-1/beforeʼ # note`") || strings.Contains(east, "host modified") ||
		!strings.Contains(west, "host modified (1) — `esx-2`") || !strings.Contains(west, "VM appeared (4) — `a`, `b`, `c` and 1 more") {
		t.Fatalf("unexpected digest:\n%s", out)
	}
}
