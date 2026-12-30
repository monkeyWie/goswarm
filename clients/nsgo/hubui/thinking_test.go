package hubui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func thinkingTranscript(summary string) Object {
	return Object{"turns": []Object{{"id": "t", "status": "inProgress", "items": []Object{
		{"id": "u", "role": "user", "text": "检查一下新版本在手机上显示是否正常。"},
		{"id": "r", "role": "reasoning", "text": "PRIVATE_TEXT", "content": "PRIVATE_CONTENT", "reasoningSummary": summary},
	}}}}
}

func TestThinkingProjectionAndPagedHistory(t *testing.T) {
	initial := thinkingTranscript(" \n ")
	if len(messages(initial)) != 1 || !needsThinkingPlaceholder(activeTurn(initial)) {
		t.Fatal("empty reasoning acquired a disclosure")
	}
	event := Object{"kind": "summary", "turnId": "t", "itemId": "r", "summary": "Public paragraph"}
	live, _ := applyEvents(initial, []Object{event})
	for _, source := range []Object{live, mergeLatest(live, initial), mergeLatest(live, thinkingTranscript("Public"))} {
		rows := messages(source)
		if len(rows) != 2 || rows[1].Role != "thinking" || rows[1].Text != "Public paragraph" || !rows[1].Live || needsThinkingPlaceholder(activeTurn(source)) {
			t.Fatal("lost the live public summary")
		}
		if navigationPreview(rows, messageNavigationTarget{id: "t|u", row: 0}).response != "" {
			t.Fatal("summary used as an answer preview")
		}
	}
	tool := Object{"kind": "item", "turnId": "t", "itemId": "cmd", "item": Object{"id": "cmd", "role": "tool", "text": "PRIVATE_OUTPUT"}}
	live, _ = applyEvents(live, []Object{tool})
	if rows := messages(live); len(rows) != 3 || rows[1].Live || !rows[2].Live {
		t.Fatal("a later tool must supersede the active summary")
	}
	live, _ = applyEvents(live, []Object{{"kind": "summary", "turnId": "t", "itemId": "r2", "summary": "Later paragraph"}})
	if rows := messages(live); len(rows) != 4 || rows[2].Live || !rows[3].Live {
		t.Fatal("a new summary must supersede the tool")
	}
	for _, status := range []string{"completed", "interrupted", "failed"} {
		final, _ := applyEvents(live, []Object{
			{"kind": "item", "turnId": "t", "itemId": "a", "item": Object{"id": "a", "role": "assistant", "text": "Done"}},
			{"kind": "turn", "turnId": "t", "status": status},
			{"kind": "summary", "turnId": "t", "itemId": "r", "summary": "late"},
		})
		page, _ := displayRecords(final)
		if strings.Contains(fmt.Sprint(page), "PRIVATE") {
			t.Fatal("non-display fields retained in a process page")
		}
		for _, transcript := range []Object{final, page} {
			rows := messages(transcript)
			if len(rows) < 3 || rows[1].Role != "work" || len(rows[1].Details) != 3 || rows[2].Text != "Done" {
				t.Fatal("summary missing from completed work")
			}
			d := rows[1].Details
			if d[0].Live || d[2].Live || d[0].Text != "Public paragraph" || d[1].Role != "activity" || d[2].Text != "Later paragraph" {
				t.Fatal("lost or reordered summary content")
			}
		}
	}
}

func TestThinkingDisclosureDesktop(t *testing.T) { testThinkingDisclosure(t, 860, false) }
func TestThinkingDisclosureNarrow(t *testing.T)  { testThinkingDisclosure(t, 320, true) }

