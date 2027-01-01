package hubui

import (
	"strconv"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// The conversation heading shares the window toolbar. Only a session change
// replaces its controls; catalogue refreshes update labels without closing details.
func (s *State) contentToolbarSlot(cx *core.Scope) core.Node {
	selection := core.NewMemo(cx, func() string {
		s.read()
		if s.selected == nil {
			return ""
		}
		return s.key()
	})
	return core.View{TestID: "content-toolbar-slot", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Style: fill.Merge(core.Style{Height: core.Pct(100), Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Edges{Left: 12, Right: 12}, Margin: core.Edges{Left: 5}}),
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if selection.Get() == "" {
				return spacer()
			}
			return core.Untracked(cx, func() core.Node { return s.conversationToolbar(cx) })
		}), s.restorePreviewButton(cx), s.portsButton(cx), s.downloadButton(cx)},
	}
}

type conversationMenuAction struct {
	id, title    string
	icon         func() *core.SVG
	selectAction func()
	disabled     func() bool
	count        func() int
	badge        core.Node
	label        func() string
}

func countedLabel(title string, count func() int) func() string {
	return func() string {
		if n := count(); n > 0 {
			return title + " (" + strconv.Itoa(n) + ")"
		}
		return title
	}
}

const actionBadgeSize = 16

func actionBadgeStyle(corner bool) core.Style {
	st := core.Style{MinWidth: core.Pt(actionBadgeSize), Height: core.Pt(actionBadgeSize), FlexShrink: core.NoShrink,
		CornerRadius: actionBadgeSize / 2, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	if corner {
		st.Position, st.Top, st.Right = core.Absolute, core.Pt(-3), core.Pt(-3)
	}
	return st
}

func actionCountBadge(id string, count func() int, corner bool) core.Node {
	return core.Show{When: func() bool { return count() > 0 }, Then: func(cx *core.Scope) core.Node {
		st := actionBadgeStyle(corner)
		st.Padding = core.Symmetric(0, 3)
		number := core.Text{ContentFunc: func() string { return strconv.Itoa(count()) }, MaxLines: 1, Style: core.Style{FontSize: 10, FontWeight: core.FontWeightSemibold, LineHeight: 13}}
		return core.View{TestID: id + "-count", PointerEvents: core.PointerEventsNone, Style: st, StyleFunc: func() core.Style {
			c := palette(cx)
			return core.Style{Background: c.foreground, Color: c.background}
		}, Children: []core.Node{number}}
	}}
}

func (s *State) downloadActivityLabel(cx *core.Scope, title string) func() string {
	l := locales.For(cx)
	return func() string {
		text := title
		if n := s.downloads.count.Get(); n > 0 {
			text += " · " + l.DownloadsActiveCount(n)
		}
		if n := s.downloads.unseen.Get(); n > 0 {
			text += " · " + l.DownloadsNewCount(n)
		}
		return text
	}
}

// Keep the count still and animate only its rim. Restore the usual count
// once the last transfer ends, without acknowledging any completed downloads.
func (s *State) downloadBadge(id string, idleCount func() int, corner bool) core.Node {
	return core.Show{When: func() bool { return s.downloads.count.Get() > 0 }, Then: func(cx *core.Scope) core.Node {
		st := actionBadgeStyle(corner)
		st.Width = core.Pt(actionBadgeSize)
		number := core.Text{ContentFunc: func() string {
			n := s.downloads.count.Get()
			if n > 9 {
				return "9+"
			}
			return strconv.Itoa(n)
		}, MaxLines: 1, Style: core.Style{FontWeight: core.FontWeightSemibold, LineHeight: 12},
			StyleFunc: func() core.Style {
				return core.Style{FontSize: choose(s.downloads.count.Get() > 9, core.Points(8), 10)}
			}}
		rim := loadingRing{id: id + "-active", size: actionBadgeSize, motion: s.loadingMotion, label: locales.For(cx).DownloadInProgress(),
			tint: func() core.Color { return palette(cx).foreground }}
		return core.View{TestID: id + "-count", PointerEvents: core.PointerEventsNone, Style: st, StyleFunc: func() core.Style {
			c := palette(cx)
			return core.Style{Background: c.background, Color: c.foreground}
		}, Children: []core.Node{
			core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0)}, Children: []core.Node{rim}},
			number,
		}}
	}, Else: func(*core.Scope) core.Node {
		return actionCountBadge(id, idleCount, corner)
	}}
}

func (s *State) downloadToolbarIcon(cx *core.Scope, id string, icon core.Node, count func() int) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(32), Height: core.Pt(32), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon, s.downloadBadge(id, count, true)}}
}

