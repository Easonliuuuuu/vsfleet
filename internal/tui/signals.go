package tui

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// handoffGrace is how long after a handoff ends an interrupt still counts as
// meant for it. Ctrl-C reaches the child and this process at the same moment,
// but on a busy machine the child can be gone before the signal is read here.
const handoffGrace = time.Second

// handoffGuard knows whether another program has the terminal, or had it a
// moment ago.
type handoffGuard struct {
	mu     sync.Mutex
	active bool
	ended  time.Time
}

func (g *handoffGuard) begin() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active = true
}

func (g *handoffGuard) end(now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active, g.ended = false, now
}

func (g *handoffGuard) owns(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.active || now.Sub(g.ended) < handoffGrace
}

// message is what a signal means to the interface, or nil when it belonged to
// the program that had the terminal.
func (g *handoffGuard) message(sig os.Signal, now time.Time) tea.Msg {
	if g.owns(now) {
		return nil
	}
	if sig == os.Interrupt {
		return tea.InterruptMsg{}
	}
	return tea.QuitMsg{}
}

// handleSignals stands in for Bubble Tea's own handler, which stops ignoring
// Ctrl-C the moment a handoff ends and so could take one meant for ssh as a
// request to quit. While the interface has the terminal, Ctrl-C is a key and
// never arrives here. The returned function stops it.
func (g *handoffGuard) handleSignals(send func(tea.Msg)) func() {
	sigs, done := make(chan os.Signal, 1), make(chan struct{})
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		for {
			select {
			case <-done:
				return
			case sig := <-sigs:
				if msg := g.message(sig, time.Now()); msg != nil {
					send(msg)
				}
			}
		}
	}()
	return func() {
		signal.Stop(sigs)
		close(done)
	}
}
