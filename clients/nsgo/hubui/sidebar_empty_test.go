package hubui

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func assertSearchMessageCentered(t *testing.T, app *nsgotest.App, area, message string) {
	t.Helper()
	box := globalBounds(app.Find("id:" + area))
	text := globalBounds(app.Find("text:" + message))
	dx := text.Origin.X + text.Size.Width/2 - box.Origin.X - box.Size.Width/2
	dy := text.Origin.Y + text.Size.Height/2 - box.Origin.Y - box.Size.Height/2
	if box.Size.Height <= text.Size.Height || math.Abs(float64(dx)) > 1.5 || math.Abs(float64(dy)) > 1.5 {
		t.Fatalf("search message %q is not centered in %s: area=%v text=%v", message, area, box, text)
	}
}

func assertSessionGuideCentered(t *testing.T, app *nsgotest.App) {
	t.Helper()
	box := globalBounds(app.Find("id:sidebar-session-area"))
	guide := globalBounds(app.Find("id:session-guide"))
	dx := guide.Origin.X + guide.Size.Width/2 - box.Origin.X - box.Size.Width/2
	dy := guide.Origin.Y + guide.Size.Height/2 - box.Origin.Y - box.Size.Height/2
	if guide.Size.Width > box.Size.Width || guide.Size.Height > box.Size.Height || math.Abs(float64(dx)) > 1.5 || math.Abs(float64(dy)) > 1.5 {
		t.Fatalf("guide outside session area or off center: area=%v guide=%v", box, guide)
	}
}

func TestSidebarEmptyGuidanceAndRecovery(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, &localDemo{newDemoAPI()})
		s.applyColors()
		s.target = "local"
		s.devices = []Object{{"id": "local", "local": true, "connected": true}}
		s.catalogue("local").loaded = true
		return s.directory(cx)
	}, nsgotest.Size(300, 760), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	assertSessionGuideCentered(t, app)
	app.Find("text:安装 Agent")
	app.Press("id:session-guide-action")
	if s.dialog.GetUntracked() != "settings:agents" {
		t.Fatal("local setup did not open Agent settings")
	}
	if app.Exists("id:section:all") || app.Exists("id:section:working") || app.Exists("id:section:pinned") {
		t.Fatal("repeated global empty states")
	}
	app.Screenshot("sidebar-first-use-light")
	app.Post(func() {
		s.dialog.Set("")
		s.localProviders = []Object{{"id": "codex-app", "installed": true, "enabled": false}}
		s.changed()
	})
	app.WaitFor("text:启用 Agent", time.Second)
	app.Post(func() {
		s.localProviders[0] = Object{"id": "codex-app", "installed": true, "lastError": "needs configuration"}
		s.changed()
	})
	app.WaitFor("text:配置 Agent", time.Second)
	app.Post(func() {
		s.localProviders = demoProviders()
		s.workspaces = map[string]workspaceCache{"local": {providers: demoProviders()}}
		s.changed()
	})
	app.WaitFor("text:直接输入消息，或在输入框下方选择项目", time.Second)
	app.Press("id:session-guide-action")
	if s.dialog.GetUntracked() != "" || s.selected != nil {
		t.Fatal("ready Agent opened a picker before the home draft")
	}
	app.Post(func() { s.dialog.Set("") })
	app.Settle()
	sidebarMenuAction(app, "theme-toggle")
	app.Screenshot("sidebar-first-use-dark")
	action := app.Find("id:session-guide-action").ID
	app.Post(func() {
		s.cx.Post(func() {
			s.catalogue("local").polling, s.polling = true, true
			s.changed()
		})
	})
	app.Settle()
	if app.Exists("id:sessions-loading") || app.Find("id:session-guide-action").ID != action {
		t.Fatal("periodic refresh flickered the settled empty state")
	}
	app.Post(func() {
		s.cx.Post(func() {
			s.connection("local").issues["catalogue"] = "fixture unavailable"
			s.changed()
		})
	})
	app.WaitFor("text:暂时无法获取会话", time.Second)
	app.Press("id:empty-sessions-action")
	if s.dialog.GetUntracked() != "connection-status" {
		t.Fatal("failure had no recovery path")
	}
	app.Post(func() {
		s.cx.Post(func() {
			delete(s.connection("local").issues, "catalogue")
			s.sessions = []Object{{"id": "first", "providerId": "codex-app", "deviceId": "local", "title": "First session", "cwd": "/fixture"}}
			s.catalogueVersion++
			s.changed()
		})
	})
	app.WaitFor("text:First session", time.Second)
	if app.Exists("id:section:working") {
		t.Fatal("idle catalogue showed Working")
	}
	if app.Exists("id:session-list-placeholder") {
		t.Fatal("empty guidance covered recovered sessions")
	}
	app.Post(func() { s.cx.Post(func() { s.filters.Agents = map[string]bool{"other": true}; s.filtersChanged() }) })
	app.WaitFor("id:all-filter-empty", time.Second)
	if app.Exists("id:session-list-placeholder") || app.Exists("id:section:working") {
		t.Fatal("filtered result became onboarding or duplicate empty state")
	}
	assertSessionGuideCentered(t, app)
	app.Find("text:没有符合条件的会话")
	app.Press("id:session-guide-action")
	app.WaitFor(sessionSelector("local", "codex-app", "first"), time.Second)
	if app.Exists("id:session-filter-panel") {
		closeSectionFilters(app)
	}
	app.Press("id:session-search")
	app.Type("id:session-search", "not-a-session")
	app.WaitFor("id:search-empty", time.Second)
	assertSearchMessageCentered(t, app, "sidebar-session-area", "没有匹配的会话")
	app.Screenshot("session-search-empty-dark")
	app.Press("id:session-search-clear")
	app.WaitFor(sessionSelector("local", "codex-app", "first"), time.Second)
}

