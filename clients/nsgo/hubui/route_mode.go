package hubui

import (
	"strconv"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *State) preferredRelayOnly(id string) bool {
	if value, ok := s.cx.Storage().GetItem("pending-relay-only:" + id); ok {
		return value == "true"
	}
	return flag(s.networkDevice(id), "relayOnly")
}
func (a *connectAttempt) retryParams() Object {
	p := copyObject(a.params)
	if a.mode != nil {
		p["relayOnly"] = a.mode.RelayOnly()
	}
	return p
}

func (s *State) reconcileRouteMode(id string, a *connectAttempt, d Object) {
	if a.mode == nil || d == nil {
		return
	}
	applied, known := d["relayOnly"].(bool)
	if !known {
		applied = false
	}
	if applied == a.mode.RelayOnly() {
		s.cx.Storage().RemoveItem("pending-relay-only:" + id)
		return
	}
	// A click can arrive between publishing the verified peer and the UI callback.
	if err := s.cx.Storage().SetItem("pending-relay-only:"+id, strconv.FormatBool(a.mode.RelayOnly())); err != nil {
		s.showNotice(userErrorText(s.messages(), err))
		return
	}
	s.connectDevice(id, false, false)
}

func confirmRouteMode(cx *core.Scope, current func() bool, apply func(bool)) func(bool) {
	l := locales.For(cx)
	pending := false
	return func(on bool) {
		if pending || current() == on {
			return
		}
		pending = true
		action := choose(on, l.NetworkEnableRelay(), l.NetworkRestoreAuto())
		base.ShowAlertDialog(cx, base.AlertDialog{
			Title:         choose(on, l.NetworkConfirmRelay(), l.NetworkConfirmAuto()),
			Description:   choose(on, l.NetworkRelayHint(), l.NetworkAutoHint()),
			Actions:       []core.AlertAction{{Label: l.CancelRemoval(), Role: core.AlertCancel}, {Label: action}},
			CloseOnEscape: core.ToggleOn, CloseOnBackdropPress: core.ToggleOn,
		}, func(answer string) {
			pending = false
			if answer == action && current() != on {
				apply(on)
			}
		})
	}
}

func (s *State) routeModeSwitch(cx *core.Scope, id string, attempt func() *connectAttempt) ui.Switch {
	title := locales.For(cx).NetworkRelayOnly()
	currentAttempt := func() *connectAttempt {
		if id != "" {
			return s.connection(id).attempt
		}
		return attempt()
	}
	check := func() bool {
		a := currentAttempt()
		s.read()
		if a != nil && a.mode != nil && (id == "" || a.active) {
			return a.mode.RelayOnly()
		}
		return s.preferredRelayOnly(id)
	}
	// A plan change may revoke relay access while a forced preference is on.
	// Always leave a way to go back to automatic selection.
	disabled := func() bool { return !check() && s.connectionRelayPolicy(id, currentAttempt()) == "locked" }
	onChange := func(on bool) {
		if on && disabled() {
			return
		}
		a := currentAttempt()
		if id != "" {
			if err := cx.Storage().SetItem("pending-relay-only:"+id, strconv.FormatBool(on)); err != nil {
				s.showNotice(userErrorText(s.messages(), err))
				return
			}
		}
		if a != nil && a.mode != nil && (a.active || id == "") {
			a.mode.Set(on)
			a.directAttempted = false
			a.routes = routeAttempts{}
			s.changed()
			return
		}
		if flag(s.networkDevice(id), "connected") || s.connectionRecovering(id) {
			s.connectDevice(id, false, !flag(s.networkDevice(id), "connected") && !flag(s.networkDevice(id), "autoReconnect"))
		} else {
			s.changed()
		}
	}
	return ui.Switch{TestID: "connection-relay-only", Label: title, Checked: check, Disabled: disabled, OnChange: confirmRouteMode(cx, check, onChange)}
}
