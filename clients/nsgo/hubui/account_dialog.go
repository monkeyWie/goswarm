package hubui

import (
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Share an in-flight sidebar refresh. Opening the sign-in form itself never
// needs a provider lookup.
func (s *State) refreshAccountOnOpen() {
	if flag(s.accountStatus, "linked") && !s.accountStatusLoading {
		s.refreshAccountStatus()
	}
}

func (s *State) accountDialog(cx *core.Scope) core.Node {
	cx.Effect(s.refreshAccountOnOpen)
	msg := locales.For(cx)
	linked := core.NewMemo(cx, func() bool { s.read(); return flag(s.accountStatus, "linked") })
	mounted := true
	cx.Cleanup(func() {
		mounted = false
	})
	close := func() {
		if mounted {
			s.closeDialog()
		}
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		title := msg.SignInTitle()
		challenge := core.NewSignal(cx, 0)
		var content core.Node
		if linked.Get() {
			title = msg.AccountTitle()
			content = s.accountProfile(cx, close)
		} else {
			content = s.signInForm(cx, close, challenge)
		}
		d := ui.Dialog{TestID: "dialog-account", Title: title, Open: func() bool { return true }, OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				close()
			}
		}, Style: core.Style{Width: core.Pt(380), MaxWidth: core.Pct(96)}, Children: []core.Node{content}}
		d.LabelFunc = func() string {
			return choose(challenge.Get() != 0, msg.LoginEmailCode(), title)
		}
		d.Style.CornerRadius = 20
		d.Style.Padding = core.All(24)
		d.Style.Gap = 10
		var actions []core.Node
		if linked.Get() {
			actions = append(actions, s.accountPlanBadge(cx))
		}
		header := dialogHeader(cx, d.TestID+"-close", title, close, actions...).(core.View)
		header.Style.Gap = 4
		heading := header.Children[0].(core.Text)
		heading.Content, heading.ContentFunc = "", d.LabelFunc
		heading.Style.FontSize, heading.Style.LineHeight = 20, 28
		header.Children[0] = heading
		return modalWithHeader(cx, d, header)
	})
}

func (s *State) accountPlanBadge(cx *core.Scope) core.Node {
	plan := func() string {
		if !s.hasOfficialAccount() || !s.paidMembership() {
			return ""
		}
		return strings.TrimSpace(str(s.accountStatus, "planName"))
	}
	return core.Show{When: func() bool { return plan() != "" }, Then: func(cx *core.Scope) core.Node {
		caption := singleLine(cx, plan, 12, false)
		caption.Style.FontWeight = core.FontWeightMedium
		mark := core.Dynamic(func(cx *core.Scope) core.Node {
			s.read()
			if icon := s.currentMark(); icon != nil {
				return glyph(cx, icon, 14)
			}
			return nil
		})
		return core.View{TestID: "account-plan", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, CornerRadius: 10, Padding: core.Symmetric(2, 8), MaxWidth: core.Pct(36), MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).selected} }, Children: []core.Node{mark, caption}}
	}}
}

func (s *State) accountRefreshButton(cx *core.Scope) core.View {
	msg := locales.For(cx)
	refresh := busyButton(cx, "account-refresh", "", lucide.RefreshCw, "ghost", func() bool { s.read(); return s.accountStatusLoading }, s.refreshAccountStatus).(core.View)
	refresh.Label = msg.RefreshAccountDevices()
	refresh.Tooltip = tooltipCard(cx, label(cx, refresh.Label, 12, false))
	size := choose(ui.Touch(cx), core.Points(44), 36)
	refresh.Style.Width, refresh.Style.MinHeight, refresh.Style.Padding = core.Pt(size), core.Pt(size), core.All(8)
	return refresh
}

func (s *State) accountProfile(cx *core.Scope, close func()) core.Node {
	return core.View{Style: core.Style{Gap: 22}, Children: []core.Node{s.accountIdentity(cx), s.billingEntry(cx, false), s.logoutButton(cx, close)}}
}

func (s *State) accountIdentity(cx *core.Scope) core.Node {
	avatar := s.accountAvatar(cx, 52).(core.View)
	avatar.StyleFunc = func() core.Style { p := palette(cx); return core.Style{Background: p.foreground} }
	avatar.Children = []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		initial := s.accountInitial()
		if initial == "" {
			return core.Icon{SVG: lucide.User(), Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}, StyleFunc: func() core.Style { return core.Style{Color: palette(cx).background} }}
		}
		letter := label(cx, initial, 22, false)
		letter.Style.FontWeight = core.FontWeightSemibold
		letter.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).background} }
		return letter
	})}
	name := singleLine(cx, s.accountName, 17, false)
	name.Style.FontWeight = core.FontWeightSemibold
	email := func() string { s.read(); return strings.TrimSpace(str(object(s.accountStatus["user"]), "email")) }
	details := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
		name,
		core.Show{When: func() bool { return email() != "" && !strings.EqualFold(email(), s.accountName()) }, Then: func(cx *core.Scope) core.Node { return singleLine(cx, email, 13, true) }},
	}}
	profile := row(avatar, details).(core.View)
	profile.Style.Gap = 14
	profile.Style.Margin.Top = 6
	return profile
}

func (s *State) logoutButton(cx *core.Scope, close func()) core.View {
	msg := locales.For(cx)
	logout := s.actionButton(cx, "account-logout", msg.SignOut(), lucide.LogOut, "ghost", func() { s.signOut(close) }).(core.View)
	logout.Style.MinHeight = core.Pt(46)
	logout.StyleFunc = func() core.Style {
		return pressStyle(cx).Merge(core.Style{Background: palette(cx).muted, Color: ui.ColorsOf(cx).Now().Danger})
	}
	return logout
}
