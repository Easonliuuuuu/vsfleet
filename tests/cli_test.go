// Package tests drives vsfleet end to end against a simulated vCenter and a real
// SOCKS5 proxy, so that the parts of the design that are hard to reason about
// — per-context routing, remote DNS, certificate pinning and failure isolation
// — are proven without access to physical VMware infrastructure.
package tests

import (
	"context"
	"crypto/tls"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vmware/govmomi/simulator"

	"github.com/easonliuuuuu/vsfleet/internal/cli"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

const testPassword = "correct-horse"

// simCreateMu serializes simulator.Model.Create because upstream govmomi
// LicenseManager.init appends to the package-level EvalLicense slice.
var simCreateMu sync.Mutex

func createSimModel(t *testing.T, model *simulator.Model) {
	t.Helper()
	simCreateMu.Lock()
	err := model.Create()
	simCreateMu.Unlock()
	if err != nil {
		t.Fatalf("create simulator model: %v", err)
	}
}

func TestMain(m *testing.M) {
	stateDir, err := os.MkdirTemp("", "vsfleet-tests-state-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("VSFLEET_STATE", filepath.Join(stateDir, "state.json"))
	_ = os.Setenv("VSFLEET_E2E_PASSWORD", testPassword)
	code := m.Run()
	_ = os.RemoveAll(stateDir)
	os.Exit(code)
}

// vcenter is a simulated vCenter with the details a context needs.
type vcenter struct {
	URL        string
	Host       string
	Port       string
	Address    string
	Thumbprint string
	// Service is the simulator's request handler, exposed so a test can
	// attach fault injection — an artificial delay on a SOAP method, say —
	// after the server is already up rather than through the tune callback,
	// which runs before the simulator's Service exists.
	Service *simulator.Service
}

func startVCenter(t *testing.T, tune func(*simulator.Model)) *vcenter {
	t.Helper()
	return startVCenterWith(t, tune, false)
}

// startVCenterWithTagging also serves the vAPI endpoints, which tags and
// tag categories are read through.
func startVCenterWithTagging(t *testing.T, tune func(*simulator.Model)) *vcenter {
	t.Helper()
	return startVCenterWith(t, tune, true)
}

func startVCenterWith(t *testing.T, tune func(*simulator.Model), endpoints bool) *vcenter {
	t.Helper()
	model := simulator.VPX()
	if tune != nil {
		tune(model)
	}
	createSimModel(t, model)
	t.Cleanup(model.Remove)
	model.Service.RegisterEndpoints = endpoints
	// vcsim serves plain HTTP unless a TLS configuration is set. A real
	// vCenter is always TLS, and the certificate policy is what these tests
	// need to exercise.
	model.Service.TLS = new(tls.Config)
	server := model.Service.NewServer()
	t.Cleanup(server.Close)

	u := *server.URL
	u.User = nil
	u.Path = ""

	vc := &vcenter{
		URL:        u.String(),
		Host:       u.Hostname(),
		Port:       u.Port(),
		Address:    u.Host,
		Thumbprint: vsphere.ThumbprintSHA256(server.Certificate()),
		Service:    model.Service,
	}
	return vc
}

// runner invokes vsfleet the way a shell would, against a throwaway config file.
type runner struct {
	t          *testing.T
	configPath string
	dbPath     string
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *lockedBuffer) Write(value []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.WriteString(string(value))
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newRunner(t *testing.T) *runner {
	t.Helper()
	// --config alone leaves the history database at its per-user default, so
	// keep each runner's config and history database inside its own TempDir.
	dir := t.TempDir()
	return &runner{
		t:          t,
		configPath: filepath.Join(dir, "config.toml"),
		dbPath:     filepath.Join(dir, "history.db"),
	}
}

// run executes one command. stdin feeds interactive prompts, which is how the
// tests supply passwords without touching the operating system keyring.
func (r *runner) run(stdin string, args ...string) (stdout, stderr string, err error) {
	r.t.Helper()
	return r.runContext(context.Background(), stdin, args...)
}

// runContext is run with a context the test can cancel, for a command that
// runs until interrupted.
func (r *runner) runContext(ctx context.Context, stdin string, args ...string) (stdout, stderr string, err error) {
	r.t.Helper()
	var out, errOut lockedBuffer
	app := &cli.App{
		In:  strings.NewReader(stdin),
		Out: &out,
		Err: &errOut,
	}
	root := cli.NewRootCommand(app)
	hasDB := false
	for _, a := range args {
		if a == "--db" || strings.HasPrefix(a, "--db=") {
			hasDB = true
			break
		}
	}
	fullArgs := []string{"--config", r.configPath}
	if !hasDB {
		fullArgs = append(fullArgs, "--db", r.dbPath)
	}
	root.SetArgs(append(fullArgs, args...))
	defer func() { _ = app.Close(context.Background()) }()
	err = root.ExecuteContext(ctx)
	return out.String(), errOut.String(), err
}

func TestRunnerClosesHistoryDatabase(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	dbPath := filepath.Join(t.TempDir(), "history.db")

	if _, _, err := r.run("", "--db", dbPath, "capture", "list"); err != nil {
		t.Fatalf("assessment list: %v", err)
	}
	if err := os.Remove(dbPath); err != nil {
		t.Fatalf("history database remained open after command: %v", err)
	}
}

// mustRun fails the test if the command does not succeed.
func (r *runner) mustRun(stdin string, args ...string) string {
	r.t.Helper()
	stdout, stderr, err := r.run(stdin, args...)
	if err != nil {
		r.t.Fatalf("vsfleet %s: %v\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, stdout, stderr)
	}
	return stdout
}

// addContext registers a direct, thumbprint-pinned context.
func (r *runner) addContext(name string, vc *vcenter, extra ...string) {
	r.t.Helper()
	args := []string{
		"config", "set-context",
		name,
		"--endpoint", vc.URL,
		"--username", "operator@vsphere.local",
		"--credential", "prompt",
		"--password-stdin",
		"--tls", "thumbprint",
		"--thumbprint", vc.Thumbprint,
	}
	r.mustRun(testPassword+"\n"+testPassword+"\n", append(args, extra...)...)
}

func TestContextLifecycleAndInventory(t *testing.T) {
	t.Parallel()
	vc := startVCenter(t, func(m *simulator.Model) {
		m.Datacenter = 1
		m.Cluster = 1
		m.ClusterHost = 2
		m.App = 1
		m.Machine = 3
	})
	r := newRunner(t)
	r.addContext("lab", vc)

	list := r.mustRun("", "config", "get-contexts")
	if !strings.Contains(list, "lab") {
		t.Fatalf("get-contexts did not show the context:\n%s", list)
	}
	if !strings.Contains(list, "Direct") {
		t.Errorf("get-contexts did not show the route:\n%s", list)
	}

	test := r.mustRun(testPassword+"\n", "doctor", "lab")
	for _, want := range []string{"Context: lab", "API available"} {
		if !strings.Contains(test, want) {
			t.Errorf("doctor output is missing %q:\n%s", want, test)
		}
	}

	vms := r.mustRun(testPassword+"\n", "get", "vms")
	if !strings.Contains(vms, "poweredOn") {
		t.Errorf("get vms did not show any running VM:\n%s", vms)
	}

	hosts := r.mustRun(testPassword+"\n", "get", "hosts")
	if !strings.Contains(hosts, "connected") {
		t.Errorf("host list did not show a connected host:\n%s", hosts)
	}

	vapps := r.mustRun(testPassword+"\n", "get", "vapps", "--context", "lab")
	if !strings.Contains(vapps, "APP0") || !strings.Contains(vapps, "PATH") {
		t.Errorf("vApp list did not show the simulated vApp and path:\n%s", vapps)
	}
	vappsJSON := r.mustRun(testPassword+"\n", "get", "vapps", "--context", "lab", "-o", "json")
	if !strings.Contains(vappsJSON, `"direct_vm_count"`) {
		t.Errorf("vApp JSON did not use the domain model:\n%s", vappsJSON)
	}
	allVApp := r.mustRun(testPassword+"\n", "get", "all", "*APP0", "--context", "lab", "-o", "name")
	if !strings.HasPrefix(allVApp, "vapp/") || strings.Count(allVApp, "\n") != 1 {
		t.Errorf("get all did not find the vApp, and only it:\n%s", allVApp)
	}

	stores := r.mustRun(testPassword+"\n", "get", "datastores")
	if !strings.Contains(stores, "LocalDS_0") {
		t.Errorf("datastore list did not show the simulated datastore:\n%s", stores)
	}

	doctor := r.mustRun(testPassword+"\n", "doctor", "lab")
	for _, want := range []string{"Configuration valid", "TLS certificate", "Authentication", "API available"} {
		if !strings.Contains(doctor, want) {
			t.Errorf("doctor output is missing the %q stage:\n%s", want, doctor)
		}
	}
}

func TestGetAllAcrossVCenters(t *testing.T) {
	t.Parallel()
	a := startVCenter(t, func(m *simulator.Model) { m.Datacenter = 1; m.Machine = 2 })
	b := startVCenter(t, func(m *simulator.Model) { m.Datacenter = 1; m.Machine = 2 })
	r := newRunner(t)
	r.addContext("alpha", a)
	r.addContext("beta", b)

	stdin := strings.Repeat(testPassword+"\n", 4)
	out, stderr, err := r.run(stdin, "get", "all", "DC0_H0_VM0", "-A")
	if err != nil {
		t.Fatalf("get all: %v\n%s", err, stderr)
	}
	if !strings.Contains(out, "alpha") || !strings.Contains(out, "beta") {
		t.Fatalf("get all did not cover both vCenters:\n%s", out)
	}
	// Neither simulator serves tagging, which every kind listed would
	// report: once is enough.
	_, stderr, err = r.run(stdin, "get", "all", "DC0*", "-A")
	if err != nil {
		t.Fatalf("get all: %v\n%s", err, stderr)
	}
	if n := strings.Count(stderr, "metadata tags unsupported"); n != 1 {
		t.Errorf("the tags warning was printed %d times; want once:\n%s", n, stderr)
	}

	// An exact name asked of every kind is missing only if no kind holds it,
	// and then it is reported once.
	_, _, err = r.run(stdin, "get", "all", "no-such-object", "-A")
	if err == nil || err.Error() != `no object matched "no-such-object"` {
		t.Errorf("get all for a missing name: err = %v; want one no-match error", err)
	}
}

// TestFailureIsolation is the behaviour that separates this tool from a set of
// per-vCenter scripts: one broken environment costs one line of output.
func TestFailureIsolation(t *testing.T) {
	t.Parallel()
	good := startVCenter(t, nil)
	r := newRunner(t)
	r.addContext("healthy", good)

	// A context pointing at a port nothing is listening on.
	broken := &vcenter{URL: "https://127.0.0.1:1", Thumbprint: good.Thumbprint}
	r.mustRun(testPassword+"\n", "config", "set-context",
		"unreachable",
		"--endpoint", broken.URL,
		"--username", "operator@vsphere.local",
		"--credential", "prompt",
		"--password-stdin",
		"--tls", "insecure",
		"--no-test",
	)

	stdin := strings.Repeat(testPassword+"\n", 4)
	stdout, stderr, err := r.run(stdin, "get", "all", "DC0*", "--all-contexts")
	if err != nil {
		t.Fatalf("get all failed outright instead of isolating the broken context: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "healthy") {
		t.Errorf("results from the healthy vCenter were lost:\n%s", stdout)
	}
	if !strings.Contains(stderr, "unreachable") {
		t.Errorf("the broken context was not reported:\n%s", stderr)
	}

	stdout, stderr, _ = r.run(stdin, "cluster-info")
	if !strings.Contains(stdout, "connected") {
		t.Errorf("status did not show the healthy vCenter as connected:\n%s", stdout)
	}
	if !strings.Contains(stdout, "failed") {
		t.Errorf("status did not show the broken vCenter as failed:\n%s\n%s", stdout, stderr)
	}
}

// TestUIStartsTheInterfaceBeforeResolvingCredentials covers issue #36's
// startup contract. A "prompt" credential with nothing on stdin to answer it
// must not fail before the interface claims the terminal: in this headless
// integration test the expected first failure is the missing TTY itself.
func TestUIStartsTheInterfaceBeforeResolvingCredentials(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	r.mustRun("", "config", "set-context",
		"lab",
		"--endpoint", "https://vcsa.example.internal",
		"--username", "operator@vsphere.local",
		"--credential", "prompt",
		"--tls", "insecure",
		"--no-test",
	)

	_, stderr, err := r.run("", "ui")
	if err == nil {
		t.Fatal("vsfleet ui should have failed because this integration test has no TTY")
	}
	if strings.Contains(err.Error(), "lab") || strings.Contains(stderr, "lab") {
		t.Errorf("credential resolution happened before the interface opened: %v\nstderr: %s", err, stderr)
	}
}

// TestUINamedContextMustExist checks that "vsfleet ui --context" is validated
// before the terminal interface opens, on an empty configuration where no
// name could possibly resolve. With no --context, an empty configuration is
// exactly when the interface is supposed to open — into its own setup form —
// so that path needs a real terminal and is exercised in internal/tui, where
// the model is driven directly rather than through a live TTY.
func TestUINamedContextMustExist(t *testing.T) {
	t.Parallel()
	r := newRunner(t)

	_, _, err := r.run("", "ui", "--context", "does-not-exist")
	if err == nil {
		t.Fatal("vsfleet ui --context does-not-exist on an empty configuration should fail")
	}
	if !strings.Contains(err.Error(), "does-not-exist") {
		t.Errorf("error should name the context that was asked for, got: %v", err)
	}
}

// TestBareCommandRoutesToTheInterface checks that "vsfleet" with no subcommand
// is wired to open the terminal interface — cobra resolves the empty
// argument list to the root command itself, and the root command has a RunE
// that would run instead of cobra's default of printing help.
//
// It stops at that structural check rather than actually invoking RunE.
// Doing so means starting a real Bubble Tea program, and there is no safe
// way to bound that in an automated test: an earlier version of this test
// gave it a context deadline, which does stop the event loop, but Bubble
// Tea's Windows input reader then blocks tea.Program.Run() itself trying to
// close a console handle out from under a goroutine parked in a blocking
// ReadConsole syscall — Windows will not let that Close return early, no
// matter how the context was cancelled. There is no context short enough to
// avoid it. The interface's actual behaviour is exercised in internal/tui,
// driven directly through its model rather than a live terminal.
func TestBareCommandRoutesToTheInterface(t *testing.T) {
	t.Parallel()
	app := &cli.App{}
	root := cli.NewRootCommand(app)

	cmd, _, err := root.Find(nil)
	if err != nil {
		t.Fatalf("Find(nil): %v", err)
	}
	if cmd != root {
		t.Fatalf("a bare invocation should resolve to the root command itself, resolved to %q instead", cmd.Name())
	}
	if root.RunE == nil {
		t.Fatal("root command has no RunE: a bare \"vsfleet\" would print help instead of opening the interface")
	}
}

// TestUnknownSubcommandIsRejected checks that a real typo is still reported
// as such rather than being silently swallowed by the interface launch that
// a bare "vsfleet" now performs.
func TestUnknownSubcommandIsRejected(t *testing.T) {
	t.Parallel()
	r := newRunner(t)

	_, _, err := r.run("", "statas")
	if err == nil {
		t.Fatal("an unknown subcommand should fail")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("expected an unknown-command error, got: %v", err)
	}
}
