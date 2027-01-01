package hubui

import (
	"context"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Never pass progress text, transport labels or raw errors to the view.
type connectionNotice struct {
	routes      routeAttempts
	title, hint string
	offer       bool
}

func (s *State) panelPresence(id string, a *connectAttempt) string {
	d := s.networkDevice(id)
	status := s.presenceFor(d)
	if a != nil && a.presenceAt.After(time.Now().Add(-75*time.Second)) && a.presenceAt.Unix() > number(status, "checkedAt") {
		return a.availability
	}
	if online, known := status["online"].(bool); known && (online || !flag(d, "independentRoutes")) {
		return choose(online, "online", "offline")
	}
	return ""
}

func (s *State) connectionNotice(l locales.Messages, id string, a *connectAttempt) connectionNotice {
	if a != nil && a.active {
		if a.stage == "approval" {
			return connectionNotice{hint: choose(str(a.params, "password") != "", l.WebVerifyingPasswordPrompt(), l.WebApproveOnHostPrompt())}
		}
		return connectionNotice{hint: l.NetworkConnectingDevice(), routes: a.routes}
	}
	presence := s.panelPresence(id, a)
	if presence == "offline" {
		return connectionNotice{title: l.ConnErrHostOfflineTitle(), hint: l.ConnErrHostOfflineDesc()}
	}
	if a == nil || a.err == "" || a.err == context.Canceled.Error() {
		return connectionNotice{title: l.DeviceDisconnected(), hint: l.ConnErrGenericDesc()}
	}
	raw := strings.ToLower(a.err)
	var n connectionNotice
	locked := presence == "online" && s.connectionRelayPolicy(id, a) == "locked"
	switch {
	case strings.Contains(raw, "device_limit") || strings.Contains(raw, "远程访问受限"):
		n.title, n.hint = l.HostingLimited(), l.HostingWaiting()
	case strings.Contains(raw, "登录并绑定") || strings.Contains(raw, "account_required"):
		n.title, n.hint = l.ConnErrAccountRequiredTitle(), l.ConnErrAccountRequiredDesc()
	case strings.Contains(raw, "离线") || strings.Contains(raw, "offline"):
		n.title, n.hint = l.ConnErrHostOfflineTitle(), l.ConnErrHostOfflineDesc()
	case strings.Contains(raw, "找不到") || strings.Contains(raw, "device_not_found"):
		n.title, n.hint = l.ConnErrDeviceNotFoundTitle(), l.ConnErrDeviceNotFoundDesc()
	case strings.Contains(raw, "主机拒绝") || strings.Contains(raw, "授权被拒绝") || strings.Contains(raw, "密码错误") || strings.Contains(raw, "denied") || strings.Contains(raw, "wrong password") || strings.Contains(raw, "unauthorized"):
		n.title, n.hint = l.ConnErrUnauthorizedTitle(), l.ConnErrUnauthorizedDesc()
	case a.stage == "approval":
		n.title, n.hint = l.ConnErrApprovalTimeoutTitle(), l.ConnErrApprovalTimeoutDesc()
	case a.directory == "unreachable":
		n.title, n.hint = l.ConnErrServiceUnreachableTitle(), l.ConnErrServiceUnreachableDesc()
	case a.directory == "denied":
		n.title, n.hint = l.ConnErrServiceDeniedTitle(), l.ConnErrServiceDeniedDesc()
	case a.directory == "error":
		n.title, n.hint = l.ConnErrServiceErrorTitle(), l.ConnErrServiceErrorDesc()
	case a.signalAttempted && !a.signalObserved:
		n.title, n.hint = l.ConnErrSignalFailedTitle(), l.ConnErrSignalFailedDesc()
	case a.mode != nil && a.mode.RelayOnly():
		n.title, n.hint = l.ConnErrRelayFailedTitle(), l.ConnErrRelayFailedDesc()
		if locked && a.relayAccess == "locked" {
			n.hint, n.offer = l.PairedRelayRequired(), true
		}
	case a.stage == "verify" || a.stage == "handshake" || strings.Contains(raw, "配对验证失败") || strings.Contains(raw, "握手失败") || strings.Contains(raw, "handshake failed"):
		n.title, n.hint = l.ConnErrVerifyFailedTitle(), l.ConnErrVerifyFailedDesc()
	case a.directAttempted && !strings.Contains(raw, "connection lost") && !strings.Contains(raw, "连接已断开") && !strings.Contains(raw, "network is unreachable"):
		n.title, n.hint = l.ConnErrNoRelayPermTitle(), l.ConnErrNoRelayPermDesc()
		if locked {
			n.hint, n.offer = l.RelayBenefit(), true
		}
	default:
		n.title, n.hint = l.ConnErrGenericTitle(), l.ConnErrGenericDesc()
	}
	return n
}

func (s *State) connectionHeader(cx *core.Scope, id string, local bool, status func() string, ready func() bool, panelID string, close func()) core.Node {
	l := locales.For(cx)
	name := func() string {
		s.read()
		if local {
			return s.localDeviceName(cx)
		}
		if d := s.networkDevice(id); d != nil {
			return deviceName(d)
		}
		return l.NetworkDevice()
	}
	state := singleLine(cx, status, 13, true)
	state.TestID, state.Role = "network-state-device", core.RoleStatus
	dot := core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4}, StyleFunc: func() core.Style {
		c := palette(cx)
		return core.Style{Background: choose(ready(), c.brand, c.mutedText)}
	}}
	encrypted := core.Show{When: func() bool { return !local && id != "" && ready() }, Then: func(cx *core.Scope) core.Node {
		lock := glyph(cx, lucide.LockKeyhole, 12).(core.Icon)
		lock.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).mutedText} }
		text := label(cx, l.NetworkEncrypted(), 12, true)
		text.TestID = "connection-encryption"
		security := row(lock, text).(core.View)
		security.Style.Gap = 4
		return security
	}}
	details := row(row(dot, state), encrypted).(core.View)
	details.Style.Wrap = core.Wrap
	details.Style.Gap = 8
	target := choose(local, "local", id)
	icon := s.hostGlyph(cx, target, 22)
	icon.TestID = "connection-device-icon"
	return deviceDialogHeader(cx, panelID, icon, name, details, close)
}

