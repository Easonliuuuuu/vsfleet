package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/health"
	"github.com/easonliuuuuu/vsfleet/internal/report"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// Import workflow regressions: `vsfleet capture import rvtools` must work offline,
// write nothing on --dry-run, warn on a repeated import, and leave imported
// runs usable by the stored-evidence commands.

// writeImportWorkbook renders a small two-vCenter estate through vsfleet's own
// RVTools writer, so the file has exactly the headers a real export has.
func writeImportWorkbook(t *testing.T, mutate func(*assessment.ExportData)) string {
	t.Helper()
	data := assessment.ExportData{
		Run: assessment.Run{ID: 1, StartedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		Contexts: []assessment.ContextRun{
			{Name: "alpha", Endpoint: "https://vc-alpha.example", VCenterID: "vc-alpha-uuid"},
			{Name: "beta", Endpoint: "https://vc-beta.example", VCenterID: "vc-beta-uuid"},
		},
		VMs: []assessment.ExportVM{
			{Observation: assessment.Observation{VCenterID: "vc-alpha-uuid", Context: "alpha", VM: vsphere.VM{Location: vsphere.Location{Context: "alpha", Datacenter: "dc-a"}, ID: "vm-1", InstanceUUID: "uuid-web", Name: "web-01", PowerState: "poweredOn", CPU: 2, MemoryMB: 4096, StorageGB: 20}}},
			{Observation: assessment.Observation{VCenterID: "vc-beta-uuid", Context: "beta", VM: vsphere.VM{Location: vsphere.Location{Context: "beta", Datacenter: "dc-b"}, ID: "vm-9", Name: "web-01", PowerState: "poweredOff", CPU: 4, MemoryMB: 8192, StorageGB: 40}}},
		},
	}
	if mutate != nil {
		mutate(&data)
	}
	var buf bytes.Buffer
	if err := report.WriteRVToolsWith(&buf, data, health.Report{}, report.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "estate.xlsx")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportDryRunWritesNothingAndReportsColumnsAndGaps(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "history.db")
	out, _, err := runCLI(t, dbPath, "capture", "import", "rvtools", writeImportWorkbook(t, nil), "--dry-run", "--captured-at", "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	for _, want := range []string{"Dry run", "WORKSHEET", "vInfo", "MISSING", "Coverage gaps", "resourcepool", "network", "2026-01-01", "explicit --captured-at"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run output is missing %q:\n%s", want, out)
		}
	}
	// A dry run must not even open the history database.
	if _, err := os.Stat(dbPath); err == nil {
		t.Fatal("a dry run created the history database")
	}
}

func TestImportTimezoneFlagInterpretsMetadataCaptureTime(t *testing.T) {
	t.Parallel()
	path := writeImportWorkbook(t, nil)
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.NewSheet("vMetaData"); err != nil {
		t.Fatal(err)
	}
	for cell, value := range map[string]string{"A1": "Creation Date/Time", "A2": "9/28/2026 11:12:23 AM"} {
		if err := f.SetCellValue("vMetaData", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	zone, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	wantCapture := time.Date(2026, 9, 28, 11, 12, 23, 0, zone).Local().Format("2006-01-02 15:04:05")
	out, _, err := runCLI(t, filepath.Join(t.TempDir(), "history.db"), "capture", "import", "rvtools", path, "--dry-run", "--timezone", "America/Los_Angeles")
	if err != nil {
		t.Fatalf("dry-run with --timezone: %v", err)
	}
	for _, want := range []string{wantCapture, "vMetaData worksheet"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run output is missing %q:\n%s", want, out)
		}
	}
}

func TestImportedRunIsMarkedAndWorksWithStoredEvidenceCommands(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "history.db")
	first := writeImportWorkbook(t, nil)
	second := writeImportWorkbook(t, func(d *assessment.ExportData) { d.VMs[0].Observation.VM.Name = "web-01-renamed" })
	for i, path := range []string{first, second} {
		if _, _, err := runCLI(t, dbPath, "capture", "import", "rvtools", path, "--label", []string{"pre-migration", "wave-1"}[i], "--captured-at", []string{"2026-01-01T12:00:00Z", "2026-06-01T12:00:00Z"}[i]); err != nil {
			t.Fatalf("import %d: %v", i+1, err)
		}
	}
	list, _, err := runCLI(t, dbPath, "capture", "list")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(list, "rvtools-import") != 2 || !strings.Contains(list, "pre-migration") || !strings.Contains(list, "wave-1") {
		t.Errorf("capture list does not identify both imports by source and label:\n%s", list)
	}
	// Runs are ordered by capture time, so the list must show when the data
	// was captured, not the day the workbook was imported.
	if !strings.Contains(list, "2026-01-01") || !strings.Contains(list, "2026-06-01") {
		t.Errorf("capture list does not show the imports' capture dates:\n%s", list)
	}
	for _, args := range [][]string{
		{"capture", "diff", "pre-migration", "wave-1"},
		{"describe", "capture", "wave-1"},
		{"analyze", "health", "--run", "wave-1"},
		{"analyze", "snapshots", "--trend"},
		{"analyze", "capacity", "--trend"},
	} {
		if _, _, err := runCLI(t, dbPath, args...); err != nil {
			t.Errorf("%v on an imported run: %v", args, err)
		}
	}
}

