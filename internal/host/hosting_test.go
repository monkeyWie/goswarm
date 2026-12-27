package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/monkeyWie/goswarm/internal/device"
)

func TestHostedListenersFollowRestrictions(t *testing.T) {
	var mode atomic.Int32
	mode.Store(1)
	checked := make(chan struct{}, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state := mode.Load()
		json.NewEncoder(w).Encode(map[string]any{"devices": []any{}, "linked": false, "hostRestricted": state == 1, "hostDisabled": state == 2})
		checked <- struct{}{}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	m := &Manager{hostingWake: make(chan struct{}, 1)}
	changes := make(chan bool, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.serveAllowed(ctx, device.Identity{Service: server.URL, Token: "fixture"}, connectivity.Policy{Deployment: "saas"}, func(life context.Context, g *sync.WaitGroup) {
			changes <- true
			g.Go(func() { <-life.Done(); changes <- false })
		})
	}()
	select {
	case <-checked:
	case <-ctx.Done():
		t.Fatal("missing startup check")
	}
	for _, v := range []int32{0, 2, 0} {
		mode.Store(v)
		wakeDirectory(m.hostingWake)
		select {
		case active := <-changes:
			if active != (v == 0) {
				t.Fatalf("state %d, listening %t", v, active)
			}
		case <-ctx.Done():
			t.Fatal("listener did not follow account state")
		}
	}
	cancel()
	<-done
}
