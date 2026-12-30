package hubui

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHostingUsageAndUpgrade(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.accountOrigin = officialServiceOrigin
		s.accountStatus = Object{"linked": true, "plan": "pro", "hostDisabled": false, "hostCount": 3, "limits": Object{"maxHostDevices": 10}}
		s.dialog.Set("devices")
		return s.workspaceView(cx)
	}, nsgotest.Size(980, 740), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	app.WaitFor("text:可控设备 3 / 10", time.Second)
	usage := globalBounds(app.Find("id:hosting-usage"))
	name := globalBounds(app.Find("id:device-local"))
	toggle := app.Find("id:allow-hosting")
	switchBounds, shortcut := globalBounds(toggle), globalBounds(app.Find("id:device-manage-agents"))
	if usage.Origin.Y+usage.Size.Height > name.Origin.Y || switchBounds.Origin.X+switchBounds.Size.Width/2 != shortcut.Origin.X+shortcut.Size.Width/2 || app.Exists("id:hosting-plans") {
		t.Fatalf("unexpected device header or switch alignment: usage=%v name=%v switch=%v shortcut=%v", usage, name, switchBounds, shortcut)
	}
	check := func(origin, plan string, count, limit any, want string, upgrade bool) {
		t.Helper()
		app.Post(func() {
			s.accountOrigin = origin
			s.accountStatus = Object{"linked": true, "plan": plan, "hostDisabled": false, "hostCount": count, "limits": Object{"maxHostDevices": limit}}
			s.changed()
		})
		app.Settle()
		if app.Exists("id:hosting-usage") != (want != "") || want != "" && app.Find("id:hosting-usage").Text != want || app.Exists("id:hosting-plans") != upgrade {
			t.Fatalf("wrong device count or upgrade offer for %s %s %v/%v", origin, plan, count, limit)
		}
	}
	check(officialServiceOrigin, "free", nil, 1, "", false)
	check(officialServiceOrigin, "free", 1, nil, "", false)
	check(officialServiceOrigin, "free", 0, 1, "可控设备 0 / 1", false)
	check(officialServiceOrigin, "pro", 10, 10, "可控设备 10 / 10", false)
	check("https://self.example.test", "free", 1, 1, "可控设备 1 / 1", false)
	check(officialServiceOrigin, "free", 1, 1, "可控设备 1 / 1", true)
	if app.Find("id:allow-hosting").ID != toggle.ID || globalBounds(app.Find("id:device-local")) != name {
		t.Fatal("refreshing the plan moved the device name or replaced the switch")
	}
	if toggle = app.Find("id:allow-hosting"); toggle.Props.Disabled || !toggle.Props.Checked {
		t.Fatal("the active host must be able to turn remote control off when Free is full")
	}
	for _, panel := range []string{"dialog-devices-close-header", "local-dashboard"} {
		app.WaitFor("id:"+panel+" >> id:hosting-plans >> text:升级 Pro", time.Second)
		app.Press("id:hosting-plans")
		app.WaitFor("id:billing-redeem", time.Second)
		app.Press("id:billing-close")
		app.WaitFor("id:"+panel+" >> text:可控设备 1 / 1", time.Second)
		if panel == "dialog-devices-close-header" {
			app.Press("id:device-local")
		}
	}
	app.Press("id:dialog-local-close")
	app.WaitFor("id:device-pairing-section", time.Second)
}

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
	if sw := app.Find("id:allow-hosting"); !sw.Props.Disabled || sw.Props.Checked {
		t.Fatal("a restricted computer cannot start hosting")
	}
	app.Press("id:hosting-limit")
	app.WaitUntil(time.Second, func() bool { return len(app.Alerts()) == 1 })
	app.Answer(0)
	app.Press("id:device-third")
	app.WaitFor("id:stop-hosting", time.Second)
	app.Press("id:stop-hosting")
	app.WaitUntil(time.Second, func() bool { return len(app.Alerts()) == 1 })
	app.Answer(0)
	app.Press("id:dialog-device-close")
	app.WaitFor("id:allow-hosting", time.Second)
	app.Post(func() { s.accountStatus["hostRestricted"] = false; s.accountStatus["hostDisabled"] = true; s.changed() })
	app.Settle()
	if !app.Find("id:allow-hosting").Props.Disabled {
		t.Fatal("cannot enable another computer while full")
	}
	app.Post(func() { s.accountStatus["hostCount"] = 2; s.changed() })
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:allow-hosting").Props.Disabled })
	if app.Find("id:allow-hosting").Props.Checked || app.Exists("id:hosting-limit") || app.Exists("id:pairing-qr") {
		t.Fatal("freeing capacity changed local consent")
	}
	if !previewValue(app, func() bool { return s.relayPolicy("third") == "locked" && s.relayPolicy("fourth") == "" }) {
		t.Fatal("relay offer eligibility")
	}
}