func TestRepeatImportWarnsButStillImportsAndCanBeSilenced(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "history.db")
	path := writeImportWorkbook(t, nil)
	if _, errOut, err := runCLI(t, dbPath, "capture", "import", "rvtools", path); err != nil || strings.Contains(errOut, "already imported") {
		t.Fatalf("first import: err=%v stderr=%q, want a clean first import", err, errOut)
	}
	_, errOut, err := runCLI(t, dbPath, "capture", "import", "rvtools", path)
	if err != nil {
		t.Fatalf("second import must not be blocked: %v", err)
	}
	if !strings.Contains(errOut, "already imported as capture 1") {
		t.Errorf("stderr = %q, want a warning naming the earlier run", errOut)
	}
	if _, errOut, err := runCLI(t, dbPath, "capture", "import", "rvtools", path, "--allow-duplicate"); err != nil || strings.Contains(errOut, "already imported") {
		t.Errorf("--allow-duplicate: err=%v stderr=%q, want it silenced", err, errOut)
	}
	list, _, _ := runCLI(t, dbPath, "capture", "list")
	if strings.Count(list, "rvtools-import") != 3 {
		t.Errorf("want three runs after three imports:\n%s", list)
	}
}

// Issue #523: a workbook read without its collector's zone shifts every snapshot
// by that zone, and only a live capture of the same snapshots can show it.
func TestImportWarnsWhenSnapshotTimesLookLocalToTheCollector(t *testing.T) {
	t.Parallel()
	created := time.Date(2026, 9, 27, 16, 29, 35, 0, time.UTC)
	const warning = "look local to the collector"
	for _, tc := range []struct {
		name     string
		live     bool
		shifts   []time.Duration // of each workbook snapshot, from what vCenter reported
		flags    []string
		wantWarn string
	}{
		{name: "every shared snapshot is a zone away", live: true, shifts: []time.Duration{-7 * time.Hour, -7 * time.Hour}, wantWarn: "differ by 7h from capture 1 for every snapshot"},
		{name: "a zone that is not a whole number of hours", live: true, shifts: []time.Duration{5*time.Hour + 45*time.Minute}, wantWarn: "differ by 5h45m from"},
		{name: "a daylight-saving change between snapshots", live: true, shifts: []time.Duration{-7 * time.Hour, -8 * time.Hour}, wantWarn: "differ by 7h or 8h"},
		{name: "the times agree", live: true, shifts: []time.Duration{0, 0}},
		{name: "one snapshot agrees", live: true, shifts: []time.Duration{-7 * time.Hour, 0}},
		{name: "a difference no zone explains", live: true, shifts: []time.Duration{-7*time.Hour - 3*time.Minute}},
		{name: "the zone was given", live: true, shifts: []time.Duration{-7 * time.Hour}, flags: []string{"--timezone", "UTC"}},
		{name: "no live capture to compare with", shifts: []time.Duration{-7 * time.Hour}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			liveVM := vsphere.VM{ID: "vm-1", Name: "app", InstanceUUID: "instance-1"}
			workbookSnapshots := make([]vsphere.VMSnapshot, 0, len(tc.shifts))
			for i, shift := range tc.shifts {
				name := "snap-" + strconv.Itoa(i)
				liveVM.Snapshots = append(liveVM.Snapshots, vsphere.VMSnapshot{ID: name, Name: name, CreateTime: created})
				workbookSnapshots = append(workbookSnapshots, vsphere.VMSnapshot{ID: name, Name: name, CreateTime: created.Add(shift)})
			}
			dbPath := filepath.Join(t.TempDir(), "history.db")
			if tc.live {
				seedRun(t, dbPath, created.Add(time.Hour), "", assessment.ContextResult{
					Name: "prod", VCenterID: "vc-1", Status: "success",
					VMs: []assessment.Observation{{VCenterID: "vc-1", Context: "prod", VM: liveVM}},
					Collections: collections(
						assessment.CollectionResult{Kind: "vm", Status: "success", ItemCount: 1},
						assessment.CollectionResult{Kind: "snapshot", Status: "success", ItemCount: len(tc.shifts)},
					),
				})
			}
			workbook := writeImportWorkbook(t, func(data *assessment.ExportData) {
				data.VMs[0].Observation.VM.InstanceUUID = "instance-1"
				data.VMs[0].Observation.VM.Snapshots = workbookSnapshots
				data.VMs[0].Snapshots = workbookSnapshots
			})
			args := append([]string{"capture", "import", "rvtools", workbook}, tc.flags...)
			_, stderr, err := runCLI(t, dbPath, args...)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantWarn == "" && strings.Contains(stderr, warning) {
				t.Errorf("stderr = %q, want no warning", stderr)
			}
			if tc.wantWarn != "" && (!strings.Contains(stderr, warning) || !strings.Contains(stderr, tc.wantWarn)) {
				t.Errorf("stderr = %q, want %q", stderr, tc.wantWarn)
			}
		})
	}
}