func (a conversationMenuAction) row(cx *core.Scope) core.Node {
	labelFunc := a.label
	if labelFunc == nil {
		labelFunc = countedLabel(a.title, a.count)
	}
	if a.badge == nil {
		a.badge = actionCountBadge(a.id, a.count, false)
	}
	return base.MenuItem{TestID: a.id, LabelFunc: labelFunc, Disabled: a.disabled, OnSelect: a.selectAction,
		Style: core.Style{MinHeight: core.Pt(48), Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(6, 14), Gap: 15, CornerRadius: 10},
		StyleFunc: func() core.Style {
			st := pressStyle(cx)
			if a.disabled != nil && a.disabled() {
				st.Opacity = core.Alpha(.46)
			}
			return st
		},
		Children: []core.Node{glyph(cx, a.icon, 19), singleLine(cx, func() string { return a.title }, 15, false), spacer(), a.badge},
	}
}

const compactHeaderPillHeight = 52
const compactMoreButtonSize = 44

func (s *State) compactConversationActions(cx *core.Scope, open *core.Signal[bool]) core.Node {
	l := locales.For(cx)
	title := singleLine(cx, func() string {
		s.read()
		if name := str(s.selected, "title"); name != "" {
			return name
		}
		return l.UnnamedSession()
	}, 13, true)
	title.TestID = "conversation-actions-title"
	title.Style.Margin = core.Edges{Left: 14, Right: 14, Top: 8, Bottom: 6}
	var actions []conversationMenuAction
	if terminal := s.terminalMenuItem(cx); terminal != nil {
		actions = append(actions, *terminal)
	}
	if !isWeb() {
		actions = append(actions, conversationMenuAction{id: "ports", title: l.Ports(), icon: lucide.Cable, selectAction: func() { s.dialog.Set("ports") }, count: s.forwardedPortCount})
	}
	actions = append(actions, conversationMenuAction{
		id: "downloads", title: l.Downloads(), icon: lucide.Download,
		selectAction: func() { s.dialog.Set("downloads") }, count: s.downloads.unseen.Get,
		badge: s.downloadBadge("downloads", s.downloads.unseen.Get, false), label: s.downloadActivityLabel(cx, l.Downloads()),
	})
	items := []core.Node{title}
	for _, action := range actions {
		items = append(items, action.row(cx))
	}
	total := core.NewMemo(cx, func() int {
		n := 0
		for _, action := range actions {
			n += action.count()
		}
		return n
	})
	moreLabel := s.downloadActivityLabel(cx, l.MoreConversationActions())
	return core.View{Ref: s.downloadTarget(cx), Children: []core.Node{base.Menu{
		TestID: "conversation-more", Open: open.Get,
		LabelFunc: func() string {
			text := moreLabel()
			for _, action := range actions {
				if action.label == nil && action.count() > 0 {
					text += " · " + countedLabel(action.title, action.count)()
				}
			}
			return text
		},
		OnOpenChange: func(value bool, _ base.Reason) { open.Set(value) },
		Placement:    core.PlaceBottom, Align: core.AlignEnd, Margin: 8,
		// Bottom placement starts at the bottom of the centered trigger.
		// Move the panel up to the top of the surrounding capsule.
		Offset: -(compactHeaderPillHeight + compactMoreButtonSize) / 2,
		Style:  core.Style{Width: core.Pt(compactMoreButtonSize), Height: core.Pt(compactMoreButtonSize), CornerRadius: 22, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		StyleFunc: func() core.Style {
			st := pressStyle(cx)
			if open.Get() {
				// Keep the anchor in place without showing a badge behind the rounded menu.
				st.Opacity = core.Alpha(0)
			}
			return st
		},
		Trigger:    s.downloadToolbarIcon(cx, "conversation-more", glyph(cx, lucide.Ellipsis, 20), total.Get),
		PopupStyle: core.Style{Padding: core.All(8), CornerRadius: 22},
		PopupStyleFunc: func() core.Style {
			c := palette(cx)
			return core.Style{Width: core.Pt(min(244, cx.Env().Window().Width-20)), Background: c.elevated, Color: c.foreground,
				Shadows: []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 24, Color: core.RGB(0).Faded(choose(cx.Dark(), float32(.30), .13))}}}
		},
		Children: items,
	}}}
}

func (s *State) conversationToolbar(cx *core.Scope) core.Node {
	return core.View{TestID: "conversation-header", Style: fill.Merge(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pct(100)}),
		Children: []core.Node{
			core.View{TestID: "conversation-title-control", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff}, Style: core.Style{MaxWidth: core.Pt(360), MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}, Children: []core.Node{s.conversationDetails(cx)}},
			spacer(),
			core.View{TestID: "conversation-toolbar-actions", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff}, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.Shrink(0)}, Children: []core.Node{s.conversationConnectionIndicator(cx), s.terminalButton(cx)}},
		},
	}
}

