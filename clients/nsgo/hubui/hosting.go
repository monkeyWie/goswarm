package hubui

import (
	"strconv"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func hostingBlocked(d Object) bool { return flag(d, "disabled") || flag(d, "restricted") }
func (s *State) accountComputer(id string) Object {
	s.read()
	for _, d := range s.accountDevices {
		if str(d, "id") == id {
			return d
		}
	}
	return nil
}
func (s *State) localBlocked() bool {
	s.read()
	return flag(s.accountStatus, "hostDisabled") || flag(s.accountStatus, "hostRestricted")
}
func (s *State) plans() {
	s.cx.OpenURL("https://goswarm.ai/pricing", func(ok bool) {
		if !ok {
			s.showNotice(s.messages().OpenRemoteDesktopFailed())
		}
	})
}
func (s *State) setHosting(id, name string, on bool) {
	l := s.messages()
	prefix, origin := s.accountEndpoint()
	generation := s.accountGeneration
	entry := s.accountComputer(id)
	target := str(entry, "host")
	if id != "" && target == "" {
		return
	}
	apply := func() {
		_, current := s.accountEndpoint()
		if current != origin || s.accountGeneration != generation || id != "" && str(s.accountComputer(id), "host") != target {
			return
		}
		s.call("hosting:"+id, prefix+"hosting", Object{"enabled": on, "id": target, "service": origin, "name": s.clientName}, func(any) {
			s.refreshAccountStatus()
			s.showNotice(l.HostingUpdated())
		})
	}
	if on {
		apply()
		return
	}
	description := l.HostingWarning()
	if flag(entry, "restricted") || id == "" && flag(s.accountStatus, "hostRestricted") {
		description = l.HostingWaitOff()
	}
	base.ShowAlertDialog(s.cx, base.AlertDialog{Title: l.HostingConfirm(name), Description: description, Actions: []core.AlertAction{{Label: l.CancelRemoval(), Role: core.AlertCancel}, {Label: l.HostingStop()}}, CloseOnEscape: core.ToggleOn, CloseOnBackdropPress: core.ToggleOn}, func(answer string) {
		if answer == l.HostingStop() {
			apply()
		}
	})
}
func (s *State) hostingControl(cx *core.Scope) core.Node {
	l := locales.For(cx)
	return core.Show{When: func() bool {
		s.read()
		return flag(s.accountStatus, "linked") && s.accountStatus["hostDisabled"] != nil
	}, Then: func(cx *core.Scope) core.Node {
		toggle := ui.Switch{TestID: "allow-hosting", Label: l.AllowHosting(), Checked: func() bool { s.read(); return !flag(s.accountStatus, "hostDisabled") }, Disabled: func() bool { return s.actionPending("hosting:") }, OnChange: func(on bool) { s.setHosting("", s.localDeviceName(cx), on) }}
		usage := dynamicText(cx, func() string {
			s.read()
			total := number(object(s.accountStatus["limits"]), "maxHostDevices")
			if total == 0 {
				return ""
			}
			return l.HostingUsage(strconv.Itoa(int(number(s.accountStatus, "hostCount"))), strconv.Itoa(int(total)))
		}, 12, true)
		return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
			row(label(cx, l.AllowHosting(), 13, false), spacer(), toggle),
			row(core.Show{When: s.localBlocked, Then: func(cx *core.Scope) core.Node {
				return row(glyph(cx, lucide.Lock, 13), dynamicText(cx, func() string {
					s.read()
					return choose(flag(s.accountStatus, "hostDisabled"), l.HostingOff(), l.HostingLimited())
				}, 12, true))
			}}, usage),
			core.Show{When: s.localBlocked, Then: func(cx *core.Scope) core.Node {
				return s.hostingExplanation(cx, func() bool { s.read(); return flag(s.accountStatus, "hostDisabled") }, true)
			}},
		}}
	}}
}
func (s *State) hostingExplanation(cx *core.Scope, disabled func() bool, local bool) core.Node {
	l := locales.For(cx)
	return core.View{Style: core.Style{Gap: 6, MinWidth: core.Pt(0)}, Children: []core.Node{
		core.Show{When: func() bool { return !disabled() }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				label(cx, choose(local, l.HostingFull(), l.HostingWaiting()), 13, true),
				core.Show{When: func() bool {
					s.read()
					return s.accountOrigin == "https://goswarm.ai" && str(s.accountStatus, "plan") == "free"
				}, Then: func(cx *core.Scope) core.Node {
					return row(button(cx, "hosting-plans", l.UpgradePlan(), lucide.ArrowUpRight, "ghost", s.plans), spacer())
				}},
			}}
		}, Else: func(cx *core.Scope) core.Node {
			if local {
				return nil
			}
			return label(cx, l.HostingStopped(), 13, true)
		}},
	}}
}
