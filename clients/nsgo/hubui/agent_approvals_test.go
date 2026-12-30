package hubui

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type agentApprovalAPI struct {
	*demoAPI
	input     bool
	decisions chan Object
}

func (a *agentApprovalAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.call" && str(r, "method") == "approvals" {
		params := Object{"title": "Agent permission", "options": []Object{{"id": "always", "name": "Always allow", "kind": "allow_always"}, {"id": "once", "name": "Allow once", "kind": "allow_once"}, {"id": "deny", "name": "Reject", "kind": "reject_once"}}}
		if a.input {
			params = Object{"title": "Your answer", "input": true, "value": "initial"}
		}
		return []Object{{"id": "approval", "sessionId": "demo-chat", "params": params}}, nil
	}
	if method == "client.call" && str(r, "method") == "decide" {
		a.decisions <- object(r["decision"])
		return nil, nil
	}
	return a.demoAPI.Call(ctx, method, p, target, r)
}
func TestAgentPermissionUsesExactOption(t *testing.T) {
	api := &agentApprovalAPI{demoAPI: newDemoAPI(), decisions: make(chan Object, 1)}
	app := startRenderedView(t, func(cx *core.Scope) core.Node { return RootWithAPI(cx, api, true) }, nsgotest.Size(390, 844))
	openDemoChat(t, app)
	app.WaitFor("id:approval-option-approval-once", 3*time.Second)
	if app.Exists("id:approve-approval") {
		t.Fatal("ACP permission fell back to generic allow button")
	}
	app.Press("id:approval-option-approval-once")
	select {
	case decision := <-api.decisions:
		if str(decision, "decision") != "once" {
			t.Fatalf("sent wrong permission: %v", decision)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("permission not submitted")
	}
}
func TestAgentTextInputUsesStructuredAnswer(t *testing.T) {
	api := &agentApprovalAPI{demoAPI: newDemoAPI(), input: true, decisions: make(chan Object, 1)}
	app := startRenderedView(t, func(cx *core.Scope) core.Node { return RootWithAPI(cx, api, true) }, nsgotest.Size(390, 844))
	openDemoChat(t, app)
	app.WaitFor("id:approval-input-approval", 3*time.Second)
	app.Clear("id:approval-input-approval")
	app.Type("id:approval-input-approval", "my answer")
	app.Press("id:approval-submit-approval")
	select {
	case decision := <-api.decisions:
		if str(decision, "decision") != "input" {
			t.Fatalf("not a text answer: %v", decision)
		}
		value := object(object(decision["answers"])["value"])
		answers := value["answers"].([]string)
		if len(answers) != 1 || answers[0] != "my answer" {
			t.Fatalf("wrong answer: %v", value)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("text answer not submitted")
	}
}

func commandApproval(id string) Object {
	return Object{"id": id, "method": "item/commandExecution/requestApproval", "params": Object{"command": "go test ./... -run Test" + id}}
}

func TestApprovalBatchUsesSnapshotAndExactOnceOption(t *testing.T) {
	app, s, f := feedbackFixture(t)
	first := commandApproval("first")
	second := Object{"id": "second", "params": Object{"title": "Edit file", "options": []Object{
		{"id": "always", "kind": "allow_always", "name": "Always"},
		{"id": "one", "kind": "allow_once", "name": "Once"},
	}}}
	input := Object{"id": "input", "params": Object{"input": true, "value": "original"}}
	app.Post(func() {
		s.setApprovals([]Object{first, second, input})
		s.changed()
	})
	app.WaitFor("text:1/2", time.Second)
	app.Type("id:approval-input-input", " draft")
	app.Press("id:approval-all")
	r := awaitFeedback(t, f)
	if r.params["approval"] != "first" || object(r.params["decision"])["decision"] != "accept" {
		t.Fatalf("wrong command decision %v", r.params)
	}
	app.WaitFor("id:approval-all-loading", time.Second)
	app.PressAt("id:approval-all", core.Point{X: 10, Y: 10})
	app.Press("id:approval-next")
	if !app.Find("id:approval-option-second-always").Props.Disabled || len(f.requests) != 0 {
		t.Fatal("batch allowed conflicting submissions")
	}
	app.Post(func() {
		s.setApprovals([]Object{first, second, input, commandApproval("late")})
		s.changed()
	})
	app.WaitFor("text:2/3", time.Second)
	r.result <- nil
	app.WaitFor("id:approval-loading-second", time.Second)
	r = awaitFeedback(t, f)
	if r.params["approval"] != "second" || object(r.params["decision"])["decision"] != "one" {
		t.Fatalf("wrong option decision %v", r.params)
	}
	r.result <- nil
	app.WaitFor("id:approve-late", time.Second)
	if len(f.requests) != 0 || app.Find("id:approve-late").Props.Disabled || app.Find("id:approval-input-input").Text != "original draft" {
		t.Fatal("new request or input was included in the batch or lost")
	}
}

func TestApprovalBatchStopsOnFailure(t *testing.T) {
	app, s, f := feedbackFixture(t)
	app.Post(func() {
		s.setApprovals([]Object{commandApproval("first"), commandApproval("second"), commandApproval("third")})
		s.changed()
	})
	app.WaitFor("id:approval-all", time.Second)
	app.Press("id:approval-all")
	awaitFeedback(t, f).result <- nil
	app.WaitFor("id:approval-loading-second", time.Second)
	next := awaitFeedback(t, f)
	next.result <- errors.New("fixture rejection")
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:approval-all").Props.Disabled })
	if len(f.requests) != 0 || app.Exists("id:approve-first") || !app.Exists("id:approve-second") || !app.Exists("text:1/2") {
		t.Fatal("batch continued after rejection or lost its place")
	}
	app.Press("id:deny-second")
	r := awaitFeedback(t, f)
	if r.params["approval"] != "second" || object(r.params["decision"])["decision"] != "decline" {
		t.Fatal("wrong request denied")
	}
	r.result <- nil
	app.WaitFor("id:approve-third", time.Second)
}

func TestApprovalQueueLayout(t *testing.T) {
	for _, tc := range []struct {
		locale, label string
		width         core.Points
		dark          bool
	}{{"zh-CN", "全部批准", 320, true}, {"en-US", "Allow all", 320, false}, {"en-US", "Allow all", 960, true}, {"zh-CN", "全部批准", 960, false}} {
		t.Run(fmt.Sprintf("%s-%g", tc.locale, tc.width), func(t *testing.T) {
			env := core.Environment{Locale: tc.locale, Dark: tc.dark, OS: core.OSMacOS, Idiom: core.IdiomDesktop}
			if tc.width < compactBreakpoint {
				env.OS, env.Idiom = core.OSAndroid, core.IdiomPhone
			}
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s := newState(cx, newDemoAPI())
				s.applyColors()
				s.width.Set(tc.width)
				s.target, s.selected = "demo-device", Object{"id": "demo-chat", "providerId": "codex-app"}
				s.devices = []Object{{"id": "demo-device", "connected": true}}
				s.applyCataloguePage("codex-app", []Object{s.selected}, false)
				s.setTranscript(Object{"turns": []Object{{"id": "turn", "status": "inProgress", "items": []Object{{"id": "user", "role": "user", "text": "Check the release build"}}}}})
				s.setApprovals([]Object{commandApproval("ReleaseSelectionAndFailureCases"), commandApproval("Build")})
				return s.conversation(cx, tc.width < compactBreakpoint)
			}, nsgotest.Size(tc.width, 720), nsgotest.Environment(env))
			app.WaitFor("text:"+tc.label, time.Second)
			next, all := app.Find("id:approval-next"), app.Find("id:approval-all")
			n, b := globalBounds(next), globalBounds(all)
			if next.Props.Label == "" || n.Origin.X+n.Size.Width > b.Origin.X || b.Origin.X+b.Size.Width > tc.width || b.Origin.Y < 0 {
				t.Fatalf("pager outside available space: %v %v", n, b)
			}
			app.Screenshot(fmt.Sprintf("approval-queue-%s-%g", tc.locale, tc.width))
			app.Press("id:approval-next")
			app.WaitFor("id:approve-Build", time.Second)
		})
	}
}

