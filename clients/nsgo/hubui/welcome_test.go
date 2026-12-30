package hubui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type welcomeFixture struct {
	*demoAPI
	login  chan Object
	result chan error
	pair   chan Object
	saved  atomic.Pointer[Object]
}

func (*welcomeFixture) CanHost() bool { return false }
func (f *welcomeFixture) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	switch method {
	case "client.list":
		if d := f.saved.Load(); d != nil {
			return []Object{*d}, nil
		}
		return []Object{}, nil
	case "client.connect":
		row := Object{"id": "work", "service": p["service"], "connectionId": p["code"], "connected": true}
		f.saved.Store(&row)
		f.pair <- p
		return []Object{row}, nil
	case "client.account.authorize":
		return socialStartFixture(p), nil
	case "client.account.exchange", "client.account.send", "client.account.verify":
		f.login <- p
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case err := <-f.result:
			return Object{"ok": true}, err
		}
	case "client.account.status":
		return Object{"linked": accountService(str(p, "service")), "devices": []Object{}}, nil
	case "client.account.watch":
		<-ctx.Done()
		return nil, ctx.Err()
	case "client.account.logout":
		return Object{}, nil
	}
	return f.demoAPI.Call(ctx, method, p, target, r)
}

func newWelcomeFixture() *welcomeFixture {
	return &welcomeFixture{demoAPI: newDemoAPI(), login: make(chan Object, 2), result: make(chan error, 2), pair: make(chan Object, 2)}
}

func welcomeApp(t *testing.T, f *welcomeFixture, phone bool) (*nsgotest.App, *State) {
	t.Helper()
	if isWeb() {
		previous := siteConsole
		siteConsole = "true"
		t.Cleanup(func() { siteConsole = previous })
	}
	var s *State
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en"}
	size := nsgotest.Size(1440, 900)
	if phone {
		env = core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN", ScanCode: true}
		size = nsgotest.Size(360, 740)
	}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.applyColors()
		s.setAppearance("dark")
		s.installWorkspaceNavigation()
		s.deviceListReady = true
		s.accountStatus = Object{"linked": false}
		return s.workspaceView(cx)
	}, size, nsgotest.Environment(env))
	app.WaitFor("id:welcome", time.Second)
	return app, s
}

func TestWelcomeNarrowSignInLayout(t *testing.T) {
	setLoginBuild(t, "google,github")
	app, _ := welcomeApp(t, newWelcomeFixture(), !isWeb())
	for _, w := range []core.Points{390, 760, 759, 320} {
		app.Resize(w, 800)
		app.Settle()
		gear := globalBounds(app.Find("id:welcome-settings"))
		pair := globalBounds(app.Find("id:welcome-pair"))
		login := globalBounds(app.Find("id:account-start"))
		google := globalBounds(app.Find("id:account-social-google"))
		github := globalBounds(app.Find("id:account-social-github"))
		if w >= welcomeSplitWidth {
			if pair.Origin.Y < github.Origin.Y+github.Size.Height {
				t.Fatal("split layout pairing", w, pair, github)
			}
			continue
		}
		if pair.Origin.Y != gear.Origin.Y || pair.Origin.X+pair.Size.Width > gear.Origin.X || gear.Origin.X+gear.Size.Width > w ||
			login.Origin.Y+login.Size.Height > google.Origin.Y || google.Origin.Y+google.Size.Height > github.Origin.Y ||
			github.Origin.Y+github.Size.Height < 750 || github.Origin.Y+github.Size.Height > 800 {
			t.Fatal("narrow sign-in layout", w, pair, gear, login, google, github)
		}
	}
	app.Press("id:welcome-pair")
	app.WaitFor(pairingInput, time.Second)
}

