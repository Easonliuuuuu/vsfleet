package assessment

import (
	"context"
	"strings"
	"testing"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/session"
)

// A capture stopped by SIGTERM cancels its context mid-run. What it had
// collected and why the rest failed must still be recorded, and the run
// finished, instead of being left for the next Open to mark interrupted.
func TestCancelledCaptureFinishesTheRun(t *testing.T) {
	t.Parallel()
	store, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	collector := &Collector{Store: store, Manager: session.New(nil)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	run, err := collector.Capture(ctx, CaptureOptions{
		Contexts: []*config.Context{{Name: "lab", Endpoint: "127.0.0.1:1"}},
		Source:   "test",
		Progress: func(p ContextProgress) {
			if p.Status == "connecting" {
				cancel()
			}
		},
	})
	if err != nil {
		t.Fatalf("Capture() error = %v, want the run finished", err)
	}
	if run.Status == RunRunning {
		t.Fatalf("run status = %q, want it finished", run.Status)
	}
	contexts, err := store.ContextRuns(context.Background(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contexts) != 1 {
		t.Fatalf("context runs = %d, want 1", len(contexts))
	}
	got := contexts[0]
	if got.VMStatus != "failed" || got.Error == "" || strings.Contains(got.Error, "save capture") {
		t.Fatalf("context run status=%q error=%q, want failed with the capture's own error", got.VMStatus, got.Error)
	}
}
