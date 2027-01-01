package hubui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type lockedChatAPI struct {
	*independentStreamAPI
	retries      chan error
	watchFailure chan error
	forks        chan string
}

func newLockedChatAPI() *lockedChatAPI {
	return &lockedChatAPI{
		independentStreamAPI: &independentStreamAPI{demoAPI: newDemoAPI(), snapshots: make(chan snapshotRequest, 2), events: make(chan Object, 2), approvalsStarted: make(chan struct{})},
		retries:              make(chan error, 1), watchFailure: make(chan error, 1), forks: make(chan string, 1),
	}
}

func (f *lockedChatAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.call" && str(r, "session") == "demo-chat" {
		switch str(r, "method") {
		case "watch":
			result := f.watchFailure
			if _, background := r["epoch"]; !background && flag(r, "probe") {
				result = f.retries
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case err := <-result:
				return Object{"epoch": "live", "reset": true, "writeAccess": "writable"}, err
			}
		case "session.fork":
			f.forks <- str(r, "session")
			return Object{"id": "branch", "providerId": "codex-app"}, nil
		}
	}
	return f.independentStreamAPI.Call(ctx, method, p, target, r)
}

func lockedConversation(t *testing.T, f API, width core.Points, fork, dark bool, locale, device string) (*nsgotest.App, *State) {
	t.Helper()
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, f)
		s.setAppearance(choose(dark, "dark", "light"))
		s.width.Set(width)
		s.target, s.selected = "demo-device", Object{"id": "demo-chat", "providerId": "codex-app", "writeAccess": "readOnly"}
		s.devices = []Object{{"id": s.target, "name": device, "connected": true}}
		s.providers = []Object{{"id": "codex-app", "capabilities": Object{"sessionFork": fork}}}
		s.applyCataloguePage("codex-app", []Object{s.selected}, true)
		return s.conversation(cx, width < compactBreakpoint)
	}, nsgotest.Size(width, 720), nsgotest.Environment(core.Environment{Locale: locale, Dark: dark}))
	return app, s
}

func TestClaudeReadOnlyGuidance(t *testing.T) {
	for _, tc := range []struct {
		name, kind, hint string
		width            core.Points
		dark             bool
	}{
		{"code-phone", "custom", "请在「工作电脑」的 Claude Desktop 中查看是否有待确认的请求。", 320, true},
		{"cowork-desktop", "cowork", "这里只能查看 Cowork 历史。请在「工作电脑」的 Claude Desktop 中继续对话。", 960, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := newLockedChatAPI()
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				cx.SetTheme(core.DefaultTheme())
				s := newState(cx, api)
				s.setAppearance(choose(tc.dark, "dark", "light"))
				s.width.Set(tc.width)
				s.target, s.selected = "demo-device", Object{"id": "demo-chat", "providerId": "claude-code", "sourceKind": tc.kind, "writeAccess": "readOnly"}
				s.devices = []Object{{"id": s.target, "name": "工作电脑", "connected": true}}
				s.providers = []Object{{"id": "claude-code", "capabilities": Object{"send": true}}}
				s.applyCataloguePage("claude-code", []Object{s.selected}, true)
				return s.conversation(cx, tc.width < compactBreakpoint)
			}, nsgotest.Size(tc.width, 720), nsgotest.Environment(core.Environment{Locale: "zh-CN", Dark: tc.dark}))
			app.Settle()
			hint := globalBounds(app.Find("text:" + tc.hint))
			card := globalBounds(app.Find("id:locked-composer"))
			if hint.Size.Height <= 0 || hint.Origin.X+hint.Size.Width > card.Origin.X+card.Size.Width || hint.Origin.Y+hint.Size.Height > card.Origin.Y+card.Size.Height {
				t.Fatalf("hint outside card %v %v", hint, card)
			}
			app.Screenshot("claude-locked-" + tc.name)
			if tc.kind == "cowork" {
				if app.Exists("id:retry-chat") || app.Exists("id:chat-input") {
					t.Fatal("Cowork offered a write or retry")
				}
				return
			}
			retry := globalBounds(app.Find("id:retry-chat"))
			if retry.Origin.Y < hint.Origin.Y+hint.Size.Height {
				t.Fatal("retry overlaps hint")
			}
			app.Press("id:retry-chat")
			api.retries <- nil
			app.WaitFor("id:chat-input", 2*time.Second)
		})
	}
}

