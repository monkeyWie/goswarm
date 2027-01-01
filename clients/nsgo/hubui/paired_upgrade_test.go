package hubui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/connectivity"
	qroute "github.com/monkeyWie/qent/route"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type pairedUpgradeFixture struct{ *demoAPI }

func (*pairedUpgradeFixture) CanHost() bool { return false }

func (f *pairedUpgradeFixture) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	switch method {
	case "client.list":
		return []Object{{"id": "scanned", "service": officialServiceOrigin, "name": "QR laptop", "hasConnected": true, "public": "qr-key"}}, nil
	case "client.account.verify":
		return Object{"ok": true}, nil
	case "client.account.status":
		return Object{"linked": true, "service": officialServiceOrigin, "plan": "free", "limits": Object{"allowRelay": false}, "paidPlans": []Object{catalogPlan("pro", "Pro", 100, 10, 800)}, "devices": []Object{{"id": "owned", "service": officialServiceOrigin, "name": "Account laptop", "public": "account-key"}}}, nil
	}
	return f.demoAPI.Call(ctx, method, p, target, r)
}

func TestPairedRelaySignInRetainsDevices(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses simulated login and device directory")
	}
	var s *State
	f := &pairedUpgradeFixture{newDemoAPI()}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, f)
		s.applyColors()
		s.accountStatus = Object{"linked": false}
		s.accountOrigin = officialServiceOrigin
		s.savedDevices = []Object{{"id": "scanned", "name": "QR laptop", "service": officialServiceOrigin, "public": "qr-key", "hasConnected": true}}
		s.mergeDevices()
		s.connectAttempt = &connectAttempt{params: Object{"service": officialServiceOrigin, "code": "123456", "public": "qr-key"}, stage: "direct", signalObserved: true, relayAccess: "locked", directAttempted: true, availability: "online", presenceAt: time.Now(), err: "connection path failed"}
		s.dialog.Set("connecting")
		return core.View{Style: fill, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })}}
	}, nsgotest.Size(360, 760), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Pointer: core.PointerCoarse, Locale: "zh-CN"}))
	app.Press("id:relay-plans")
	app.WaitFor("id:dialog-account >> id:account-email", time.Second)
	app.Back()
	app.WaitFor("id:connect-retry", time.Second)
	app.Press("id:relay-plans")
	app.Type("id:account-email", "alice@example.test")
	app.Press("id:account-have-code")
	app.Type("id:account-otp >> label:/.+/", "123456")
	app.WaitFor("id:billing-checkout", 2*time.Second)
	if len(app.OpenedURLs) != 0 || s.networkDevice("scanned") == nil || s.networkDevice("owned") == nil || len(s.devices) != 2 || flag(s.networkDevice("scanned"), "accountMember") {
		t.Fatal("sign-in launched checkout, dropped a device or claimed the paired computer")
	}
	app.Back()
	app.WaitFor("id:connect-edit", time.Second)
	app.Press("id:relay-plans")
	app.WaitFor("id:billing-checkout", time.Second)
	app.Back()
	app.Press("id:connect-edit")
	app.WaitFor(pairingInput, time.Second)
	if app.Find(pairingInput).Text != "123456" {
		t.Fatal("return lost the code")
	}
}

func TestPairedRelayAccess(t *testing.T) {
	for _, dark := range []bool{true, false} {
		if !dark && nsgotest.Target() == "web" {
			continue
		}
		t.Run(choose(dark, "phone", "desktop"), func(t *testing.T) {
			var s *State
			var a *connectAttempt
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				cx.SetTheme(core.DefaultTheme())
				cx.Storage().SetItem("account-service", officialServiceOrigin)
				s = newState(cx, &pairedUpgradeFixture{newDemoAPI()})
				s.applyColors()
				s.setAppearance(choose(dark, "dark", "light"))
				s.accountStatus = Object{"linked": false}
				a = &connectAttempt{active: true, params: Object{"service": officialServiceOrigin, "code": "123456"}}
				s.connectAttempt = a
				return s.connectionPanel(cx, "", a, true)
			}, nsgotest.Size(choose(dark, core.Points(320), 760), 630), nsgotest.Environment(core.Environment{OS: choose(dark, core.OSAndroid, core.OSMacOS), Idiom: choose(dark, core.IdiomPhone, core.IdiomDesktop), Locale: choose(dark, "zh-CN", "en-US"), Dark: dark}))
			ctx := s.observeConnection(context.Background(), a, func() bool { return true })
			qroute.Note(ctx, "signal", "signal", "", "", "success")
			connectivity.ReportRelayAccess(ctx, false)
			qroute.Note(ctx, "handshake", "handshake", "", "", "success")
			qroute.Report(ctx, "direct", "", time.Second)
			app.Post(func() { a.finish(time.Now(), errors.New("no direct path")); s.changed() })
			app.WaitFor("id:relay-plans", time.Second)
			app.Advance(450 * time.Millisecond)
			app.Screenshot("paired-offer-" + choose(dark, "dark", "light"))
			for _, change := range []func(){
				func() { a.relayAccess = "available" },
				func() { a.relayAccess = "" },
				func() { a.relayAccess = "locked"; a.params["service"] = "https://self.example.test" },
				func() { a.params["service"] = officialServiceOrigin; a.availability = "offline" },
				func() { a.availability = "online"; a.err = "wrong password" },
			} {
				app.Post(func() { change(); s.changed() })
				app.Settle()
				if app.Exists("id:relay-plans") {
					t.Fatal("unexpected offer")
				}
			}
		})
	}
}
