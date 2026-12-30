package remote

import (
	"context"
	"crypto/ed25519"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/relay"
	"github.com/monkeyWie/qent/punch"
)

func TestDirectQUICOverSignal(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	token := strings.Repeat("r", 32)
	room := relay.New(token)
	defer room.Close()
	srv := httptest.NewServer(room)
	defer srv.Close()
	stun, err := punch.ListenSTUN("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer stun.Close()
	policy := connectivity.Policy{SelfSTUN: []string{"stun:" + stun.Addr().String()}}
	host, device := relay.ID(), relay.ID()
	pair := Pairing{Host: host, Relay: "ws" + strings.TrimPrefix(srv.URL, "http"), RelayToken: token, Key: strings.Repeat("ab", 32)}
	status := NewHostStatus(pair.Relay)
	fake := &testProvider{log: provider.NewEventLog()}
	dispatcher := &control.Dispatcher{Providers: map[string]provider.Provider{"test": fake}, Network: status.Snapshot}
	opts := Options{
		ICEServers:         policy.Servers(),
		DisableTCP:         true,
		DisableWebRTC:      true,
		DisablePortMapping: true,
	}
	go RunHostObserved(ctx, pair, opts, dispatcher, status)
	waitFor(t, func() bool { return status.Snapshot().State == "connected" })
	client, err := ConnectRoutes(ctx, pair, opts, device, relay.Routes{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	waitFor(t, func() bool { return client.Path() == "P2P · QUIC" })
	var sessions provider.SessionPage
	if err := client.Call(ctx, control.Request{Method: "sessions", Provider: "test"}, &sessions); err != nil || len(sessions.Sessions) != 1 {
		t.Fatal(err)
	}
	if err := client.Call(ctx, control.Request{Method: "send", Provider: "test", Session: "original-thread", Text: "continue"}, nil); err != nil || fake.sends.Load() != 1 {
		t.Fatal(fake.sends.Load(), err)
	}
	metrics := client.Metrics()
	var found bool
	for _, r := range metrics["routes"].([]map[string]any) {
		if r["path"] == "P2P · QUIC" && r["state"] == "active" && r["localAddress"] != "" && r["peerAddress"] != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing active P2P · QUIC route diagnostics: %v", metrics["routes"])
	}
}

func TestDirectQUICOverNodeSurvivesRelayDrop(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	room := relay.New(relay.ID())
	defer room.Close()
	_, signer, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	node, err := room.ListenNative("127.0.0.1:0", "", signer)
	if err != nil {
		t.Fatal(err)
	}
	defer node.Close()
	ns, host, device := relay.ID(), relay.ID(), relay.ID()
	hostNode := room.Enroll(ns, host, host, "host", "127.0.0.1", signer)[0]
	clientNode := room.Enroll(ns, host, device, "client", "127.0.0.1", signer)[0]
	pair := Pairing{Host: host, Key: strings.Repeat("ab", 32)}
	status := NewHostStatus("test")
	fake := &testProvider{log: provider.NewEventLog()}
	dispatcher := &control.Dispatcher{Providers: map[string]provider.Provider{"test": fake}, Network: status.Snapshot}
	stun, err := punch.ListenSTUN("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer stun.Close()
	policy := connectivity.Policy{SelfSTUN: []string{"stun:" + stun.Addr().String()}}
	opts := Options{
		ICEServers:         policy.Servers(),
		DisableTCP:         true,
		DisableWebRTC:      true,
		DisablePortMapping: true,
		ResolveKey:         func(id string) (string, bool) { return pair.Key, id == device },
	}
	go RegisterPaired(ctx, hostNode, host, opts, dispatcher, status)
	opts.directOnly = true
	client, err := connectPaired(ctx, pair, opts, device, clientNode.Endpoint, "", clientNode)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if client.Path() != "P2P · QUIC" {
		t.Fatalf("got path %q, want P2P · QUIC", client.Path())
	}
	// Closing the relay node must not disrupt an established direct QUIC tunnel.
	node.Close()
	room.Close()
	time.Sleep(100 * time.Millisecond)
	var sessions provider.SessionPage
	if err := client.Call(ctx, control.Request{Method: "sessions", Provider: "test"}, &sessions); err != nil || len(sessions.Sessions) != 1 {
		t.Fatalf("direct QUIC did not survive relay drop: %v", err)
	}
}

// Use real loopback relay listeners. The first cached enrollment is valid,
// but its node is no longer reachable when the controller reconnects.
func TestRelayConnectionUsesAvailableAlternate(t *testing.T) {
	ctx, cancel := context.WithTimeout(connectivity.IndependentOnly(t.Context()), 12*time.Second)
	defer cancel()
	ns, host, device := relay.ID(), relay.ID(), relay.ID()
	pair := Pairing{Host: host, Key: strings.Repeat("ab", 32)}
	status := NewHostStatus("test")
	opts := Options{RelayOnly: true, DisableQUIC: true, ResolveKey: func(id string) (string, bool) { return pair.Key, id == device }}
	dispatcher := &control.Dispatcher{Network: status.Snapshot}
	start := func() (*relay.Enrollment, *relay.Enrollment, func()) {
		t.Helper()
		room := relay.New(relay.ID())
		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		node, err := room.ListenNative("127.0.0.1:0", "", key)
		if err != nil {
			t.Fatal(err)
		}
		owner := room.Enroll(ns, host, host, "host", "127.0.0.1", key)[0]
		peer := room.Enroll(ns, host, device, "client", "127.0.0.1", key)[0]
		return owner, peer, func() { node.Close(); room.Close() }
	}
	_, first, stopFirst := start()
	owner, second, stopSecond := start()
	defer stopSecond()
	stopFirst()
	go RegisterPaired(ctx, owner, host, opts, dispatcher, status)
	waitFor(t, func() bool { return status.IsRegistered(owner) })
	c, err := ConnectRoutes(ctx, pair, opts, device, relay.Routes{Node: first, Alternates: []*relay.Enrollment{second}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Path() != "Relay · TCP" {
		t.Fatalf("unexpected path %q", c.Path())
	}
	if err := c.Call(ctx, control.Request{Method: "network", Fresh: true}, nil); err != nil {
		t.Fatal(err)
	}
}
