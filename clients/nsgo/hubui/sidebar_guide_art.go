package hubui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

var guideSparks = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 80" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round">
	<path d="M11 27h5m-2.5-2.5v5M109 17h6m-3-3v6M21 61h4m-2-2v4"/>
	<circle cx="36" cy="11" r="1"/><circle cx="117" cy="48" r="1"/>
</svg>`))

func sessionGuideArt(cx *core.Scope, art string) core.Node {
	// Anchor the layers to a single footprint so only the artwork changes
	// when a new computer or Agent becomes available.
	at := func(w, h, x, y core.Points) core.Style {
		return core.Style{Position: core.Absolute, Width: core.Pt(w), Height: core.Pt(h), Left: core.Pt(64 + x - w/2), Top: core.Pt(40 + y - h/2),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	}
	tile := func(style core.Style, angle float32, radius core.Points, front bool, children ...core.Node) core.Node {
		style.Transform.Rotate = angle
		style.CornerRadius, style.BorderWidth = radius, 1
		return core.View{Style: style, StyleFunc: func() core.Style {
			p := palette(cx)
			surface := ui.Mix(p.sidebar, p.foreground, .045)
			if front {
				surface = choose(cx.Dark(), ui.Mix(p.sidebar, p.foreground, .085), p.background)
			}
			return core.Style{Background: surface, BorderColor: ui.Mix(p.sidebar, p.foreground, choose[float32](front, .20, .13)), Color: p.foreground,
				Shadows: []core.BoxShadow{ui.Shadow(0, 3, 8, 0, ui.Black(choose[float32](cx.Dark(), .18, .07)))}}
		}, Children: children}
	}
	layers := []core.Node{core.Icon{SVG: guideSparks, Style: at(128, 80, 0, 0), StyleFunc: func() core.Style { return core.Style{Color: palette(cx).mutedText.Faded(.4)} }}}
	front := at(49, 50, 0, -3)
	var icon core.Node
	switch art {
	case "agent":
		left, right := at(35, 39, -28, 5), at(35, 39, 28, 5)
		left.Padding.Right, right.Padding.Left = 10, 10
		layers = append(layers, tile(left, -16, 10, false, settingsIndicator(cx, lucide.Terminal)), tile(right, 16, 10, false, settingsIndicator(cx, lucide.CodeXml)))
		icon = glyph(cx, lucide.Bot, 28)
	case "desktop":
		layers = append(layers, tile(at(60, 42, -5, -4), -9, 9, false), tile(at(60, 42, 5, -4), 9, 9, false))
		front = at(65, 47, 0, 3)
		icon = core.Group{glyph(cx, lucide.Monitor, 33), core.Icon{SVG: brandLogos["goswarm"], Style: core.Style{Position: core.Absolute, Top: core.Pt(12), Left: core.Pt(24), Width: core.Pt(15), Height: core.Pt(15)}}}
	case "chat":
		layers = append(layers, tile(at(47, 39, -9, 4), -14, 10, false), tile(at(47, 39, 9, 4), 14, 10, false))
		icon = glyph(cx, lucide.MessageSquarePlus, 25)
	case "failed":
		icon = glyph(cx, lucide.Unplug, 25)
	case "offline":
		icon = glyph(cx, lucide.MonitorOff, 25)
	case "filter":
		icon = glyph(cx, lucide.SearchX, 25)
	default:
		icon = glyph(cx, lucide.MonitorSmartphone, 25)
	}
	layers = append(layers, tile(front, 0, 13, true, icon))
	if art == "agent" {
		badge := at(20, 20, 20, 18)
		badge.CornerRadius, badge.BorderWidth = 10, 2
		layers = append(layers, core.View{Style: badge, StyleFunc: func() core.Style {
			p := palette(cx)
			return core.Style{Background: p.foreground, BorderColor: p.sidebar, Color: p.sidebar}
		}, Children: []core.Node{core.Icon{SVG: lucide.Plus(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}}})
	}
	return core.View{TestID: "session-guide-art", PointerEvents: core.PointerEventsNone, Style: core.Style{Width: core.Pt(128), Height: core.Pt(80)}, Children: layers}
}
