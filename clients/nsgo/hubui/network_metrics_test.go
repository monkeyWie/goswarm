package hubui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestConnectionPanelLight(t *testing.T) { testConnectionPanel(t, false) }
func TestConnectionPanelDark(t *testing.T)  { testConnectionPanel(t, true) }
func testConnectionPanel(t *testing.T, dark bool) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, newDemoAPI())
		s.applyColors()
		s.devices = []Object{{"id": "fixture", "name": "MacBook Pro", "connected": true, "path": "P2P · QUIC", "relayNodes": []Object{{"state": "assigned", "tcp": "203.0.113.8:26332", "wss": "relay.example.test:443"}}, "network": Object{
			"signal": "disconnected", "paths": Object{"P2P · QUIC": "active", "P2P · TCP": "unavailable", "P2P · WebRTC": "connecting", "Relay · WebSocket": "standby"}, "responseMs": 51, "connectedMs": 32000, "uploadBps": 4500, "downloadBps": 25100, "lastProgressMs": 1340, "pendingRequests": 1,
			"routes": []Object{
				{"path": "P2P · QUIC", "state": "active", "latencyMs": 19, "localAddress": "198.51.100.4:52138", "peerAddress": "203.0.113.27:45216", "localSTUN": "203.0.113.8:26331", "peerSTUN": "203.0.113.8:26331"},
				{"path": "P2P · TCP", "state": "unavailable", "via": "direct", "endpoint": "192.0.2.5:4242"},
				{"path": "P2P · WebRTC", "state": "connecting", "via": "service", "endpoint": "control.test", "candidateAddresses": []Object{
					{"side": "local", "address": "192.168.1.4:51001", "protocol": "UDP", "kind": "host"}}},
				{"path": "Relay · WebSocket", "via": "service", "endpoint": "hub.example.test:443", "state": "standby", "latencyMs": 48},
				{"path": "Relay · WSS", "state": "standby", "via": "node", "endpoint": "relay.example.test:443", "latencyMs": 34},
				{"path": "P2P · QUIC", "state": "standby", "latencyMs": 2, "via": "node", "endpoint": "signal.test:443"},
				{"path": "P2P · WebRTC", "state": "unavailable", "via": "node", "endpoint": "signal.test:443"}},
			"candidateAddresses": []Object{
				{"side": "local", "address": "198.51.100.4:52138", "protocol": "UDP", "kind": "srflx", "server": "203.0.113.8:26331"},
				{"side": "peer", "address": "203.0.113.27:45216", "protocol": "UDP", "kind": "srflx", "server": "203.0.113.8:26331"},
				{"side": "local", "address": "192.168.1.4:51000", "protocol": "UDP", "kind": "host"},
				{"side": "peer", "address": "[2001:db8::20]:51023", "protocol": "UDP", "kind": "host"}},
			"probeNodes": Object{"UDP · stun.example.test:3478": "success", "TCP4 · 203.0.113.8:26331": "warning", "TCP6 · 203.0.113.8:26331": "success", "UDP · 203.0.113.8:26331": "info"}}}}
		s.devicePresence = map[string]Object{"fixture": {"serviceState": "unreachable", "serviceCheckedAt": time.Now().UnixMilli()}}
		return s.connectionPanel(cx, "fixture", nil, false)
	}, nsgotest.Size(320, 640), nsgotest.Environment(core.Environment{Locale: "zh-CN", Dark: dark, OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	app.WaitFor("id:active-channel-metrics", time.Second)
	app.Find("text:P2P 直连 · UDP")
	app.Find("text:端到端加密")
	app.Find("id:connection-diagram")
	if app.Exists("id:connection-relay-icon") || app.Exists("id:connection-backup") || strings.Contains(app.Dump(), "加密中继") {
		t.Fatal("standby relay shown alongside direct route")
	}
	app.Find("text:19 ms")
	app.Find("text:4.5 KB/s")
	assertPrivatePanel(t, app)
	app.Screenshot(fmt.Sprintf("network-summary-%t", dark))
	identity := app.Find("id:connection-route").ID
	app.Post(func() {
		rows := objects(object(s.devices[0]["network"])["routes"])
		rows[0]["state"] = "unavailable"
		rows[3]["state"] = "active"
		s.changed()
	})
	app.WaitFor("text:48 ms", time.Second)
	if app.Find("id:connection-route").ID != identity || app.Find("id:connection-route").Text != "加密中继 · WebSocket" || app.Exists("id:connection-backup") || !app.Exists("id:connection-relay-icon") {
		t.Fatal("route change remounted status or selected the wrong path")
	}
	app.Post(func() {
		s.devices[0]["network"] = Object{"activePath": "unknown:private.example.test", "responseMs": 44}
		s.devices[0]["path"] = "unknown:private.example.test"
		s.changed()
	})
	app.WaitUntil(time.Second, func() bool { return app.Find("id:network-latencyMs").Text == "—" })
	if app.Exists("id:connection-route") || app.Exists("id:connection-backup") {
		t.Fatal("unverified route still visible")
	}
	assertPrivatePanel(t, app)
}

func assertPrivatePanel(t *testing.T, app *nsgotest.App) {
	t.Helper()
	tree := app.Dump()
	for _, raw := range []string{"copy-connection-log", "network-diagnostics", "network-details", "candidate-column", "STUN", "WebSocket failed", "QUIC", "goswarm.ai", "example.test", "203.0.113", "192.168.", "198.51.100", "2001:db8", "43.166.", "26331", "26332", "stun.cloudflare.com", "probe.example.com", "private-test-marker"} {
		if strings.Contains(tree, raw) {
			t.Fatalf("connection view exposed %q", raw)
		}
	}
}

func TestLocalHostPanelKeepsServicePrivate(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, newDemoAPI())
		s.host = Object{"serviceUrl": "https://private.example.test", "network": Object{"state": "error", "detail": "private-test-marker: WebSocket failed"}}
		return s.connectionPanel(cx, "", nil, false)
	}, nsgotest.Size(780, 480), nsgotest.Environment(core.Environment{Locale: "en", Idiom: core.IdiomDesktop, OS: core.OSMacOS}))
	app.WaitFor("text:Trying to reconnect…", time.Second)
	assertPrivatePanel(t, app)
	app.Post(func() {
		s.host["network"] = Object{"state": "connected", "peers": []Object{{"path": "P2P · QUIC", "ip": "203.0.113.3"}}}
		s.changed()
	})
	app.WaitFor("text:A device is connected to this computer.", time.Second)
	assertPrivatePanel(t, app)
	if app.Exists("id:relay-plans") || app.Exists("id:connection-retry") || app.Exists("id:connection-encryption") {
		t.Fatal("remote controls on local host")
	}
}

func TestPanelProtocolLabels(t *testing.T) {
	for path, expected := range map[string]string{
		"P2P · QUIC": "P2P · UDP", "P2P · TCP": "P2P · TCP", "P2P · WebRTC": "P2P · WebRTC",
		"Relay · WSS": "Encrypted relay · WSS", "Relay · QUIC": "Encrypted relay · UDP",
		"Relay · UDP": "Encrypted relay · UDP", "Relay · TCP": "Encrypted relay · TCP", "Relay · WebSocket": "Encrypted relay · WebSocket",
		"Relay · TCP @ private-test-marker": "", "P2P · private.example.test": "", "unknown": "",
	} {
		if got := routeLabel(locales.In("en"), path); got != expected {
			t.Errorf("route %q formatted as %q, expected %q", path, got, expected)
		}
	}
}
