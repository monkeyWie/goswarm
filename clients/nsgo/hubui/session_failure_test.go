package hubui

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type failedSubscriptionAPI struct {
	*independentStreamAPI
	blocked      bool
	failHistory  atomic.Bool
	historyErr   atomic.Value
	watchEpochs  chan string
	disconnected atomic.Bool
	reconnects   atomic.Int32
}

func (f *failedSubscriptionAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	switch method {
	case "client.list":
		return []Object{{"id": "demo-device", "connected": !f.disconnected.Load()}}, nil
	case "client.reconnect":
		f.reconnects.Add(1)
		f.disconnected.Store(false)
		return []Object{{"id": "demo-device", "connected": true}}, nil
	case "client.call":
		switch str(r, "method") {
		case "watch":
			select {
			case f.watchEpochs <- str(r, "epoch"):
			default:
			}
			if f.blocked {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			if f.disconnected.Load() {
				return nil, errors.New("设备离线")
			}
			return nil, errors.New("暂不支持测试 IPC 状态版本")
		case "transcript":
			if f.disconnected.Load() {
				return nil, errors.New("设备离线")
			}
			if f.failHistory.Swap(false) {
				if custom, ok := f.historyErr.Load().(string); ok && custom != "" {
					return nil, errors.New(custom)
				}
				return nil, errors.New("测试历史结构不支持")
			}
		}
	}
	return f.independentStreamAPI.Call(ctx, method, p, target, r)
}
func newFailedSubscriptionAPI(blocked bool) *failedSubscriptionAPI {
	return &failedSubscriptionAPI{independentStreamAPI: &independentStreamAPI{
		demoAPI: newDemoAPI(), snapshots: make(chan snapshotRequest, 4), events: make(chan Object, 8), approvalsStarted: make(chan struct{}),
	}, blocked: blocked, watchEpochs: make(chan string, 4)}
}
func TestInitialHistoryDoesNotWaitForFailedOrBlockedSubscription(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		name := "failed"
		if blocked {
			name = "blocked"
		}
		t.Run(name, func(t *testing.T) {
			f := newFailedSubscriptionAPI(blocked)
			app, s := conversationFixture(t, f, 390, nil, true)
			app.Post(func() {
				s.cx.Post(func() {
					// A cursor without its persisted messages cannot establish a baseline.
					s.streamKey, s.streamEpoch, s.streamCursor = s.key(), "missing-baseline", 100
					s.startSessionWatch()
				})
			})
			app.WaitUntil(time.Second, func() bool { return len(f.snapshots) > 0 && len(f.watchEpochs) > 0 })
			if epoch := <-f.watchEpochs; epoch != "" {
				t.Fatalf("resumed cursor without content: %s", epoch)
			}
			request := <-f.snapshots
			app.WaitFor("id:transcript-loading", time.Second)
			if app.Exists("id:transcript-syncing") {
				t.Fatal("initial loading duplicated catch-up dots")
			}
			request.fragments <- provider.Transcript{StreamEpoch: "history", Session: provider.Session{ID: "demo-chat"}, Turns: []provider.Turn{{ID: "t", Status: "completed", Items: []provider.Item{{ID: "a", Role: "assistant", Text: "独立历史第一条"}}}}}
			app.WaitFor("text:独立历史第一条", time.Second)
			app.WaitFor("id:transcript-syncing", time.Second)
			request.reply <- Object{"streamEpoch": "history", "streamCursor": 3, "turns": []Object{{"id": "t", "status": "completed", "items": []Object{{"id": "a", "role": "assistant", "text": "独立历史第一条"}}}}}
			app.WaitUntil(time.Second, func() bool { return !app.Exists("id:transcript-syncing") })
			app.Find("text:独立历史第一条")
			if f.reads.Load() != 1 {
				t.Fatalf("repeated initial history without live join: %d", f.reads.Load())
			}
		})
	}
}
func TestFailedHistoryKeepsLoadingAndAutoRetriesWhileConnected(t *testing.T) {
	f := newFailedSubscriptionAPI(true)
	f.historyErr.Store("设备读取连续 30 秒没有进展，已取消本次读取，请重试")
	f.failHistory.Store(true)
	app, s := conversationFixture(t, f, 390, nil, true)
	app.Post(func() { s.cx.Post(s.startSessionWatch) })
	app.WaitUntil(time.Second, func() bool { return s.stream != nil && s.stream.historyError != nil })
	spinnerID := app.Find("id:transcript-loading").ID
	app.Find("text:正在加载消息…")
	if app.Exists("id:transcript-network-error") || app.Exists("id:reconnect-transcript") || app.Exists("text:消息加载失败") || app.Exists("text:30 秒") {
		t.Fatal("connected stall failure replaced loading with an error or retry screen")
	}
	// Automatic retry should run after transient backoff (~0.8-1s) without any user tap.
	app.WaitUntil(3*time.Second, func() bool { return len(f.snapshots) > 0 })
	if app.Find("id:transcript-loading").ID != spinnerID {
		t.Fatal("automatic retry remounted the loading spinner")
	}
	request := <-f.snapshots
	request.reply <- Object{"streamEpoch": "history", "streamCursor": 1, "turns": []Object{{"id": "t", "status": "completed", "items": []Object{{"id": "a", "role": "assistant", "text": "自动重试已恢复"}}}}}
	app.WaitFor("text:自动重试已恢复", time.Second)
	if app.Exists("id:transcript-placeholder") {
		t.Fatal("successful history retained loading placeholder")
	}
	app.Screenshot("history-auto-retry-restored")
}

