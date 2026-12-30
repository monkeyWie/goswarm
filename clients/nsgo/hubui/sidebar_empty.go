package hubui

import (
	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// Keep a settled guide mounted across presence and catalogue refreshes.
type sessionGuideStep struct {
	kind, target string
}

func (s *State) needsDesktopSetup() bool {
	s.read()
	return !s.api.CanHost() && flag(s.accountStatus, "linked") && len(s.devices) == 0 && len(s.accountDevices) == 0
}

func (s *State) emptySessionStep() sessionGuideStep {
	s.read()
	if s.cataloguePending() {
		return sessionGuideStep{kind: "loading"}
	}
	if s.needsDesktopSetup() {
		if s.accountOrigin == "" && s.accountStatusLoading {
			return sessionGuideStep{kind: "loading"}
		}
		if s.accountReadFailures > 0 {
			return sessionGuideStep{kind: "account-error"}
		}
		return sessionGuideStep{kind: "desktop-setup"}
	}
	allOffline := len(s.devices) > 0
	var failed string
	retrying := false
	connected, canCreate := false, false
	for _, d := range s.devices {
		id := str(d, "id")
		h := s.connections[id]
		if s.connectionReady(id) {
			if h != nil && h.issues["catalogue"] != "" {
				return sessionGuideStep{kind: "unavailable", target: id}
			}
			connected = true
			canCreate = canCreate || s.firstProjectAgent(id) != ""
		} else if online, known := s.deviceOnline(d); !known || online {
			allOffline = false
			if failed == "" && h != nil && h.issues["reconnect"] != "" {
				failed = id
				retrying = s.connectionRecovering(id) || flag(d, "accountMember") && !flag(d, "reconnectDisabled") && s.deviceListReady
			}
		}
	}
	switch {
	case canCreate:
		return sessionGuideStep{kind: "create"}
	case s.api.CanHost():
		return sessionGuideStep{kind: s.localAgentGuide()}
	case connected:
		return sessionGuideStep{kind: "remote-agent-setup"}
	case failed != "":
		if retrying {
			return sessionGuideStep{kind: "retrying", target: failed}
		}
		return sessionGuideStep{kind: "failed", target: failed}
	case allOffline:
		return sessionGuideStep{kind: "offline"}
	case len(s.devices) != 0 || len(s.accountDevices) != 0:
		return sessionGuideStep{kind: "devices"}
	default:
		return sessionGuideStep{kind: "pair"}
	}
}

func (s *State) localAgentGuide() string {
	providers := s.localProviders
	if len(providers) == 0 {
		providers = s.workspaces[control.LocalTarget].providers
		if len(providers) == 0 && !s.deviceListReady && s.presencePolling {
			return "loading"
		}
	}
	action := "install"
	for _, p := range providers {
		switch agentSetup(p) {
		case "disabled":
			return "enable"
		case "configure", "connecting", "":
			action = "configure"
		}
	}
	return action
}

func (s *State) emptyCatalogue(cx *core.Scope) core.Node {
	step := core.NewMemo(cx, s.emptySessionStep)
	return core.View{TestID: "session-list-placeholder", Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}), Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			l := locales.For(cx)
			state := step.Get()
			dialog := func() { s.dialog.Set(state.kind) }
			settings := func() { s.openSettings("agents") }
			details := func() { s.showConnectionDetails(cx, state.target) }
			switch state.kind {
			case "loading":
				return s.loadingRing("sessions-loading", l.SessionsLoading(), 16)
			case "unavailable":
				return core.Group{label(cx, l.SessionsUnavailable(), 13, true), button(cx, "empty-sessions-action", l.ViewDetails(), nil, "ghost", details)}
			case "account-error":
				return core.Group{label(cx, l.SessionsDevicesUnavailable(), 13, true), button(cx, "empty-account-action", l.RefreshAccountDevices(), nil, "ghost", s.refreshAccountStatus)}
			case "create":
				return sessionGuide(cx, "chat", l.NewSession(), l.SessionsCreateHint(), func() { s.openSessionCreation(nil) })
			case "install":
				return sessionGuide(cx, "agent", l.SessionsInstallAgent(), l.SessionsInstallHint(), settings)
			case "enable":
				return sessionGuide(cx, "agent", l.SessionsEnableAgent(), l.SessionsEnableHint(), settings)
			case "configure":
				return sessionGuide(cx, "agent", l.HomeConfigureAgents(), l.SessionsConfigureHint(), settings)
			case "desktop-setup":
				return sessionGuide(cx, "desktop", l.SessionsDesktopSetup(), l.SessionsSetupHint(), dialog)
			case "remote-agent-setup":
				return sessionGuide(cx, "agent", l.SessionsRemoteAgent(), l.SessionsRemoteHint(), dialog)
			case "offline":
				return sessionGuide(cx, "offline", l.SessionsOffline(), l.SessionsOfflineHint(), func() { s.dialog.Set("devices") })
			case "failed", "retrying":
				return sessionGuide(cx, "failed", l.SessionsFailed(), choose(state.kind == "retrying", l.SessionsRetryHint(), l.SessionsFailedHint()), details)
			case "devices":
				return sessionGuide(cx, "pair", l.SessionsConnect(), l.SessionsDevicesHint(), dialog)
			default:
				return sessionGuide(cx, "pair", l.SessionsConnect(), l.SessionsPairHint(), func() { s.scanned = nil; s.openDeviceAction("connect") })
			}
		}),
	}}
}

func sessionGuide(cx *core.Scope, art, title, hint string, open func()) core.Node {
	action := label(cx, title, 14, false)
	action.Style.FontWeight = core.FontWeightMedium
	action.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).readingText} }
	caption := label(cx, hint, 12, true)
	caption.Style.TextAlign, caption.Style.MaxWidth = core.TextAlignCenter, core.Pct(100)
	link := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(5, 10), CornerRadius: 9},
		StyleFunc: func() core.Style {
			hover := &core.Style{Background: palette(cx).selected}
			return core.Style{GroupStyle: &core.GroupStyle{Name: "guide", Hover: hover, FocusWithin: hover}}
		},
		Children: []core.Node{action, glyph(cx, lucide.ArrowRight, 15)}}
	return core.Scroll{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(284), FlexShrink: core.Shrink(1)}, Children: []core.Node{
		core.View{TestID: "session-guide", Style: core.Style{AlignItems: core.AlignCenter, Padding: core.Symmetric(6, 10)}, Children: []core.Node{
			core.View{TestID: "session-guide-action", Role: core.RoleButton, Label: title, Hint: hint,
				Style: core.Style{Group: "guide", AlignItems: core.AlignCenter, MaxWidth: core.Pct(100), MinHeight: core.Pt(44), CornerRadius: 10},
				StyleFunc: func() core.Style {
					return core.Style{Active: &core.Style{Opacity: core.Alpha(.72)}, FocusVisible: pressStyle(cx).FocusVisible}
				},
				OnPress: func(core.PressEvent) { open() }, Children: []core.Node{
					core.Show{When: func() bool { return cx.Env().Window().Height >= 380 }, Then: func(cx *core.Scope) core.Node {
						return sessionGuideArt(cx, art)
					}}, link, caption,
				}},
		}},
	}}
}