func TestRestoredCodexComposerWaitsForLiveWriterCheck(t *testing.T) {
	for _, cachedLock := range []bool{true, false} {
		t.Run(choose(cachedLock, "cached-locked", "cached-writable"), func(t *testing.T) {
			f := &cachedWorkspaceAPI{demoAPI: newDemoAPI(), liveRelease: make(chan struct{})}
			f.online.Store(true)
			if cachedLock {
				f.sessions[0]["writeAccess"] = "readOnly"
			}
			var s *State
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s = newState(cx, f)
				s.ready = true
				s.restoreSession = Object{"deviceId": "demo-device", "providerId": "codex-app", "id": "demo-chat"}
				s.devices = []Object{{"id": "demo-device", "connected": true}}
				s.reconcileEnvironments()
				return s.workspaceView(cx)
			}, nsgotest.Size(1000, 720))
			app.WaitFor("text:本地保存的完整消息", time.Second)
			app.Type("id:chat-input", "unsent draft")
			editor := app.Find("id:chat-input").ID
			assertPending := func() {
				t.Helper()
				if app.Exists("id:locked-composer") || !app.Find("id:send-message").Props.Disabled {
					t.Fatal("unconfirmed writer changed the composer or enabled sending")
				}
				app.Submit("id:chat-input")
				if input := app.Find("id:chat-input"); input.ID != editor || input.Text != "unsent draft" {
					t.Fatal("unconfirmed submit consumed the draft or replaced its editor")
				}
			}
			assertPending()
			row := Object{"providerId": "codex-app", "id": "demo-chat"}
			pending := copyObject(row)
			pending["writeAccess"] = "unknown"
			app.Post(func() {
				s.applyEnvironmentPage("other-device", "codex-app", []Object{row}, true)
				s.applyCataloguePage("codex-app", []Object{pending}, false)
			})
			app.Settle()
			assertPending()
			close(f.liveRelease)
			if cachedLock {
				app.WaitFor("id:locked-composer", 3*time.Second)
				app.Post(func() { s.applyCataloguePage("codex-app", []Object{row}, true) })
			}
			app.WaitUntil(3*time.Second, func() bool { return app.Exists("id:send-message") && !app.Find("id:send-message").Props.Disabled })
			if app.Find("id:chat-input").Text != "unsent draft" || !cachedLock && app.Find("id:chat-input").ID != editor {
				t.Fatal("writer confirmation disturbed the draft")
			}
		})
	}
}

type writerProbeAPI struct {
	*retryMessageAPI
	probe chan Object
}

