package tests

import (
	"context"
	"net/url"
	"sync"
	"testing"

	"github.com/vmware/govmomi"
	"github.com/vmware/govmomi/property"
	"github.com/vmware/govmomi/vim25/mo"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/contextops"
	"github.com/easonliuuuuu/vsfleet/internal/session"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// openSessions counts the sessions the vCenter holds, including the control
// connection's own.
func openSessions(t *testing.T, ctx context.Context, control *govmomi.Client) int {
	t.Helper()
	var sm mo.SessionManager
	if err := property.DefaultCollector(control.Client).RetrieveOne(ctx, *control.ServiceContent.SessionManager, []string{"sessionList"}, &sm); err != nil {
		t.Fatalf("read the session list: %v", err)
	}
	return len(sm.SessionList)
}

// The interface issues several live queries for one context at once, each
// through Manager.Connect. They must share one login: every extra login is a
// vCenter session nothing will ever log out of.
func TestConcurrentConnectsShareOneLogin(t *testing.T) {
	t.Parallel()
	vc := startVCenter(t, nil)
	cfg := newCfg(t)
	resolver := staticResolver()
	ctx := context.Background()
	in := contextops.Input{
		Name: "prod", Endpoint: vc.URL, Username: "operator@vsphere.local",
		TLS:      config.TLSConfig{Mode: config.TLSThumbprint, Thumbprint: vc.Thumbprint},
		Password: testPassword, HavePassword: true,
	}
	res, err := contextops.Save(ctx, cfg, resolver, vsphere.ConnectOptions{}, in, true)
	if err != nil {
		t.Fatalf("save the context: %v", err)
	}
	cc := res.Context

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
	const callers = 8
	clients := make([]*vsphere.Client, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := mgr.Connect(ctx, cc)
			if err != nil {
				t.Errorf("Connect: %v", err)
				return
			}
			clients[i] = s.Client()
		}()
	}
	wg.Wait()
	for i, c := range clients {
		if c != clients[0] {
			t.Errorf("caller %d got a different client than caller 0", i)
		}
	}
	if got := openSessions(t, ctx, control) - before; got != 1 {
		t.Errorf("sessions opened by %d concurrent connects = %d, want 1", callers, got)
	}
	if err := mgr.Logout(ctx, cc); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if got := openSessions(t, ctx, control) - before; got != 0 {
		t.Errorf("sessions left after logout = %d, want 0", got)
	}
}