func TestDisconnectedEmptyTranscriptShowsNetworkErrorAndResumesLoading(t *testing.T) {
	for _, tc := range []struct {
		name, locale string
		dark         bool
		manual       bool
		wantError    string
		wantLoading  string
		wantButton   string
	}{
		{"zh-auto-recover", "zh-CN", true, false, "网络连接已断开，消息加载失败", "正在加载消息…", "重新连接"},
		{"en-manual-reconnect", "en-US", false, true, "Connection lost. Couldn’t load messages.", "Loading messages…", "Reconnect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFailedSubscriptionAPI(true)
			f.historyErr.Store("设备读取连续 30 秒没有进展，已取消本次读取，请重试")
			f.failHistory.Store(true)
			var s *State
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				cx.SetTheme(core.DefaultTheme())
				s = newState(cx, f)
				s.setAppearance(choose(tc.dark, "dark", "light"))
				s.width.Set(360)
				s.devices = []Object{{"id": "demo-device", "connected": true}}
				s.target = "demo-device"
				s.selected = Object{"id": "demo-chat", "providerId": "codex-app", "title": "演示对话"}
				return s.conversation(cx, true)
			}, nsgotest.Size(360, 800), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: tc.locale, Dark: tc.dark}))

			// 1. Connected + 30s stall stays in loading.
			app.Post(func() { s.cx.Post(s.startSessionWatch) })
			app.WaitUntil(time.Second, func() bool { return s.stream != nil && s.stream.historyError != nil })
			app.Find("id:transcript-loading")
			app.Find("text:" + tc.wantLoading)

			// 2. Network disconnects -> centered network error with reconnect button.
			f.disconnected.Store(true)
			app.Post(func() { s.cx.Post(s.pollPresence) })
			app.WaitFor("id:transcript-network-error", time.Second)
			app.Find("text:" + tc.wantError)
			btn := app.Find("id:reconnect-transcript")
			if app.Exists("id:transcript-loading") {
				t.Fatal("disconnected screen stayed in loading")
			}
			timeline := globalBounds(app.Find("id:timeline"))
			icon := globalBounds(app.Find("id:transcript-network-error"))
			btnBounds := globalBounds(btn)
			groupTop := icon.Origin.Y
			groupBottom := btnBounds.Origin.Y + btnBounds.Size.Height
			groupCenterY := (groupTop + groupBottom) / 2
			timelineCenterY := timeline.Origin.Y + timeline.Size.Height/2
			if math.Abs(float64(groupCenterY-timelineCenterY)) > 8 {
				t.Fatalf("network error not vertically centered: groupCenterY=%v timelineCenterY=%v", groupCenterY, timelineCenterY)
			}
			btnCenterX := btnBounds.Origin.X + btnBounds.Size.Width/2
			timelineCenterX := timeline.Origin.X + timeline.Size.Width/2
			if math.Abs(float64(btnCenterX-timelineCenterX)) > 2 {
				t.Fatalf("reconnect button not horizontally centered: btnCenterX=%v timelineCenterX=%v", btnCenterX, timelineCenterX)
			}
			if btnBounds.Origin.X < timeline.Origin.X || btnBounds.Origin.X+btnBounds.Size.Width > timeline.Origin.X+timeline.Size.Width {
				t.Fatalf("reconnect button overflowed phone viewport: %+v in %+v", btnBounds, timeline)
			}
			app.Screenshot("empty-transcript-disconnected-" + tc.name)

			// 3. Background automatic reconnect retry after a prior failure must not flicker loading.
			app.Post(func() {
				s.cx.Post(func() {
					h := s.connection("demo-device")
					h.retryFailures = 1
					h.reconnecting = true
					h.attempt = &connectAttempt{active: true, params: Object{"automatic": true}}
					s.changed()
				})
			})
			app.Settle()
			app.Find("id:transcript-network-error")
			if app.Exists("id:transcript-loading") {
				t.Fatal("background automatic retry after failure flickered back to loading")
			}
			app.Post(func() {
				s.cx.Post(func() {
					h := s.connection("demo-device")
					h.reconnecting = false
					h.attempt = nil
					s.changed()
				})
			})
			app.Settle()

			// 4. Connection recovers (either automatically via presence or via manual reconnect button) -> enters loading and fetches messages.
			if tc.manual {
				app.Press("id:reconnect-transcript")
			} else {
				f.disconnected.Store(false)
				app.Post(func() { s.cx.Post(s.pollPresence) })
			}
			app.WaitFor("id:transcript-loading", 2*time.Second)
			app.Find("text:" + tc.wantLoading)
			if app.Exists("id:transcript-network-error") {
				t.Fatal("recovered connection kept network error visible")
			}
			app.WaitUntil(2*time.Second, func() bool { return len(f.snapshots) > 0 })
			request := <-f.snapshots
			request.reply <- Object{"streamEpoch": "history", "streamCursor": 1, "turns": []Object{{"id": "t", "status": "completed", "items": []Object{{"id": "a", "role": "assistant", "text": "网络恢复后自动加载完成"}}}}}
			app.WaitFor("text:网络恢复后自动加载完成", time.Second)
			if app.Exists("id:transcript-placeholder") {
				t.Fatal("loaded conversation retained placeholder")
			}
		})
	}
}
func TestInitialHistoryRejectsReplacedStreamBoundary(t *testing.T) {
	f := &independentStreamAPI{demoAPI: newDemoAPI(), snapshots: make(chan snapshotRequest, 4), events: make(chan Object, 8), approvalsStarted: make(chan struct{})}
	app, s := conversationFixture(t, f, 390, nil, true)
	app.Post(func() { s.cx.Post(s.startSessionWatch) })
	app.WaitUntil(time.Second, func() bool { return len(f.snapshots) > 0 && s.stream.epoch == "live" })
	initial := <-f.snapshots
	f.events <- Object{"epoch": "replacement", "cursor": 0, "reset": true}
	app.WaitUntil(time.Second, func() bool { return s.stream.epoch == "replacement" })
	initial.reply <- Object{"streamEpoch": "live", "turns": []Object{{"id": "old", "status": "completed", "items": []Object{{"id": "a", "role": "assistant", "text": "旧流消息"}}}}}
	app.WaitUntil(time.Second, func() bool { return len(f.snapshots) > 0 })
	replacement := <-f.snapshots
	if app.Exists("text:旧流消息") {
		t.Fatal("superseded history committed")
	}
	replacement.reply <- Object{"streamEpoch": "replacement", "turns": []Object{{"id": "new", "status": "completed", "items": []Object{{"id": "b", "role": "assistant", "text": "新流消息"}}}}}
	app.WaitFor("text:新流消息", time.Second)
	if f.reads.Load() != 2 {
		t.Fatalf("replacement history looped: %d", f.reads.Load())
	}
}

