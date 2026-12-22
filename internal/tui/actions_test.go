package tui

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// fakeHandoff records what the field-cursor actions asked of the operator's
// workstation instead of touching it — the same reason fakeBackend stands in
// for a real vCenter connection. Its SSH never actually runs anything: see
// the comment on sshCmd in commands.go for why tea.ExecProcess makes that
// safe to call from this synchronous test harness in the first place.
type fakeHandoff struct {
	copied  []string
	opened  []string
	ssh     []string
	copyErr error
	openErr error
	sshErr  error
}

func (f *fakeHandoff) Copy(v string) error {
	f.copied = append(f.copied, v)
	return f.copyErr
}

func (f *fakeHandoff) OpenURL(u string) error {
	f.opened = append(f.opened, u)
	return f.openErr
}

func (f *fakeHandoff) SSH(address string) (*exec.Cmd, error) {
	f.ssh = append(f.ssh, address)
	if f.sshErr != nil {
		return nil, f.sshErr
	}
	return exec.Command("true"), nil
}

// proxiedCtx builds a context routed through an unauthenticated SOCKS5 proxy
// — the case #84 did not account for: the browser cannot follow the route
// vsfleet itself uses.
func proxiedCtx(name, endpoint, proxyAddr string) *config.Context {
	cc := ctx(name, endpoint)
	cc.Transport = config.TransportConfig{Type: config.TransportSOCKS5, Address: proxyAddr}
	return cc
}

// findRow switches to kind and returns the named row, ignoring any jump
// constraint left over from an earlier action in the same test.
func findRow(t *testing.T, m *Model, kind vsphere.Kind, name string) row {
	t.Helper()
	m.kind = kind
	m.jump = nil
	for _, r := range m.rows() {
		if r.name == name {
			return r
		}
	}
	t.Fatalf("row %q of kind %v not found", name, kind)
	return row{}
}

// asVCenters gives every VM named vm in b's inventories a guest DNS name that
// reads as a vCenter appliance, the evidence that makes "Add as a vCenter
// context" apply to it. The guest name is offered as an SSH target first, so
// anything that needs a fixed action position should look the action up by
// label.
func asVCenters(b *fakeBackend, vm string) {
	for _, inv := range b.inventories {
		for i := range inv.VMs {
			if inv.VMs[i].Name == vm {
				inv.VMs[i].GuestHostName = "vcsa-" + vm + ".lab.internal"
			}
		}
	}
}

// selectAction moves the open popup's cursor onto the action labelled label.
func selectAction(t *testing.T, m *Model, label string) {
	t.Helper()
	if m.actions == nil {
		t.Fatal("no action popup is open")
	}
	for i, a := range m.actions.items {
		if a.label == label {
			m.actions.cursor = i
			return
		}
	}
	t.Fatalf("popup has no action %q: %v", label, labels(m.actions.items))
}

func labels(items []action) []string {
	out := make([]string, len(items))
	for i, a := range items {
		out[i] = a.label
	}
	return out
}

func findAction(items []action, label string) (action, bool) {
	for _, a := range items {
		if a.label == label {
			return a, true
		}
	}
	return action{}, false
}

// TestDetailCursorSkipsDashFields checks that Up/Down never stop on a field
// humanize.Dash blanked out — build-runner-3 has no guest IP, no tools
// state, and no guest state, and none of those should ever be reachable by
// the field cursor, only by paging past them.
func TestDetailCursorSkipsDashFields(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	press(t, m, "down", "enter") // app-01, then build-runner-3
	r, ok := m.currentRow()
	if !ok || r.name != "build-runner-3" {
		t.Fatalf("expected build-runner-3 detail, got %+v ok=%v", r, ok)
	}
	focusable := detailFocusable(r)
	sawIPAddress := false
	for i := 0; i < len(focusable)+3; i++ {
		if !focusable[m.detailCursor] {
			t.Fatalf("cursor landed on non-focusable line %d after %d presses", m.detailCursor, i)
		}
		if m.detailCursor >= 2 && r.detail[m.detailCursor-2].label == "IP address" {
			sawIPAddress = true
		}
		press(t, m, "down")
	}
	if sawIPAddress {
		t.Fatalf("cursor should never stop on build-runner-3's blank IP address field")
	}
}