func testThinkingDisclosure(t *testing.T, width core.Points, dark bool) {
	var s *State
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN", Dark: dark}
	if width < compactBreakpoint {
		env.OS, env.Idiom = core.OSAndroid, core.IdiomPhone
	}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, newDemoAPI())
		s.applyColors()
		s.width.Set(width)
		s.target, s.devices = "remote", []Object{{"id": "remote", "connected": true}}
		s.selected = Object{"id": "s", "providerId": "codex-app", "title": "检查手机布局"}
		s.setTranscript(thinkingTranscript(""))
		return core.View{Style: fill, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).background} }, Children: []core.Node{s.conversation(cx, width < compactBreakpoint)}}
	}, nsgotest.Size(width, 740), nsgotest.Environment(env))
	const toggle = "id:thinking-toggle-t|r"
	const body = "id:thinking-body-t|r"
	const title = "**检查窄屏布局**"
	const paragraph = "正在核对消息列表、附件和输入框之间的间距，确认较长的文本也能在手机上完整换行。"
	if !app.Exists("id:thinking-status") || app.Exists(toggle) || !app.Exists("text:思考中…") {
		t.Fatal("initial state should be a status only")
	}
	update := func(f func()) {
		t.Helper()
		app.Post(func() { f(); s.changed() })
		app.Settle()
	}
	update(func() { s.setTranscript(thinkingTranscript(title)) })
	button := app.Find(toggle)
	if button.Props.Label != "思考中…" || button.Props.Expanded || app.Exists(body) || app.Exists("id:thinking-status") {
		t.Fatal("expected a single collapsed thinking disclosure")
	}
	app.Screenshot(fmt.Sprintf("thinking-collapsed-%d", int(width)))
	app.Press(toggle)
	app.WaitFor("text:检查窄屏布局", time.Second)
	update(func() {
		next, _ := applyEvents(s.transcript, []Object{{"kind": "summary", "turnId": "t", "itemId": "r", "summary": title + "\n\n" + paragraph}})
		s.setTranscript(next)
	})
	app.WaitFor("text:"+paragraph, time.Second)
	if v := app.Find(toggle); v.ID != button.ID || !v.Props.Expanded || app.Exists("text:PRIVATE_TEXT") || app.Exists("text:PRIVATE_CONTENT") {
		t.Fatal("streaming remounted the disclosure or exposed hidden data")
	}
	if bounds := globalBounds(app.Find(body)); bounds.Origin.X < 0 || bounds.Origin.X+bounds.Size.Width > width+1 {
		t.Fatal("summary overflows conversation", bounds)
	}
	app.Screenshot(fmt.Sprintf("thinking-expanded-%d", int(width)))
	for _, paused := range []string{"approval", "offline"} {
		update(func() {
			if paused == "approval" {
				s.approvals = []Object{commandApproval("test")}
			} else {
				s.devices = []Object{{"id": "remote", "connected": false}}
			}
		})
		if app.Exists("id:activity-sweep") || app.Find(toggle).Props.Label != "思考摘要" || !app.Exists(body) {
			t.Fatal("paused summary still looks active or lost expansion", paused)
		}
		update(func() {
			s.approvals = nil
			s.devices = []Object{{"id": "remote", "connected": true}}
		})
		app.WaitFor("id:activity-sweep", time.Second)
	}
	if nsgotest.Target() == "macos" {
		app.Focus(toggle)
		app.Key("space")
	} else {
		app.Press(toggle)
	}
	if app.Exists(body) || app.Find(toggle).Props.Expanded {
		t.Fatal("summary did not collapse")
	}
	update(func() {
		next, _ := applyEvents(s.transcript, []Object{
			{"kind": "item", "turnId": "t", "itemId": "a", "item": Object{"id": "a", "role": "assistant", "text": "页面显示正常。"}},
			{"kind": "turn", "turnId": "t", "status": "completed"},
		})
		s.setTranscript(next)
	})
	app.Press("id:work-toggle-t|work|t|r")
	app.WaitFor(toggle, time.Second)
	app.Press(toggle)
	app.WaitFor("text:"+paragraph, time.Second)
	app.WaitUntil(time.Second, func() bool {
		details := app.Find("id:work-details-t|work|t|r")
		return details.Content.Height <= details.Frame.Size.Height+1
	})
	if app.Exists("id:activity-sweep") || app.Exists("text:思考中…") || !app.Exists("text:页面显示正常。") {
		t.Fatal("completed summary changed answer presentation")
	}
	app.Screenshot(fmt.Sprintf("thinking-history-%d", int(width)))
}
