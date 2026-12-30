package hubui

import (
	_ "embed"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The website bundles its own account page. A self-hosted console does not.
var siteConsole string

//go:embed assets/welcome-dark.jpg
var welcomeDark []byte

//go:embed assets/welcome-light.jpg
var welcomeLight []byte

type entryMode int

const (
	entryWorkspace entryMode = iota
	entryLoading
	entryUnavailable
	entryLogin
	entryPair
)

// A saved pairing remains a workspace even when its transport is offline.
// Keep restricted account computers accessible through device management.
func (s *State) controllerEntry() entryMode {
	if s.api.CanHost() {
		return entryWorkspace
	}
	s.read()
	if flag(s.accountStatus, "linked") || len(s.devices) != 0 || len(s.accountDevices) != 0 {
		return entryWorkspace
	}
	if !s.deviceListReady {
		if s.presenceGeneration == 0 {
			return entryWorkspace
		}
		if s.connection("").issues["presence"] != "" {
			return entryUnavailable
		}
		return entryLoading
	}
	_, origin := s.accountEndpoint()
	if accountService(origin) {
		return entryLogin
	}
	return entryPair
}

func accountService(origin string) bool {
	return isOfficialService(origin) || isWeb() && siteConsole == "true" && origin == serviceOrigin()
}

const welcomeSplitWidth core.Points = 760

func (s *State) welcomePage(cx *core.Scope, mode entryMode) core.Node {
	l := locales.For(cx)
	if mode == entryLoading {
		return core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}),
			Children: []core.Node{loadingRing{label: l.LoadingWorkspace(), size: 22}}}
	}
	if mode == entryUnavailable {
		return core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 16}),
			Children: []core.Node{label(cx, l.WelcomeRefreshFailed(), 15, false),
				busyButton(cx, "welcome-retry", l.PreviewRetry(), lucide.RefreshCw, "outline", func() bool { s.read(); return s.presencePolling }, func() { s.pollPresence(); s.changed() })}}
	}
	size := core.NewSignal(cx, cx.Env().Window())
	wide := core.NewMemo(cx, func() bool { return size.Get().Width >= welcomeSplitWidth })
	challenge := core.NewSignal(cx, 0)
	var login core.Node
	if mode == entryLogin {
		// Keep the address and verification step when the layout changes.
		login = s.signInForm(cx, func() {}, challenge)
	}
	pair := func() { s.scanned = nil; s.openDeviceAction("connect") }
	return core.View{TestID: "welcome", Style: fill, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).background} },
		OnLayout: func(b core.Bounds) { size.Set(b.Size) },
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			split := wide.Get()
			return core.Untracked(cx, func() core.Node {
				phone := !split && (isMobile(cx) || isWeb())
				header := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.Shrink(0)},
					StyleFunc: func() core.Style {
						x := choose(split, min(64, size.Get().Width*.0325), core.Points(18))
						return core.Style{Padding: core.Symmetric(choose(split, core.Points(22), 10), x)}
					}, Children: []core.Node{brandName(cx, choose(split, core.Points(23), 21)), spacer()}}
				if phone && mode != entryPair {
					link := button(cx, "welcome-pair", l.ManualPairing(), nil, "ghost", pair).(core.View)
					link.Style.MinHeight, link.Style.Padding = core.Pt(44), core.Symmetric(8, 6)
					link.StyleFunc = func() core.Style { return pressStyle(cx).Merge(core.Style{Color: palette(cx).mutedText}) }
					header.Children = append(header.Children, link)
				}
				settings := labelledIconButton(cx, "welcome-settings", l.ServerSettings(), lucide.Settings, func() { s.dialog.Set("service-settings") }).(core.View)
				settings.Style.Width, settings.Style.Height = core.Pt(44), core.Pt(44)
				settings.Children = []core.Node{glyph(cx, lucide.Settings, 19)}
				header.Children = append(header.Children, settings)
				keyboard := func() core.Points {
					if !phone {
						return 0
					}
					return max(0, cx.Env().KeyboardHeight()-cx.Env().SafeArea().Bottom)
				}
				art := core.Image{TestID: "welcome-art", ResizeMode: core.Contain, SourceFunc: func() core.ImageSource {
					return core.ImageSource{Data: choose(cx.Dark(), welcomeDark, welcomeLight)}
				}, StyleFunc: func() core.Style {
					w, h := size.Get().Width, size.Get().Height
					if split {
						width := welcomeArtWidth(w)
						return core.Style{Width: core.Pt(width), Height: core.Pt(min(width*.732, max(290, h-176))), FlexShrink: core.Shrink(0)}
					}
					height := min(choose(phone, core.Points(380), 290), max(128, h*choose(phone, core.Points(.445), .35)), w*.91)
					if mode == entryLogin {
						if keyboard() > 0 {
							return core.Style{Display: core.DisplayNone}
						}
						height = min(height, max(80, h-460))
					}
					return core.Style{Width: core.Pt(height * 1.367), Height: core.Pt(height), Margin: core.Edges{Top: -height * .09, Bottom: -height * .04}, FlexShrink: core.Shrink(0)}
				}}
				form := s.welcomeForm(cx, mode, phone, split, size, pair, login, challenge)
				content := core.View{StyleFunc: func() core.Style {
					w, h := size.Get().Width, size.Get().Height
					if split {
						off := welcomeOffset(w)
						leftWidth := welcomeArtWidth(w)
						return core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(max(0, h-176)),
							Padding: core.Edges{Left: w/2 - off - leftWidth/2}, Gap: 2*off - (leftWidth+welcomeFormWidth(w))/2}
					}
					return core.Style{AlignItems: core.AlignCenter, MinHeight: core.Pt(max(0, h-64-keyboard())), JustifyContent: core.JustifyCenter,
						Padding: core.Edges{Bottom: choose(phone, core.Points(26), 32)}}
				}, Children: []core.Node{art, form}}
				return core.View{Style: fill, Children: []core.Node{header, core.Scroll{Style: fill, StyleFunc: func() core.Style { return core.Style{Margin: core.Edges{Bottom: keyboard()}} }, Behavior: core.ScrollBehavior{KeyboardShouldPersistTaps: core.KeyboardTapsHandled}, Children: []core.Node{content}}}}
			})
		})}}
}