func TestSidebarEmptyDeviceChanges(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, newWelcomeFixture())
		s.applyColors()
		return s.directory(cx)
	}, nsgotest.Size(260, 600), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	app.Find("text:输入电脑上显示的连接码")
	app.Press("id:session-guide-action")
	if s.dialog.GetUntracked() != "connect" {
		t.Fatal("manual pairing did not open the code form")
	}
	app.Post(func() {
		s.dialog.Set("")
		s.accountStatus = Object{"linked": true}
		s.accountDevices = []Object{{"id": "pc", "restricted": true}}
		s.changed()
	})
	app.WaitFor("text:查看设备和连接状态", time.Second)
	app.Press("id:session-guide-action")
	if s.dialog.GetUntracked() != "devices" {
		t.Fatal("restricted device offered pairing instead of device management")
	}
	app.Post(func() {
		s.dialog.Set("")
		s.accountDevices = nil
		s.devices = []Object{{"id": "pc"}}
		s.devicePresence = map[string]Object{"pc": {"online": false, "checkedAt": time.Now().Unix()}}
		s.workspaces = map[string]workspaceCache{"pc": {providers: demoProviders()}}
		s.changed()
	})
	app.Settle()
	app.Find("text:电脑离线")
	app.Post(func() {
		delete(s.devicePresence, "pc")
		s.connection("pc").issues["reconnect"] = "failure"
		s.changed()
	})
	app.WaitFor("text:连接失败", time.Second)
	app.Post(func() {
		h := s.connection("pc")
		s.devices[0]["accountMember"] = true
		s.deviceListReady = true
		h.reconnecting, h.retryFailures = true, 1
		s.changed()
	})
	app.WaitFor("text:正在自动重连，可查看连接详情", time.Second)
	app.Press("id:session-guide-action")
	if s.dialog.GetUntracked() != "connection-status" || s.connectionDetailTarget != "pc" {
		t.Fatal("failed peer did not open the matching diagnostics")
	}
	app.Post(func() {
		s.dialog.Set("")
		s.connection("pc").reconnecting = false
		delete(s.connection("pc").issues, "reconnect")
		s.devices[0]["connected"] = true
		s.changed()
	})
	app.WaitFor("id:sessions-loading", time.Second)
	if app.Exists("id:session-guide-action") {
		t.Fatal("cached Agent offered creation before the first live catalogue")
	}
	app.Post(func() {
		s.catalogue("pc").loaded = true
		s.workspaces["pc"].providers[0]["enabled"] = false
		s.workspaces["pc"].providers[1]["state"] = "unavailable"
		s.changed()
	})
	app.WaitFor("text:在电脑上启用 Agent", time.Second)
	app.Press("id:session-guide-action")
	if s.dialog.GetUntracked() != "remote-agent-setup" {
		t.Fatal("controller did not show host setup instructions")
	}
	app.Post(func() {
		s.dialog.Set("")
		s.workspaces["pc"].providers[0]["enabled"] = true
		s.workspaces["pc"].providers[0]["needsAuthorization"] = true
		s.changed()
	})
	app.Settle()
	app.Find("text:在电脑上启用 Agent")
	app.Post(func() {
		delete(s.workspaces["pc"].providers[0], "needsAuthorization")
		s.changed()
	})
	app.WaitFor("text:直接输入消息，或在输入框下方选择项目", time.Second)
	assertSessionGuideCentered(t, app)
	app.Screenshot("sidebar-empty-ready")
	app.Resize(280, 340)
	app.Settle()
	app.WaitForGone("id:session-guide-art", time.Second)
	assertSessionGuideCentered(t, app)
	app.Press("id:session-guide-action")
	if s.dialog.GetUntracked() != "" || s.selected != nil {
		t.Fatal("remote Agent opened a picker before the home draft")
	}
}

func TestSidebarEmptyWaitsForNewAgentHistory(t *testing.T) {
	api := &orderedCatalogueAPI{newDemoAPI(), make(chan catalogueReply, 1)}
	api.sessions = nil
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, api)
		s.applyColors()
		s.target = "demo-device"
		s.devices = []Object{{"id": s.target, "connected": true}}
		s.catalogue(s.target).loaded = true
		s.installWorkspaceNavigation()
		return s.workspaceView(cx)
	}, nsgotest.Size(1060, 720), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	app.WaitFor("text:在电脑上启用 Agent", time.Second)
	app.Post(s.pollCatalogues)
	app.WaitUntil(2*time.Second, func() bool { return len(api.requests) > 0 })
	req := <-api.requests
	app.WaitFor("id:sessions-loading", time.Second)
	if app.Exists("id:session-guide-action") {
		t.Error("newly discovered Agent offered a session before history arrived")
	}
	req.result <- nil
	app.WaitFor("text:直接输入消息，或在输入框下方选择项目", time.Second)
	app.Screenshot("sidebar-ready-workspace")
	app.Press("id:session-guide-action")
	app.WaitFor("id:home-input", time.Second)
	if app.Exists("id:project-search") || app.Exists("id:dialog-create") {
		t.Fatal("empty sidebar should go directly to the home composer")
	}
	app.WaitUntil(time.Second, func() bool { return app.Find("id:home-input").Focused })
}