// Local execution has no remote transport. Host connectivity belongs to the
// device overview, not to a local conversation's desktop or compact header.
func (s *State) conversationConnectionIndicator(cx *core.Scope) core.Node {
	return core.Show{When: func() bool {
		s.read()
		return s.target != "" && s.target != control.LocalTarget
	}, Then: func(cx *core.Scope) core.Node {
		return s.connectionIndicator(cx, func() string { return s.target })
	}}
}

func (s *State) conversationDetails(cx *core.Scope) core.Node {
	open := core.NewSignal(cx, false)
	title := func() string {
		s.read()
		if name := str(s.selected, "title"); name != "" {
			return name
		}
		return locales.For(cx).UnnamedSession()
	}
	heading := dynamicText(cx, title, 14, false)
	heading.Selectable, heading.MaxLines = core.SelectableOn, 4
	return base.Popover{TestID: "conversation-details", Label: locales.For(cx).SessionInformation(), Open: open.Get,
		OnOpenChange: func(value bool, _ base.Reason) { open.Set(value) }, Placement: core.PlaceBottom, Align: core.AlignStart, Offset: 7, Margin: 8,
		Style:      core.Style{MinWidth: core.Pt(0), FlexShrink: core.Shrink(1), Height: core.Pt(30), CornerRadius: 7, Padding: core.Symmetric(5, 8), JustifyContent: core.JustifyCenter},
		StyleFunc:  func() core.Style { return pressStyle(cx) },
		Trigger:    row(glyph(cx, lucide.FolderClosed, 14), singleLine(cx, title, 13, false), glyph(cx, lucide.ChevronDown, 12)),
		PopupStyle: core.Style{Padding: core.All(16), Gap: 14, CornerRadius: 12, BorderWidth: 1},
		PopupStyleFunc: func() core.Style {
			c := palette(cx)
			return core.Style{Width: core.Pt(min(360, max(160, cx.Env().Window().Width-24))), Background: c.elevated, Color: c.foreground, BorderColor: c.border,
				Shadows: []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 20, Color: core.RGB(0).Faded(.16)}}}
		},
		Children: []core.Node{core.View{TestID: "conversation-info-panel", Style: core.Style{Gap: 14, MinWidth: core.Pt(0)}, Children: []core.Node{
			heading,
			row(s.hostGlyph(cx, s.target, 16), singleLine(cx, func() string { s.read(); return s.environmentName(s.target) }, 13, true)),
			row(agentGlyph(cx, s.sessionAgent(s.selected), 16), singleLine(cx, func() string { s.read(); return s.providerName(s.target, s.sessionAgent(s.selected)) }, 13, true)),
			core.Show{When: func() bool { s.read(); return projectDirectory(s.selected).Path != "" }, Then: func(cx *core.Scope) core.Node {
				return core.View{Style: core.Style{Gap: 5}, Children: []core.Node{label(cx, locales.For(cx).Projects(), 11, true),
					singleLine(cx, func() string { s.read(); return projectDirectory(s.selected).Title }, 13, false),
				}}
			}},
			core.Show{When: func() bool { s.read(); return str(s.selected, "cwd") != "" }, Then: func(cx *core.Scope) core.Node {
				text := dynamicText(cx, func() string { s.read(); return str(s.selected, "cwd") }, 12, false)
				text.Selectable, text.MaxLines = core.SelectableOn, 4
				return core.View{Style: core.Style{Gap: 5}, Children: []core.Node{label(cx, locales.For(cx).WorkingDirectory(), 11, true), text}}
			}},
			core.Show{When: func() bool { return s.copyableSessionID(s.selected) != "" }, Then: func(cx *core.Scope) core.Node {
				l := locales.For(cx)
				id := func() string { return s.copyableSessionID(s.selected) }
				idText := dynamicText(cx, id, 12, false)
				idText.TestID = "conversation-session-id"
				idText.Selectable, idText.MaxLines = core.SelectableOn, 2
				idText.Style.FontFamily = codeFont(cx)
				idText.Style.FlexShrink, idText.Style.MinWidth = core.Shrink(1), core.Pt(0)
				copied := core.NewMemo(cx, func() bool { return id() == s.copiedValue && s.copiedValue != "" })
				title := dynamicText(cx, func() string { return choose(copied.Get(), l.CopiedLabel(), l.CopySessionID()) }, 12, false)
				copyBtn := contextualIconButtonWithLabel(cx, "conversation-copy-session-id", title, nil, func() { s.copy(id()) })
				copyBtn.Children = []core.Node{core.Icon{
					SVGFunc: func() *core.SVG { return choose(copied.Get(), lucide.Check, lucide.Copy)() },
					Style:   core.Style{Width: core.Pt(16), Height: core.Pt(16)},
				}}
				return core.View{Style: core.Style{Gap: 1}, Children: []core.Node{label(cx, l.SessionID(), 11, true),
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 3, MinWidth: core.Pt(0)}, Children: []core.Node{idText, copyBtn}},
				}}
			}},
		}}},
	}
}