// Center the two columns at equal offsets, leaving room for the form even
// at the smallest split width.
func welcomeArtWidth(w core.Points) core.Points {
	off := welcomeOffset(w)
	return min(900, w-2*off, 4*off-welcomeFormWidth(w)-28)
}

func welcomeOffset(w core.Points) core.Points    { return min(w*.214, 310) }
func welcomeFormWidth(w core.Points) core.Points { return min(378, max(304, w*.32)) }

func (s *State) welcomeForm(cx *core.Scope, mode entryMode, phone, split bool, size *core.Signal[core.Size], pair func(), login core.Node, challenge *core.Signal[int]) core.Node {
	l := locales.For(cx)
	title := l.WelcomeTitle()
	if mode == entryPair {
		title = l.WelcomeConnect()
	}
	heading := dynamicText(cx, func() string { return choose(challenge.Get() != 0, l.LoginEmailCode(), title) }, 28, false)
	heading.Role = core.RoleHeader
	heading.StyleFunc = func() core.Style {
		w := size.Get().Width
		font := min(29, max(23, w*.069))
		if split {
			font = min(36, max(28, w*.0265))
		}
		return core.Style{Color: palette(cx).foreground, FontSize: font, LineHeight: font * 1.3, FontWeight: core.FontWeightSemibold, TextAlign: core.TextAlignCenter, WhiteSpace: core.WhiteSpaceNormal}
	}
	form := core.View{StyleFunc: func() core.Style {
		if split {
			return core.Style{Width: core.Pt(welcomeFormWidth(size.Get().Width)), FlexShrink: core.Shrink(0)}
		}
		return core.Style{Width: core.Pt(min(378, size.Get().Width-40)), FlexGrow: choose(phone, float32(1), 0)}
	}, Children: []core.Node{heading}}
	actions := core.View{Style: core.Style{Gap: 12, Margin: core.Edges{Top: choose(split, core.Points(34), 24)}}}
	if mode == entryLogin {
		actions.Style.Margin.Top = choose(split, core.Points(18), 12)
		actions.Children = []core.Node{login}
	}
	if phone {
		form.Children = append(form.Children, spacer())
	}
	if mode == entryPair {
		actions.Children = []core.Node{welcomeButton(button(cx, "welcome-pair", l.ManualPairing(), nil, "primary", pair).(core.View))}
	}
	form.Children = append(form.Children, actions)
	if !phone && mode != entryPair {
		line := sectionDivider(cx).(core.View)
		line.Style.Width, line.Style.FlexGrow = core.Pt(0), 1
		sep := row(line, label(cx, l.WelcomeOr(), 13, true), line).(core.View)
		sep.Style.Gap, sep.Style.Margin = 16, core.Symmetric(choose(split, core.Points(21), 15), 0)
		b := button(cx, "welcome-pair", l.ManualPairing(), lucide.MonitorSmartphone, "ghost", pair).(core.View)
		b.StyleFunc = func() core.Style {
			c := palette(cx)
			return pressStyle(cx).Merge(core.Style{Background: c.muted, Color: c.foreground, Hover: &core.Style{Background: ui.Mix(c.muted, c.foreground, .08)}})
		}
		form.Children = append(form.Children, sep, welcomeButton(b))
	}
	return form
}
