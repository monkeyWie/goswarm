package hubui

import (
	"context"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/connectivity"
	qroute "github.com/monkeyWie/qent/route"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type connectionStep struct {
	qroute.Progress
	at time.Time
}

type connectAttempt struct {
	mode                            *connectivity.RouteMode
	probes                          qroute.ProbeNodes
	addresses                       qroute.CandidateAddresses
	candidates                      map[string]qroute.Progress
	directory, availability         connectionStep
	signalObserved, signalAttempted bool
	events                          []connectionStep
	target                          string
	complete                        bool
	savedPairing                    bool
	params                          Object
	cancel                          context.CancelFunc
	step                            qroute.Progress
	started, finished               time.Time
	active                          bool
	err                             string
}

func (s *State) connect(p Object) {
	if a := s.connectAttempt; a != nil && a.active {
		s.replaceDialog("connecting")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	ctx, mode := connectivity.WithRouteMode(ctx, flag(p, "relayOnly"))
	l := s.messages()
	a := &connectAttempt{mode: mode, params: copyObject(p), cancel: cancel, active: true, started: time.Now(), step: qroute.Progress{Stage: "service", Message: l.ConnStepService(), Timeout: qroute.StageTimeout}}
	a.inherit(s.connectAttempt)
	if s.connectAttempt != nil {
		a.record(qroute.Progress{ID: "retry", Stage: "retry", Message: l.ConnStepManualRetry(), State: "info"})
	}
	a.record(a.step)
	s.connectAttempt = a
	s.error = ""

	s.replaceDialog("connecting")
	s.changed()
	ctx = qroute.WithProgress(ctx, func(p qroute.Progress) {
		s.cx.Post(func() {
			if s.ctx.Err() == nil && a.complete && a.target != "" && s.connection(a.target).attempt != a {
				s.logConnection(a.target, p.Stage, p.Message, p.Detail, p.State)
				s.changed()
				return
			}
			if s.ctx.Err() != nil || (s.connectAttempt != a && (a.target == "" || s.connection(a.target).attempt != a)) || !a.active && !a.complete {
				return
			}
			a.record(p)
			s.changed()
		})
	})
	go func() {
		v, err := s.api.Call(ctx, "client.connect", a.params, "", nil)
		finished := time.Now()
		cancel()
		s.cx.Post(func() {
			if s.ctx.Err() != nil || s.connectAttempt != a || !a.active {
				return
			}
			a.finish(finished, err)
			if err != nil {
				a.err = err.Error()
				s.changed()
				return
			}
			a.complete = true
			s.closeDialog()
			devices := objects(v)
			for _, d := range devices {
				if str(d, "connectionId") == strings.NewReplacer(" ", "", "-", "").Replace(str(p, "code")) && str(d, "service") == str(p, "service") {
					a.target = str(d, "id")
					s.connection(a.target).attempt = a
					s.devicePairingVersion++
					s.acceptConnection(a.target, devices)
					if s.target != a.target {
						s.navigation.record(nil)
						s.restoreSession = nil
					}
					s.selectDevice(a.target)
					s.reconcileRouteMode(a.target, a, d)
					break
				}
			}
			s.changed()
			s.poll()
		})
	}()
}

func (s *State) closeConnectAttempt() {
	if a := s.connectAttempt; a != nil {
		if a.active {
			a.stop(s.messages().ConnStepCancelled())
		}
	}
	s.connectAttempt = nil
	s.closeDialog()
	s.changed()
}

func connectionFailure(l locales.Messages, a *connectAttempt) (string, string) {
	raw := strings.ToLower(a.err)
	switch {
	case strings.Contains(raw, "device_limit") || strings.Contains(raw, "远程访问受限"):
		return l.HostingLimited(), l.HostingWaiting()
	case strings.Contains(raw, "登录并绑定") || strings.Contains(raw, "account_required"):
		return l.ConnErrAccountRequiredTitle(), l.ConnErrAccountRequiredDesc()
	case strings.Contains(raw, "离线") || strings.Contains(raw, "host_offline") || strings.Contains(raw, "offline"):
		return l.ConnErrHostOfflineTitle(), l.ConnErrHostOfflineDesc()
	case strings.Contains(raw, "找不到") || strings.Contains(raw, "device_not_found"):
		return l.ConnErrDeviceNotFoundTitle(), l.ConnErrDeviceNotFoundDesc()
	case strings.Contains(raw, "主机拒绝") || strings.Contains(raw, "授权被拒绝") || strings.Contains(raw, "密码错误") || strings.Contains(raw, "denied") || strings.Contains(raw, "wrong password"):
		return l.ConnErrUnauthorizedTitle(), l.ConnErrUnauthorizedDesc()
	case a.mode != nil && a.mode.RelayOnly() && len(a.candidates) > 0:
		return l.ConnErrRelayFailedTitle(), l.ConnErrRelayFailedDesc()
	case strings.Contains(raw, "中继权限") || strings.Contains(raw, "不包含中继") || strings.Contains(raw, "relay access"):
		return l.ConnErrNoRelayPermTitle(), l.ConnErrNoRelayPermDesc()
	case a.step.Stage == "approval":
		return l.ConnErrApprovalTimeoutTitle(), l.ConnErrApprovalTimeoutDesc()
	case a.directory.Detail == "unreachable":
		return l.ConnErrServiceUnreachableTitle(), l.ConnErrServiceUnreachableDesc()
	case a.directory.Detail == "denied":
		return l.ConnErrServiceDeniedTitle(), l.ConnErrServiceDeniedDesc()
	case a.directory.Detail == "error":
		return l.ConnErrServiceErrorTitle(), l.ConnErrServiceErrorDesc()
	case a.signalAttempted && !a.signalObserved:
		return l.ConnErrSignalFailedTitle(), l.ConnErrSignalFailedDesc()
	case a.step.Stage == "direct":
		return l.ConnErrVerifyFailedTitle(), l.ConnErrVerifyFailedDesc()
	default:
		return l.ConnErrGenericTitle(), l.ConnErrGenericDesc()
	}
}

// Retain the preceding failure and node results when the user retries.
func (a *connectAttempt) inherit(previous *connectAttempt) {
	if previous == nil {
		return
	}
	a.events = append(a.events, previous.events...)
	if previous.err != "" {
		a.record(qroute.Progress{Stage: "retry", Message: locales.Current().ConnStepPrevFailed(), Detail: previous.err, State: "warning"})
	}
}

func (a *connectAttempt) record(p qroute.Progress) {
	if p.Stage == "address" {
		a.addresses.Observe(p.Address, nil)
		return
	}
	a.events = appendDiagnostic(a.events, p)
	a.probes.Observe(p)
	if p.Timeout > 0 {
		a.step = p
	}
	switch p.Stage {
	case "candidate":
		if a.candidates == nil {
			a.candidates = map[string]qroute.Progress{}
		}
		a.candidates[p.ID] = p
	case "directory":
		a.directory = connectionStep{p, time.Now()}
	case "directory-device":
		a.availability = connectionStep{p, time.Now()}
	case "signal":
		a.signalAttempted = true
		if p.ID == "signal" && p.State == "success" {
			a.signalObserved = true
		}
	}

}

func (s *State) connectAttemptView(cx *core.Scope) core.Node {
	return s.connectionPanel(cx, "", nil, true)
}

// Pairing, connection status and every retry share this one compact panel.
// Keep the outer dialog/sheet mounted while attempts start and finish so live
// route updates never replay entrance animations or discard scroll/disclosure state.
func (s *State) connectionPanel(cx *core.Scope, id string, fixed *connectAttempt, initial bool) core.Node {
	close := s.closeDialog
	if initial {
		close = s.closeConnectAttempt
	}
	attempt := func() *connectAttempt {
		if initial {
			if s.connectAttempt != nil {
				return s.connectAttempt
			}
			return fixed
		}
		if id != "" {
			if a := s.connection(id).attempt; a != nil {
				return a
			}
		}
		return fixed
	}
	msgs := locales.For(cx)
	d := ui.Dialog{TestID: choose(initial, "dialog-connecting", "dialog-connection-status"), Label: msgs.NetworkStatus(), Open: func() bool { return true }, NoCloseOnBackdropPress: !ui.Touch(cx) || initial,
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				close()
			}
		}, Style: core.Style{Width: core.Pt(448), MaxWidth: core.Pct(96)}}
	if ui.Touch(cx) {
		// Hold a consistent sheet height on mobile so route state transitions
		// and metrics updates never bounce the panel frame or footer actions.
		d.StyleFunc = func() core.Style {
			return core.Style{Height: core.Pt(min(core.Points(620), bottomSheetMaxHeight(cx)))}
		}
	}

	statusKind := core.NewMemo(cx, func() string {
		s.read()
		a := attempt()
		if a == nil {
			return ""
		}
		if a.active {
			if a.step.Stage == "approval" {
				return "approval:" + a.step.Message
			}
			return ""
		}
		if a.err != "" && a.err != context.Canceled.Error() {
			summary, hint := connectionFailure(msgs, a)
			return "error:" + summary + "\n" + hint
		}
		return ""
	})
	statusNote := core.Dynamic(func(cx *core.Scope) core.Node {
		v := statusKind.Get()
		if tip, ok := strings.CutPrefix(v, "approval:"); ok {
			return label(cx, tip, 12, true)
		}
		if errText, ok := strings.CutPrefix(v, "error:"); ok {
			summary, hint, _ := strings.Cut(errText, "\n")
			return core.View{Style: core.Style{Gap: 5, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.Symmetric(10, 4)}, Children: []core.Node{label(cx, summary, 13, false), label(cx, hint, 12, true)}}
		}
		return nil
	})
	ready := func() bool { s.read(); return id != "" && id != "local" && s.connectionReady(id) }
	diagnostics := core.NewSignal(cx, false)
	overview := func(cx *core.Scope) core.Node { return s.connectionOverview(cx, id, attempt) }
	d.Children = []core.Node{statusNote}
	if !initial && id != "" && id != "local" {
		d.Children = append(d.Children, s.relayService(cx, id, attempt), core.Show{When: ready, Then: func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{networkDisclosure(cx, core.NewSignal(cx, false), "network-details", msgs.DeviceConnectionDetails(), func(cx *core.Scope) core.Node { return s.networkDetails(cx, id) }), networkDisclosure(cx, diagnostics, "network-diagnostics", msgs.NetworkDiagnostics(), overview)}}
		}, Else: overview})
	} else {
		d.Children = append(d.Children, overview(cx))
	}

	actionMode := core.NewMemo(cx, func() string {
		s.read()
		a := attempt()
		switch {
		case a != nil && a.active:
			return "cancel"
		case initial && a != nil && !a.complete:
			return "connect-retry"
		case id != "" && (!ready() || diagnostics.Get() || len(s.connection(id).issues) > 0):
			return "connection-retry"
		default:
			return ""
		}
	})
	showEdit := core.NewMemo(cx, func() bool {
		s.read()
		a := attempt()
		return initial && a != nil && !a.active && !a.complete
	})
	hasControls := initial || fixed != nil || id != "" && id != "local"
	if hasControls {
		actions := []core.Node{}
		if initial {
			actions = append(actions, core.Show{When: showEdit.Get, Then: func(cx *core.Scope) core.Node {
				return button(cx, "connect-edit", msgs.NetworkEdit(), nil, "outline", func() {
					if a := attempt(); a != nil {
						s.scanned = a.retryParams()
					}
					s.connectAttempt = nil
					s.replaceDialog("connect")
				})
			}})
		}
		actions = append(actions, spacer())
		relay := s.routeModeSwitch(cx, id, attempt)
		actions = append(actions, core.Show{When: func() bool { return s.relayPolicy(id) != "locked" || relay.Checked() }, Then: func(cx *core.Scope) core.Node { return row(label(cx, relay.Label, 13, false), relay) }})
		actions = append(actions, core.Dynamic(func(cx *core.Scope) core.Node {
			switch actionMode.Get() {
			case "cancel":
				return button(cx, "connect-cancel", msgs.CancelRemoval(), nil, "outline", func() {
					if id != "" {
						s.cancelDeviceAttempt(id, msgs.ConnStepCancelled())
						s.connection(id).established = false
					} else if a := attempt(); a != nil {
						a.stop(msgs.ConnStepCancelled())
					}
					close()
					s.changed()
				})
			case "connect-retry":
				return button(cx, "connect-retry", msgs.NetworkRetry(), lucide.RefreshCw, "primary", func() {
					if a := attempt(); a != nil {
						s.connect(a.retryParams())
					}
				})
			case "connection-retry":
				return button(cx, "connection-retry", msgs.NetworkRetry(), lucide.RefreshCw, "primary", func() { s.reconnectDevice(id) })
			default:
				return nil
			}
		}))
		d.Footer = []core.Node{row(actions...)}
	}
	if !ui.Touch(cx) {
		d.Children = []core.Node{core.Scroll{TestID: "connection-body", Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{core.View{Style: core.Style{Gap: 12}, Children: d.Children}}}}
	}
	header := core.View{Style: core.Style{Gap: 10, FlexShrink: core.Shrink(0)}, Children: []core.Node{
		s.connectionHeader(cx, id, attempt, d.TestID, close),
		core.Show{When: func() bool {
			s.read()
			return id != "" && id != "local" && s.connectionReady(id)
		}, Then: func(cx *core.Scope) core.Node { return s.networkCard(cx, id) }},
	}}
	return modalWithHeader(cx, d, header)
}

