package hubui

import (
	"context"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type queuedEdit struct {
	key, id, version, original string
	attachments                int
	scheduled                  bool
	generation                 uint64
}

func queueActionSize(cx *core.Scope) core.Points {
	return choose(ui.Touch(cx) || !cx.Env().Desktop(), core.Points(44), 32)
}

func queueEditButton(cx *core.Scope, id string, disabled func() bool, edit func()) core.View {
	b := contextualIconButton(cx, id, locales.For(cx).QueueEdit(), lucide.Pencil, edit)
	size := queueActionSize(cx)
	b.Disabled = disabled
	b.Style.Width, b.Style.Height, b.Style.MinHeight = core.Pt(size), core.Pt(size), core.Pt(size)
	b.Style.Padding = core.All((size - 16) / 2)
	return b
}

func editableMessage(m Object) bool {
	status := str(m, "status")
	return !flag(m, "readOnly") && str(m, "editVersion") != "" && (status == "queued" || status == "paused")
}

func (s *State) loadScheduledEdit(row Object) {
	id, key, target, agent, session := str(row, "id"), s.key(), s.target, str(s.selected, "providerId"), str(s.selected, "id")
	generation := s.sessionGeneration
	s.quotaList.editRequest++
	request := s.quotaList.editRequest
	s.runActionResult(s.ctx, "quota-edit:"+key+":"+id, false, func(ctx context.Context) (any, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return rpc(ctx, s.api, target, agent, session, "quota.read", Object{"fresh": true, "params": Object{"id": id}})
	}, func(v any, err error) {
		if s.key() != key || s.sessionGeneration != generation || s.quotaList.editRequest != request || s.dialog.GetUntracked() != "" {
			return
		}
		detail := object(v)
		if err != nil || str(detail, "editVersion") == "" {
			s.showNotice(s.messages().QuotaEditReadFailed())
			s.refreshQuotaList()
			return
		}
		s.openQueuedEdit(Object{"id": id, "text": str(detail, "text"), "editVersion": str(detail, "editVersion"), "attachmentCount": number(detail, "attachmentCount")}, true)
	})
}

func (s *State) openQueuedEdit(m Object, scheduled bool) {
	s.quotaList.editRequest++ // A late read must not reopen the editor after dismissal.
	attachments := len(objects(m["attachments"]))
	if scheduled {
		attachments = int(number(m, "attachmentCount"))
	}
	s.queueEditor = &queuedEdit{key: s.key(), id: str(m, "id"), generation: s.sessionGeneration, version: str(m, "editVersion"), original: str(m, "text"), attachments: attachments, scheduled: scheduled}
	s.dialog.Set("queue-edit")
}

func (s *State) queueEditCurrent(e *queuedEdit) bool {
	s.read()
	if s.key() != e.key || s.sessionGeneration != e.generation {
		return false
	}
	if e.scheduled {
		for _, row := range s.quotaRows() {
			if str(row, "id") == e.id {
				return str(row, "status") == "waiting"
			}
		}
		return false
	}
	for _, m := range objects(object(s.transcript["queue"])["messages"]) {
		if str(m, "id") == e.id {
			return editableMessage(m) && str(m, "editVersion") == e.version
		}
	}
	return false
}

func (s *State) queuedEditDialog(cx *core.Scope, e *queuedEdit) core.Node {
	l := locales.For(cx)
	title := choose(e.scheduled, l.QuotaEditTitle(), l.QueueEditTitle())
	text := core.NewSignal(cx, e.original)
	problem := core.NewSignal(cx, "")
	blocked := core.NewSignal(cx, false)
	method := choose(e.scheduled, "quota.edit", "queue.edit")
	action := choose(e.scheduled, "quota-edit:", "queue:") + e.key + ":" + e.id
	busy := func() bool { return s.actionPending(action) }
	current := core.NewMemo(cx, func() bool { return s.queueEditCurrent(e) })
	cx.Effect(func() {
		s.read()
		if s.queueEditor == e && (s.key() != e.key || s.sessionGeneration != e.generation) && s.dialog.GetUntracked() == "queue-edit" {
			s.closeDialog()
		}
	})
	close := func() {
		if s.queueEditor == e && s.dialog.GetUntracked() == "queue-edit" && !busy() {
			s.queueEditor = nil
			s.closeDialog()
		}
	}
	cx.Cleanup(func() {
		if s.queueEditor == e && s.dialog.GetUntracked() != "queue-edit" {
			s.queueEditor = nil
		}
	})
	disabled := func() bool {
		if busy() || blocked.Get() || !current.Get() || !s.connected() || !e.scheduled && (!s.canWriteSession() || str(object(s.transcript["queue"]), "state") != "ready") {
			return true
		}
		v := text.Get()
		return v == e.original || e.attachments == 0 && strings.TrimSpace(v) == ""
	}
	save := func() {
		if disabled() || s.queueEditor != e || !s.queueEditCurrent(e) {
			return
		}
		target, agent, session := s.target, str(s.selected, "providerId"), str(s.selected, "id")
		next := text.GetUntracked()
		problem.Set("")
		s.runActionResult(s.ctx, action, false, func(ctx context.Context) (any, error) {
			return rpc(ctx, s.api, target, agent, session, method, Object{"text": next, "params": Object{"id": e.id, "version": e.version}})
		}, func(_ any, err error) {
			if s.key() == e.key && s.sessionGeneration == e.generation {
				if e.scheduled {
					s.refreshQuotaList()
				} else {
					s.refreshAfterSend(e.key, target, agent, session, true)
				}
			}
			if cx.Disposed() || s.queueEditor != e {
				return
			}
			switch {
			case err == nil:
				close()
			case control.OutcomeUnknown(err):
				blocked.Set(true)
				problem.Set(l.QueueEditUnknown())
			case control.ErrorCode(err) == control.TurnChanged:
				blocked.Set(true)
				problem.Set(l.QueueEditChanged())
			case control.ErrorCode(err) == control.QueueReference:
				problem.Set(l.QueueEditReference())
			default:
				problem.Set(l.QueueEditFailed())
			}
		})
	}
	field := editorInput{TestID: "queue-edit-input", Label: title, Value: text.Get, OnChange: func(v string) {
		text.Set(v)
		if !blocked.GetUntracked() {
			problem.Set("")
		}
	}, Multiline: true, AutoFocus: cx.Env().Desktop(), Disabled: busy,
		Style: core.Style{FontSize: 14, Padding: core.All(12), BorderWidth: 1, CornerRadius: 10, Width: core.Pct(100)},
		StyleFunc: func() core.Style {
			c := palette(cx)
			return textInputStyle(cx).Merge(core.Style{Height: core.Pt(min(220, max(96, cx.Env().Window().Height/4))), Background: c.canvas, BorderColor: c.border, Focus: &core.Style{BorderColor: c.focus}})
		}}
	body := []core.Node{field}
	if e.attachments > 0 {
		body = append(body, label(cx, l.QueueAttachmentCount(e.attachments), 12, true))
	}
	feedback := func() string {
		if msg := problem.Get(); msg != "" {
			return msg
		}
		if !busy() && !current.Get() {
			return l.QueueEditChanged()
		}
		return ""
	}
	body = append(body, core.Show{When: func() bool { return feedback() != "" }, Then: func(cx *core.Scope) core.Node {
		msg := dynamicText(cx, feedback, 13, true)
		msg.TestID, msg.Role = "queue-edit-error", core.RoleStatus
		return msg
	}})
	confirm := busyButton(cx, "queue-edit-save", l.DialogSave(), nil, "primary", busy, save).(core.View)
	confirm.Disabled = disabled
	dismiss := button(cx, "queue-edit-cancel", l.DialogCancel(), nil, "ghost", close).(core.View)
	dismiss.Disabled = busy
	return modalDialog(cx, ui.Dialog{TestID: "queue-edit-dialog", Title: title, Open: func() bool { return true }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			close()
		}
	},
		Style: core.Style{Width: core.Pt(480), MaxWidth: core.Pct(96), Gap: 12}, Children: body, Footer: []core.Node{dismiss, confirm}}, close)
}