func TestWelcomeInlineEmailSignIn(t *testing.T) {
	setLoginBuild(t, "google,github")
	f := newWelcomeFixture()
	app, s := welcomeApp(t, f, !isWeb())
	app.Resize(360, 740)
	app.Settle()
	app.Screenshot("welcome-email-phone")
	const email = "alex@example.com"
	const otp = "id:account-otp >> label:/.+/"
	app.Type("id:welcome >> id:account-email", email)
	app.Press("id:account-have-code")
	app.Type(otp, "01")
	app.Resize(1100, 760)
	app.Settle()
	if len(f.login) != 0 || app.Find(otp).Text != "01" || app.Exists("id:account-social-google") {
		t.Fatal("resizing must preserve the code step without requesting email")
	}
	app.Press("id:account-edit-email")
	if app.Find("id:account-email").Text != email || !app.Exists("id:account-social-google") {
		t.Fatal("editing the address must restore the initial form")
	}
	app.Post(func() { s.setAppearance("light") })
	app.Settle()
	app.Screenshot("welcome-email-wide")
	app.Press("id:account-start")
	app.WaitUntil(time.Second, func() bool { return len(f.login) > 0 })
	if req := <-f.login; req["email"] != email || req["otp"] != nil {
		t.Fatal("unexpected email code request")
	}
	f.result <- nil
	app.WaitFor(otp, time.Second)
	app.Type(otp, "012345")
	app.WaitUntil(time.Second, func() bool { return len(f.login) > 0 })
	if req := <-f.login; req["email"] != email || req["otp"] != "012345" {
		t.Fatal("unexpected verification request")
	}
	f.result <- nil
	app.WaitFor("id:session-list-placeholder", time.Second)
}

func TestWelcomePhoneEmailKeyboard(t *testing.T) {
	if isWeb() || nsgotest.Target() != "" {
		t.Skip("uses the simulated phone keyboard")
	}
	setLoginBuild(t, "google,github")
	app, _ := welcomeApp(t, newWelcomeFixture(), true)
	app.Resize(360, 667)
	app.Press("id:account-email")
	app.Type("id:account-email", "alex")
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN", KeyboardHeight: 310}
	app.SetEnvironment(env)
	app.Settle()
	menu := globalBounds(app.Find("id:account-email-options"))
	email := globalBounds(app.Find("id:account-email"))
	send := globalBounds(app.Find("id:account-start"))
	if menu.Origin.Y < 0 || menu.Origin.Y+menu.Size.Height > email.Origin.Y ||
		send.Origin.Y+send.Size.Height > 667-env.KeyboardHeight {
		t.Fatal("keyboard obscured the email form", menu, email, send)
	}
	app.Press("role:option alex@gmail.com")
	env.KeyboardHeight = 0
	app.SetEnvironment(env)
	app.Settle()
	if app.Find("id:account-email").Text != "alex@gmail.com" || globalBounds(app.Find("id:account-social-github")).Size.Height == 0 {
		t.Fatal("closing keyboard must preserve address and restore sign-in options")
	}
}

func TestWelcomePhonePairScanAndReturn(t *testing.T) {
	if isWeb() {
		t.Skip("native phone scanner")
	}
	setLoginBuild(t, "google,github")
	f := newWelcomeFixture()
	app, s := welcomeApp(t, f, true)
	gear := globalBounds(app.Find("id:welcome-settings"))
	pair := globalBounds(app.Find("id:welcome-pair"))
	last := globalBounds(app.Find("id:account-social-github"))
	if pair.Origin.Y != gear.Origin.Y || pair.Origin.X+pair.Size.Width > gear.Origin.X || last.Origin.Y+last.Size.Height < 680 {
		t.Fatal("phone actions", pair, gear, last)
	}
	app.Find("id:welcome >> id:account-email")
	if app.Exists("id:dialog-account") || app.Exists("id:account-password-toggle") {
		t.Fatal("the welcome screen must show the email field inline")
	}
	app.Press("id:welcome-settings")
	app.WaitFor("id:server-url", time.Second)
	app.Clear("id:server-url")
	app.Press("id:restore-server")
	if app.Find("id:server-url").Text != serviceOrigin() {
		t.Fatal("default server not restored")
	}
	app.Press("id:dialog-service-settings-close")
	app.Press("id:welcome-pair")
	if app.Exists("id:connection-service") || app.Exists("id:session-sidebar") {
		t.Fatal("unexpected settings or sidebar")
	}
	scan := globalBounds(app.Find("id:pair-scan"))
	closeButton := globalBounds(app.Find("id:dialog-connect-close"))
	if scan.Origin.Y != closeButton.Origin.Y || scan.Origin.X+scan.Size.Width > closeButton.Origin.X || scan.Size.Width < 44 {
		t.Fatal("scan and close must be adjacent", scan, closeButton)
	}
	app.Type(pairingInput, "012")
	app.ScanCode = func(nsgotest.CodeScan) (*core.ScannedCode, error) { return nil, nil }
	app.Press("id:pair-scan")
	app.Press("id:scan-manual")
	if app.Find(pairingInput).Text != "012" {
		t.Fatal("lost partial code")
	}
	app.ScanCode = func(nsgotest.CodeScan) (*core.ScannedCode, error) {
		return &core.ScannedCode{Kind: core.CodeQR, Text: pairingCode(Object{"service": DefaultService, "connectionId": "012345", "public": "fixture"})}, nil
	}
	app.Press("id:pair-scan")
	app.WaitFor(pairingInput, time.Second)
	app.Press("id:connect-submit")
	app.WaitUntil(time.Second, func() bool { return len(f.pair) > 0 })
	if args := <-f.pair; str(args, "code") != "012345" || str(args, "public") != "fixture" || str(args, "service") != DefaultService {
		t.Fatal("lost scanned target")
	}
	app.WaitFor("id:mobile-menu", time.Second)
	f.saved.Store(nil)
	app.Post(s.pollPresence)
	app.WaitFor("id:welcome", time.Second)
}

