package servercmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/monkeyWie/goswarm/internal/device"
	"github.com/monkeyWie/goswarm/internal/deviceservice"
	"github.com/monkeyWie/goswarm/internal/relay"
	"github.com/monkeyWie/qent/packet"
)

// Default to an isolated Go control and standalone Go data plane. The same wire
// checks can target a locally configured Worker and external Go node.
func TestExternalNativeRelay(t *testing.T) {
	var standalone *Runtime
	origin := os.Getenv("GOSWARM_TEST_EXTERNAL_CONTROL")
	if origin == "" {
		node := readTestConfig(t, `{"control":{"enable":false,"listen":"127.0.0.1:0"},"stun":{"listen":"127.0.0.1:0"},"relay":{"native":{"listen":"127.0.0.1:0"}}}`)
		rt, err := Start(node)
		if err != nil {
			t.Fatal(err)
		}
		defer rt.Close()
		standalone = rt
		credential, err := deviceservice.ReadRelayCredential(node.State)
		if err != nil {
			t.Fatal(err)
		}
		control := readTestConfig(t, `{"relay":{"enable":false},"control":{"listen":"127.0.0.1:0","externalRelays":[{"addresses":["`+rt.native.Addr().String()+`"],"credential":"`+credential+`"}],"stunServers":["udp:udp.example:3478","tcp:tcp.example:3478"]},"stun":{"listen":"127.0.0.1:0"}}`)
		ctrl, err := Start(control)
		if err != nil {
			t.Fatal(err)
		}
		defer ctrl.Close()
		origin = "http://" + ctrl.HTTPAddr.String()
		policy, err := device.Network(t.Context(), origin)
		if err != nil {
			t.Fatal(err)
		}
		if len(policy.SelfSTUN) != 2 || !slices.Contains(policy.SelfSTUN, "stun:udp.example:3478") ||
			len(policy.TCPSTUN) != 2 || !slices.Contains(policy.TCPSTUN, "tcp.example:3478") {
			t.Fatal("missing local or external discovery endpoints", policy.SelfSTUN, policy.TCPSTUN)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	register := func(isHost bool) device.Identity {
		i, err := device.NewIdentity("external-relay-fixture")
		if err != nil {
			t.Fatal(err)
		}
		i, err = device.Register(ctx, origin, i, isHost)
		if err != nil {
			t.Fatal(err)
		}
		return i
	}
	host, client := register(true), register(false)
	id := relay.ID()
	post := func(path, token string, data any) {
		t.Helper()
		if err := device.Post(ctx, origin, token, path, data, nil); err != nil {
			t.Fatal(err)
		}
	}
	post("/p2p/v1/pairings/request", client.Token, map[string]any{"host": host.ID, "id": id, "envelope": "fixture"})
	post("/p2p/v1/pairings/respond", host.Token, map[string]any{"id": id, "allow": true, "reply": "fixture"})

	enroll := func(identity device.Identity) *relay.Enrollment {
		t.Helper()
		var routes relay.Routes
		err := device.Post(ctx, origin, identity.Token, "/p2p/v1/routes", map[string]string{"host": host.ID}, &routes)
		if err != nil || routes.Node == nil {
			t.Fatal("missing enrollment", err)
		}
		return routes.Node
	}
	h, c := enroll(host), enroll(client)
	if h.Endpoint != c.Endpoint || h.Key == c.Key {
		t.Fatal("role credentials not isolated")
	}
	dial := func(network string) *packet.Link {
		l, err := packet.Dial(ctx, c.Endpoint, network)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		return l
	}
	registration := dial("QUIC")
	if err := h.Open(ctx, registration, "register", relay.Invitation{Host: host.ID, Device: host.ID, Peer: relay.ID()}); err != nil {
		t.Fatal(err)
	}
	invite := relay.Invitation{Host: host.ID, Device: client.ID, Peer: relay.ID()}
	if standalone != nil {
		for _, invalid := range []string{"pin", "membership"} {
			t.Run("reject wrong WebSocket "+invalid, func(t *testing.T) {
				bad := *c
				if invalid == "pin" {
					bad.Pin = packet.Pin(packet.Key([]byte("different fixture node"), "relay"))
				} else {
					bad.Key = h.Key
				}
				check, stop := context.WithTimeout(t.Context(), 3*time.Second)
				defer stop()
				link, err := packet.DialWebSocket(check, "ws://"+standalone.HTTPAddr.String()+"/p2p/v1/node")
				if err != nil {
					t.Fatal(err)
				}
				defer link.Close()
				if err := bad.Open(check, link, "connect", invite); err == nil || check.Err() != nil {
					t.Fatal("expected the node identity or membership check to reject the connection promptly", err)
				}
			})
		}
	}
	if err := c.Open(ctx, dial("TCP"), "accept", invite); err == nil {
		t.Fatal("controller credential admitted as host")
	}
	controller := dial("TCP")
	connected := make(chan error, 1)
	go func() { connected <- c.Open(ctx, controller, "connect", invite) }()
	raw, err := registration.Setup(ctx)
	var got relay.Invitation
	if err != nil || json.Unmarshal(raw, &got) != nil || got != invite {
		t.Fatal("missing invitation", err)
	}
	accept := dial("QUIC")
	if err := h.Open(ctx, accept, "accept", got); err != nil {
		t.Fatal(err)
	}
	if err := <-connected; err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]*packet.Link{{accept, controller}, {controller, accept}} {
		if err := pair[0].Send(ctx, 0, []byte("opaque fixture record")); err != nil {
			t.Fatal(err)
		}
		raw, err := pair[1].Setup(ctx)
		if err != nil || string(raw) != "opaque fixture record" {
			t.Fatal("mixed transport forwarding", err)
		}
	}
	if standalone != nil {
		standalone.directory.SetRevokedRelayDevices([]string{client.ID})
		check, stop := context.WithTimeout(ctx, time.Second)
		defer stop()
		if _, err := controller.Setup(check); err == nil || check.Err() != nil {
			t.Fatal("node did not close revoked controller")
		}
		if err := c.Open(check, dial("TCP"), "connect", invite); err == nil {
			t.Fatal("node accepted revoked membership")
		}
		if err := registration.Send(ctx, 0, []byte("ping")); err != nil {
			t.Fatal(err)
		}
		raw, err := registration.Setup(ctx)
		if err != nil || string(raw) != "pong" {
			t.Fatal("controller revocation closed shared host registration", err)
		}
	}
	post("/p2p/v1/pairings/revoke", host.Token, map[string]string{"client": client.ID})
	if err := device.Post(ctx, origin, client.Token, "/p2p/v1/routes", map[string]string{"host": host.ID}, nil); err == nil {
		t.Fatal("enrolled a revoked device")
	}
}

// Test the public URL exactly as a controller receives it, including the
// reverse proxy's path rewrite to the fixed Go node listener.
func TestCustomWebSocketRelayPath(t *testing.T) {
	node := readTestConfig(t, `{"control":{"enable":false,"listen":"127.0.0.1:0"},"stun":{"enable":false},"relay":{"enable":true,"native":{"enable":false}}}`)
	rt, err := Start(node)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	credential, err := deviceservice.ReadRelayCredential(node.State)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	proxy := httptest.NewTLSServer(mux)
	defer proxy.Close()

	target := &url.URL{Scheme: "http", Host: rt.HTTPAddr.String()}
	forward := httputil.NewSingleHostReverseProxy(target)
	mux.HandleFunc("/edge/KR", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/p2p/v1/node"
		forward.ServeHTTP(w, r)
	})
	public := "wss" + strings.TrimPrefix(proxy.URL, "https") + "/edge/KR"
	nodes, err := relay.ResolveNodes([]relay.NodeConfig{{Credential: credential, Addresses: []string{public}}})
	if err != nil {
		t.Fatal(err)
	}
	control := relay.New("standalone-test-control")
	control.ExternalRelays = nodes
	host := relay.ID()
	enrollment := control.Enroll(relay.ID(), host, host, "host", "", nil)[0]
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, enrollment.WSS, &websocket.DialOptions{HTTPClient: proxy.Client(), Subprotocols: []string{packet.NodeProtocol}})
	if err != nil {
		t.Fatal(err)
	}
	link := packet.WebSocketLink(ws)
	defer link.Close()
	if err := enrollment.Open(ctx, link, "register", relay.Invitation{Host: host, Device: host, Peer: relay.ID()}); err != nil {
		t.Fatal(err)
	}
}
