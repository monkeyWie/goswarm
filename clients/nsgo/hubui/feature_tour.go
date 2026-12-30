package hubui

import (
	"strconv"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	featureTourID    = "feature-tour"
	tourDismissedKey = "feature-tour-dismissed"
)

func (s *State) supportsFeatureTour() bool {
	return !isWeb() && s.api.CanHost() && !s.mobileClient && s.cx.Env().Desktop()
}

func (s *State) offerFeatureTour() {
	if !s.supportsFeatureTour() || s.dialog.GetUntracked() != "" {
		return
	}
	if _, dismissed := s.cx.Storage().GetItem(tourDismissedKey); !dismissed {
		s.dialog.Set(featureTourID)
	}
}

type tourPage struct {
	title, detail string
	duration      time.Duration
	scene         func(tourScene) []core.Node
}

func (s *State) featureTour(cx *core.Scope) core.Node {
	l := locales.For(cx)
	pages := []tourPage{
		{l.TourAgents(), l.TourAgentsDetail(), 7500 * time.Millisecond, tourScene.agents},
		{l.TourSwarm(), l.TourSwarmDetail(), 7 * time.Second, tourScene.swarm},
		{l.TourRemote(), l.TourRemoteDetail(), 7 * time.Second, tourScene.remote},
		{l.TourLink(), l.TourLinkDetail(), 7 * time.Second, tourScene.link},
		{l.TourQuota(), l.TourQuotaDetail(), 7500 * time.Millisecond, tourScene.quota},
	}
	page := core.NewSignal(cx, 0)
	last := len(pages) - 1
	dismiss := func() {
		if err := s.cx.Storage().SetItem(tourDismissedKey, "1"); err != nil {
			s.showNotice(l.TourSaveFailed())
		}
		s.closeDialog()
	}
	previous := func() { page.Set(max(0, page.GetUntracked()-1)) }
	forward := func() { page.Set(min(last, page.GetUntracked()+1)) }
	next := func() {
		if page.GetUntracked() == last {
			dismiss()
			return
		}
		forward()
	}

	dots := core.View{Style: core.Style{Direction: core.Row, AlignSelf: core.AlignCenter}}
	for i, p := range pages {
		selected := func() bool { return page.Get() == i }
		dots.Children = append(dots.Children, core.View{
			TestID: "tour-dot-" + strconv.Itoa(i+1), Role: core.RoleButton, Label: p.title, Selected: selected,
			OnPress:   func(core.PressEvent) { page.Set(i) },
			Style:     core.Style{Width: core.Pt(24), Height: core.Pt(28), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: 8},
			StyleFunc: func() core.Style { return pressStyle(cx) },
			Children: []core.Node{core.View{StyleFunc: func() core.Style {
				c := palette(cx)
				return core.Style{Height: core.Pt(6), Width: core.Pt(choose[core.Points](selected(), 18, 6)), CornerRadius: 3, Background: choose(selected(), c.foreground, c.mutedText.Faded(.35))}
			}}},
		})
	}
	title := dynamicText(cx, func() string { return pages[page.Get()].title }, 23, false)
	title.AdjustsFontSizeToFit, title.MinimumFontScale, title.MaxLines = true, .8, 1
	title.TestID, title.Role = "tour-heading", core.RoleHeader
	title.Style.FontWeight, title.Style.TextAlign = core.FontWeightSemibold, core.TextAlignCenter
	detail := dynamicText(cx, func() string { return pages[page.Get()].detail }, 14, true)
	detail.Style.TextAlign = core.TextAlignCenter
	copyBlock := core.View{Role: core.RoleStatus, Style: core.Style{Gap: 6, Padding: core.Symmetric(0, 28), JustifyContent: core.JustifyCenter, MinHeight: core.Pt(88)}, Children: []core.Node{title, detail}}
	closeButton := dialogCloseButton(cx, "tour-close", dismiss)
	closeButton.Style.Position, closeButton.Style.Right, closeButton.Style.Top = core.Absolute, core.Pt(10), core.Pt(10)
	back := button(cx, "tour-back", l.TourPrevious(), nil, "ghost", previous)
	nextButton := button(cx, "tour-next", "", nil, "primary", next).(core.View)
	nextButton.LabelFunc = func() string { return choose(page.Get() == last, l.TourStart(), l.TourNext()) }
	nextButton.Style.MinWidth = core.Pt(88)
	nextButton.Style.FlexShrink = core.Shrink(1)
	nextButton.Children = []core.Node{core.Text{ContentFunc: nextButton.LabelFunc, MaxLines: 1, AdjustsFontSizeToFit: true, MinimumFontScale: .72, Style: core.Style{FontSize: 13, LineHeight: 18, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}}}
	footer := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Edges{Top: 8, Left: 12, Right: 22, Bottom: 20}}, Children: []core.Node{
		button(cx, "tour-skip", l.QuestionSkip(), nil, "ghost", dismiss),
		spacer(),
		core.Show{When: func() bool { return page.Get() > 0 }, Then: func(*core.Scope) core.Node { return back }},
		nextButton,
	}}
	return base.Dialog{TestID: featureTourID, Label: l.TourName(), Open: func() bool { return true },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				dismiss()
			}
		},
		BackdropStyle: core.Style{Background: core.RGB(0).Faded(.36)},
		PopupStyleFunc: func() core.Style {
			w, c := cx.Env().Window(), palette(cx)
			return core.Style{Width: core.Pt(min(600, w.Width-24)), MaxHeight: core.Pt(max(1, w.Height-68)),
				Background: c.background, BorderWidth: 1, BorderColor: c.border, CornerRadius: 20, Overflow: core.Hidden,
				ShadowColor: core.RGB(0).Faded(.18), ShadowRadius: 24, ShadowOffset: core.Point{Y: 10}}
		},
		Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
			cx.OnKey("left", previous)
			cx.OnKey("right", forward)
			art := core.Dynamic(func(cx *core.Scope) core.Node { return pages[page.Get()].illustration(cx) })
			return core.Group{
				core.Scroll{Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{art, copyBlock}},
				dots, footer, closeButton,
			}
		})},
	}
}

