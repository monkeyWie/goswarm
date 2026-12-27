package hubui

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func exampleProfile() composerReference {
	r := profileReference(control.ComposerTarget{Device: "local", Agent: "codex-app", Profile: strings.Repeat("a", 32) + "." + strings.Repeat("b", 32), Name: "最强大脑"})
	r.Host = "demo-device"
	return r
}

func TestTargetPromptProjection(t *testing.T) {
	r := exampleProfile()
	manual := (provider.PromptRoute{Agent: r.Target.Agent, Device: r.Target.Device, Profile: r.Target.Profile}).Expand(r.Label, false)
	raw := "🙂 @main.go 手打 " + manual + "\n请 " + r.Label + " 审查 **变更**，还有 " + r.Label
	text := "   " + raw + "  "
	r.Offset = strings.Index(text, "请 ") + len("请 ")
	refs := composerReferences{{Kind: "file", Label: "@main.go", Offset: strings.Index(text, "@"), Path: "src/main.go"}, r}
	d := draftState{Text: text, References: refs, History: &switchHistory{Messages: []quotedMessage{{Role: "assistant", Text: "old"}}}}
	p := d.submission()
	if len(p.spans) != 2 || p.spans[0].Kind != "file" || p.spans[1].Kind != "profile" || p.spans[1].Target != 1 || strings.Count(p.text, `profile="`+r.Target.Profile+`"`) != 1 {
		t.Fatalf("controller expanded target or lost selection: text=%q spans=%+v", p.text, p.spans)
	}
	extra := quotaDraftPayload(d)
	if extra["text"] != p.text || !reflect.DeepEqual(extra["promptSpans"], p.spans) {
		t.Fatal("scheduled submission lost ranges")
	}
	// Simulate the execution host expanding the target with a future wording
	// while preserving the manually pasted text untouched.
	futureExpanded := r.Label + " (Future Host Wording v2, profile=" + r.Target.Profile + ")"
	hostText := p.text[:p.spans[1].Start] + futureExpanded + p.text[p.spans[1].End:]
	hostSpans := provider.PromptSpans{
		p.spans[0],
		{Start: p.spans[1].Start, End: p.spans[1].Start + len(futureExpanded), Label: r.Label, Kind: "profile", Agent: r.Target.Agent, Device: r.Target.Device},
	}
	item := Object{"id": "u", "role": "user", "text": hostText + "\n", "promptSpans": hostSpans}
	encoded, _ := json.Marshal(outgoingTranscript(item))
	var transcript Object
	if err := json.Unmarshal(encoded, &transcript); err != nil {
		t.Fatal(err)
	}
	row := messages(transcript)[0]
	if got := messageCopyText(row); got != raw {
		t.Fatalf("copy changed draft: %q", got)
	}
	if !matchesOutgoing(&outgoingMessage{Text: p.text, PromptSpans: p.spans}, row) ||
		matchesOutgoing(&outgoingMessage{Text: raw}, row) {
		t.Fatal("delivery did not match host-expanded echo against structured outgoing spans")
	}
	delete(item, "promptSpans")
	unannotated := messages(outgoingTranscript(item))[0]
	if got := displayText(unannotated); got != hostText+"\n" {
		t.Fatal("manual input was interpreted as a selection")
	}
	if matchesOutgoing(&outgoingMessage{Text: p.text, PromptSpans: p.spans}, unannotated) {
		t.Fatal("matched unannotated plain message against structured target")
	}
	doc := (messageLinks{}).userDocument(hostText, hostSpans)
	if got := doc.PlainText(); strings.Count(got, `profile="`+r.Target.Profile+`"`) != 1 || strings.Contains(got, "Future Host Wording") || targetSlot.Pattern.MatchString(got) {
		t.Fatalf("manual command was hidden, future expansion leaked, or slot escaped: %q", got)
	}
}

