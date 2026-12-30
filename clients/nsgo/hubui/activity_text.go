package hubui

import (
	"slices"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type activityAppearance struct {
	label string
	icon  func() *core.SVG
}

func activityTypeFor(l locales.Messages, kind string) activityAppearance {
	switch kind {
	case "read":
		return activityAppearance{l.ActivityRead(), lucide.FileText}
	case "list":
		return activityAppearance{l.ActivityList(), lucide.FolderOpen}
	case "search":
		return activityAppearance{l.ActivitySearch(), lucide.Search}
	case "command", "execute":
		return activityAppearance{l.ActivityCommand(), lucide.SquareTerminal}
	case "edit":
		return activityAppearance{l.ActivityEdit(), lucide.FilePenLine}
	case "delete":
		return activityAppearance{l.ActivityDelete(), lucide.FileMinus}
	case "move":
		return activityAppearance{l.ActivityMove(), lucide.FileSymlink}
	case "web":
		return activityAppearance{l.ActivityWeb(), lucide.Globe}
	case "browser":
		return activityAppearance{l.ActivityBrowser(), lucide.Monitor}
	case "integration":
		return activityAppearance{l.ActivityIntegration(), lucide.Monitor}
	case "fetch":
		return activityAppearance{l.ActivityFetch(), lucide.Globe}
	case "agent":
		return activityAppearance{l.ActivityAgent(), lucide.UsersRound}
	case "image":
		return activityAppearance{l.ActivityImage(), lucide.Image}
	case "plan":
		return activityAppearance{l.ActivityPlan(), lucide.ListChecks}
	case "think":
		return activityAppearance{l.ActivityThink(), lucide.Brain}
	case "switch_mode":
		return activityAppearance{l.ActivitySwitchMode(), lucide.Settings2}
	case "tool":
		return activityAppearance{l.ActivityTool(), lucide.Wrench}
	case "group":
		return activityAppearance{l.ActivityGeneric(), lucide.FolderClosed}
	default:
		return activityAppearance{l.ActivityGeneric(), lucide.Wrench}
	}
}

type integrationTarget struct{ kind, name string }

func toolIntegration(tool Object) integrationTarget {
	actions := objects(tool["activities"])
	if len(actions) == 1 {
		a := actions[0]
		if kind := str(a, "kind"); kind == "browser" || kind == "integration" {
			return integrationTarget{kind, str(a, "detail")}
		}
	}
	return integrationTarget{}
}

func activityHeading(l locales.Messages, m Message) activitySummary {
	if len(m.Tools) == 0 || toolIntegration(m.Tools[0]).kind == "" {
		return summarizeActivityFor(l, m)
	}
	running := m.Live && str(m.Tools[len(m.Tools)-1], "status") == "inProgress"
	var names []string
	for _, tool := range m.Tools {
		target := toolIntegration(tool)
		name := target.name
		if name == "" {
			// Pending calls acquire a target on completion. Don't add a
			// temporary Computer Use label to an already identified group.
			if str(tool, "status") == "inProgress" {
				continue
			}
			name = choose(target.kind == "browser", l.IntegrationBrowser(), l.IntegrationApp())
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		names = append(names, l.IntegrationApp())
	}
	name := names[0]
	if last := len(names) - 1; last > 0 {
		name = l.IntegrationListEnd(strings.Join(names[:last], l.IntegrationListSeparator()), names[last])
		return activitySummary{choose(running, l.UsingIntegrations(name), l.UsedIntegrations(name)), "integration", running}
	}
	return activitySummary{choose(running, l.UsingIntegration(name), l.UsedIntegration(name)), "integration", running}
}

func activityType(kind string) activityAppearance {
	return activityTypeFor(locales.Current(), kind)
}

// The mask travels across a stationary copy, counter-translated on the
// same native clock. Only the original content is interactive and accessible.
func sweepHighlight(cx *core.Scope, id string, width func() core.Points, size core.Points, copyNode func(core.Style) core.Node) core.Node {
	phase := core.NewAnimatedValue(cx, 0)
	cx.StartAnimation(core.ValueKeyframes(phase, core.KeyframeTiming{Duration: 2 * time.Second, Easing: core.BezierEasing(core.Linear), Iterations: core.Forever}, core.Stops(0, 1)...), nil)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		w := width()
		band := min(w*0.4, 36)
		// Keep the sweep speed independent of the visible band's width.
		overscan := min(w, 8*size)
		x := ui.Lerp(phase, float64(-overscan-band/2), float64(w+overscan-band/2))
		mask := core.LinearGradient(90, ui.White(0), ui.White(.15), ui.White(.5), ui.White(.85), ui.White(1), ui.White(.85), ui.White(.5), ui.White(.15), ui.White(0))
		style := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: core.Pt(w), Animated: &core.AnimatedStyle{TranslateX: core.Mul(x, core.Constant(-1))}}
		return core.View{TestID: id, PointerEvents: core.PointerEventsNone, ImportantForAccessibility: core.ImportantNoHideDescendants,
			Style:    core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(band), Mask: &mask, Overflow: core.Hidden, Animated: &core.AnimatedStyle{TranslateX: x}},
			Children: []core.Node{copyNode(style)}}
	})
}

