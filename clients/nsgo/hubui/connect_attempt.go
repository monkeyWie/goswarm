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

type connectAttempt struct {
	routes                                           routeAttempts
	mode                                             *connectivity.RouteMode
	stage, directory, availability, relayAccess      string
	presenceAt                                       time.Time
	signalObserved, signalAttempted, directAttempted bool
	target                                           string
	complete                                         bool
	savedPairing                                     bool
	params                                           Object
	cancel                                           context.CancelFunc
	started, finished                                time.Time
	active                                           bool
	err                                              string
}

func (s *State) connect(p Object) {
	if a := s.connectAttempt; a != nil && a.active {
		s.replaceDialog("connecting")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	ctx, mode := connectivity.WithRouteMode(ctx, flag(p, "relayOnly"))
	a := &connectAttempt{mode: mode, params: copyObject(p), cancel: cancel, active: true, started: time.Now(), stage: "service"}
	s.connectAttempt = a
	s.error = ""

	s.replaceDialog("connecting")
	s.changed()
	ctx = s.observeConnection(ctx, a, func() bool { return s.connectAttempt == a })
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
				s.changed()
				return
			}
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
			a.stop()
		}
	}
	s.connectAttempt = nil
	s.closeDialog()
	s.changed()
}

// Consume only the state needed for the panel. The route pool owns all
// diagnostic data, including addresses, errors and per-dial history.
func (s *State) observeConnection(ctx context.Context, a *connectAttempt, current func() bool) context.Context {
	return qroute.WithProgress(ctx, func(p qroute.Progress) {
		switch p.Stage {
		case "candidate", "directory", "directory-device", "signal", "direct", "approval", "verify", "handshake", "network":
		default:
			return
		}
		s.cx.Post(func() {
			if s.ctx.Err() != nil || !a.active || !current() {
				return
			}
			if p.Timeout > 0 {
				a.stage = p.Stage
			}
			switch p.Stage {
			case "candidate":
				a.routes.observe(p.Path, p.State)
			case "directory":
				a.directory = p.Detail
			case "directory-device":
				a.availability, a.presenceAt = p.Detail, time.Now()
			case "signal":
				a.signalAttempted = true
				if p.ID == "signal" && p.State == "success" {
					a.signalObserved = true
				}
				if p.ID == "relay-access" {
					a.relayAccess = p.Detail
				}
			case "handshake":
				if p.State == "success" {
					a.availability, a.presenceAt = "online", time.Now()
				}
			case "direct":
				a.directAttempted = true
			}
			s.changed()
		})
	})
}

func (s *State) connectAttemptView(cx *core.Scope) core.Node {
	return s.connectionPanel(cx, "", nil, true)
}