func (p tourPage) illustration(cx *core.Scope) core.Node {
	// Only the mounted scene owns a clock. All transitions run on NSGo's
	// native animation graph, independent of workspace updates and polling.
	phase := core.NewAnimatedValue(cx, .91)
	cx.Effect(func() {
		if cx.Env().ReduceMotion() || cx.Env().Lifecycle() == core.LifecycleBackground || cx.Env().Minimized() {
			phase.Set(.91)
			return
		}
		cx.StartAnimation(core.ValueKeyframes(phase, core.KeyframeTiming{Duration: p.duration, Iterations: core.Forever, Easing: core.BezierEasing(core.Linear)}, core.Stops(0, 1)...), nil)
	})
	c := palette(cx)
	scale := func() float32 {
		w := cx.Env().Window()
		return float32(max(.32, min(1, (w.Width-48)/520, (w.Height-294)/256)))
	}
	scene := tourScene{cx: cx, c: c, l: locales.For(cx), phase: phase}
	return core.View{TestID: "tour-stage", PointerEvents: core.PointerEventsNone, AccessibilityElementsHidden: func() bool { return true },
		Style: core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Overflow: core.Hidden,
			Gradients: []core.Gradient{core.LinearGradient(176, ui.Mix(c.muted, c.brand, .085), c.background)}},
		StyleFunc: func() core.Style { return core.Style{Height: core.Pt(36 + 256*core.Points(scale()))} },
		Children: []core.Node{
			core.Canvas{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100)}, Draw: func(d *core.Drawing, size core.Size) {
				for y := float32(12); y < float32(size.Height); y += 18 {
					d.SetFillColor(c.mutedText.Faded(.2 * (1 - y/float32(size.Height)))).BeginPath()
					for x := float32(12); x < float32(size.Width); x += 18 {
						d.Ellipse(x, y, .9, .9)
					}
					d.Fill()
				}
			}},
			core.View{Style: core.Style{Width: core.Pt(520), Height: core.Pt(256), FlexShrink: core.NoShrink},
				StyleFunc: func() core.Style { return core.Style{Transform: core.Transform{Scale: scale()}} },
				Children:  p.scene(scene)},
		},
	}
}