// TestManagedObjectFieldRunsSingleActionImmediately checks the "one action
// runs, two or more open a list" rule: the Managed object field offers only
// Copy MoRef, so Enter there must copy without opening a popup.
func TestManagedObjectFieldRunsSingleActionImmediately(t *testing.T) {
	t.Parallel()
	fake := &fakeHandoff{}
	m := newTestModel(t, twoHealthy(), Options{Current: "prod", Handoff: fake})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	idx := -1
	for i, f := range r.detail {
		if f.label == "Managed object" {
			idx = 2 + i
		}
	}
	if idx < 0 {
		t.Fatal("fixture VM has no Managed object field")
	}
	press(t, m, "enter") // open the detail pane
	m.detailCursor = idx
	press(t, m, "enter")
	if m.actions != nil {
		t.Fatalf("a field with exactly one action must not open a popup, got %+v", m.actions)
	}
	if len(fake.copied) != 1 || fake.copied[0] != r.target.moref {
		t.Fatalf("expected the MoRef %q copied once, got %v", r.target.moref, fake.copied)
	}
}

// TestIPFieldOpensPopupWithSSHActions checks the other half of that rule:
// a VM's IP address offers SSH, SSH as another user, a copyable ssh command,
// and Copy value, so Enter there must open a popup rather than guessing which
// one is meant.
func TestIPFieldOpensPopupWithSSHActions(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	idx := -1
	for i, f := range r.detail {
		if f.label == "IP address" {
			idx = 2 + i
		}
	}
	press(t, m, "enter")
	m.detailCursor = idx
	press(t, m, "enter")
	if m.actions == nil {
		t.Fatal("expected the IP address field to open a popup")
	}
	wantLabels := []string{"SSH to " + r.target.address, "Copy ssh " + r.target.address, "Copy value"}
	for _, want := range wantLabels {
		if _, ok := findAction(m.actions.items, want); !ok {
			var got []string
			for _, a := range m.actions.items {
				got = append(got, a.label)
			}
			t.Errorf("missing action %q, got %v", want, got)
		}
	}
}

// TestJumpFromHostShowsOnlyItsVMs exercises the cross-resource jump: from
// the host's own header, "Show VMs on this host" must narrow the VM table to
// exactly the VMs whose Host field names it — vm.Host does not contain the
// host's own name as a substring, so the plain text filter could never do
// this on its own.
func TestJumpFromHostShowsOnlyItsVMs(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	press(t, m, "3", "enter") // Hosts tab, the fixture's one host: esxi-01
	r, ok := m.currentRow()
	if !ok || r.kind != vsphere.KindHost || r.name != "esxi-01" {
		t.Fatalf("expected esxi-01 host detail, got %+v ok=%v", r, ok)
	}
	press(t, m, "enter") // object header's action list
	if m.actions == nil {
		t.Fatal("expected the host header to open a popup")
	}
	idx := -1
	for i, a := range m.actions.items {
		if a.label == "Show VMs on this host" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("no jump action offered on the host header: %+v", m.actions.items)
	}
	m.actions.cursor = idx
	press(t, m, "enter")

	if m.jump == nil || m.kind != vsphere.KindVM {
		t.Fatalf("expected a VM jump after running the action, got jump=%+v kind=%v", m.jump, m.kind)
	}
	names := map[string]bool{}
	for _, row := range m.rows() {
		names[row.name] = true
	}
	if !names["app-01"] || names["build-runner-3"] {
		t.Fatalf("jump should show only the VMs on esxi-01 (app-01), got %v", names)
	}

	// Esc clears the jump before it clears anything else.
	press(t, m, "esc")
	if m.jump != nil {
		t.Fatalf("esc should have cleared the jump")
	}
	names = map[string]bool{}
	for _, row := range m.rows() {
		names[row.name] = true
	}
	if !names["build-runner-3"] {
		t.Fatalf("clearing the jump should restore build-runner-3 to the VM table, got %v", names)
	}
}