func TestWelcomeDesktopLayout(t *testing.T) {
	setLoginBuild(t, "github")
	app, _ := welcomeApp(t, newWelcomeFixture(), false)
	if app.Exists("id:account-social-google") {
		t.Fatal("provider not in build")
	}
	for _, w := range []core.Points{1440, 760, 759, 320, 1024} {
		if isWeb() && w < welcomeSplitWidth {
			continue // Covered by TestWelcomeNarrowSignInLayout.
		}
		app.Resize(w, 800)
		app.Settle()
		art := globalBounds(app.Find("id:welcome-art"))
		login := globalBounds(app.Find("id:account-start"))
		provider := globalBounds(app.Find("id:account-social-github"))
		pair := globalBounds(app.Find("id:welcome-pair"))
		if pair.Size.Width != login.Size.Width || pair.Origin.X != login.Origin.X || pair.Origin.Y < provider.Origin.Y+provider.Size.Height+28 || pair.Origin.Y+pair.Size.Height > 800 ||
			(w >= 760 && art.Origin.X+art.Size.Width > login.Origin.X) || (w < 760 && art.Origin.Y+art.Size.Height > login.Origin.Y) {
			t.Fatal("layout", w, art, login, provider, pair)
		}
	}
}

func TestWelcomeWideLoginFailureSignOutAndOfflineDevice(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("AuthAnswer requires the isolated auth session model")
	}
	setLoginBuild(t, "github")
	f := newWelcomeFixture()
	app, s := welcomeApp(t, f, false)
	app.AuthAnswer = approveSocial
	app.Press("id:account-social-github")
	app.WaitFor("id:account-social-github-loading", time.Second)
	if !app.Find("id:account-start").Props.Disabled {
		t.Fatal("competing sign-in enabled")
	}
	app.WaitUntil(time.Second, func() bool { return len(f.login) > 0 })
	if request := <-f.login; request["provider"] != "github" {
		t.Fatal("wrong provider")
	}
	f.result <- errors.New("network failure")
	app.WaitForGone("id:account-social-github-loading", time.Second)
	app.Press("id:account-social-github")
	f.result <- nil
	app.WaitFor("id:session-list-placeholder", time.Second)
	app.Press("id:sidebar-menu")
	app.WaitFor("id:account-logout", time.Second)
	app.Press("id:account-logout")
	app.WaitFor("id:account-start", time.Second)
	app.Post(func() {
		s.savedDevices = []Object{{"id": "offline", "service": DefaultService}}
		s.mergeDevices()
		s.changed()
	})
	app.WaitFor("id:session-sidebar", time.Second)
	app.Post(func() { s.setConnectionIssue("", "presence", errors.New("unavailable")); s.changed() })
	if app.Exists("id:welcome") {
		t.Fatal("offline pairing lost after failed read")
	}
	app.Post(func() { s.savedDevices = nil; s.mergeDevices(); s.saveControllerService("https://local.example") })
	app.WaitFor("id:welcome-pair", time.Second)
	if app.Exists("id:account-start") || app.Exists("id:account-social-github") {
		t.Fatal("account buttons on self-hosted service")
	}
	app.Press("id:welcome-pair")
	app.Type(pairingInput, "123456")
	app.Press("id:connect-submit")
	app.WaitUntil(time.Second, func() bool { return len(f.pair) > 0 })
	if request := <-f.pair; request["service"] != "https://local.example" {
		t.Fatal("ignored configured pairing service")
	}
}

