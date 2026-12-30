package hubui

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func (s *State) approvalCard(cx *core.Scope, a Object, rowIndex func() int) core.Node {
	if len(objects(a["questions"])) > 0 {
		return s.questionCard(cx, a, rowIndex)
	}
	return s.messageInset(cx, card(cx, label(cx, locales.For(cx).ApprovalTitle(), 14, false), s.approvalBody(cx, a)))
}

func (s *State) approvalBody(cx *core.Scope, a Object) core.Node {
	l := locales.For(cx)
	params, id := object(a["params"]), str(a, "id")
	title := str(params, "title")
	if title == "" {
		switch str(a, "method") {
		case "item/commandExecution/requestApproval":
			title = l.ApprovalCommand()
		case "item/fileChange/requestApproval":
			title = l.ApprovalFileChange()
		default:
			title = str(a, "method")
		}
	}
	body := []core.Node{label(cx, title, 14, false)}
	if reason := str(params, "reason"); reason != "" && reason != title {
		body = append(body, label(cx, reason, 13, true))
	}
	if command := str(params, "command"); command != "" && command != title {
		code := label(cx, command, 13, false)
		code.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).foreground, FontFamily: codeFont(cx)} }
		body = append(body, code)
	}

	key := s.approvalKey(a)
	busy := func() bool { return s.actionPending(key) }
	action := func(testID, title, style string, press func()) core.View {
		v := button(cx, testID, title, nil, style, press).(core.View)
		v.Busy = busy
		v.Disabled = func() bool { return busy() || !s.canWriteSession() || s.inApprovalBatch(a) }
		return v
	}
	options := objects(params["options"])
	for _, o := range options {
		style := choose(str(o, "kind") == "allow_once", "primary", "outline")
		choice := str(o, "id")
		body = append(body, action("approval-option-"+id+"-"+choice, str(o, "name"), style, func() { s.decision(a, choice) }))
	}
	if flag(params, "input") {
		value := core.NewSignal(cx, str(params, "value"))
		body = append(body, editorInput{
			TestID: "approval-input-" + id, Label: l.ApprovalInputLabel(), Value: value.Get, OnChange: value.Set, Multiline: true,
			Style: core.Style{MinHeight: core.Pt(72), MaxHeight: core.Pt(180)}, StyleFunc: func() core.Style { return textInputStyle(cx) },
		}, action("approval-submit-"+id, l.DialogSubmit(), "primary", func() { s.answerApproval(a, value.Get()) }))
	} else if len(options) == 0 {
		allow := action("approve-"+id, l.ApprovalAllowOnce(), "primary", func() { s.decision(a, "accept") })
		deny := action("deny-"+id, l.DialogDeny(), "outline", func() { s.decision(a, "decline") })
		body = append(body, row(allow, deny))
	}
	body = append(body, core.Show{When: busy, Then: func(cx *core.Scope) core.Node {
		return row(actionSpinner(cx, "approval-loading-"+id, l.ApprovalSubmitting(), false, 16), label(cx, l.ApprovalSubmittingEllipsis(), 12, true))
	}})
	return core.View{Style: core.Style{Gap: 8}, Children: body}
}

func isPermission(a Object) bool {
	params := object(a["params"])
	if len(objects(a["questions"])) > 0 || flag(params, "input") {
		return false
	}
	// Generic selection prompts also use options, without permission kinds.
	options := objects(params["options"])
	return len(options) == 0 || slices.ContainsFunc(options, func(o Object) bool { return str(o, "kind") != "" })
}

func permissionRequests(active []Object) []Object {
	var requests []Object
	for _, a := range active {
		if isPermission(a) {
			requests = append(requests, a)
		}
	}
	return requests
}

func approvalIndex(requests []Object, id string) int {
	return slices.IndexFunc(requests, func(a Object) bool { return str(a, "id") == id })
}

func (s *State) resetApprovals() {
	s.approvals, s.approvalPage, s.approvalBatch = nil, "", nil
}

// Keep the open request across refreshes. When it leaves, prefer its successor.
func (s *State) updateApprovalPage(active []Object) {
	requests := permissionRequests(active)
	if len(requests) == 0 {
		s.approvalPage = ""
		return
	}
	if approvalIndex(requests, s.approvalPage) >= 0 {
		return
	}
	index := approvalIndex(permissionRequests(s.approvals), s.approvalPage)
	if index < 0 || index >= len(requests) {
		index = 0
	}
	s.approvalPage = str(requests[index], "id")
}