// TestDemoDisablesExternalActions checks that "vsfleet demo dials nothing"
// still holds for the detail pane: SSH and the browser links must be listed
// and disabled, never silently omitted or, worse, actually launched.
func TestDemoDisablesExternalActions(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod", Demo: true})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	items := m.actionsFor(r, 0)

	ssh, ok := findAction(items, "SSH to "+r.target.address)
	if !ok || ssh.disabled != demoDisabledReason {
		t.Errorf("expected SSH disabled with %q in demo, got %+v", demoDisabledReason, ssh)
	}
	open, ok := findAction(items, "Open in vSphere Client")
	if !ok || open.disabled != demoDisabledReason {
		t.Errorf("expected the browser link disabled with %q in demo, got %+v", demoDisabledReason, open)
	}
	copyMoref, ok := findAction(items, "Copy MoRef")
	if !ok || copyMoref.disabled != "" {
		t.Errorf("copying is not an external command and must stay enabled in demo, got %+v", copyMoref)
	}
}

// TestProxiedContextDisablesBrowserActionsButNotSSH checks the case #84's
// original design did not account for: a proxied vCenter has no route for
// the operator's own browser, so the browser links decline. SSH is still
// offered and runs plain "ssh <address>": whether the guest needs a proxy is
// for ~/.ssh/config to say, not the vCenter's transport.
func TestProxiedContextDisablesBrowserActionsButNotSSH(t *testing.T) {
	t.Parallel()
	name := "osaka"
	fake := &fakeHandoff{}
	b := &fakeBackend{
		contexts:    []*config.Context{proxiedCtx(name, "https://vcsa.osaka.internal", "127.0.0.1:1080")},
		inventories: map[string]*vsphere.Inventory{name: inventoryFor(name)},
		instanceIDs: map[string]string{name: "52-aaaa-bbbb"},
	}
	m := newTestModel(t, b, Options{Current: name, Handoff: fake})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	items := m.actionsFor(r, 0)

	open, ok := findAction(items, "Open in vSphere Client")
	if !ok || !strings.Contains(open.disabled, "proxied") {
		t.Errorf("expected the browser link disabled for a proxied context, got %+v", open)
	}
	ssh, ok := findAction(items, "SSH to "+r.target.address)
	if !ok || ssh.disabled != "" {
		t.Fatalf("SSH should still be offered, got %+v", ssh)
	}
	if ssh.detail != "ssh "+r.target.address {
		t.Errorf("SSH command = %q, want plain ssh with no options", ssh.detail)
	}
	if ssh.run(m) == nil || !slices.Equal(fake.ssh, []string{r.target.address}) {
		t.Errorf("SSH launched %v, want only the address", fake.ssh)
	}
}

// A VM is offered every address it reports, name first, each adapter address
// labelled with its network. Duplicates and IPv6 link-local addresses, which
// need an interface to be usable, are left out.
func TestVMSSHOffersEveryAddress(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	vm := *r.vm
	vm.GuestHostName = "app-01.corp.local"
	vm.NICs = []vsphere.VMNIC{
		{Network: "VM Network", IPv4: []string{r.target.address}},
		{Network: "backup", IPv4: []string{"192.168.40.5", r.target.address}, IPv6: []string{"fe80::1", "2001:db8::5"}},
	}
	r.vm, r.target.hostName = &vm, vm.GuestHostName

	want := []string{
		"SSH to app-01.corp.local · guest DNS name",
		"SSH to " + r.target.address + " · primary IP, VM Network",
		"SSH to 192.168.40.5 · backup",
		"SSH to 2001:db8::5 · backup",
	}
	if got := labels(m.vmSSHActions(r)); !slices.Equal(got, want) {
		t.Errorf("SSH actions = %q, want %q", got, want)
	}
}

