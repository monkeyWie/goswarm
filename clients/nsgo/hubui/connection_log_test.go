package hubui

import (
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	qroute "github.com/monkeyWie/qent/route"
)

func TestReconnectDisablesCommandsWithStaleConnectedSnapshot(t *testing.T) {
	f := &retryProgressFixture{demoAPI: newDemoAPI(), steps: make(chan qroute.Progress, 8), finish: make(chan error, 1)}
	app, s := conversationFixture(t, f, 390, Object{}, true)
	app.Type("id:chat-input", "保留输入")
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:send-message").Props.Disabled })
	app.Post(func() { s.cx.Post(func() { s.reconnectDevice("demo-device") }) })
	app.WaitFor("id:connection-retrying", time.Second)
	if !app.Find("id:send-message").Props.Disabled {
		t.Fatal("stale connected snapshot enabled send while verifying transport")
	}
	f.finish <- nil
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:send-message").Props.Disabled })
	if app.Find("id:chat-input").Text != "保留输入" {
		t.Fatal("reconnect discarded draft")
	}
}

func TestRecoveryBackoffRemainsConnectingAndInitialFailureDoesNot(t *testing.T) {
	s := &State{api: newDemoAPI(), devices: []Object{{"id": "test", "connected": false, "autoReconnect": true}}}
	h := s.connection("test")
	h.established = true
	h.attempt = &connectAttempt{err: "network reset"}
	if s.connectionTitle("test") != locales.Current().ConnStatusConnecting() || s.connectionReady("test") {
		t.Fatal("backoff became unavailable or enabled commands")
	}
	h.established = false
	if s.connectionRecovering("test") {
		t.Fatal("first connection failure claimed automatic retry")
	}
}

func TestHostConnectionIndicatorReflectsAutomaticServiceRecovery(t *testing.T) {
	s := &State{api: newDemoAPI(), host: Object{}}
	for _, state := range []string{"connecting", "error", "connected", "stopped"} {
		s.host["network"] = Object{"state": state}
		want := state == "connecting" || state == "error"
		if s.connectionRecovering("") != want {
			t.Fatalf("host state %s has wrong recovery indicator", state)
		}
	}
}