// Only use an explicit one-shot grant. Option IDs are opaque to the controller.
func allowOnce(a Object) string {
	if !isPermission(a) {
		return ""
	}
	options := objects(object(a["params"])["options"])
	if len(options) == 0 {
		switch str(a, "method") {
		case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
			return "accept"
		}
	}
	var choice string
	for _, o := range options {
		if str(o, "kind") == "allow_once" {
			if choice != "" || str(o, "id") == "" {
				return ""
			}
			choice = str(o, "id")
		}
	}
	return choice
}

func (s *State) inApprovalBatch(a Object) bool {
	return approvalIndex(s.approvalBatch, str(a, "id")) >= 0
}

func (s *State) canApproveAll(requests []Object) bool {
	s.read()
	if len(requests) < 2 || len(s.approvalBatch) > 0 || !s.canWriteSession() {
		return false
	}
	for _, a := range requests {
		if allowOnce(a) == "" || s.actionPending(s.approvalKey(a)) {
			return false
		}
	}
	return true
}

// Submit serially, checking the original snapshot before each write. Requests
// arriving while a decision is in flight require another explicit action.
func (s *State) submitNextApproval() {
	for len(s.approvalBatch) > 0 && s.canWriteSession() {
		a := s.approvalBatch[0]
		i := approvalIndex(s.approvals, str(a, "id"))
		if i >= 0 && reflect.DeepEqual(s.approvals[i], a) {
			s.submitApproval(a, Object{"decision": allowOnce(a)}, true)
			return
		}
		s.approvalBatch = s.approvalBatch[1:]
	}
	s.approvalBatch = nil
}

func (s *State) permissionCard(cx *core.Scope) core.Node {
	l := locales.For(cx)
	requests := core.NewMemoFunc(cx, func() []Object {
		s.read()
		return permissionRequests(s.approvals)
	}, func(a, b []Object) bool { return reflect.DeepEqual(a, b) })
	index := core.NewMemo(cx, func() int {
		s.read()
		return max(0, approvalIndex(requests.Get(), s.approvalPage))
	})
	move := func(delta int) {
		i := index.Get() + delta
		if i >= 0 && i < len(requests.Get()) {
			s.approvalPage = str(requests.Get()[i], "id")
			s.changed()
		}
	}
	header := core.Show{When: func() bool { return len(requests.Get()) > 1 }, Else: func(cx *core.Scope) core.Node {
		return label(cx, l.ApprovalTitle(), 13, true)
	}, Then: func(cx *core.Scope) core.Node {
		prev := questionHeaderButton(cx, "approval-previous", l.ApprovalPrevious(), lucide.ChevronLeft, func() { move(-1) })
		next := questionHeaderButton(cx, "approval-next", l.ApprovalNext(), lucide.ChevronRight, func() { move(1) })
		prev.Disabled = func() bool { return index.Get() == 0 }
		next.Disabled = func() bool { return index.Get()+1 >= len(requests.Get()) }
		counter := dynamicText(cx, func() string { return fmt.Sprintf("%d/%d", index.Get()+1, len(requests.Get())) }, 13, true)
		all := core.Show{When: func() bool {
			return !slices.ContainsFunc(requests.Get(), func(a Object) bool { return allowOnce(a) == "" })
		}, Then: func(cx *core.Scope) core.Node {
			busy := func() bool { s.read(); return len(s.approvalBatch) > 0 }
			v := busyButton(cx, "approval-all", l.ApprovalAllowAll(), nil, "outline", busy, func() {
				items := requests.Get()
				if s.canApproveAll(items) {
					s.approvalBatch = items
					s.submitNextApproval()
				}
			}).(core.View)
			v.Disabled = func() bool { return !s.canApproveAll(requests.Get()) }
			return v
		}}
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{prev, counter, next, spacer(), all}}
	}}
	current := core.NewMemoFunc(cx, func() Object {
		items, i := requests.Get(), index.Get()
		if i >= len(items) {
			return nil
		}
		return items[i]
	}, func(a, b Object) bool { return reflect.DeepEqual(a, b) })
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if a := current.Get(); a != nil {
			return s.approvalBody(cx, a)
		}
		return nil
	})
	v := card(cx, header, body).(core.View)
	v.Style.Padding, v.Style.Gap = core.All(14), 10
	return s.messageInset(cx, v)
}
