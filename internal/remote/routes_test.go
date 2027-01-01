package remote

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/relay"
	"github.com/monkeyWie/qent/packet"
)

type pendingSendProvider struct {
	*testProvider
	entered chan struct{}
	release chan struct{}
}

func (p *pendingSendProvider) Send(ctx context.Context, id, text string) error {
	p.sends.Add(1)
	close(p.entered)
	select {
	case <-p.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestFirstUsableRouteDrainsPendingWriteOnUpgrade(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	room := relay.New(strings.Repeat("r", 32))
	srv := httptest.NewServer(room)
	defer srv.Close()
	defer room.Close()
	host, device := relay.ID(), relay.ID()
	p := Pairing{Host: host, Relay: "ws" + strings.TrimPrefix(srv.URL, "http"), RelayToken: strings.Repeat("r", 32), Key: strings.Repeat("ab", 32)}
	fake := &pendingSendProvider{testProvider: &testProvider{log: provider.NewEventLog()}, entered: make(chan struct{}), release: make(chan struct{})}
	d := &control.Dispatcher{Providers: map[string]provider.Provider{"test": fake}}
	status := NewHostStatus(p.Relay)
	opts := Options{DisableTCP: true, DisableWebRTC: true, DisableQUIC: true}
	go RunHostObserved(ctx, p, opts, d, status)
	waitFor(t, func() bool { return status.Snapshot().State == "connected" })
	key := packet.Key([]byte("isolated"), "host")
	hold := make(chan struct{})
	listener, err := packet.Listen(ctx, "127.0.0.1:0", key, func(life context.Context, l *packet.Link) {
		select {
		case <-hold:
		case <-life.Done():
			return
		}
		o := opts
		o.ResolveKey = func(id string) (string, bool) { return p.Key, id == device }
		ServePaired(life, l, host, nil, o, d, status)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	direct := []packet.Endpoint{{Address: net.JoinHostPort("127.0.0.1", port), Pin: packet.Pin(key)}}
	c, err := ConnectRoutes(ctx, p, opts, device, relay.Routes{}, direct)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Path() != "Relay · WebSocket" {
		t.Fatal("first usable path", c.Path())
	}
	metrics := c.Metrics()
	paths := metrics["paths"].(map[string]any)
	if paths["P2P · TCP"] != "connecting" || paths["Relay · WebSocket"] != "active" || metrics["signal"] != "connected" {
		t.Fatal("initial race", metrics)
	}
	// The socket is established while the host deliberately holds the handshake.
	// Its addresses should be available even though only the relay is verified.
	waitFor(t, func() bool {
		for _, r := range c.Metrics()["routes"].([]map[string]any) {
			if r["path"] != "P2P · TCP" || r["state"] != "connecting" || r["via"] != "direct" {
				continue
			}
			local, peer := "", ""
			candidates, _ := r["candidateAddresses"].([]map[string]any)
			for _, addr := range candidates {
				switch addr["side"] {
				case "local":
					local, _ = addr["address"].(string)
				case "peer":
					peer, _ = addr["address"].(string)
				}
			}
			if local != "" && peer == direct[0].Address {
				return true
			}
		}
		return false
	})
	result := make(chan error, 1)
	go func() {
		result <- c.Call(ctx, control.Request{ID: "pending-command", Method: "send", Session: "original-thread", Provider: "test", Text: "continue"}, nil)
	}()
	select {
	case <-fake.entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(hold)
	waitFor(t, func() bool {
		return c.Path() == "P2P · TCP" && c.Metrics()["paths"].(map[string]any)["Relay · WebSocket"] == "stopped"
	})
	paths = c.Metrics()["paths"].(map[string]any)
	if paths["P2P · TCP"] != "active" || paths["Relay · WebSocket"] != "stopped" {
		t.Fatal("upgraded routes", paths)
	}
	for _, r := range c.Metrics()["routes"].([]map[string]any) {
		if r["state"] == "active" || r["state"] == "standby" {
			if r["endpoint"] == "" || r["latencyMs"] == nil {
				t.Fatal("missing verified route measurements", r)
			}
		}
	}
	if err := c.Call(ctx, control.Request{Method: "providers"}, nil); err != nil {
		t.Fatal(err)
	}
	close(fake.release)
	if err := <-result; err != nil || fake.sends.Load() != 1 {
		t.Fatalf("in-flight write after switch: %v, executions %d", err, fake.sends.Load())
	}
}

func TestConnectRoutesSkipsServiceWhenCachedDirectSucceeds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var serviceDials atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serviceDials.Add(1)
		http.Error(w, "service should not be dialed", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	host, device := relay.ID(), relay.ID()
	p := Pairing{Host: host, Relay: "ws" + strings.TrimPrefix(srv.URL, "http"), RelayToken: strings.Repeat("r", 32), Key: strings.Repeat("ab", 32)}
	fake := &testProvider{log: provider.NewEventLog()}
	d := &control.Dispatcher{Providers: map[string]provider.Provider{"test": fake}}
	status := NewHostStatus(p.Relay)
	opts := Options{DisableTCP: true, DisableWebRTC: true, DisableQUIC: true}
	key := packet.Key([]byte("cached-direct"), "host")
	listener, err := packet.Listen(ctx, "127.0.0.1:0", key, func(life context.Context, l *packet.Link) {
		o := opts
		o.ResolveKey = func(id string) (string, bool) { return p.Key, id == device }
		ServePaired(life, l, host, nil, o, d, status)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	direct := []packet.Endpoint{{Address: net.JoinHostPort("127.0.0.1", port), Pin: packet.Pin(key)}}
	// Hold both fallback timers until LAN selection cancels the race. Real TLS
	// handshakes can take longer than the node head start under load.
	canceled := make(chan time.Duration, 2)
	waitDelay := func(race context.Context, _ time.Time, delay time.Duration) bool {
		select {
		case <-race.Done():
			canceled <- delay
		case <-ctx.Done():
		}
		return false
	}
	cached := relay.Routes{Node: &relay.Enrollment{Host: host, Device: device, Role: "client", Endpoint: packet.Endpoint{Pin: packet.Pin(key), TCPAddress: direct[0].Address}}}
	c, err := connectRoutes(ctx, p, opts, device, cached, direct, waitDelay)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Path() != "P2P · TCP" {
		t.Fatalf("got path %q, want P2P · TCP", c.Path())
	}
	var gotDelays []time.Duration
	for range 2 {
		select {
		case delay := <-canceled:
			gotDelays = append(gotDelays, delay)
		case <-ctx.Done():
			t.Fatal("LAN selection did not cancel staggered dials")
		}
	}
	slices.Sort(gotDelays)
	if !slices.Equal(gotDelays, []time.Duration{100 * time.Millisecond, 800 * time.Millisecond}) {
		t.Fatalf("unexpected stagger delays: %v", gotDelays)
	}
	if routes := c.Metrics()["routes"].([]map[string]any); len(routes) != 1 || routes[0]["via"] != "direct" {
		t.Fatalf("extra dials after LAN selection: %v", routes)
	}
	if got := serviceDials.Load(); got != 0 {
		t.Fatalf("expected 0 service dials when cached direct won, got %d", got)
	}
	if sig := c.Metrics()["signal"]; sig != "" {
		t.Fatalf("skipped service candidate should not report signal state, got %q", sig)
	}
}

func TestDetachServiceSignalMarksStoppedWithoutLostWarning(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	room := relay.New(strings.Repeat("r", 32))
	srv := httptest.NewServer(room)
	defer srv.Close()
	defer room.Close()
	host, device := relay.ID(), relay.ID()
	p := Pairing{Host: host, Relay: "ws" + strings.TrimPrefix(srv.URL, "http"), RelayToken: strings.Repeat("r", 32), Key: strings.Repeat("ab", 32)}
	fake := &testProvider{log: provider.NewEventLog()}
	d := &control.Dispatcher{Providers: map[string]provider.Provider{"test": fake}}
	status := NewHostStatus(p.Relay)
	opts := Options{DisableTCP: true, DisableWebRTC: true, DisableQUIC: true}
	go RunHostObserved(ctx, p, opts, d, status)
	waitFor(t, func() bool { return status.Snapshot().State == "connected" })
	key := packet.Key([]byte("detach-direct"), "host")
	listener, err := packet.Listen(ctx, "127.0.0.1:0", key, func(life context.Context, l *packet.Link) {
		o := opts
		o.ResolveKey = func(id string) (string, bool) { return p.Key, id == device }
		ServePaired(life, l, host, nil, o, d, status)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	direct := []packet.Endpoint{{Address: net.JoinHostPort("127.0.0.1", port), Pin: packet.Pin(key)}}
	c, err := ConnectRoutes(ctx, p, opts, device, relay.Routes{}, direct)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// Exercise detachServiceSignal on a direct wire connected via signal group.
	g := &signalGroup{life: ctx}
	clientOpts := opts
	clientOpts.RelayOnly = true
	sigClient, err := g.connect(ctx, p, clientOpts)
	if err != nil {
		t.Fatal(err)
	}
	defer sigClient.Close()
	g.release("*")
	// Mark direct path active so detachServiceSignal takes effect and closes group ws cleanly.
	sigClient.wire.mu.Lock()
	sigClient.wire.direct = true
	sigClient.wire.mu.Unlock()
	sigClient.detachServiceSignal()
	if !sigClient.wire.signalDetached.Load() {
		t.Fatal("detachServiceSignal did not set signalDetached")
	}
	if sigClient.wire.opts.group.readCtx.Err() == nil {
		t.Fatal("detachServiceSignal did not stop signal group heartbeat context")
	}
}