func (f *writerProbeAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.call" && str(r, "method") == "watch" {
		if flag(r, "probe") {
			select {
			case batch := <-f.probe:
				return batch, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.retryMessageAPI.Call(ctx, method, p, target, r)
}

func TestPhoneSendWhileCodexDirectoryIsPending(t *testing.T) {
	f := &writerProbeAPI{retryMessageAPI: &retryMessageAPI{demoAPI: newDemoAPI(), requests: make(chan retryRequest, 2)}, probe: make(chan Object, 1)}
	app, s := conversationFixture(t, f, 360, Object{}, true)
	pending := copyObject(s.selected)
	pending["writeAccess"] = "unknown"
	app.Post(func() {
		s.applyCataloguePage("codex-app", []Object{pending}, false)
		s.startSessionWatch()
	})
	const field, send = "id:chat-input", "id:send-message"
	const draft = "已输入文字，等待会话连接。"
	app.Press(field)
	app.Type(field, draft)
	if !app.Find(send).Props.Disabled {
		t.Fatal("sending enabled before the host confirmed the writer")
	}
	f.probe <- Object{"epoch": "live", "reset": true, "writeAccess": "writable"}
	app.WaitUntil(3*time.Second, func() bool { return !app.Find(send).Props.Disabled })
	app.Post(func() { s.applyCataloguePage("codex-app", []Object{pending}, true) })
	app.Settle()
	if app.Find(send).Props.Disabled || len(f.requests) != 0 {
		t.Fatal("an inconclusive directory refresh blocked or submitted the draft")
	}
	app.Press(send)
	app.WaitUntil(2*time.Second, func() bool { return len(f.requests) == 1 })
	request := <-f.requests
	if str(request.params, "method") != "send" || str(request.params, "text") != draft {
		t.Fatalf("unexpected explicit submission: %v", request.params)
	}
	request.result <- nil
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:send-loading") })
	locked := copyObject(s.selected)
	locked["writeAccess"] = "readOnly"
	app.Post(func() { s.applyCataloguePage("codex-app", []Object{locked}, true) })
	app.WaitFor("id:locked-composer", time.Second)
	app.Post(func() { s.applyCataloguePage("codex-app", []Object{pending}, true) })
	app.WaitFor(field, time.Second)
	app.Type(field, "second draft")
	if !app.Find(send).Props.Disabled {
		t.Fatal("previous writer confirmation survived a new lock")
	}
}

func TestLockedComposerSyncsHistoryAndRetriesWithoutWriting(t *testing.T) {
	f := newLockedChatAPI()
	app, s := lockedConversation(t, f, 390, false, false, "zh-CN", "")
	app.Find("id:locked-composer")
	app.Find("text:请先在被控电脑的 Codex 中关闭此会话，才能在这里继续。")
	if app.Exists("id:chat-input") || app.Exists("id:fork-chat") {
		t.Fatal("locked host offered an unavailable action")
	}
	app.Post(func() { s.devices[0]["name"] = "设计电脑"; s.changed() })
	app.WaitFor("text:请先在「设计电脑」的 Codex 中关闭此会话，才能在这里继续。", time.Second)
	app.Post(func() { s.cx.Post(s.startSessionWatch) })
	page := func(text string) {
		t.Helper()
		app.WaitUntil(time.Second, func() bool { return len(f.snapshots) > 0 })
		req := <-f.snapshots
		req.reply <- Object{"streamEpoch": "history", "turns": []Object{{"id": "t", "status": "completed", "items": []Object{{"id": "a", "role": "assistant", "text": text}}}}}
		app.WaitFor("text:"+text, time.Second)
		app.Find("id:locked-composer")
	}
	page("原窗口已保存的消息")
	f.watchFailure <- errors.New("原窗口占用此会话")
	page("原窗口随后保存的新消息")
	app.Press("id:retry-chat")
	app.WaitFor("id:retry-chat-loading", time.Second)
	f.retries <- errors.New("会话仍在使用")
	app.WaitFor("text:会话仍在使用", time.Second)
	app.Find("text:原窗口随后保存的新消息")
	app.Press("id:retry-chat")
	f.retries <- nil
	app.WaitFor("id:chat-input", time.Second)
	if app.Exists("id:locked-composer") {
		t.Fatal("released session remained locked")
	}
}

func TestLockedComposerPhoneLayoutAndBranch(t *testing.T) {
	testLockedComposerBranch(t, 320, true, "zh-CN")
}

func TestLockedComposerPhoneEnglish(t *testing.T) {
	testLockedComposerBranch(t, 320, false, "en-US")
}

func TestLockedComposerDesktopLayoutAndBranch(t *testing.T) {
	testLockedComposerBranch(t, 1000, false, "zh-CN")
}

func testLockedComposerBranch(t *testing.T, width core.Points, dark bool, locale string) {
	t.Helper()
	f := newLockedChatAPI()
	app, s := lockedConversation(t, f, width, true, dark, locale, "MacBook Pro")
	app.Settle()
	message := "请先在「MacBook Pro」的 Codex 中关闭此会话，才能在这里继续。"
	if locale == "en-US" {
		message = "Close this chat in Codex on “MacBook Pro” to continue here."
	}
	app.Find("id:locked-composer >> text:" + choose(locale == "en-US", "Open in another app", "已在另一个应用中打开"))
	hint := globalBounds(app.Find("text:" + message))
	retry := globalBounds(app.Find("id:retry-chat"))
	fork := globalBounds(app.Find("id:fork-chat"))
	card := globalBounds(app.Find("id:locked-composer"))
	if retry.Origin.X+retry.Size.Width > fork.Origin.X || fork.Origin.X+fork.Size.Width > card.Origin.X+card.Size.Width || hint.Size.Width <= 0 {
		t.Fatalf("actions did not fit %v: %v %v %v", card, hint, retry, fork)
	}
	if width < compactBreakpoint && retry.Origin.Y < hint.Origin.Y+hint.Size.Height || width >= compactBreakpoint && retry.Origin.X < hint.Origin.X+hint.Size.Width {
		t.Fatalf("actions overlapped hint: %v %v", hint, retry)
	}
	app.Screenshot(choose(width < compactBreakpoint, "locked-composer-phone", "locked-composer-desktop") + "-" + locale)
	app.Press("id:fork-chat")
	app.WaitFor("id:chat-input", time.Second)
	if len(f.forks) != 1 || <-f.forks != "demo-chat" || str(s.selected, "id") != "branch" {
		t.Fatal("fork did not open a new writable chat")
	}
	for _, ss := range s.sessions {
		if str(ss, "id") == "demo-chat" && str(ss, "writeAccess") != "readOnly" {
			t.Fatal("fork cleared the source lock")
		}
	}
}

func TestLockedComposerKeepsOrdinarySidebarStatus(t *testing.T) {
	var row string
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := sidebarInteractionFixture(cx)
		s.sessions[0]["writeAccess"] = "readOnly"
		row = sessionRowID("working", s.sessions[0])
		return s.directory(cx)
	}, nsgotest.Size(390, 720))
	app.Find("id:running-" + row)
	if app.Exists("id:codex-warning-" + row) {
		t.Fatal("sidebar displayed the writer warning")
	}
}