// A host is reached at its registered name, with the same plain command.
func TestHostSSHRunsPlainSSH(t *testing.T) {
	t.Parallel()
	fake := &fakeHandoff{}
	m := newTestModel(t, twoHealthy(), Options{Current: "prod", Handoff: fake})
	host := findRow(t, m, vsphere.KindHost, "esxi-01")
	a, ok := findAction(m.actionsFor(host, 0), "SSH to "+host.target.address)
	if !ok {
		t.Fatalf("no SSH action for the host: %v", labels(m.actionsFor(host, 0)))
	}
	if a.run(m) == nil || !slices.Equal(fake.ssh, []string{host.target.address}) {
		t.Errorf("SSH launched %v, want %q", fake.ssh, host.target.address)
	}
}

func TestSSHFailureRetainsLastDiagnostic(t *testing.T) {
	t.Parallel()
	err := sshFailure(errors.New("exit status 255"), "ssh: connect to host 10.20.0.11 port 22: Connection refused\n")
	if err == nil || !strings.Contains(err.Error(), "Connection refused") || !strings.Contains(err.Error(), "255") {
		t.Fatalf("SSH diagnostic was not retained: %v", err)
	}
}

func TestVMHeaderOffersAddingItAsAContext(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	asVCenters(b, "app-01")
	m := newTestModel(t, b, Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "app-01")

	if _, ok := findAction(m.actionsFor(r, 0), `Add "app-01" as a vCenter context`); !ok {
		t.Fatalf("VM header did not offer context promotion: %+v", m.actionsFor(r, 0))
	}
}

func TestAddAsContextIsDisabledWithoutAnAddress(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	asVCenters(b, "build-runner-3")
	m := newTestModel(t, b, Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "build-runner-3")
	a, ok := findAction(m.actionsFor(r, 0), `Add "build-runner-3" as a vCenter context`)
	if !ok {
		t.Fatalf("VM without an address did not offer the disabled action: %+v", m.actionsFor(r, 0))
	}
	if a.disabled != "no address available" {
		t.Errorf("disabled reason is %q, want no address available", a.disabled)
	}
}

func TestAddAsContextSlugDeduplicatesAgainstExistingNames(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	b.contexts = append(b.contexts, ctx("app-01", "https://vcsa.app-01.internal"))
	asVCenters(b, "app-01")
	m := newTestModel(t, b, Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "app-01")

	if _, ok := findAction(m.actionsFor(r, 0), `Add "app-01-2" as a vCenter context`); !ok {
		t.Fatalf("context slug did not avoid the existing name: %+v", m.actionsFor(r, 0))
	}
}

func TestAddAsContextSeedsTheFormFromTheVM(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	b.contexts[1].Transport = config.TransportConfig{Type: config.TransportSOCKS5, Address: "127.0.0.1:1080", RemoteDNS: true}
	asVCenters(b, "app-01")
	m := newTestModel(t, b, Options{Current: "prod"})
	press(t, m, "7", "enter", "enter")

	a, ok := findAction(m.actionsFor(*m.vappVM, 0), `Add "app-01" as a vCenter context`)
	if !ok {
		t.Fatalf("member VM did not offer context promotion: %+v", m.actionsFor(*m.vappVM, 0))
	}
	a.run(m)
	settleForm(m)
	if m.form == nil {
		t.Fatal("context promotion did not open the form")
	}
	if m.form.endpoint.Value() != "https://10.20.0.11" || m.form.username.Value() != "" {
		t.Errorf("form was not seeded with endpoint/blank username: endpoint=%q username=%q", m.form.endpoint.Value(), m.form.username.Value())
	}
	if m.form.tlsIdx != 1 || m.form.thumbprint.Value() != "" {
		t.Errorf("seeded form trust policy is tls=%d thumbprint=%q", m.form.tlsIdx, m.form.thumbprint.Value())
	}
	if m.form.transportIdx != 1 || m.form.proxyAddr.Value() != "127.0.0.1:1080" || !m.form.remoteDNS {
		t.Errorf("parent route was not seeded: form=%+v", m.form)
	}
	if m.form.via != "prod" || m.form.viaMoRef != "prod-vm-1" || m.returnTo != modeVAppVMDetail {
		t.Errorf("seeded provenance/return state is via=%q moref=%q return=%v", m.form.via, m.form.viaMoRef, m.returnTo)
	}
	if m.form.cursor != 3 {
		t.Errorf("seeded form cursor is %d, want Username row 3", m.form.cursor)
	}
}