func TestRelayEntitlementPanel(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, newDemoAPI())
		s.applyColors()
		s.accountOrigin = "https://goswarm.ai"
		s.accountStatus = Object{"linked": true, "plan": "free", "limits": Object{"allowRelay": false}}
		s.accountDevices = []Object{{"id": "mac", "service": s.accountOrigin, "name": "MacBook Pro", "connected": true, "path": "P2P · QUIC"}}
		s.devices = s.accountDevices
		s.connectionDetailTarget = "mac"
		s.dialogReturn = "devices"
		s.dialog.Set("connection-status")
		return core.View{Style: fill, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })}}
	}, nsgotest.Size(320, 568), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	app.WaitFor("id:active-channel-metrics", time.Second)
	const toggle = "id:connection-relay-only"
	sw := app.Find(toggle)
	if app.Exists("id:relay-plans") || !sw.Props.Disabled || sw.Props.Checked {
		t.Fatal("healthy free connection should show the switch disabled and off")
	}
	app.Find("text:强制中继")
	app.Find("text:升级 Pro")
	app.Post(func() { s.accountStatus["limits"] = Object{"allowRelay": true}; s.changed() })
	app.WaitUntil(time.Second, func() bool { return !app.Find(toggle).Props.Disabled })
	if app.Exists("id:force-relay-plans") || app.Find(toggle).ID != sw.ID {
		t.Fatal("granting access did not unlock the mounted switch")
	}
	app.Post(func() { s.accountStatus["limits"] = Object{"allowRelay": false}; s.changed() })
	app.WaitFor("id:force-relay-plans", time.Second)
	if !app.Find(toggle).Props.Disabled {
		t.Fatal("revoked access left the switch enabled")
	}
	app.Press("id:force-relay-plans")
	app.WaitFor("id:billing-redeem", time.Second)
	app.Post(func() {
		if !s.connectionReady("mac") || s.preferredRelayOnly("mac") {
			t.Error("opening plans changed the verified route")
		}
	})
	app.Back()
	app.WaitFor("id:force-relay-plans", time.Second)
	app.Post(func() {
		s.devices[0]["connected"] = false
		s.connection("mac").attempt = &connectAttempt{stage: "direct", directAttempted: true, err: "连接路径验证失败: private-test-marker 203.0.113.2:26332", availability: "online", presenceAt: time.Now()}
		s.changed()
	})
	app.WaitFor("id:relay-plans", time.Second)
	app.Find("text:当前网络无法直连")
	app.Find("id:relay-plans >> text:升级 Pro")
	app.Find("id:connection-link-broken")
	if app.Exists("id:force-relay-plans") || app.Exists("id:connection-encryption") {
		t.Fatal("failed connection presented live connection controls")
	}
	app.Find("id:connection-retry")
	assertPrivatePanel(t, app)
	app.Screenshot("relay-offer")
	app.Post(func() { s.accountStatus["limits"] = Object{"allowRelay": true}; s.changed() })
	app.WaitFor("id:connection-relay-only", time.Second)
	if app.Exists("id:relay-plans") {
		t.Fatal("preview access advertised an upgrade")
	}
	app.Post(func() { s.accountStatus["limits"] = Object{"allowRelay": false}; s.changed() })
	app.WaitFor("id:relay-plans", time.Second)
	app.Press("id:relay-plans")
	app.WaitFor("id:billing-redeem", time.Second)
	app.Find("text:使用兑换码")
	app.Back()
	app.WaitFor("id:relay-plans", time.Second)
	app.Find("id:connection-retry")
	if !previewValue(app, func() bool {
		return s.connectionDetailTarget == "mac" && s.dialogReturn == "devices" && !s.preferredRelayOnly("mac")
	}) {
		t.Fatal("plan preview lost the selected device, return destination or relay preference")
	}
}

