package hubui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type editQueueAPI struct {
	*demoAPI
	original string
	edits    chan Object
}

func (f *editQueueAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.call" {
		switch str(r, "method") {
		case "quota.read":
			return Object{"text": f.original, "editVersion": "reservation", "attachmentCount": 1}, nil
		case "queue.edit", "quota.edit":
			f.edits <- r
			return nil, nil
		case "transcript":
			return nil, context.Canceled
		}
	}
	return f.demoAPI.Call(ctx, method, p, target, r)
}

func TestQueuedMessageEdit(t *testing.T) {
	for _, phone := range []bool{false, true} {
		t.Run(choose(phone, "phone", "desktop"), func(t *testing.T) {
			api := &editQueueAPI{newDemoAPI(), strings.Repeat("一段很长的文字。", 30) + "\n最后一行", make(chan Object, 4)}
			var s *State
			var mobile bool
			width := choose(phone, core.Points(320), 800)
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				mobile = isMobile(cx)
				s = newState(cx, api)
				s.applyColors()
				s.setAppearance(choose(phone, "dark", "light"))
				s.width.Set(width)
				s.target = "studio"
				s.devices = []Object{{"id": s.target, "connected": true}}
				s.selected = Object{"id": "session", "providerId": "zcode"}
				s.providers = []Object{{"id": "zcode", "capabilities": Object{"send": true, "queueInput": true}}}
				s.recordWriteAccess(s.target, "zcode", "session", writeAllowed)
				s.draft.Set("未发送的草稿")
				s.setQuotaRows([]Object{{"id": "later", "status": "waiting", "resetsAt": time.Now().Unix() + 3600, "text": "一段很长…"}})
				s.setTranscript(Object{"queue": Object{"state": "ready", "messages": []Object{
					{"id": "next", "status": "queued", "text": "排队内容", "editVersion": "first"},
					{"id": "locked", "status": "preparing", "text": "已开始", "editVersion": "second"},
				}}})
				return core.View{Style: fill.Merge(core.Style{JustifyContent: core.JustifyCenter}), StyleFunc: func() core.Style { return core.Style{Background: palette(cx).background} }, Children: []core.Node{s.messageQueueView(cx), s.quotaSendRows(cx), core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })}}
			}, nsgotest.Size(width, 620), nsgotest.Environment(core.Environment{OS: choose(phone, core.OSAndroid, core.OSMacOS), Idiom: choose(phone, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN", Dark: phone}), nsgotest.Measure())
			if app.Exists("id:queue-row-edit-locked") {
				t.Fatal("editing preparing input")
			}
			queued := globalBounds(app.Find("id:queue-row-edit-next"))
			scheduled := globalBounds(app.Find("id:quota-edit-later"))
			if queued.Size != scheduled.Size || queued.Origin.X != scheduled.Origin.X || mobile && queued.Size.Height < 44 {
				t.Fatalf("edit targets are inconsistent: %v, %v", queued, scheduled)
			}
			app.Screenshot("queue-actions-" + choose(phone, "phone", "desktop"))
			open := func() {
				app.Press("id:queue-row-edit-next")
				app.WaitFor("id:queue-edit-input", time.Second)
			}
			app.Press("id:queued-message-next")
			app.WaitFor("id:queue-edit-next", time.Second)
			app.Press("id:queue-edit-next")
			app.WaitFor("id:queue-edit-input", time.Second)
			app.Type("id:queue-edit-input", "取消")
			app.Press("id:queue-edit-cancel")
			app.WaitForGone("id:queue-edit-dialog", time.Second)
			if len(api.edits) != 0 {
				t.Fatal("cancel saved")
			}
			for _, scheduled := range []bool{false, true} {
				if scheduled {
					app.Press("id:quota-edit-later")
					app.WaitFor("id:queue-edit-input", time.Second)
				} else {
					open()
				}
				if app.Find("id:queue-edit-input").Text != choose(scheduled, api.original, "排队内容") {
					t.Fatal("missing original text")
				}
				app.Advance(300 * time.Millisecond)
				app.Screenshot("edit-" + choose(scheduled, "scheduled", "queued") + "-" + choose(phone, "phone", "desktop"))
				app.Clear("id:queue-edit-input")
				app.Type("id:queue-edit-input", "修改\n完成")
				app.Press("id:queue-edit-save")
				app.WaitForGone("id:queue-edit-dialog", time.Second)
				select {
				case r := <-api.edits:
					params := object(r["params"])
					if str(r, "method") != choose(scheduled, "quota.edit", "queue.edit") || str(r, "session") != "session" || str(r, "text") != "修改\n完成" || str(params, "id") != choose(scheduled, "later", "next") || str(params, "version") != choose(scheduled, "reservation", "first") {
						t.Fatal("wrong edit", r)
					}
				default:
					t.Fatal("not saved")
				}
				if previewValue(app, s.draft.GetUntracked) != "未发送的草稿" {
					t.Fatal("lost draft")
				}
			}
			open()
			app.Type("id:queue-edit-input", "保留")
			app.Post(func() {
				s.setTranscript(Object{"queue": Object{"state": "ready", "messages": []Object{}}})
				s.changed()
			})
			app.WaitFor("id:queue-edit-error", time.Second)
			if !app.Find("id:queue-edit-save").Props.Disabled || !strings.Contains(app.Find("id:queue-edit-input").Text, "保留") {
				t.Fatal("stale edit lost or remains writable")
			}
			app.Post(func() {
				s.sessionGeneration++
				s.selected = Object{"id": "different", "providerId": "zcode"}
				s.changed()
			})
			app.WaitForGone("id:queue-edit-dialog", time.Second)
		})
	}
}