func TestAddAsContextSwitchesToItsExistingContext(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	nested := ctx("nested-app", "https://10.20.0.11")
	nested.Via, nested.ViaMoRef = "prod", "prod-vm-1"
	b.contexts = append(b.contexts, nested)
	m := newTestModel(t, b, Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	a, ok := findAction(m.actionsFor(r, 0), `Switch to context "nested-app"`)
	if !ok {
		t.Fatalf("existing nested context was not recognized: %+v", m.actionsFor(r, 0))
	}
	a.run(m)
	if m.mode != modeBrowse || m.current() == nil || m.current().cc.Name != "nested-app" || m.allScope {
		t.Fatalf("switch action did not select the nested context: mode=%v current=%v all=%v", m.mode, m.current(), m.allScope)
	}
}

func TestAddAsContextDisabledInDemo(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	asVCenters(b, "app-01")
	m := newTestModel(t, b, Options{Current: "prod", Demo: true})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	a, ok := findAction(m.actionsFor(r, 0), `Add "app-01" as a vCenter context`)
	if !ok {
		t.Fatalf("demo VM did not offer context promotion: %+v", m.actionsFor(r, 0))
	}
	if a.disabled != demoReadOnlyReason {
		t.Fatalf("expected context promotion disabled with %q in demo, got disabled=%q", demoReadOnlyReason, a.disabled)
	}
	if a.run != nil {
		t.Error("disabled action must not have a run func")
	}
}

func TestSwitchToExistingContextEnabledInDemo(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	nested := ctx("nested-app", "https://10.20.0.11")
	nested.Via, nested.ViaMoRef = "prod", "prod-vm-1"
	b.contexts = append(b.contexts, nested)
	m := newTestModel(t, b, Options{Current: "prod", Demo: true})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	a, ok := findAction(m.actionsFor(r, 0), `Switch to context "nested-app"`)
	if !ok {
		t.Fatalf("existing nested context was not recognized in demo: %+v", m.actionsFor(r, 0))
	}
	if a.disabled != "" {
		t.Fatalf("switch action should be enabled in demo, got disabled=%q", a.disabled)
	}
	if a.run == nil {
		t.Fatal("switch action must have a run func")
	}
	a.run(m)
	if m.mode != modeBrowse || m.current() == nil || m.current().cc.Name != "nested-app" || m.allScope {
		t.Fatalf("switch action did not select the nested context in demo: mode=%v current=%v all=%v", m.mode, m.current(), m.allScope)
	}
}

// TestActionPopupFitsTerminalWidth guards the popup the way
// TestDetailViewNeverExceedsWidth already guards the rest of the interface:
// a long label plus a long URL must truncate rather than wrap the frame.
func TestActionPopupFitsTerminalWidth(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	m.width, m.height = 80, 24
	r := findRow(t, m, vsphere.KindVM, "app-01")
	press(t, m, "enter")
	m.detailCursor = 0
	press(t, m, "enter")
	if m.actions == nil {
		t.Fatal("expected the object header to open a popup")
	}
	_ = r
	for _, line := range m.actionListLines() {
		if w := ansi.StringWidth(line); w > m.width {
			t.Errorf("action popup line exceeds terminal width (%d > %d): %q", w, m.width, line)
		}
	}
}

func TestOrdinaryVMDoesNotOfferToBeAddedAsAContext(t *testing.T) {
	t.Parallel()
	// app-01 has an address but nothing marks it as a vCenter, the way a
	// domain controller does not.
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "app-01")
	for _, a := range m.actionsFor(r, 0) {
		if strings.Contains(a.label, "vCenter context") {
			t.Fatalf("ordinary VM was offered %q: %v", a.label, labels(m.actionsFor(r, 0)))
		}
	}
	press(t, m, "enter", "enter")
	if m.actions == nil || m.actions.cursor != 0 || !m.actions.items[0].runnable() {
		t.Fatalf("popup on an ordinary VM did not start on its first runnable action: %+v", m.actions)
	}
}