func TestRelayOfferRequiresConfirmedDirectFailure(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, newDemoAPI())
		s.accountOrigin = "https://goswarm.ai"
		s.accountStatus = Object{"linked": true, "plan": "free", "limits": Object{"allowRelay": false}}
		s.accountDevices = []Object{{"id": "mac", "service": s.accountOrigin, "name": "MacBook Pro"}}
		s.devices = s.accountDevices
		s.connection("mac").attempt = &connectAttempt{stage: "direct", directAttempted: true, err: "Direct connection failed and no relay is available: private-test-marker", availability: "online", presenceAt: time.Now()}
		return s.connectionPanel(cx, "mac", nil, false)
	}, nsgotest.Size(760, 490), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en"}))
	app.WaitFor("id:relay-plans", time.Second)
	app.Find("id:relay-plans >> text:Upgrade to Pro")
	for _, tc := range []struct {
		name   string
		change func(*connectAttempt)
	}{
		{"offline", func(a *connectAttempt) { a.availability = "offline" }},
		{"expired presence", func(a *connectAttempt) { a.presenceAt = time.Now().Add(-5 * time.Minute) }},
		{"cancelled", func(a *connectAttempt) { a.err = "context canceled" }},
		{"no proof of direct attempt", func(a *connectAttempt) { a.directAttempted = false }},
		{"denied", func(a *connectAttempt) { a.err = "access denied" }},
		{"verification", func(a *connectAttempt) { a.stage = "verify" }},
		{"service failure", func(a *connectAttempt) { a.directory = "unreachable" }},
		{"self-hosted", func(a *connectAttempt) { s.accountDevices[0]["service"] = "https://private.example.test" }},
		{"blocked", func(a *connectAttempt) { s.accountDevices[0]["restricted"] = true }},
		{"signed out", func(a *connectAttempt) { s.accountStatus["linked"] = false }},
		{"unknown permissions", func(a *connectAttempt) { s.accountStatus["limits"] = Object{} }},
		{"paid", func(a *connectAttempt) { s.accountStatus["plan"] = "pro" }},
	} {
		app.Post(func() {
			s.accountStatus = Object{"linked": true, "plan": "free", "limits": Object{"allowRelay": false}}
			s.accountDevices[0]["service"] = s.accountOrigin
			s.accountDevices[0]["restricted"] = false
			a := &connectAttempt{stage: "direct", directAttempted: true, err: "Direct connection failed and no relay is available: private-test-marker", availability: "online", presenceAt: time.Now()}
			tc.change(a)
			s.connection("mac").attempt = a
			s.changed()
		})
		app.Settle()
		if app.Exists("id:relay-plans") {
			t.Fatalf("invalid Pro offer for %s", tc.name)
		}
		assertPrivatePanel(t, app)
	}
}

func TestRemoteAccessLayoutAndAgents(t *testing.T) {
	for _, tc := range []struct {
		key, lang        string
		width            core.Points
		dark, restricted bool
	}{
		{"free", "zh-CN", 920, true, false},
		{"full", "en", 560, false, true},
		{"compact", "en", 320, false, false},
		{"blocked", "zh-CN", 380, true, true},
	} {
		t.Run(tc.key, func(t *testing.T) {
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s := workspaceLayoutFixture(cx)
				s.setAppearance(choose(tc.dark, "dark", "light"))
				s.accountOrigin = officialServiceOrigin
				s.accountStatus = Object{"linked": true, "plan": "free", "hostDisabled": false, "hostRestricted": tc.restricted, "hostCount": 1, "limits": Object{"maxHostDevices": 1}, "paidPlans": []Object{{"id": "pro", "limits": Object{"maxHostDevices": 10, "allowRelay": true}}}}
				s.devices = []Object{{"id": "air", "name": "MacBook Air", "platform": "darwin", "connected": true}, {"id": "work", "name": "Windows Workstation", "platform": "windows", "connected": true}}
				s.host["qr"] = Object{"connectionId": "123456", "public": "fixture-public", "service": "https://fixture.invalid", "version": 2}
				s.dialog.Set("devices")
				return s.workspaceView(cx)
			}, nsgotest.Size(tc.width, 720), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: tc.lang, Dark: tc.dark}))
			app.WaitFor("id:device-manage-agents", time.Second)
			app.Settle()
			if nsgotest.Target() == "" {
				app.Hover("id:hosting-plans")
				app.Advance(450 * time.Millisecond)
				if tip := app.Find("id:hosting-benefits").Text; !strings.Contains(tip, "10") || !strings.Contains(tip, choose(tc.lang == "en", "encrypted relay", "加密中继")) {
					t.Fatal("missing plan benefits", tip)
				}
				app.HoverOut()
				if tc.restricted {
					app.Hover("id:hosting-limit")
					app.Advance(450 * time.Millisecond)
					app.Find("id:hosting-limit-reason")
					app.HoverOut()
				}
			}
			bounds := func(id string) core.Bounds { return globalBounds(app.Find("id:" + id)) }
			list, local := bounds("device-control-list"), bounds("device-pairing-section")
			if local.Origin.Y+local.Size.Height > list.Origin.Y+1 {
				t.Fatal("local device should stack above the control list", list, local)
			}
			if !tc.restricted {
				code, qr := bounds("panel-device-code"), bounds("sidebar-show-qr")
				if code.Origin.X+code.Size.Width > qr.Origin.X || code.Origin.Y > qr.Origin.Y+qr.Size.Height || code.Origin.Y+code.Size.Height < qr.Origin.Y {
					t.Fatal("code and QR are not side by side", code, qr)
				}
			}
			app.Press("id:device-manage-agents")
			app.WaitFor("id:agent-settings-list", time.Second)
			if tc.width >= settingsSplitWidth {
				app.Find("id:settings-nav-agents")
			}
			app.Press("id:settings-close")
			app.WaitFor("id:device-manage-agents", time.Second)
			if app.Exists("id:sidebar-show-qr") == tc.restricted || app.Find("id:allow-hosting").Props.Disabled != tc.restricted {
				t.Fatal("returning from settings changed access")
			}
		})
	}
}
