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
		description = choose(s.hostingUpgrade(), l.HostingFullFree(), l.HostingFull()) + "\n" + l.HostingWaitOff()
	}
	base.ShowAlertDialog(s.cx, base.AlertDialog{Title: l.HostingConfirm(name), Description: description, Actions: []core.AlertAction{{Label: l.CancelRemoval(), Role: core.AlertCancel}, {Label: l.HostingStop()}}, CloseOnEscape: core.ToggleOn, CloseOnBackdropPress: core.ToggleOn}, func(answer string) {
		if answer == l.HostingStop() {
			apply()
		}
	})
}

func (s *State) hostingQuota() (used, limit int64, known bool) {
	s.read()
	limits := object(s.accountStatus["limits"])
	known = flag(s.accountStatus, "linked") && s.accountStatus["hostCount"] != nil && limits["maxHostDevices"] != nil
	return number(s.accountStatus, "hostCount"), number(limits, "maxHostDevices"), known
}

func (s *State) hostingAtLimit() bool {
	used, limit, known := s.hostingQuota()
	return flag(s.accountStatus, "hostRestricted") || known && used >= limit
}

func (s *State) hostingUpgrade() bool {
	return s.hasOfficialAccount() && str(s.accountStatus, "plan") == "free" && s.hostingAtLimit()
}

func (s *State) hostingPlans() {
	s.replaceDialog("hosting-plans:" + s.dialog.GetUntracked())
}

func (s *State) hostingBenefits(cx *core.Scope) string {
	l := locales.For(cx)
	_, current, known := s.hostingQuota()
	for _, p := range objects(s.accountStatus["paidPlans"]) {
		if str(p, "id") != "pro" {
			continue
		}
		limits := object(p["limits"])
		var text string
		if total := number(limits, "maxHostDevices"); total > 0 && (!known || total > current) {
			text = l.HostingProLimit(strconv.FormatInt(total, 10))
		}
		if flag(limits, "allowRelay") && !flag(object(s.accountStatus["limits"]), "allowRelay") {
			if text != "" {
				text += "\n"
			}
			text += l.HostingProRelay()
		}
		if text != "" {
			return text
		}
	}
	return l.HostingProPlans()
}

func hostingHint(cx *core.Scope, id string, message func() string) base.Tooltip {
	text := dynamicText(cx, message, 12, false)
	text.TestID = id
	text.StyleFunc = func() core.Style {
		return core.Style{MaxWidth: core.Pt(min(244, tooltipMaxWidth(cx)-2*tooltipInset)), WhiteSpace: core.WhiteSpaceNormal, Color: palette(cx).foreground}
	}
	return tooltipCard(cx, text)
}

func (s *State) hostingHeader(cx *core.Scope, title core.Node) core.View {
	l := locales.For(cx)
	usage := core.Show{When: func() bool { _, _, known := s.hostingQuota(); return known }, Then: func(cx *core.Scope) core.Node {
		text := dynamicText(cx, func() string {
			used, limit, _ := s.hostingQuota()
			return l.HostingUsage(strconv.FormatInt(used, 10), strconv.FormatInt(limit, 10))
		}, 12, true)
		text.TestID = "hosting-usage"
		return core.View{Style: core.Style{Padding: core.Symmetric(4, 8), CornerRadius: 8}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: []core.Node{text}}
	}}
	upgrade := core.Show{When: s.hostingUpgrade, Then: func(cx *core.Scope) core.Node {
		b := s.compactProButton(cx, "hosting-plans", s.hostingPlans)
		b.Style.MinHeight = core.Pt(choose(ui.Touch(cx), core.Points(44), 28))
		b.Tooltip = hostingHint(cx, "hosting-benefits", func() string { return s.hostingBenefits(cx) })
		return b
	}}
	leading := actionRow(title, usage).(core.View)
	leading.Style.FlexGrow, leading.Style.FlexShrink, leading.Style.MinWidth = 1, core.Shrink(1), core.Pt(0)
	header := row(leading, upgrade).(core.View)
	header.Style.MinHeight = core.Pt(30)
	if title == nil {
		header.StyleFunc = func() core.Style {
			if _, _, known := s.hostingQuota(); !known && !s.hostingUpgrade() {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{}
		}
	}
	return header
}

func (s *State) hostingControl(cx *core.Scope) core.Node {
	l := locales.For(cx)
	return core.Show{When: func() bool {
		s.read()
		return flag(s.accountStatus, "linked") && s.accountStatus["hostDisabled"] != nil
	}, Then: func(cx *core.Scope) core.Node {
		// A full plan never locks an active computer out of turning itself off.
		locked := func() bool { return s.localBlocked() && s.hostingAtLimit() }
		toggle := ui.Switch{TestID: "allow-hosting", Label: l.AllowHosting(),
			Checked:  func() bool { return !s.localBlocked() },
			Disabled: func() bool { return locked() || s.actionPending("hosting:") },
			OnChange: func(on bool) {
				if !locked() {
					s.setHosting("", s.localDeviceName(cx), on)
				}
			},
		}
		message := func() string { return choose(s.hostingUpgrade(), l.HostingFullFree(), l.HostingFull()) }
		reason := core.Show{When: locked, Then: func(cx *core.Scope) core.Node {
			b := button(cx, "hosting-limit", l.HostingLimitReached(), lucide.Lock, "ghost", func() {
				// A restricted host can still revoke its existing consent.
				if flag(s.accountStatus, "hostRestricted") && !flag(s.accountStatus, "hostDisabled") {
					s.setHosting("", s.localDeviceName(cx), false)
					return
				}
				s.showNotice(message())
			}).(core.View)
			b.LabelFunc = message
			b.Label = ""
			b.Style.Padding, b.Style.Gap = core.Symmetric(4, 2), 3
			b.Style.MinHeight = core.Pt(choose(ui.Touch(cx), core.Points(44), 32))
			b.StyleFunc = func() core.Style { return pressStyle(cx).Merge(core.Style{Color: cx.Palette().Warning}) }
			b.Children = []core.Node{core.Icon{SVG: lucide.Lock(), Style: core.Style{Width: core.Pt(13), Height: core.Pt(13)}}, core.Text{Content: l.HostingLimitReached(), Style: core.Style{FontSize: 12}}}
			b.Tooltip = hostingHint(cx, "hosting-limit-reason", message)
			return b
		}}
		t := label(cx, l.AllowHosting(), 14, false)
		t.Style.FlexGrow, t.Style.FlexShrink, t.Style.MinWidth = 1, core.Shrink(1), core.Pt(0)
		icon := core.Icon{SVG: lucide.ScreenShare(), Style: buttonIconStyle(), StyleFunc: func() core.Style { return core.Style{Color: palette(cx).mutedText} }}
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(50)}, Children: []core.Node{deviceRowDivider(cx), icon, t, reason, toggle}}
	}}
}

func (s *State) hostingExplanation(cx *core.Scope, disabled func() bool) core.Node {
	l := locales.For(cx)
	return core.Show{When: disabled, Then: func(cx *core.Scope) core.Node { return label(cx, l.HostingStopped(), 13, true) }, Else: func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
			label(cx, l.HostingWaiting(), 13, true),
			core.Show{When: func() bool { return s.hasOfficialAccount() && str(s.accountStatus, "plan") == "free" }, Then: func(cx *core.Scope) core.Node {
				return row(button(cx, "hosting-plans", l.UpgradePlan(), s.upgradeMark(), "ghost", s.hostingPlans), spacer())
			}},
		}}
	}}
}