func deviceDialogHeader(cx *core.Scope, panelID string, icon core.Node, deviceName func() string, details core.Node, close func()) core.Node {
	name := dynamicText(cx, deviceName, 17, false)
	name.TestID, name.Role, name.MaxLines = panelID+"-device-name", core.RoleHeader, 2
	name.Style.FontWeight = core.FontWeightSemibold
	nodes := []core.Node{
		core.View{Style: core.Style{Width: core.Pt(44), Height: core.Pt(44), CornerRadius: 13, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.Shrink(0)}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: []core.Node{icon}},
		core.View{Style: fill, Children: []core.Node{name, details}},
	}
	if !ui.Touch(cx) {
		nodes = append(nodes, dialogCloseButton(cx, panelID+"-close", close))
	}
	return core.View{TestID: panelID + "-close-header", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, FlexShrink: core.Shrink(0)}, Children: nodes}
}

func connectionMessage(cx *core.Scope, loading bool, notice func() connectionNotice) core.Node {
	v := core.View{TestID: "connection-message", Style: core.Style{Gap: 7, Padding: core.Symmetric(14, 6), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}}
	if loading {
		v.Children = append(v.Children, routeSearch(cx))
	} else {
		heading := dynamicText(cx, func() string { return notice().title }, 16, false)
		heading.Style.FontWeight = core.FontWeightSemibold
		heading.Style.TextAlign = core.TextAlignCenter
		heading.Style.MaxWidth = core.Pct(100)
		symbol := core.Dynamic(func(cx *core.Scope) core.Node {
			if notice().offer {
				return connectionDiagram(cx, false, true)
			}
			return glyph(cx, lucide.WifiOff, 24)
		})
		v.Children = append(v.Children, symbol, heading)
	}
	message := func() string { return notice().hint }
	if loading {
		l := locales.For(cx)
		// The scope owns the timer. Closing the sheet or completing a connection
		// stops rotation without changing the network race or delaying readiness.
		cursor := core.NewSignal(cx, 0)
		cx.Effect(func() {
			routes := notice().routes
			i := routes.next(cursor.Get())
			if i < 0 || ui.ReduceMotion(cx) {
				return
			}
			if next := routes.next(i + 1); next != i {
				cx.AfterFunc(300*time.Millisecond, func() { cursor.Set(next) })
			}
		})
		message = func() string {
			n := notice()
			if i := n.routes.next(cursor.Get()); i >= 0 {
				return l.NetworkAssigning(routeLabel(l, panelRoutes[i]))
			}
			return n.hint
		}
	}
	hint := dynamicText(cx, message, 14, true)
	hint.TestID = "connection-hint"
	if !loading {
		hint.Role = core.RoleStatus
	}
	hint.Style.TextAlign = core.TextAlignCenter
	hint.Style.MaxWidth = core.Pct(100)
	v.Children = append(v.Children, hint)
	return v
}