func TestMalformedWorkbookImportFailsWithoutCreatingARun(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "history.db")
	bad := filepath.Join(t.TempDir(), "bad.xlsx")
	if err := os.WriteFile(bad, []byte("this is not a zip archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCLI(t, dbPath, "capture", "import", "rvtools", bad); err == nil {
		t.Fatal("importing garbage succeeded")
	}
	s, err := assessment.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if runs, _ := s.Runs(context.Background()); len(runs) != 0 {
		t.Fatalf("a failed import left %d run(s) behind", len(runs))
	}
}

func TestImportRequiresNoConfigurationOrNetwork(t *testing.T) {
	t.Parallel()
	// Every side-effecting dependency on App is a lazy accessor; each one
	// still being nil after the import proves it read no configuration,
	// keyring or session.
	dbPath := filepath.Join(t.TempDir(), "history.db")
	var out, errOut bytes.Buffer
	a := &App{DBPath: dbPath, Out: &out, Err: &errOut}
	root := NewRootCommand(a)
	root.SetArgs([]string{"--db", dbPath, "capture", "import", "rvtools", writeImportWorkbook(t, nil)})
	defer func() { _ = a.Close(context.Background()) }()
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("import: %v (stderr=%s)", err, errOut.String())
	}
	if !strings.Contains(out.String(), "Imported capture") {
		t.Errorf("output = %q", out.String())
	}
	if a.cfg != nil || a.resolver != nil || a.mgr != nil {
		t.Errorf("import touched the machine: config loaded=%v, resolver built=%v, session manager built=%v", a.cfg != nil, a.resolver != nil, a.mgr != nil)
	}
}

func TestImportJSONReportCarriesGapsAndProvenance(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "history.db")
	var out, errOut bytes.Buffer
	a := &App{DBPath: dbPath, Out: &out, Err: &errOut}
	root := NewRootCommand(a)
	root.SetArgs([]string{"--db", dbPath, "-o", "json", "capture", "import", "rvtools", writeImportWorkbook(t, nil), "--dry-run"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Report struct {
			ProfileVersion string `json:"profile_version"`
			SourceSHA256   string `json:"source_sha256"`
			Gaps           []struct {
				Evidence string `json:"evidence"`
			} `json:"gaps"`
			Sheets []struct {
				Name string `json:"name"`
			} `json:"sheets"`
		} `json:"report"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if payload.Report.ProfileVersion == "" || len(payload.Report.SourceSHA256) != 64 || len(payload.Report.Gaps) == 0 || len(payload.Report.Sheets) == 0 {
		t.Errorf("report = %+v, want profile version, a 64-hex fingerprint, gaps and sheets", payload.Report)
	}
}