func TestWelcomeSignedInEmptyDirectory(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		t.Run(locale, func(t *testing.T) {
			var s *State
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s = newState(cx, newWelcomeFixture())
				s.applyColors()
				s.setAppearance(choose(locale == "zh-CN", "dark", "light"))
				s.installWorkspaceNavigation()
				s.deviceListReady = true
				s.accountStatus = Object{"linked": false}
				return s.workspaceView(cx)
			}, nsgotest.Size(360, 780), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Pointer: core.PointerCoarse, Locale: locale}))
			app.WaitFor("id:welcome", time.Second)
			app.Post(func() { s.didSignIn(officialServiceOrigin, "user@example.test") })
			app.WaitFor("id:session-list-placeholder", time.Second)
			app.WaitUntil(time.Second, func() bool { return !s.accountStatusLoading })
			if app.Exists("id:welcome") || !app.Find("id:mobile-menu").Props.Expanded {
				t.Fatal("sign-in did not open the empty session directory")
			}
			app.Advance(450 * time.Millisecond)
			app.Find("text:" + choose(locale == "zh-CN", "在电脑上登录同一账号即可同步会话", "Use the same account to sync sessions"))
			assertSessionGuideCentered(t, app)
			app.Screenshot("empty-directory-" + locale)
			app.Press("id:session-guide-action")
			app.WaitFor("id:open-desktop-download", time.Second)
			if app.Exists(pairingInput) || app.Exists("id:pair-scan") {
				t.Fatal("signed-in setup asked for a pairing code")
			}
			app.Advance(450 * time.Millisecond)
			app.Screenshot("desktop-setup-" + locale)
			body := globalBounds(app.Find("id:desktop-setup-steps"))
			install := globalBounds(app.Find("id:open-desktop-download"))
			address := globalBounds(app.Find("id:open-desktop-download >> text:goswarm.ai/download"))
			if install.Size.Height < 44 || install.Origin.Y != body.Origin.Y || address.Origin.X+address.Size.Width > install.Origin.X+install.Size.Width {
				t.Fatalf("download link must fit inside the first step: body=%v install=%v address=%v", body, install, address)
			}
			if nsgotest.Target() == "" {
				app.Press("id:open-desktop-download")
				want := officialServiceOrigin + choose(locale == "zh-CN", "/zh-CN/download", "/download")
				if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != want {
					t.Fatalf("download opened %v, want %s", app.OpenedURLs, want)
				}
			}
			pressWorkspaceBack(t, app)
			app.WaitForGone("id:dialog-desktop-setup", time.Second)
			app.Find("id:session-guide-action")
			app.Press("id:remote-devices")
			app.WaitFor("id:connect-device", time.Second)
			pressWorkspaceBack(t, app)
			app.WaitForGone("id:dialog-devices", time.Second)
			pressWorkspaceBack(t, app)
			app.WaitForGone("id:mobile-sidebar", time.Second)
			app.Press("id:home-desktop-setup")
			app.WaitFor("id:open-desktop-download", time.Second)
			pressWorkspaceBack(t, app)
			app.WaitForGone("id:dialog-desktop-setup", time.Second)
			app.Post(func() {
				s.applyAccountDirectory(officialServiceOrigin, []Object{{"id": "first", "service": officialServiceOrigin, "online": false}})
				s.applyAccountDirectory(officialServiceOrigin, nil)
				s.changed()
			})
			app.Settle()
			if app.Exists("id:welcome") || app.Exists("id:mobile-sidebar") {
				t.Fatal("directory update changed the current screen")
			}
			app.Find("id:mobile-menu")
		})
	}
}