func TestTargetReferenceRetry(t *testing.T) {
	f := &retryMessageAPI{demoAPI: newDemoAPI(), requests: make(chan retryRequest, 3)}
	app, s := conversationFixture(t, f, 390, Object{}, true)
	r := exampleProfile()
	r.Offset = len("安排 ")
	draft := "安排 " + r.Label + " 看一下"
	app.Post(func() {
		s.changeDraft(draft)
		s.setReferences(false, composerReferences{r})
		s.uploads = []*Upload{{ID: "upload", Name: "spec.md", MIME: "text/plain", Status: "ready", SHA256: "fixture"}}
		s.changed()
	})
	app.Settle()
	app.Press("id:send-message")
	app.WaitUntil(time.Second, func() bool { return len(f.requests) == 1 })
	first := <-f.requests
	spans, _ := first.params["promptSpans"].(provider.PromptSpans)
	targets, _ := first.params["targets"].([]control.ComposerTarget)
	if str(first.params, "text") != draft || len(targets) != 1 || targets[0].Profile != r.Target.Profile || len(spans) != 1 || spans[0].Target != 1 || spans[0].Kind != "profile" {
		t.Fatalf("missing original target: %+v", first.params)
	}
	first.result <- errors.New("fixture refusal")
	app.WaitFor("id:message-reference-profile", time.Second)
	id := previewValue(app, func() string { return s.outgoing[s.key()][0].ID })
	app.WaitFor("id:retry-message-"+id, time.Second)
	app.Press("id:copy-message-" + id)
	if nsgotest.Target() == "" && app.Clipboard != draft {
		t.Fatalf("wrong copy: %q", app.Clipboard)
	}
	app.Post(func() {
		// Rehydrate the failed delivery just as restoring a cached transcript does.
		b, _ := json.Marshal(s.outgoing[s.key()])
		delete(s.outgoing, s.key())
		s.restoreOutgoing(Object{"localMessages": json.RawMessage(b)})
		s.reconcileOutgoing(time.Now())
		s.rebuildMessages()
		s.changeDraft("新草稿")
		s.model = "new-model"
		s.changed()
	})
	app.Settle()
	app.Press("id:retry-message-" + id)
	app.WaitUntil(time.Second, func() bool { return len(f.requests) == 1 })
	retry := <-f.requests
	if !reflect.DeepEqual(first.params, retry.params) {
		t.Fatal("retry changed the command, references, attachments or model")
	}
	retry.result <- nil
	app.WaitForGone("id:send-loading", time.Second)
	app.Post(func() {
		expanded := (provider.PromptRoute{Agent: r.Target.Agent, Device: r.Target.Device, Profile: r.Target.Profile}).Expand(r.Label, false)
		hostText := "安排 " + expanded + " 看一下"
		hostSpans := provider.PromptSpans{{Start: len("安排 "), End: len("安排 " + expanded), Label: r.Label, Kind: "profile", Agent: r.Target.Agent, Device: r.Target.Device}}
		s.setTranscript(outgoingTranscript(Object{"id": "echo", "role": "user", "text": hostText + "\n", "promptSpans": hostSpans, "attachments": []Object{{"sha256": "fixture", "name": "spec.md", "kind": "file"}}}))
		s.changed()
	})
	app.Settle()
	if len(s.messageRows) != 1 || s.messageRows[0].ID != "turn|echo" || messageCopyText(s.messageRows[0]) != draft || s.draft.GetUntracked() != "新草稿" {
		t.Fatal("echo duplicated the bubble or retry consumed the new draft")
	}
	app.Find("id:message-reference-profile")
}

func TestTargetBubbleDesktop(t *testing.T) { testTargetBubble(t, false) }
func TestTargetBubblePhone(t *testing.T)   { testTargetBubble(t, true) }
func testTargetBubble(t *testing.T, phone bool) {
	width := core.Points(890)
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}
	if phone {
		width = 320
		env.OS = core.OSAndroid
		env.Idiom = core.IdiomPhone
		env.Dark = true
	}
	r := exampleProfile()
	a := composerReference{Kind: "agent", Label: "#Claude Code · MacBook Air", Target: &control.ComposerTarget{Agent: "claude-code", Device: "peer"}}
	d := composerReference{Kind: "device", Label: "#MacBook Air", Target: &control.ComposerTarget{Device: "peer"}}
	const draft = "请 #最强大脑 和 #Claude Code · MacBook Air 复核一下方案，再到 #MacBook Air 上确认。\n这里的 #最强大脑 是手打的。"
	refs := composerReferences{r, a, d}
	for i := range refs {
		refs[i].Offset = strings.Index(draft, refs[i].Label)
	}
	p := refs.prompt(draft)
	if len(p.spans) != 3 {
		t.Fatalf("missing spans: %d", len(p.spans))
	}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := workspaceLayoutFixture(cx)
		if phone {
			s.setAppearance("dark")
		}
		s.width.Set(width)
		s.setTranscript(outgoingTranscript(Object{"id": "refs", "role": "user", "text": p.text, "promptSpans": p.spans}))
		return core.View{Style: fill, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).background} }, Children: []core.Node{s.conversation(cx, phone)}}
	}, nsgotest.Size(width, 640), nsgotest.Environment(env))
	for _, kind := range []string{"profile", "agent", "device"} {
		id := "id:message-reference-" + kind
		app.WaitFor(id, time.Second)
		b := globalBounds(app.Find(id))
		if b.Origin.X < 0 || b.Origin.X+b.Size.Width > width {
			t.Fatalf("%s clipped: %v", kind, b)
		}
	}
	app.Screenshot(choose(phone, "target-phone", "target-desktop"))
	if nsgotest.Target() == "" {
		app.Press("id:copy-message-turn|refs")
		if app.Clipboard != draft {
			t.Fatalf("wrong clipboard: %q", app.Clipboard)
		}
	}
}

func TestTargetInlineCodeKeepsLabel(t *testing.T) {
	r := exampleProfile()
	r.Offset = 1
	text := "`" + r.Label + "`"
	p := composerReferences{r}.prompt(text)
	if got := (messageLinks{}).userDocument(p.text, p.spans).PlainText(); got != r.Label {
		t.Fatalf("literal changed: %q", got)
	}
	if (provider.PromptSpans{{Start: 0, End: len(text), Label: "#manually written"}}).PlainText(text) != text {
		t.Fatal("bad span hid text")
	}
}

func TestTargetSelectionCopy(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("requires headless range replay")
	}
	r := exampleProfile()
	r.Offset = 4
	p := composerReferences{r}.prompt("ask " + r.Label + " now")
	app, _ := markdownSelectionFixture(t, outgoingTranscript(Object{"id": "sample", "role": "user", "text": p.text, "promptSpans": p.spans}))
	app.Focus("id:copy-message-turn|sample")
	line := "text:ask "
	app.SelectTextRange("id:message-body-turn|sample", line, 0, line, 9)
	app.Key("mod+c")
	if app.Clipboard != "ask "+r.Label+" now" {
		t.Fatalf("copied %q", app.Clipboard)
	}
}
