package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sync/errgroup"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

func TestExportHTML(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cluster := vsphere.Cluster{Name: "private<cluster>", Hosts: 4, TotalCPUMHz: 32000, TotalMemoryMB: 65536}
	db := seedHistory(t, at, assessment.CurrentInventorySchemaVersion,
		assessment.ContextResult{Name: "prod", VCenterID: "vc-1", Status: "success",
			VMs: []assessment.Observation{{Context: "prod", VCenterID: "vc-1", VM: vsphere.VM{ID: "vm-1", Name: "private-vm"}}},
			Collections: collections(
				assessment.CollectionResult{Kind: "vm", Status: "success", ItemCount: 1},
				assessment.CollectionResult{Kind: "cluster", Status: "success", ItemCount: 1, Resources: []assessment.ResourceObservation{resourcePayload(t, "prod", "vc-1", "cluster", "domain-c1", cluster.Name, cluster)}},
				assessment.CollectionResult{Kind: "datastore", Status: "failed", Error: "access denied <script>alert(1)</script>"})},
		assessment.ContextResult{Name: "offline", VCenterID: "vc-2", Status: "failed", Error: "unreachable"})
	seedRun(t, db, at.Add(time.Hour), assessment.CurrentInventorySchemaVersion, assessment.ContextResult{Name: "later", Status: "empty"})
	export := func(t *testing.T, args ...string) string {
		t.Helper()
		out, _, err := runCLI(t, db, append([]string{"export", "report", "--format", "html", "--run", "1"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	t.Run("selected capture and incomplete coverage", func(t *testing.T) {
		out := export(t)
		for _, want := range []string{
			"<!doctype html>", "02 Jan 2026", "Virtual machines</dt><dd>1</dd>", "Clusters</dt><dd>1</dd>",
			"private&lt;cluster&gt;", "32,000", "65,536", "Incomplete evidence",
			"offline · vm · failed", "prod · datastore · failed", "access denied &lt;script&gt;",
			`href="#migration"`, `id="migration"`, "@media print", "default-src 'none'",
			`aria-label="Color theme"`, `id="system" checked`, `id="light"`, `id="dark"`,
			"color-scheme: light dark", ":has(#light:checked)", ":has(#dark:checked)",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q", want)
			}
		}
		for _, s := range []string{"<script", "later ·", "src=", "href=\"http"} {
			if strings.Contains(out, s) {
				t.Errorf("unexpected %q", s)
			}
		}
		if scoped := export(t, "-n", "prod"); strings.Contains(scoped, "offline ·") || !strings.Contains(scoped, "1 of 2 contexts selected") {
			t.Error("context selection did not limit report")
		}
	})
	t.Run("file publication", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "report.html")
		if export(t, "--file", path) != "" {
			t.Fatal("unexpected stdout")
		}
		if _, _, err := runCLI(t, db, "export", "report", "--format", "html", "--file", path); err == nil {
			t.Fatal("overwrote an existing report")
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != export(t) {
			t.Fatalf("file differs from deterministic stdout (%v)", err)
		}
	})
	t.Run("share", func(t *testing.T) {
		key := filepath.Join(t.TempDir(), "key")
		if err := os.WriteFile(key, []byte("fictional-test-key"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, profile := range []string{"full-inventory", "sizing-summary"} {
			out := export(t, "--profile", profile, "--pseudonymize", "--pseudonymize-key-file", key)
			for _, s := range []string{"private", "prod", "offline ·", "access denied", "fictional-test-key"} {
				if strings.Contains(out, s) {
					t.Errorf("%s leaked %q", profile, s)
				}
			}
			if !strings.Contains(out, "ctx-") || !strings.Contains(out, "cluster-") || !strings.Contains(out, "Incomplete evidence") {
				t.Error("missing tokens or warning")
			}
			if profile == "sizing-summary" && strings.Contains(out, "Migration blockers") {
				t.Error("sizing report included findings")
			}
		}
	})
}

func TestExportHTMLDemo(t *testing.T) {
	t.Parallel()
	db := filepath.Join(t.TempDir(), "unused.db")
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("fictional-test-key"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, masked string
	var g errgroup.Group
	g.Go(func() error {
		var err error
		out, _, err = runCLI(t, db, "export", "report", "--format", "html", "--demo")
		return err
	})
	g.Go(func() error {
		var err error
		masked, _, err = runCLI(t, db, "export", "report", "--format", "html", "--demo", "--profile", "full-inventory", "--pseudonymize", "--pseudonymize-key-file", key)
		return err
	})
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Error("demo touched history")
	}
	for _, s := range []string{"SYNTHETIC SAMPLE", "Virtual machines</dt><dd>1,204</dd>", "dr-site", "snapshot-age", "datastore-inaccessible", "cdrom-connected", "<details>"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q", s)
		}
	}
	for _, s := range []string{"prod-vc", "edge-vc", "dr-site", "compute-a", "installer.iso"} {
		if !strings.Contains(out, s) || strings.Contains(masked, s) {
			t.Errorf("expected %q only in the original report", s)
		}
	}
	if !strings.Contains(masked, "snapshot-age") || !strings.Contains(masked, "vm-") {
		t.Error("masked report lost finding evidence")
	}
}

func TestExportHTMLRejectsConflicts(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--demo"}, {"--format", "pdf"}, {"--format", "html", "-o", "json"}, {"--format", "html", "--profile", "unknown"}, {"--format", "html", "--pseudonymize"}, {"--format", "html", "--profile", "full-inventory", "--pseudonymize"}, {"--profile", "sizing-summary"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out, _, err := runCLI(t, newExportTestHistoryDB(t), append([]string{"export", "report"}, args...)...)
			if err == nil || out != "" {
				t.Fatalf("expected failure without output, got %v", err)
			}
		})
	}
}
