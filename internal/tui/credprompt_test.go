package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/credentials"
)

// getOutcome is what a background credentials.Resolve-style call to
// PromptCoordinator.Get eventually returns.
type getOutcome struct {
	cred credentials.Credential
	err  error
}

// askInBackground calls coord.Get the way session.Manager.Connect ->
// credentials.Resolve does today: from a goroutine racing the interface for
// the terminal, which is exactly the setup issue #26 reproduces.
func askInBackground(ctx context.Context, coord *PromptCoordinator, label string) <-chan getOutcome {
	out := make(chan getOutcome, 1)
	go func() {
		cred, err := coord.Get(ctx, credentials.Ref{Scheme: credentials.SchemePrompt, Value: label})
		out <- getOutcome{cred, err}
	}()
	return out
}

// TestCredPromptOwnsKeystrokes reproduces issue #26: while a background load
// is waiting on a "prompt" credential, "q" — vsfleet's quit shortcut
// everywhere else — must reach the password field instead of being handled
// as a global shortcut, and the answer typed there must be what the
// background caller receives.
func TestCredPromptOwnsKeystrokes(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	coord := NewPromptCoordinator()
	m := New(context.Background(), b, Options{Credentials: coord})
	m.width, m.height = 140, 30
	// An explicit load is what may open the overlay at all; see
	// credentialPromptAllowed.
	m.beginLoad(m.byName["lab"], false, false, true)

	listenCmd := m.nextCredPromptCmd()
	if listenCmd == nil {
		t.Fatal("nextCredPromptCmd returned nil with a coordinator configured")
	}

	results := askInBackground(context.Background(), coord, "lab")

	msg := listenCmd()
	reqMsg, ok := msg.(credRequestMsg)
	if !ok {
		t.Fatalf("listenForCredRequest produced %T, want credRequestMsg", msg)
	}
	if _, cmd := m.Update(reqMsg); cmd != nil {
		t.Fatal("credRequestMsg should not itself produce a command")
	}
	if m.credPrompt == nil {
		t.Fatal("expected the credential overlay to be showing")
	}
	// A real half-second cursor-blink timer would otherwise make this test
	// synchronously wait on it, the same reason newTestModel disables it on
	// every other text field.
	m.credPrompt.input.Cursor.SetMode(cursor.CursorStatic)

	press := func(r rune) {
		t.Helper()
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		if cmd != nil {
			cmd()
		}
	}

	press('q')
	if m.quitting {
		t.Fatal(`"q" quit the program instead of reaching the credential field`)
	}
	if m.credPrompt == nil {
		t.Fatal(`"q" closed the overlay instead of being typed into it`)
	}
	if got := m.credPrompt.input.Value(); got != "q" {
		t.Fatalf("password field = %q, want %q", got, "q")
	}

	for _, r := range "secret" {
		press(r)
	}
	if got := m.credPrompt.input.Value(); got != "qsecret" {
		t.Fatalf("password field = %q, want %q", got, "qsecret")
	}

	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil {
		t.Fatal("expected enter to re-arm the listener for the next request")
	}
	if m.credPrompt != nil {
		t.Fatal("expected the overlay to close once enter answers it")
	}

	select {
	case res := <-results:
		if res.err != nil {
			t.Fatalf("Get returned error %v", res.err)
		}
		if res.cred.Password != "qsecret" {
			t.Fatalf("Get returned password %q, want %q", res.cred.Password, "qsecret")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the background Get() call never unblocked")
	}
}

// TestCredPromptEscCancelsWithoutQuitting covers esc: it answers the pending
// request with cancellation, closes the overlay, and re-arms the listener,
// but — unlike ctrl+c — leaves the interface running.
func TestCredPromptEscCancelsWithoutQuitting(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	coord := NewPromptCoordinator()
	m := New(context.Background(), b, Options{Credentials: coord})
	m.beginLoad(m.byName["lab"], false, false, true)

	results := askInBackground(context.Background(), coord, "lab")
	reqMsg := m.nextCredPromptCmd()().(credRequestMsg)
	m.Update(reqMsg)
	if m.credPrompt == nil {
		t.Fatal("expected the credential overlay to be showing")
	}

	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd == nil {
		t.Fatal("expected esc to re-arm the listener")
	}
	if m.credPrompt != nil {
		t.Fatal("expected esc to close the overlay")
	}
	if m.quitting {
		t.Fatal("esc must cancel the prompt without quitting the interface")
	}

	select {
	case res := <-results:
		if res.err == nil {
			t.Fatal("expected Get to report cancellation, got a credential")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the background Get() call never unblocked")
	}
}

// TestCredPromptCtrlCCancelsAndQuits covers ctrl+c: it retains its usual
// meaning of quitting the interface outright, but must still answer the
// stuck background caller rather than leaving it blocked forever.
func TestCredPromptCtrlCCancelsAndQuits(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	coord := NewPromptCoordinator()
	m := New(context.Background(), b, Options{Credentials: coord})
	m.beginLoad(m.byName["lab"], false, false, true)

	results := askInBackground(context.Background(), coord, "lab")
	reqMsg := m.nextCredPromptCmd()().(credRequestMsg)
	m.Update(reqMsg)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected ctrl+c to return tea.Quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected ctrl+c to quit the program")
	}
	if !m.quitting {
		t.Fatal("expected ctrl+c to set quitting")
	}

	select {
	case res := <-results:
		if res.err == nil {
			t.Fatal("expected Get to report cancellation, got a credential")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ctrl+c left the background Get() call blocked")
	}
}

// TestCredPromptSerializesConcurrentAskers covers a second context also
// using a prompt credential: its request must not be shown until the first
// is resolved, so the two overlays never race for the screen.
func TestCredPromptSerializesConcurrentAskers(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab-a"}, {Name: "lab-b"}}}
	coord := NewPromptCoordinator()
	m := New(context.Background(), b, Options{Credentials: coord})
	m.beginLoad(m.byName["lab-a"], false, false, true)
	m.beginLoad(m.byName["lab-b"], false, false, true)

	resultsA := askInBackground(context.Background(), coord, "lab-a")
	reqMsg := m.nextCredPromptCmd()().(credRequestMsg)
	m.Update(reqMsg)
	if got := m.credPrompt.label; got != "lab-a" {
		t.Fatalf("first overlay label = %q, want %q", got, "lab-a")
	}

	resultsB := askInBackground(context.Background(), coord, "lab-b")

	// The second asker has nobody listening yet — the model only rearms
	// after answering the first — so it must not have been able to hand off
	// its request.
	select {
	case <-resultsB:
		t.Fatal("second asker resolved before the first overlay was answered")
	case <-time.After(50 * time.Millisecond):
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected enter to re-arm the listener")
	}

	select {
	case res := <-resultsA:
		if res.err != nil {
			t.Fatalf("first asker returned error %v", res.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first asker never unblocked")
	}

	reqMsg2, ok := cmd().(credRequestMsg)
	if !ok {
		t.Fatalf("expected the re-armed listener to pick up the queued request, got %T", reqMsg2)
	}
	m.Update(reqMsg2)
	if got := m.credPrompt.label; got != "lab-b" {
		t.Fatalf("second overlay label = %q, want %q", got, "lab-b")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	select {
	case res := <-resultsB:
		if res.err != nil {
			t.Fatalf("second asker returned error %v", res.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second asker never unblocked")
	}
}

func TestCredPromptMarksTheSelectedContextAsCredentialsRequired(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	m := New(context.Background(), b, Options{Credentials: NewPromptCoordinator()})
	st := m.byName["lab"]
	if m.beginLoad(st, false, false, true) == nil {
		t.Fatal("expected the selected context to begin loading")
	}
	request := credRequest{label: "lab", resp: make(chan credResult, 1)}
	m.Update(credRequestMsg{req: request})

	if st.phase != phaseCredentials {
		t.Fatalf("context phase = %q, want %q", st.phase, phaseCredentials)
	}
	if m.credPrompt == nil || !strings.Contains(strings.Join(m.viewCredPrompt(), "\n"), "Password for lab") {
		t.Fatal("the credential request did not open a context-labelled overlay")
	}
	m.resolveCredPrompt(credResult{err: errPromptCanceled})
}

// TestStartupCredentialRequestWaitsForExplicitLoad covers the startup policy:
// automatic keyring/session work is allowed, but crossing an interactive
// credential boundary leaves the normal pane usable. Reloading is the explicit
// action that may then open the masked password overlay.
func TestStartupCredentialRequestWaitsForExplicitLoad(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	m := New(context.Background(), b, Options{Credentials: NewPromptCoordinator()})
	m.width, m.height = 120, 30
	st := m.byName["lab"]

	if cmds := m.ensureSelectedLoadedAtStartup(); len(cmds) == 0 {
		t.Fatal("expected startup to try the selected context")
	}
	if st.allowCredentialPrompt {
		t.Fatal("startup load must not be allowed to open a password overlay")
	}

	request := credRequest{label: "lab", resp: make(chan credResult, 1)}
	m.Update(credRequestMsg{req: request})
	if m.credPrompt != nil {
		t.Fatal("startup credential request opened an interactive prompt")
	}
	res := <-request.resp
	if !errors.Is(res.err, errDeferredCredentialPrompt) {
		t.Fatalf("startup credential response = %v, want %v", res.err, errDeferredCredentialPrompt)
	}

	m.Update(beginInventoryMsg{
		context: "lab", cc: st.cc, generation: st.generation, err: res.err,
	})
	if st.loading || !st.credentialsRequired() {
		t.Fatalf("startup state = loading:%v credentials-required:%v", st.loading, st.credentialsRequired())
	}
	out := m.View()
	if !strings.Contains(out, "credentials required · press r to connect") {
		t.Fatalf("startup pane does not explain how to continue:\n%s", out)
	}
	if strings.Contains(out, "1 failed") {
		t.Fatalf("a deferred startup credential was counted as a failed vCenter:\n%s", out)
	}
	if cmd := m.enterScope(); cmd != nil {
		t.Fatal("a presentation-only scope change retried the deferred credential")
	}

	if cmds := m.ensureSelectedLoaded(false); len(cmds) == 0 {
		t.Fatal("explicit reload did not retry the waiting context")
	}
	if !st.allowCredentialPrompt {
		t.Fatal("explicit reload should permit the credential overlay")
	}
	request = credRequest{label: "lab", resp: make(chan credResult, 1)}
	m.Update(credRequestMsg{req: request})
	if m.credPrompt == nil {
		t.Fatal("explicit reload did not open the credential overlay")
	}
	m.resolveCredPrompt(credResult{err: errPromptCanceled})
}

func TestBackgroundCredentialRequestDoesNotOpenPrompt(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	m := New(context.Background(), b, Options{Credentials: NewPromptCoordinator()})
	st := m.byName["lab"]
	if m.beginLoad(st, true, true, false) == nil {
		t.Fatal("expected a quiet refresh to begin loading")
	}
	request := credRequest{label: "lab", resp: make(chan credResult, 1)}
	_, cmd := m.Update(credRequestMsg{req: request})

	if m.credPrompt != nil {
		t.Fatal("a background refresh opened an interactive credential prompt")
	}
	if !st.credentialPrompted || st.phase != phaseCredentials {
		t.Fatalf("background credential state = prompted:%v phase:%q, want true/%q", st.credentialPrompted, st.phase, phaseCredentials)
	}
	select {
	case res := <-request.resp:
		if !errors.Is(res.err, errDeferredCredentialPrompt) {
			t.Fatalf("background credential response = %v, want %v", res.err, errDeferredCredentialPrompt)
		}
	default:
		t.Fatal("background credential request was not released")
	}
	if cmd == nil {
		t.Fatal("credential listener was not re-armed after deferring the background request")
	}
}

func TestBackgroundRefreshDoesNotRepeatCredentialPrompt(t *testing.T) {
	t.Parallel()
	b := twoHealthy()
	m := newTestModel(t, b, Options{Current: "prod"})
	m.refreshInterval = time.Minute
	st := m.byName["customer-a"]
	st.attempted = true
	st.credentialPrompted = true
	st.phase = phaseCredentials
	st.err = errPromptCanceled

	tickRefresh(t, m)
	if got := b.calls["customer-a"]; got != 0 {
		t.Fatalf("background refresh retried a context waiting for credentials %d times", got)
	}

	for i, candidate := range m.states {
		if candidate == st {
			m.ctxCursor = i
			break
		}
	}
	drive(t, m, m.useContext())
	if got := b.calls["customer-a"]; got != 1 {
		t.Fatalf("selecting the context did not retry it exactly once; calls = %d", got)
	}
	if st.credentialPrompted {
		t.Fatal("a successful explicit retry left the credential gate armed")
	}
}

// openCredOverlay returns a model with the credential overlay showing, the
// way an explicit reload answering a "prompt" credential does.
func openCredOverlay(t *testing.T, w, h int) *Model {
	t.Helper()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	m := New(context.Background(), b, Options{Credentials: NewPromptCoordinator()})
	m.width, m.height = w, h
	st := m.byName["lab"]
	if m.beginLoad(st, false, false, true) == nil {
		t.Fatal("expected the selected context to begin loading")
	}
	request := credRequest{label: "lab", resp: make(chan credResult, 1)}
	m.Update(credRequestMsg{req: request})
	if m.credPrompt == nil {
		t.Fatal("expected the credential overlay to be showing")
	}
	m.credPrompt.input.Cursor.SetMode(cursor.CursorStatic)
	return m
}

// TestCredPromptWrapsAtNarrowWidth covers issue #124: the overlay's guidance
// was emitted as unwrapped single lines, so at 80 columns the explanatory
// sentence clipped mid-sentence ("...nothing else responds until i") while
// the overlay owned every keystroke.
func TestCredPromptWrapsAtNarrowWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{minTermWidth, 80, 140} {
		m := openCredOverlay(t, w, 24)
		lines := m.viewCredPrompt()
		for _, line := range lines {
			if got := ansi.StringWidth(line); got > w {
				t.Errorf("%d columns: overlay line is %d columns wide: %q", w, got, line)
			}
		}
		// Joining with spaces reconstructs the prose across wrapped lines;
		// every word of the guidance must still be present, not clipped.
		flat := strings.Join(func() []string {
			out := make([]string, 0, len(lines))
			for _, line := range lines {
				out = append(out, strings.TrimSpace(ansi.Strip(line)))
			}
			return out
		}(), " ")
		for _, want := range []string{
			"nothing else responds until it is answered",
			"continue", "cancel this load", "quit",
		} {
			if !strings.Contains(flat, want) {
				t.Errorf("%d columns: overlay is missing %q:\n%s", w, want, flat)
			}
		}
	}

	// At 80 columns the prose no longer fits on one line, so it must wrap
	// rather than clip.
	m := openCredOverlay(t, 80, 24)
	var prose int
	for _, line := range m.viewCredPrompt() {
		if s := strings.TrimSpace(ansi.Strip(line)); strings.Contains(s, "background load") ||
			strings.Contains(s, "nothing else responds") ||
			strings.Contains(s, "is answered") {
			prose++
		}
	}
	if prose < 2 {
		t.Errorf("at 80 columns the explanatory prose should wrap across at least 2 lines, got %d", prose)
	}

	// At the minimum width even the key hints do not fit inline, so each
	// action gets its own line instead of being clipped.
	m = openCredOverlay(t, minTermWidth, 24)
	for _, line := range m.viewCredPrompt() {
		if s := ansi.Strip(line); strings.Contains(s, "enter") && strings.Contains(s, "ctrl+c") {
			t.Errorf("at %d columns the key hints should stack, not share one line: %q", minTermWidth, s)
		}
	}

	// At a wide viewport the compact single-line layout is kept.
	m = openCredOverlay(t, 140, 24)
	var proseSingle, keysSingle bool
	for _, line := range m.viewCredPrompt() {
		if s := ansi.Strip(line); strings.Contains(s, "nothing else responds until it is answered") {
			proseSingle = true
		}
		if s := ansi.Strip(line); strings.Contains(s, "enter") && strings.Contains(s, "ctrl+c") {
			keysSingle = true
		}
	}
	if !proseSingle {
		t.Error("at 140 columns the explanatory prose should stay on one line")
	}
	if !keysSingle {
		t.Error("at 140 columns the key hints should stay on one line")
	}
}

// TestDiagnosisCredentialRequestOpensPrompt covers diagnosing a context whose
// password source is prompt: the walk resolves the credential itself, outside
// any inventory load, and must still be allowed to ask rather than fail
// "Credential available" with a deferred prompt.
func TestDiagnosisCredentialRequestOpensPrompt(t *testing.T) {
	t.Parallel()
	b := &fakeBackend{contexts: []*config.Context{{Name: "lab"}}}
	m := New(context.Background(), b, Options{Credentials: NewPromptCoordinator()})
	m.width, m.height = 120, 30
	st := m.byName["lab"]
	if m.diagnoseContext(st) == nil {
		t.Fatal("expected the diagnosis to start")
	}

	request := credRequest{label: "lab", resp: make(chan credResult, 1)}
	m.Update(credRequestMsg{req: request})
	if m.credPrompt == nil {
		t.Fatal("diagnosis credential request did not open the credential overlay")
	}
	select {
	case res := <-request.resp:
		t.Fatalf("diagnosis credential request answered without asking: %v", res.err)
	default:
	}
	m.resolveCredPrompt(credResult{err: errPromptCanceled})
}
