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

	"github.com/coder/websocket"
	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/monkeyWie/goswarm/internal/control"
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
		m.serveAllowed(ctx, device.Identity{Service: server.URL, Token: "fixture"}, connectivity.Policy{Deployment: "saas"}, func(life context.Context, g *sync.WaitGroup, refresh <-chan struct{}) {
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

func TestDesktopSharesAccountWatchAndReconcilesOnInitialReady(t *testing.T) {
	var snapshots, watches atomic.Int32
	var disabled, allowRelay atomic.Bool
	watchReadyGate := make(chan struct{})
	push := make(chan string, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/account/device-snapshot":
			snapshots.Add(1)
			json.NewEncoder(w).Encode(map[string]any{
				"devices":      []any{},
				"linked":       true,
				"hostDisabled": disabled.Load(),
				"limits":       map[string]bool{"allowRelay": allowRelay.Load()},
			})
		case "/api/account/device-watch":
			watches.Add(1)
			ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"goswarm.p2p.v1"}})
			if err != nil {
				return
			}
			defer ws.CloseNow()
			select {
			case <-watchReadyGate:
			case <-r.Context().Done():
				return
			}
			_ = ws.Write(r.Context(), websocket.MessageText, []byte("ready"))
			for {
				select {
				case <-r.Context().Done():
					return
				case msg := <-push:
					if ws.Write(r.Context(), websocket.MessageText, []byte(msg)) != nil {
						return
					}
				}
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	id := device.Identity{ID: "0123456789abcdef0123456789abcdef", Service: server.URL, Token: "fixture"}
	m := &Manager{hostingWake: make(chan struct{}, 1)}
	m.state.Identity = id
	m.state.Policy = connectivity.Policy{Deployment: "saas"}
	routeEvents := make(chan bool, 8)
	refreshed := make(chan struct{}, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.serveAllowed(ctx, id, m.state.Policy, func(life context.Context, g *sync.WaitGroup, refresh <-chan struct{}) {
			routeEvents <- true
			g.Go(func() {
				defer func() { routeEvents <- false }()
				for {
					select {
					case <-life.Done():
						return
					case <-refresh:
						refreshed <- struct{}{}
					}
				}
			})
		})
	}()
	// Wait for initial allowed snapshot to open routes and dial the single watch socket.
	select {
	case opened := <-routeEvents:
		if !opened {
			t.Fatal("expected routes to open on initial allowed snapshot")
		}
	case <-ctx.Done():
		t.Fatal("routes did not open")
	}
	deadline := time.Now().Add(2 * time.Second)
	for watches.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("host did not open account watch")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Subscribe desktop UI BEFORE ready arrives: it must attach to the host-owned
	// watch instead of opening a second WebSocket.
	uiEvents := make(chan string, 8)
	uiCtx, stopUI := context.WithCancel(ctx)
	defer stopUI()
	uiDone := make(chan struct{})
	go func() {
		defer close(uiDone)
		obs := device.WithAccountChange(uiCtx, func(ev string) { uiEvents <- ev })
		_, _ = m.Local(obs, control.Request{Method: "host.account.watch"})
	}()
	time.Sleep(40 * time.Millisecond)
	if watches.Load() != 1 {
		t.Fatalf("desktop UI opened duplicate device-watch before ready: got %d", watches.Load())
	}
	// Simulate a remote disable arriving between the startup snapshot and watch
	// registration. Receiving initial "ready" MUST reconcile and close routes.
	disabled.Store(true)
	close(watchReadyGate)
	select {
	case ev := <-uiEvents:
		if ev != "ready" {
			t.Fatalf("got %q want ready", ev)
		}
	case <-ctx.Done():
		t.Fatal("UI did not receive shared ready")
	}
	select {
	case opened := <-routeEvents:
		if opened {
			t.Fatal("expected routes to close after remote disable caught on initial ready")
		}
	case <-ctx.Done():
		t.Fatal("host failed to close routes on initial ready reconciliation")
	}
	if watches.Load() != 1 {
		t.Fatalf("desktop opened duplicate device-watch sockets: got %d", watches.Load())
	}
	offlineEvent := "offline:fedcba9876543210fedcba9876543210"
	push <- offlineEvent
	select {
	case ev := <-uiEvents:
		if ev != offlineEvent {
			t.Fatalf("got %q want %q", ev, offlineEvent)
		}
	case <-ctx.Done():
		t.Fatal("UI did not receive forwarded offline event")
	}
	disabled.Store(false)
	push <- "changed"
	select {
	case opened := <-routeEvents:
		if !opened {
			t.Fatal("expected routes to reopen after changed event")
		}
	case <-ctx.Done():
		t.Fatal("changed event did not refresh hosting snapshot")
	}
	for _, allowed := range []bool{true, false} {
		allowRelay.Store(allowed)
		push <- "changed"
		select {
		case <-refreshed:
		case <-routeEvents:
			t.Fatal("relay policy change restarted direct listeners")
		case <-ctx.Done():
			t.Fatalf("no route refresh after allowRelay=%t", allowed)
		}
	}
	stopUI()
	<-uiDone
	cancel()
	<-done
}

func TestHostWatchReconnectUsesBackoffAndKeepsSingleDesktopWatch(t *testing.T) {
	prevInitial, prevMax := watchRetryInitial, watchRetryMax
	watchRetryInitial = 60 * time.Millisecond
	watchRetryMax = 300 * time.Millisecond
	t.Cleanup(func() {
		watchRetryInitial = prevInitial
		watchRetryMax = prevMax
	})
	var watches atomic.Int32
	var mu sync.Mutex
	var watchTimes []time.Time
	var dropTimes [2]time.Time
	dropFirst := make(chan struct{})
	thirdReady := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/account/device-snapshot":
			json.NewEncoder(w).Encode(map[string]any{"devices": []any{}, "linked": true})
		case "/api/account/device-watch":
			n := watches.Add(1)
			mu.Lock()
			watchTimes = append(watchTimes, time.Now())
			mu.Unlock()
			ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"goswarm.p2p.v1"}})
			if err != nil {
				return
			}
			defer ws.CloseNow()
			switch n {
			case 1:
				_ = ws.Write(r.Context(), websocket.MessageText, []byte("ready"))
				select {
				case <-dropFirst:
				case <-r.Context().Done():
				}
				mu.Lock()
				dropTimes[0] = time.Now()
				mu.Unlock()
			case 2:
				// Drop immediately before sending "ready" to trigger exponential backoff.
				mu.Lock()
				dropTimes[1] = time.Now()
				mu.Unlock()
				return
			default:
				_ = ws.Write(r.Context(), websocket.MessageText, []byte("ready"))
				select {
				case <-thirdReady:
				default:
					close(thirdReady)
				}
				<-r.Context().Done()
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	id := device.Identity{ID: "0123456789abcdef0123456789abcdef", Service: server.URL, Token: "fixture"}
	m := &Manager{hostingWake: make(chan struct{}, 1)}
	m.state.Identity = id
	m.state.Policy = connectivity.Policy{Deployment: "saas"}
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.serveAllowed(ctx, id, m.state.Policy, func(life context.Context, g *sync.WaitGroup, refresh <-chan struct{}) { g.Go(func() { <-life.Done() }) })
	}()
	// Wait until host opens watch #1 so Manager owns the watch lifecycle, then
	// run UI's fast retry loop continuously across disconnect and host backoff.
	deadline := time.Now().Add(2 * time.Second)
	for watches.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("host did not open initial watch")
		}
		time.Sleep(5 * time.Millisecond)
	}
	uiReady := make(chan struct{}, 8)
	uiCtx, stopUI := context.WithCancel(ctx)
	defer stopUI()
	uiDone := make(chan struct{})
	go func() {
		defer close(uiDone)
		for uiCtx.Err() == nil {
			obs := device.WithAccountChange(uiCtx, func(ev string) {
				if ev == "ready" {
					select {
					case uiReady <- struct{}{}:
					default:
					}
				}
			})
			_, _ = m.Local(obs, control.Request{Method: "host.account.watch"})
			if uiCtx.Err() != nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	select {
	case <-uiReady:
	case <-ctx.Done():
		t.Fatal("UI did not receive initial ready")
	}
	close(dropFirst)
	select {
	case <-thirdReady:
	case <-ctx.Done():
		t.Fatal("host did not reconnect after backoff")
	}
	select {
	case <-uiReady:
	case <-ctx.Done():
		t.Fatal("UI did not receive ready after host reconnected")
	}
	if got := watches.Load(); got != 3 {
		t.Fatalf("expected exactly 3 host watch connections (0 UI duplicates), got %d", got)
	}
	mu.Lock()
	gap12 := watchTimes[1].Sub(dropTimes[0])
	gap23 := watchTimes[2].Sub(dropTimes[1])
	mu.Unlock()
	if gap12 < 40*time.Millisecond || gap23 < 85*time.Millisecond || gap23 <= gap12 {
		t.Fatalf("watch reconnect did not back off exponentially: gap12=%v gap23=%v", gap12, gap23)
	}
	stopUI()
	<-uiDone
	cancel()
	<-done
}

func TestHostDirectoryOfflineRetryResetsOnSignalRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	wake := make(chan struct{}, 1)
	reset := make(chan struct{}, 1)
	var attempts atomic.Int32
	firstDone := make(chan struct{})
	secondDone := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		syncOnChange(ctx, wake, reset, func() time.Duration { return 15 * time.Minute }, func(context.Context) error {
			switch attempts.Add(1) {
			case 1:
				close(firstDone)
				return context.DeadlineExceeded
			case 2:
				close(secondDone)
				return nil
			}
			return nil
		})
	})
	wakeDirectory(wake)
	select {
	case <-firstDone:
	case <-ctx.Done():
		t.Fatal("first sync attempt did not run")
	}
	// Signal recovery immediately wakes the sleeping failure retry.
	start := time.Now()
	wakeDirectory(reset)
	select {
	case <-secondDone:
	case <-ctx.Done():
		t.Fatal("reset did not wake offline retry")
	}
	if elapsed := time.Since(start); elapsed > 400*time.Millisecond {
		t.Fatalf("reset took too long to wake backoff: %v", elapsed)
	}
	cancel()
	wg.Wait()
}
