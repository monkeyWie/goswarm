package hubui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHostingDirectoryAndLocalControl(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.accountOrigin = "https://goswarm.ai"
		s.accountStatus = Object{"linked": true, "plan": "free", "hostDisabled": false, "hostRestricted": true, "hostCount": 3, "limits": Object{"maxHostDevices": 3, "allowRelay": false}}
		s.accountDevices = []Object{{"id": "third", "host": "third-device", "name": "MacBook Pro", "service": s.accountOrigin}, {"id": "fourth", "name": "Windows Workstation with a long display name", "restricted": true}, {"id": "fifth", "name": "Mac Studio", "disabled": true}}
		s.savedDevices = []Object{{"id": "fourth", "autoReconnect": true}}
		s.mergeDevices()
		s.dialog.Set("devices")
		return s.workspaceView(cx)
	}, nsgotest.Size(960, 720), nsgotest.PendingAlerts(), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN", Dark: true}))
	app.WaitFor("id:allow-hosting", time.Second)
	app.Find("id:device-fourth >> text:受限")
	app.Find("id:device-fifth >> text:已关闭")
	if s.networkDevice("fourth") != nil || s.networkDevice("fifth") != nil || app.Exists("id:panel-device-code") || app.Exists("id:sidebar-show-qr") {
		t.Fatal("blocked computers are not connection targets")
	}
	app.Screenshot("hosting-restricted")
	app.Press("id:allow-hosting")
	app.WaitUntil(time.Second, func() bool { return len(app.Alerts()) == 1 })
	app.Answer(0)
	app.Press("id:device-third")
	app.WaitFor("id:stop-hosting", time.Second)
	app.Press("id:stop-hosting")
	app.WaitUntil(time.Second, func() bool { return len(app.Alerts()) == 1 })
	app.Answer(0)
	app.Post(func() { s.accountStatus["hostRestricted"] = false; s.accountStatus["hostDisabled"] = true; s.changed() })
	if !previewValue(app, func() bool { return s.relayPolicy("third") == "locked" && s.relayPolicy("fourth") == "" }) {
		t.Fatal("relay offer eligibility")
	}
}

func TestRelayEntitlementPanel(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, newDemoAPI())
		s.accountOrigin = "https://goswarm.ai"
		s.accountStatus = Object{"linked": true, "plan": "free", "limits": Object{"allowRelay": false}}
		s.accountDevices = []Object{{"id": "mac", "service": s.accountOrigin, "name": "MacBook Pro", "connected": true, "path": "P2P · QUIC"}}
		s.devices = s.accountDevices
		return s.connectionPanel(cx, "mac", nil, false)
	}, nsgotest.Size(340, 640), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	app.WaitFor("id:relay-plans", time.Second)
	if app.Exists("id:connection-relay-only") {
		t.Fatal("cannot force an unavailable relay")
	}
	app.Screenshot("relay-offer")
	app.Post(func() { s.accountStatus["limits"] = Object{"allowRelay": true}; s.changed() })
	app.WaitFor("id:connection-relay-only", time.Second)
	if app.Exists("id:relay-plans") {
		t.Fatal("preview access advertised an upgrade")
	}
}
