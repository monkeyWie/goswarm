package hubui

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTrayShortcutsRestoreWindowAndKeepConversation(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("records desktop menu callbacks with the simulated platform")
	}
	var state *State
	shows := 0
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		state = newState(cx, newDemoAPI())
		state.target, state.selected = "paired-device", Object{"id": "saved-conversation"}
		state.draft.Set("未发送的草稿")
		buttons := []core.Node{}
		for _, item := range state.trayMenu(func() { shows++ }) {
			if !item.Separator {
				buttons = append(buttons, button(cx, item.Label, item.Label, nil, "ghost", item.OnSelect))
			}
		}
		return core.View{Children: buttons}
	}, nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
	for _, label := range []string{"显示", "连接设备", "Agent 管理", "设置"} {
		app.Press("id:" + label)
	}
	if shows != 4 || state.target != "paired-device" || str(state.selected, "id") != "saved-conversation" || state.draft.GetUntracked() != "未发送的草稿" {
		t.Fatal("tray navigation lost the window state")
	}
	if state.dialog.GetUntracked() != "settings:general" {
		t.Fatal("settings shortcut did not select general settings")
	}
	app.Press("id:退出")
	if app.Quits != 1 {
		t.Fatal("tray quit did not terminate explicitly")
	}
}

func TestTrayNewSessionRestoresWorkspaceAndDrafts(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("records desktop menu callbacks with the simulated platform")
	}
	var labels []string
	var newSession, settings func()
	shows := 0
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := workspaceLayoutFixture(cx)
		s.api = &draftCatalogueAPI{API: s.api, workspace: "/Users/demo/Projects"}
		s.navigation.record(s.selected)
		for _, item := range s.trayMenu(func() { shows++ }) {
			labels = append(labels, item.Label)
			switch item.Label {
			case "New session":
				newSession = item.OnSelect
			case "Settings":
				settings = item.OnSelect
			}
		}
		return s.workspaceView(cx)
	}, nsgotest.Size(1080, 740), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en-US"}))
	want := []string{"Show", "New session", "", "Connect a device", "Agent Management", "Settings", "", "Quit"}
	if !slices.Equal(labels, want) || newSession == nil || settings == nil {
		t.Fatalf("unexpected tray actions: %v", labels)
	}
	app.Type("id:chat-input", "conversation draft")
	app.Post(settings)
	app.Settle()
	app.Post(newSession)
	app.WaitFor("id:home-input", time.Second)
	app.WaitUntil(time.Second, func() bool { return app.Find("id:home-input").Focused })
	if shows != 2 || app.Find("id:home-input").Text != "" {
		t.Fatal("tray action did not restore the workspace with an independent home draft")
	}
	app.Type("id:home-input", "home draft")
	app.Press("id:navigate-back")
	app.WaitUntil(time.Second, func() bool {
		return app.Exists("id:chat-input") && app.Find("id:chat-input").Text == "conversation draft"
	})
	app.Post(newSession)
	app.WaitFor("id:home-input", time.Second)
	if shows != 3 || app.Find("id:home-input").Text != "home draft" {
		t.Fatal("tray action lost the previous home draft")
	}
}