// Pairing, connection status and every retry share this one compact panel.
// Keep the outer dialog/sheet mounted while attempts start and finish so live
// route updates never replay entrance animations or discard focus.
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
	local := !initial && (id == "local" || id == "" && s.api.CanHost())
	ready := core.NewMemo(cx, func() bool {
		s.read()
		if local {
			return str(object(s.host["network"]), "state") == "connected"
		}
		return id != "" && s.connectionReady(id)
	}).Get
	active := core.NewMemo(cx, func() bool { s.read(); a := attempt(); return a != nil && a.active })
	status := func() string {
		if ready() {
			return msgs.NetworkConnected()
		}
		if active.Get() || local && s.connectionRecovering("") {
			return msgs.NetworkChecking()
		}
		if !local {
			switch s.panelPresence(id, attempt()) {
			case "online":
				return msgs.NetworkDeviceOnline()
			case "offline":
				return msgs.NetworkOffline()
			}
		}
		return msgs.DeviceDisconnected()
	}
	header := s.connectionHeader(cx, id, local, status, ready, d.TestID, close)
	if local {
		d.Children = []core.Node{dynamicText(cx, func() string {
			s.read()
			if !ready() {
				if s.connectionRecovering("") {
					return msgs.NetworkReconnecting()
				}
				return msgs.HostingOff()
			}
			if len(objects(object(s.host["network"])["peers"])) == 0 {
				return msgs.NetworkNoPeers()
			}
			return msgs.NetworkRemoteActive()
		}, 14, true)}
		return modalWithHeader(cx, d, header)
	}
	notice := core.NewMemo(cx, func() connectionNotice {
		s.read()
		if ready() {
			return connectionNotice{}
		}
		return s.connectionNotice(msgs, id, attempt())
	})
	body := core.Show{When: ready, Then: func(cx *core.Scope) core.Node {
		return s.networkCard(cx, id)
	}, Else: func(cx *core.Scope) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node { return connectionMessage(cx, active.Get(), notice.Get) })
	}}
	d.Children = []core.Node{body}
	if !ui.Touch(cx) {
		d.Children = []core.Node{core.Scroll{TestID: "connection-body", Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: d.Children}}
	}
	if initial || id != "" {
		relay := s.routeModeSwitch(cx, id, attempt)
		action := func(cx *core.Scope, key, title, variant string, press func()) core.View {
			b := button(cx, key, title, nil, variant, press).(core.View)
			if ui.Touch(cx) {
				b.Style.MinHeight = core.Pt(44)
			}
			return b
		}
		viewPro := func() {
			s.replaceDialog(choose(initial, "pairing-plans", "connection-plans"))
		}
		// Keep the switch mounted as permissions change. The upgrade action is
		// separate so a disabled control cannot change routes or open billing.
		switchRow := core.Show{When: func() bool { return relay.Checked() || !notice.Get().offer && (ready() || !relay.Disabled()) }, Then: func(cx *core.Scope) core.Node {
			upgrade := core.Show{When: func() bool { return ready() && relay.Disabled() }, Then: func(cx *core.Scope) core.Node {
				return s.compactProButton(cx, "force-relay-plans", viewPro)
			}}
			return row(label(cx, relay.Label, 13, false), relay, upgrade)
		}}
		controls := core.Dynamic(func(cx *core.Scope) core.Node {
			if active.Get() {
				return action(cx, "connect-cancel", msgs.CancelRemoval(), "outline", func() {
					if id != "" {
						s.cancelDeviceAttempt(id)
						s.connection(id).established = false
					} else if a := attempt(); a != nil {
						a.stop()
					}
					close()
					s.changed()
				})
			}
			if initial {
				editConnection := func() {
					if a := attempt(); a != nil {
						s.scanned = a.retryParams()
					}
					s.connectAttempt = nil
					s.replaceDialog("connect")
				}
				retry := action(cx, "connect-retry", msgs.NetworkRetry(), choose(notice.Get().offer, "outline", "primary"), func() {
					if a := attempt(); a != nil {
						s.connect(a.retryParams())
					}
				})
				if !notice.Get().offer {
					return row(action(cx, "connect-edit", msgs.NetworkEdit(), "outline", editConnection), retry)
				}
				edit := contextualIconButton(cx, "connect-edit", msgs.NetworkEdit(), lucide.Pencil, editConnection)
				edit.Style.Width, edit.Style.Height = core.Pt(44), core.Pt(44)
				return row(edit, retry, s.compactProButton(cx, "relay-plans", viewPro))
			}
			if ready() {
				title := msgs.NetworkReconnect()
				b := action(cx, "connection-retry", title, "ghost", func() { s.reconnectDevice(id) })
				b.Style.Gap, b.Style.Padding = 5, core.Symmetric(0, 4)
				b.Children = []core.Node{glyph(cx, lucide.RefreshCw, 13), label(cx, title, 12, false)}
				return b
			}
			retry := action(cx, "connection-retry", msgs.NetworkRetry(), choose(notice.Get().offer, "outline", "primary"), func() { s.reconnectDevice(id) })
			if !notice.Get().offer {
				return retry
			}
			plans := button(cx, "relay-plans", s.upgradeTitle(cx), s.upgradeMark(), "primary", viewPro).(core.View)
			plans.Style.MinHeight = retry.Style.MinHeight
			plans.Style.Gap = 5
			retry.Style.FlexGrow, plans.Style.FlexGrow = 1, 1
			retry.Style.FlexBasis, plans.Style.FlexBasis = core.Pt(0), core.Pt(0)
			r := row(retry, plans).(core.View)
			r.Style.FlexGrow = 1
			return r
		})
		footer := row(switchRow, core.Show{When: func() bool { return !notice.Get().offer }, Then: func(*core.Scope) core.Node { return spacer() }}, controls).(core.View)
		footer.Style.Width = core.Pct(100)
		footer.Style.Wrap = core.Wrap
		footer.Style.JustifyContent = core.JustifyEnd
		if initial && ui.Touch(cx) {
			footer.Style.Direction = core.Column
			footer.Style.AlignItems = core.AlignStretch
			footer.Children = []core.Node{switchRow, controls}
		}
		d.Footer = []core.Node{footer}
	}
	return modalWithHeader(cx, d, header)
}

func (a *connectAttempt) finish(at time.Time, err error) {
	a.active, a.complete, a.finished = false, err == nil, at
	a.routes = routeAttempts{}
	if err != nil {
		a.err = err.Error()
	}
}

func (a *connectAttempt) stop() {
	a.finish(time.Now(), context.Canceled)
	if a.cancel != nil {
		a.cancel()
	}
}

func (s *State) connectionRelayPolicy(id string, a *connectAttempt) string {
	s.read()
	if id != "" && s.accountComputer(id) != nil {
		return s.relayPolicy(id)
	}
	if a == nil || !a.signalObserved {
		return ""
	}
	service := str(a.params, "service")
	if id != "" {
		service = str(s.networkDevice(id), "service")
	}
	if _, origin := s.accountEndpoint(); !isOfficialService(service) || !isOfficialService(origin) {
		return ""
	}
	return a.relayAccess
}

// Only an account-owned target shares the controller's plan. A manually
// paired computer can have entirely different relay access.
func (s *State) relayPolicy(id string) string {
	entry := s.accountComputer(id)
	if entry == nil || hostingBlocked(entry) || !s.hasOfficialAccount() || !isOfficialService(str(entry, "service")) {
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
