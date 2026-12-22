package tests

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/vmware/govmomi"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/contextops"
	"github.com/easonliuuuuu/vsfleet/internal/session"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// A login still on its way when its context is forgotten, or the manager
// closed, lands on a session nothing tracks any more. It must be logged out,
// not left open on the vCenter until its idle timeout.
func TestLoginInFlightWhenSessionIsDiscardedIsLoggedOut(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		discard func(context.Context, *session.Manager, *config.Context) error
	}{
		{"forget", func(ctx context.Context, m *session.Manager, cc *config.Context) error { return m.Forget(ctx, cc.Name) }},
		{"close", func(ctx context.Context, m *session.Manager, _ *config.Context) error { return m.Close(ctx) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			vc := startVCenter(t, nil)
			proxy := startHTTPProxy(t, "", nil)
			cfg := newCfg(t)
			resolver := staticResolver()
			ctx := context.Background()
			res, err := contextops.Save(ctx, cfg, resolver, vsphere.ConnectOptions{}, contextops.Input{
				Name: "prod", Endpoint: vc.URL, Username: "operator@vsphere.local",
				TLS:      config.TLSConfig{Mode: config.TLSThumbprint, Thumbprint: vc.Thumbprint},
				Password: testPassword, HavePassword: true,
			}, true)
			if err != nil {
				t.Fatalf("save the context: %v", err)
			}
			cc := *res.Context
			cc.Transport = config.TransportConfig{Type: "http", Address: proxy.Address()}
			cc.Normalize()

			control, err := govmomi.NewClient(ctx, mustURL(t, vc.URL), true)
			if err != nil {
				t.Fatal(err)
			}
			if err := control.Login(ctx, url.UserPassword("user", "pass")); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = control.Logout(context.Background()) })
			before := openSessions(t, ctx, control)

			mgr := session.New(resolver)
			release := proxy.Hold()
			t.Cleanup(release)
			done := make(chan error, 1)
			go func() {
				_, err := mgr.Connect(ctx, &cc)
				done <- err
			}()
			waitFor(t, "the login to reach the proxy", func() bool { return len(proxy.Requests()) > 0 })
			if err := tc.discard(ctx, mgr, &cc); err != nil {
				t.Fatalf("discard the session: %v", err)
			}
			release()
			if err := <-done; err == nil {
				t.Error("Connect succeeded on a session that was discarded while it logged in")
			}
			waitFor(t, "the late login to be logged out", func() bool { return openSessions(t, ctx, control) == before })
			if st, ok := mgr.Status(cc.Name); ok && st.State == session.Connected {
				t.Errorf("discarded context reports %s", st.State)
			}
		})
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