func activityText(cx *core.Scope, title func() string, size core.Points, maxLines int, color func() core.Color, running func() bool) core.Node {
	base := singleLine(cx, title, size, true)
	base.MaxLines = maxLines
	base.StyleFunc = func() core.Style { return core.Style{Color: color()} }
	width := core.NewSignal(cx, core.Points(0))
	base.OnLayout = func(b core.Bounds) { width.Set(b.Size.Width) }
	return core.View{Style: core.Style{MinWidth: core.Pt(0), FlexShrink: core.Shrink(1), Overflow: core.Hidden}, Children: []core.Node{
		base, core.Show{When: func() bool { return running() && !cx.Env().ReduceMotion() && width.Get() > 0 }, Then: func(cx *core.Scope) core.Node {
			return sweepHighlight(cx, "activity-sweep", width.Get, size, func(style core.Style) core.Node {
				ink := base
				ink.OnLayout = nil
				ink.Style = ink.Style.Merge(style)
				ink.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).foreground} }
				return ink
			})
		}},
	}}
}

// Short runs size to their content, including wrapped step titles on phones.
// Long runs reuse the bounded activity viewport.
func integrationSteps(cx *core.Scope, get func() Message) core.Node {
	const inlineLimit = 16
	const stepHeight = 32
	tools := func() []Object { return get().Tools }
	step := func(cx *core.Scope, tool func() Object) core.Node {
		icon := core.Icon{SVG: lucide.Monitor(), Style: core.Style{Width: core.Pt(13), Height: core.Pt(13), FlexShrink: core.Shrink(0)}, StyleFunc: func() core.Style { return core.Style{Color: palette(cx).mutedText} }}
		title := dynamicText(cx, func() string {
			actions := objects(tool()["activities"])
			if len(actions) > 0 && str(actions[0], "title") != "" {
				return str(actions[0], "title")
			}
			l := locales.For(cx)
			switch str(tool(), "status") {
			case "failed":
				return l.IntegrationFailed()
			case "inProgress":
				if get().Live {
					return l.IntegrationRunning()
				}
				return l.IntegrationAction()
			}
			return l.IntegrationStep()
		}, 12, true)
		title.Style.FlexShrink = core.Shrink(1)
		title.Style.MinWidth = core.Pt(0)
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, Padding: core.Symmetric(7, 0), MinWidth: core.Pt(0)}, Children: []core.Node{icon, title}}
	}
	line := core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(7.5), Top: core.Pt(4), Bottom: core.Pt(4), Width: core.Pt(1)}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).border} }}
	return core.View{TestID: "integration-steps", Style: core.Style{MinWidth: core.Pt(0), Padding: core.Edges{Left: 25}}, Children: []core.Node{line, core.Show{When: func() bool { return len(tools()) <= inlineLimit }, Then: func(*core.Scope) core.Node {
		return core.Each(tools, func(t Object) string { return str(t, "id") }, func(cx *core.Scope, t func() Object, _ func() int) core.Node { return step(cx, t) })
	}, Else: func(*core.Scope) core.Node {
		return core.List{Count: func() int { return len(tools()) }, EstimatedSize: stepHeight, Style: core.Style{Height: core.Pt(inlineLimit * stepHeight)}, Row: func(cx *core.Scope, r core.ListRow) core.Node {
			return step(cx, func() Object {
				v, i := tools(), r.Index()
				if i < 0 || i >= len(v) {
					return nil
				}
				return v[i]
			})
		}}
	}}}}
}

func (s *State) liveActivity(m Message) bool {
	return m.Live && s.connected() && len(s.approvals) == 0 && s.reading == nil
}

// A nil open signal denotes a status without any details to disclose.
func activityHeadingView(cx *core.Scope, id string, open *core.Signal[bool], summary func() activitySummary, active func() bool) core.Node {
	hover := core.NewSignal(cx, false)
	color := func() core.Color {
		if hover.Get() {
			return ui.Mix(palette(cx).mutedText, palette(cx).foreground, .65)
		}
		return palette(cx).mutedText
	}
	title := func() string { return summary().title }
	kind := core.Untracked(cx, summary).kind
	lines := choose(kind == "integration", 2, 1)
	size := choose(kind == "think", core.Points(13), core.Points(12))
	icon := core.Icon{SVGFunc: func() *core.SVG { return activityType(summary().kind).icon() },
		Style:     core.Style{Width: core.Pt(16), Height: core.Pt(16), FlexShrink: core.Shrink(0)},
		StyleFunc: func() core.Style { return core.Style{Color: color()} }}
	header := core.View{TestID: id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, Padding: core.Symmetric(8, 0), CornerRadius: 8},
		Children: []core.Node{icon, activityText(cx, title, size, lines, color, active)}}
	if open == nil {
		return header
	}
	header.Role, header.LabelFunc = core.RoleButton, title
	header.ShowsExpanded, header.Expanded = true, open.Get
	header.OnMouseEnter = func(core.MouseEvent) { hover.Set(true) }
	header.OnMouseLeave = func(core.MouseEvent) { hover.Set(false) }
	header.OnPress = func(core.PressEvent) { open.Set(!open.Get()) }
	header.StyleFunc = func() core.Style {
		return core.Style{Active: &core.Style{Opacity: core.Alpha(.65)}, FocusVisible: &core.Style{OutlineWidth: 2, OutlineColor: palette(cx).focus}}
	}
	disclosure := func() bool { return summary().kind == "integration" || summary().kind == "think" }
	header.Children = append(header.Children, core.Show{When: func() bool { return disclosure() || open.Get() }, Then: func(*core.Scope) core.Node {
		return core.Icon{SVGFunc: func() *core.SVG {
			if !disclosure() {
				return lucide.ChevronUp()
			}
			if open.Get() {
				return lucide.ChevronDown()
			}
			return lucide.ChevronRight()
		}, Style: core.Style{Width: core.Pt(13), Height: core.Pt(13), FlexShrink: core.Shrink(0)}, StyleFunc: func() core.Style { return core.Style{Color: color()} }}
	}})
	return header
}