func TestApprovalBatchSkipsChangedAndExpiredRequests(t *testing.T) {
	app, s, f := feedbackFixture(t)
	first, second := commandApproval("first"), commandApproval("second")
	app.Post(func() {
		s.setApprovals([]Object{first, second, commandApproval("expired")})
		s.changed()
	})
	app.WaitFor("id:approval-all", time.Second)
	app.Press("id:approval-all")
	r := awaitFeedback(t, f)
	app.Post(func() {
		changed := Object{"id": "second", "params": Object{"title": "New permission", "options": []Object{
			{"id": "always", "kind": "allow_always", "name": "Always"},
			{"id": "deny", "kind": "reject_once", "name": "Deny"},
		}}}
		s.setApprovals([]Object{first, changed, commandApproval("new")})
		s.changed()
	})
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:approval-all") })
	r.result <- nil
	app.WaitFor("id:approval-option-second-always", time.Second)
	if app.Find("id:approval-option-second-always").Props.Disabled || app.Exists("id:approval-all") || len(f.requests) != 0 {
		t.Fatal("changed request must require manual review")
	}
}

func TestApprovalBatchStopsWhenLeavingSession(t *testing.T) {
	app, s, f := feedbackFixture(t)
	app.Post(func() {
		s.setApprovals([]Object{commandApproval("first"), commandApproval("second")})
		s.changed()
	})
	app.WaitFor("id:approval-all", time.Second)
	app.Press("id:approval-all")
	r := awaitFeedback(t, f)
	app.Post(func() { s.showHome() })
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:approval-all") })
	r.result <- nil
	app.WaitUntil(time.Second, func() bool { return previewValue(app, func() bool { return len(s.actions) == 0 }) })
	if len(f.requests) != 0 {
		t.Fatal("sent another approval after leaving the session")
	}
}