func (a *connectAttempt) finish(at time.Time, err error) {
	a.active, a.complete, a.finished = false, err == nil, at
	if err != nil {
		a.err = err.Error()
	}
}

func (a *connectAttempt) stop(reason string) {
	a.finish(time.Now(), context.Canceled)
	a.record(qroute.Progress{ID: "cancel", Stage: "cancel", Message: reason, State: "info"})
	if a.cancel != nil {
		a.cancel()
	}
}

// Only an account-owned target shares the controller's plan. A manually
// paired computer can have entirely different relay access.
func (s *State) relayPolicy(id string) string {
	entry := s.accountComputer(id)
	if entry == nil || hostingBlocked(entry) || !flag(s.accountStatus, "linked") || str(entry, "service") != "https://goswarm.ai" || s.accountOrigin != str(entry, "service") {
		return ""
	}
	allowed, ok := object(s.accountStatus["limits"])["allowRelay"].(bool)
	if !ok {
		return ""
	}
	if allowed {
		return "available"
	}
	if str(s.accountStatus, "plan") == "free" {
		return "locked"
	}
	return ""
}
func (s *State) relayService(cx *core.Scope, id string, attempt func() *connectAttempt) core.Node {
	l := locales.For(cx)
	state := core.NewMemo(cx, func() string {
		policy := s.relayPolicy(id)
		if policy == "" {
			return ""
		}
		if s.connectionReady(id) {
			if strings.HasPrefix(s.networkValue(cx, id, "path"), "Relay") {
				return "active"
			}
			return policy
		}
		a := attempt()
		if policy != "locked" || a == nil || a.active || a.err == "" || s.networkOverview(id, a).device != "online" {
			return ""
		}
		summary, _ := connectionFailure(l, a)
		if summary == l.ConnErrNoRelayPermTitle() || summary == l.ConnErrVerifyFailedTitle() {
			return "offer"
		}
		return ""
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		v := state.Get()
		if v == "" {
			return nil
		}
		var action core.Node
		if v == "locked" || v == "offer" {
			action = button(cx, "relay-plans", l.RelayOffer(), lucide.ArrowUpRight, choose(v == "offer", "outline", "ghost"), func() {
				base.ShowAlertDialog(cx, base.AlertDialog{Title: l.NetworkRelayService(), Description: l.RelayBenefit(), Actions: []core.AlertAction{{Label: l.CancelRemoval(), Role: core.AlertCancel}, {Label: l.UpgradePlan()}}, CloseOnEscape: core.ToggleOn, CloseOnBackdropPress: core.ToggleOn}, func(answer string) {
					if answer == l.UpgradePlan() {
						s.plans()
					}
				})
			})
		} else {
			action = label(cx, choose(v == "active", l.RelayUsing(), l.RelayAvailable()), 13, true)
		}
		line := row(label(cx, l.NetworkRelayService(), 13, false), spacer(), action).(core.View)
		line.Style.Padding = core.Symmetric(0, 8)
		line.Style.MinHeight = core.Pt(40)
		if v == "offer" {
			return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{line, label(cx, l.RelayBenefit(), 12, true)}}
		}
		return line
	})
}