func TestVCenterNameEvidence(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"vcsa":                 true,
		"prod-vcsa-01":         true,
		"VCSA01":               true,
		"vcenter.lab.local":    true,
		"vCenter Server 8":     true,
		"vc01":                 true,
		"dc-vc-02":             true,
		"ad-dc-01":             false,
		"vcls-1":               false,
		"abc01":                false,
		"build-runner-3":       false,
		"app-01":               false,
		"vcard-service":        false,
		"":                     false,
		"nvcenter-lookalike-x": false,
	} {
		if got := vcenterNameEvidence(name); got != want {
			t.Errorf("vcenterNameEvidence(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestUnavailableActionsSortAfterRunnableOnes(t *testing.T) {
	t.Parallel()
	// build-runner-3 looks like a vCenter but has no address: the add action
	// applies and cannot run yet, so it stays listed, last, with its reason.
	b := twoHealthy()
	asVCenters(b, "build-runner-3")
	m := newTestModel(t, b, Options{Current: "prod"})
	r := findRow(t, m, vsphere.KindVM, "build-runner-3")
	items := m.actionsFor(r, 0)
	seenDisabled := false
	for _, a := range items {
		if !a.runnable() {
			seenDisabled = true
		} else if seenDisabled {
			t.Fatalf("runnable %q listed after an unavailable action: %v", a.label, labels(items))
		}
	}
	add, ok := findAction(items, `Add "build-runner-3" as a vCenter context`)
	if !ok || add.disabled != "no address available" {
		t.Fatalf("applicable but unavailable action missing or lost its reason: %+v", items)
	}
	if last := items[len(items)-1]; last.runnable() {
		t.Fatalf("expected the list to end with an unavailable action, got %q", last.label)
	}
}

func TestActionPopupCursorSkipsUnavailableActions(t *testing.T) {
	t.Parallel()
	// In demo mode every launching action is disabled and used to be listed
	// first: the cursor must start on, and never leave, the runnable entries.
	b := twoHealthy()
	asVCenters(b, "app-01")
	m := newTestModel(t, b, Options{Current: "prod", Demo: true})
	m.width, m.height = 80, 24
	press(t, m, "enter", "enter")
	if m.actions == nil {
		t.Fatal("expected a popup on the VM header")
	}
	if !m.actions.items[m.actions.cursor].runnable() || m.actions.cursor != 0 {
		t.Fatalf("cursor starts on %d (%q), want the first runnable action", m.actions.cursor, m.actions.items[m.actions.cursor].label)
	}
	for i := 0; i < len(m.actions.items)+2; i++ {
		press(t, m, "down")
		if !m.actions.items[m.actions.cursor].runnable() {
			t.Fatalf("down moved the cursor onto unavailable %q", m.actions.items[m.actions.cursor].label)
		}
	}
	for i := 0; i < len(m.actions.items)+2; i++ {
		press(t, m, "up")
		if !m.actions.items[m.actions.cursor].runnable() {
			t.Fatalf("up moved the cursor onto unavailable %q", m.actions.items[m.actions.cursor].label)
		}
	}
	for _, line := range m.actionListLines() {
		if strings.Contains(line, "▸") && strings.Contains(line, "demo —") {
			t.Errorf("popup marks an unavailable action as the cursor row: %q", line)
		}
	}
	press(t, m, "enter")
	if m.actions != nil {
		t.Error("Enter on the runnable entry did not run and close the popup")
	}
}

func TestOpenActionListWithNothingRunnableExplainsWhy(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, twoHealthy(), Options{Current: "prod"})
	press(t, m, "enter")
	cmd := m.openActionList([]action{
		{label: "SSH to 10.20.0.11", disabled: "no route"},
		{label: "Open in vSphere Client", disabled: "vCenter not in scope"},
	})
	if cmd != nil || m.actions != nil {
		t.Fatalf("popup opened with nothing to run: cmd=%v actions=%+v", cmd, m.actions)
	}
	if !m.messageBad || !strings.Contains(m.message, "no route") {
		t.Errorf("message does not give the reason: %q", m.message)
	}
}
