package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestExportDigest(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 1, 6, 0, 0, 0, time.UTC)
	const schema = assessment.CurrentInventorySchemaVersion
	empty := assessment.ContextResult{Name: "prod", VCenterID: "vc-prod", Status: "empty", Collections: collections()}
	changed := empty
	changed.Status = "success"
	changed.VMs = []assessment.Observation{{Context: "prod", VCenterID: "vc-prod", VM: vsphere.VM{ID: "vm-1", Name: "app", PowerState: "poweredOn", ToolsState: "guestToolsNotRunning"}}}
	ds := vsphere.Datastore{ID: "ds-1", Name: "archive"}
	changed.Collections = collections(assessment.CollectionResult{Kind: "vm", Status: "success", ItemCount: 1},
		assessment.CollectionResult{Kind: "datastore", Status: "success", ItemCount: 1, Resources: []assessment.ResourceObservation{resourcePayload(t, "prod", "vc-prod", "datastore", ds.ID, ds.Name, ds)}})
	failed := assessment.ContextResult{Name: "prod", VCenterID: "vc-prod", Status: "failed", Error: "private endpoint"}
	edge := assessment.ContextResult{Name: "edge", VCenterID: "vc-edge", Status: "empty", Collections: collections()}
	db := seedHistory(t, at, schema, empty, edge)
	seedRun(t, db, at.Add(time.Hour), schema, empty, edge)
	seedRun(t, db, at.Add(2*time.Hour), schema, changed, edge)
	seedRun(t, db, at.Add(3*time.Hour), schema, failed, edge)
	for _, tc := range []struct {
		name              string
		args, want, avoid []string
		policy            bool
	}{
		{"first", []string{"--run", "1"}, []string{"No comparable baseline", "Capture #1"}, []string{"VM appeared", "No inventory changes"}, false},
		{"quiet", []string{"--run", "2"}, []string{"Baseline #1", "0 critical, 0 warnings", "No inventory changes"}, []string{"Changes since baseline"}, false},
		{"changed", []string{"--base", "1", "--run", "3", "-n", "prod", "--fail-on", "appeared"}, []string{"Baseline #1", "2026-01-01 08:00 UTC", "Policy failed", "Active critical findings", "datastore-inaccessible", "Active warnings", "tools-not-running", "Changes since baseline", "VM appeared (1)", "app"}, []string{"edge"}, true},
		{"partial", nil, []string{"Capture #4", "Baseline #3", "Coverage gap", "## `prod`", "## `edge`"}, []string{"vanished", "private endpoint", "archive"}, false},
		{"require complete", []string{"--require-complete"}, []string{"Policy failed", "require-complete"}, []string{"vanished"}, true},
		{"missing baseline policy", []string{"--run", "1", "--fail-on", "vanished"}, []string{"Policy failed", "No comparable baseline"}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"export", "digest"}, tc.args...)
			out, _, err := runCLI(t, db, args...)
			var gate *policyExitError
			if tc.policy {
				if !errors.As(err, &gate) || gate.ExitCode() != 2 {
					t.Fatalf("expected exit 2: %v\n%s", err, out)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			for _, v := range tc.want {
				if !strings.Contains(out, v) {
					t.Errorf("missing %q in\n%s", v, out)
				}
			}
			for _, v := range tc.avoid {
				if strings.Contains(out, v) {
					t.Errorf("unexpected %q in\n%s", v, out)
				}
			}
			file := filepath.Join(t.TempDir(), "digest.md")
			stdout, _, err := runCLI(t, db, append(args, "--file", file)...)
			if stdout != "" || errors.As(err, &gate) != tc.policy || (!tc.policy && err != nil) {
				t.Fatalf("file output: %q, %v", stdout, err)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != out {
				t.Fatalf("file did not match stdout: %v\n%s", err, got)
			}
		})
	}
	for _, args := range [][]string{{"--run", "2", "--base", "3"}, {"--base", "latest"}, {"--base", "bad"}, {"-o", "json"}, {"--fail-on", "invalid"}} {
		if out, _, err := runCLI(t, db, append([]string{"export", "digest"}, args...)...); err == nil || out != "" {
			t.Errorf("unexpected success for %v: %s", args, out)
		}
	}
}

func TestDigestUsesNewestTargetEvenWithoutPredecessor(t *testing.T) {
	t.Parallel()
	db := seedPerContextCaptures(t, "first", "first", "new")
	out := mustRunCLI(t, db, "export", "digest")
	if !strings.Contains(out, "Capture #3") || !strings.Contains(out, "No comparable baseline") {
		t.Fatal(out)
	}
}