func TestProviderReadOnlyRejectionRestoresDraft(t *testing.T) {
	f := &retryMessageAPI{demoAPI: newDemoAPI(), requests: make(chan retryRequest, 2)}
	app, s := conversationFixture(t, f, 320, Object{}, true)
	row := Object{"id": "demo-chat", "providerId": "another-agent", "writeAccess": "writable"}
	app.Post(func() { s.selected = row; s.applyCataloguePage("another-agent", []Object{row}, true) })
	app.Type("id:chat-input", "  keep my draft  ")
	app.Press("id:send-message")
	app.WaitUntil(time.Second, func() bool { return len(f.requests) == 1 })
	req := <-f.requests
	req.result <- &control.ResponseError{Code: control.SessionReadOnly, Message: "native session is held"}
	app.WaitFor("id:locked-composer", time.Second)
	app.Find("text:消息仍会同步。恢复写入后，可以在这里继续对话。")
	if app.Exists("id:chat-input") || s.error != "" {
		t.Fatal("locked chat still offered input or a generic error")
	}
	app.Post(func() {
		s.applyEnvironmentPage("other-device", "another-agent", []Object{row}, true)
		s.applyCataloguePage("codex-app", []Object{{"providerId": "codex-app", "id": "demo-chat", "writeAccess": "writable"}}, true)
	})
	app.Settle()
	app.Find("id:locked-composer")
	app.Post(func() { s.applyCataloguePage("another-agent", []Object{row}, true) })
	app.WaitFor("id:chat-input", time.Second)
	if got := app.Find("id:chat-input").Text; got != "  keep my draft  " || len(f.requests) > 0 || len(s.outgoing[s.key()]) != 0 {
		t.Fatalf("draft after unlocking %q", got)
	}
}