func TestInitialHistoryBeforeLiveJoinCannotSkipTheOwnersSnapshot(t *testing.T) {
	f := &independentStreamAPI{demoAPI: newDemoAPI(), snapshots: make(chan snapshotRequest, 4), events: make(chan Object, 8), approvalsStarted: make(chan struct{})}
	app, s := conversationFixture(t, f, 390, nil, true)
	// Model an owner publishing its current state after the independent disk
	// history starts, before the live join returns its reset boundary.
	app.Post(func() {
		s.cx.Post(func() {
			ctx, cancel := context.WithCancel(s.ctx)
			s.watchCancel = cancel
			w := &sessionStream{s: s, ctx: ctx, target: s.target, provider: "codex-app", session: "demo-chat", key: s.key(), approvals: make(chan struct{}, 1)}
			s.stream = w
			w.startSnapshot()
			w.batch(Object{"epoch": "live", "cursor": 10, "reset": true})
		})
	})
	app.WaitUntil(time.Second, func() bool { return len(f.snapshots) > 0 })
	initial := <-f.snapshots
	initial.reply <- Object{"streamEpoch": "live", "streamCursor": 0, "turns": []Object{{"id": "t", "status": "completed", "items": []Object{{"id": "a", "role": "assistant", "text": "旧的持久化回复"}}}}}
	app.WaitUntil(time.Second, func() bool { return len(f.snapshots) > 0 })
	fresh := <-f.snapshots
	if app.Exists("text:旧的持久化回复") {
		t.Fatal("pre-join history skipped owner state")
	}
	fresh.reply <- Object{"streamEpoch": "live", "streamCursor": 10, "turns": []Object{{"id": "t", "status": "inProgress", "items": []Object{{"id": "a", "role": "assistant", "text": "App 当前最新回复"}}}}}
	app.WaitFor("text:App 当前最新回复", time.Second)
	if f.reads.Load() != 2 {
		t.Fatalf("join boundary failed to converge: %d", f.reads.Load())
	}
}
