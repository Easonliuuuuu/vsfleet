package tui

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Ctrl-C on an ssh session must not close vsfleet, including when ssh is gone
// before vsfleet reads the signal.
func TestInterruptDuringHandoffDoesNotQuit(t *testing.T) {
	t.Parallel()
	now := time.Now()
	running := &handoffGuard{}
	running.begin()
	ended := &handoffGuard{}
	ended.begin()
	ended.end(now)
	for _, tc := range []struct {
		name  string
		guard *handoffGuard
		sig   os.Signal
		at    time.Time
		want  tea.Msg
	}{
		{"no handoff", &handoffGuard{}, os.Interrupt, now, tea.InterruptMsg{}},
		{"ssh running", running, os.Interrupt, now, nil},
		{"ssh just gone", ended, os.Interrupt, now.Add(50 * time.Millisecond), nil},
		{"long after ssh", ended, os.Interrupt, now.Add(time.Minute), tea.InterruptMsg{}},
		{"terminate", ended, syscall.SIGTERM, now.Add(time.Minute), tea.QuitMsg{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.guard.message(tc.sig, tc.at); got != tc.want {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestSSHHandoffHoldsTheGuard(t *testing.T) {
	t.Parallel()
	guard := &handoffGuard{}
	cmd := &sshExecCommand{cmd: exec.Command(os.Args[0], "-test.run=^$"), guard: guard}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if guard.active || !guard.owns(time.Now()) {
		t.Fatalf("a finished handoff left %+v", guard)
	}
}
