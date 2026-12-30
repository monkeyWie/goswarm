package hubui

import (
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/mobile"
	"github.com/nsgo-dev/nsgo/ui"
)

func brandName(cx *core.Scope, size core.Points) core.Text {
	title := label(cx, "Goswarm", size, false)
	title.Style.FontWeight = core.FontWeightBold
	title.MaxLines = 1
	return title
}

func (s *State) brandHome(cx *core.Scope, children ...core.Node) core.View {
	return core.View{
		TestID: "brand-home", Role: core.RoleButton, Label: "Goswarm · " + locales.For(cx).WorkspaceHome(),
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
		Style:   core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6},
		StyleFunc: func() core.Style {
			return core.Style{Hover: &core.Style{Opacity: core.Alpha(.8)}, FocusVisible: &core.Style{OutlineWidth: 2, OutlineColor: palette(cx).focus}}
		},
		OnPress:  func(core.PressEvent) { s.navigation.record(nil); s.showHome() },
		Children: children,
	}
}

func (s *State) sidebarBrand(cx *core.Scope) core.Node {
	mark := compactBrandMark(cx, 20)
	target := choose(s.mobileClient || ui.Touch(cx), core.Points(44), core.Points(32))
	if !isWeb() && cx.Env().OS() == core.OSMacOS {
		brand := s.brandHome(cx, mark)
		brand.Style.Width, brand.Style.Height = core.Pt(target), core.Pt(target)
		brand.Tooltip = tooltipCard(cx, label(cx, "Goswarm", 12, false))
		return brand
	}
	title := brandName(cx, choose(s.mobileClient, core.Points(18), 15))
	if !s.mobileClient {
		title.Style.FontWeight = core.FontWeightSemibold
	}
	title.Style.FlexShrink, title.Style.MinWidth = core.Shrink(1), core.Pt(0)
	brand := s.brandHome(cx, mark, title)
	brand.Style.MinHeight, brand.Style.FlexShrink, brand.Style.MinWidth = core.Pt(target), core.Shrink(1), core.Pt(0)
	return brand
}

func (s *State) workspaceBack() bool {
	if s.dismissWorkspaceLayer() || s.moveWorkspace(-1) {
		return true
	}
	return s.rootBack()
}

func (s *State) dismissWorkspaceLayer() bool {
	if s.mobileSidebarOpen.GetUntracked() {
		s.closeMobileSidebar()
		return true
	}
	if s.mobilePreview.GetUntracked() != nil && s.previewFraction.GetUntracked() > 0 {
		s.previewFraction.Set(0)
		return true
	}
	return false
}

const rootBackInterval = 2 * time.Second

func (s *State) clearRootBack() {
	if !s.rootBackDeadline.IsZero() {
		s.rootBackDeadline = time.Time{}
		s.changed()
	}
}

func (s *State) rootBack() bool {
	if isWeb() || s.cx.Env().OS() != core.OSAndroid {
		return true
	}
	now := s.cx.Now()
	if now.Before(s.rootBackDeadline) {
		s.clearRootBack()
		mobile.ExitApp(s.cx)
		return true
	}
	deadline := now.Add(rootBackInterval)
	s.rootBackDeadline = deadline
	s.changed()
	s.cx.AfterFunc(rootBackInterval, func() {
		if s.rootBackDeadline == deadline {
			s.clearRootBack()
		}
	})
	return true
}

func (s *State) exitHintOverlay(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { s.read(); return !s.rootBackDeadline.IsZero() }, Then: func(cx *core.Scope) core.Node {
		message := label(cx, locales.For(cx).ExitBackHint(), 14, false)
		message.Role = core.RoleStatus
		message.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).background} }
		return core.Overlay{Topmost: true, PointerEvents: core.PointerEventsNone,
			Style: core.Style{Left: core.Pt(0), Top: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{core.View{TestID: "exit-hint", Style: core.Style{Padding: core.Symmetric(10, 18), CornerRadius: 12},
				StyleFunc: func() core.Style { return core.Style{Background: palette(cx).foreground} }, Children: []core.Node{message}}},
		}
	}}
}
