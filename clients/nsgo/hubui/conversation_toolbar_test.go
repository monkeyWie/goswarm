package hubui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestConversationToolbarDetailsPreserveWorkspace(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		return s.workspaceView(cx)
	}, nsgotest.Size(1100, 820), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	header := globalBounds(app.Find("id:conversation-header"))
	toggle := globalBounds(app.Find("id:toggle-sidebar"))
	timeline := globalBounds(app.Find("id:timeline"))
	if math.Abs(float64(header.Origin.Y+header.Size.Height/2-toggle.Origin.Y-toggle.Size.Height/2)) > 1 || timeline.Origin.Y != header.Origin.Y+header.Size.Height {
		t.Fatal("conversation heading does not share the window toolbar", header, toggle, timeline)
	}
	if app.Exists(`text:"/work/design"`) {
		t.Fatal("working path remained in the resting toolbar")
	}
	if app.Exists("id:connection-status-local") {
		t.Fatal("local conversation exposes a remote connection indicator")
	}
	for _, id := range []string{"conversation-title-control", "conversation-toolbar-actions", "ports"} {
		if app.Find("id:"+id).Props.WindowDrag != core.WindowDragOff {
			t.Fatal("toolbar control can drag the window", id)
		}
	}
	app.Type("id:chat-input", "Keep the draft while inspecting details")
	input := app.Find("id:chat-input").ID
	app.Screenshot("conversation-toolbar-light")
	app.Press("id:conversation-details")
	app.Find(`text:"/work/design"`)
	panel := app.Find("id:conversation-info-panel").ID
	titleControl := app.Find("id:conversation-details").ID
	for i := 0; i < 3; i++ {
		app.Post(func() {
			s.cx.Post(func() {
				s.selected = copyObject(s.selected)
				s.selected["title"] = "更新标题时保持会话与面板"
				s.changed()
			})
		})
		app.Settle()
		if app.Find("id:conversation-info-panel").ID != panel || app.Find("id:conversation-details").ID != titleControl || app.Find("id:chat-input").ID != input {
			t.Fatal("metadata refresh replaced the disclosure or editor")
		}
	}
	app.Press("id:conversation-details")
	sidebarMenuAction(app, "theme-toggle")
	app.Press("id:conversation-details")
	app.Screenshot("conversation-details-dark")
	if app.Exists("id:attachment-cache") {
		t.Fatal("device cache is in the conversation toolbar")
	}
	app.Press("id:conversation-details")
	if app.Find("id:chat-input").ID != input || app.Find("id:chat-input").Text != "Keep the draft while inspecting details" {
		t.Fatal("toolbar action reset the editor")
	}
	app.Post(func() {
		s.cx.Post(func() {
			s.selected = copyObject(s.selected)
			s.selected["title"] = strings.Repeat("一个很长的会话标题", 12)
			s.changed()
		})
	})
	app.Settle()
	wide := globalBounds(app.Find("id:conversation-details"))
	if wide.Size.Width <= 0 || wide.Size.Width > 360 {
		t.Fatalf("long desktop title uses %g points", wide.Size.Width)
	}
	app.Resize(650, 820)
	app.Settle()
	titleBounds := globalBounds(app.Find("id:conversation-details"))
	actions := globalBounds(app.Find("id:conversation-toolbar-actions"))
	if titleBounds.Size.Width <= 0 || titleBounds.Origin.X+titleBounds.Size.Width > actions.Origin.X || actions.Origin.X+actions.Size.Width > 650 {
		t.Fatal("long title pushed toolbar actions outside the viewport", titleBounds, actions)
	}
	app.Screenshot("conversation-toolbar-narrow-long-title")
	app.Press("id:conversation-details")
	app.Find("id:conversation-info-panel")
	app.Press(sessionSelector("remote", "claude-code", "review"))
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:conversation-info-panel") })
	app.Find("id:connection-status-remote")
	app.Press("id:conversation-details")
	app.Find(`text:"/srv/goswarm"`)
	if app.Exists(`text:"/work/design"`) {
		t.Fatal("new session retained stale detail metadata")
	}
	app.Press("id:conversation-details")
	app.Resize(390, 844)
	app.WaitFor("id:mobile-menu", time.Second)
	app.Find("id:conversation-header-fade")
	if app.Exists("id:conversation-details") {
		t.Fatal("wide toolbar remained in compact navigation")
	}
	app.Find("id:connection-status-remote")
	app.Press("id:mobile-menu")
	localSession := "id:" + sessionRowID("pinned", Object{"deviceId": "local", "providerId": "pi", "id": "design"})
	app.WaitFor(localSession, time.Second)
	app.Press(localSession)
	app.WaitFor("id:conversation-header-fade", time.Second)
	if app.Exists("id:connection-status-local") || app.Exists("id:connection-status-remote") {
		t.Fatal("compact local conversation retained a remote connection indicator")
	}
	app.Press("id:conversation-more")
	app.Find("id:downloads")
	if app.Exists("id:copy-session-id") {
		t.Fatal("compact desktop conversation menu exposed Copy session ID")
	}
	app.Screenshot("conversation-toolbar-local-compact")
}

func TestConversationCopySessionIDInline(t *testing.T) {
	const id = "01234567-89ab-cdef-0123-456789abcdef"
	const copyButton = "id:conversation-copy-session-id"
	const value = "id:conversation-session-id"
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.selected = copyObject(s.selected)
		s.selected["id"], s.selected["title"] = id, "检查项目设置"
		return s.workspaceView(cx)
	}, nsgotest.Size(940, 720), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	app.Press("id:conversation-details")
	checkLayout := func() {
		t.Helper()
		text := globalBounds(app.Find(value))
		icon := globalBounds(app.Find(copyButton))
		panel := globalBounds(app.Find("id:conversation-info-panel"))
		gap := icon.Origin.X - text.Origin.X - text.Size.Width
		if gap < 0 || gap > 6 || math.Abs(float64(icon.Origin.Y+icon.Size.Height/2-text.Origin.Y-text.Size.Height/2)) > 1 || icon.Origin.X+icon.Size.Width > panel.Origin.X+panel.Size.Width+1 {
			t.Fatal("copy icon is not beside the session ID", text, icon, panel)
		}
	}
	checkLayout()
	if app.Find(copyButton).Props.Label != "复制会话 ID" || app.Exists("text:复制会话 ID") {
		t.Fatal("expected a labelled icon only")
	}
	app.Advance(300 * time.Millisecond)
	app.Screenshot("session-id-inline-light")
	app.Press(copyButton)
	if app.Find(copyButton).Props.Label != "已复制" || nsgotest.Target() == "" && app.Clipboard != id {
		t.Fatal("copy did not confirm the full session ID")
	}
	checkLayout()
	app.FastForward(2 * time.Second)
	if app.Find(copyButton).Props.Label != "复制会话 ID" {
		t.Fatal("copy feedback did not expire")
	}
	longID := strings.Repeat(id, 3)
	app.Post(func() {
		s.setAppearance("dark")
		s.selected = copyObject(s.selected)
		s.selected["id"] = longID
		s.changed()
	})
	app.Settle()
	if !app.Exists(value) {
		app.Press("id:conversation-details")
	}
	checkLayout()
	app.Advance(300 * time.Millisecond)
	app.Screenshot("session-id-inline-dark-long")
	app.Press(copyButton)
	if previewValue(app, func() string { return s.copiedValue }) != longID {
		t.Fatal("long ID was truncated or stale")
	}
}
