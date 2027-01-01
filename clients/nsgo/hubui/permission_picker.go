package hubui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/ui/chat"
)

func permissionIcon(id string, modes map[string]string, full bool) func() *core.SVG {
	mode := modes[id]
	if mode == "" {
		mode = id
	}
	switch {
	case full:
		return lucide.TriangleAlert
	case mode == "read-only":
		return lucide.Eye
	case mode == "plan":
		return lucide.ClipboardList
	case mode == "ask":
		return lucide.Hand
	case mode == "accept-edits":
		return lucide.Pencil
	case mode == "auto":
		return lucide.ShieldCheck
	default:
		return lucide.Shield
	}
}

func compactPermissionStyle() core.Style {
	const size = 44
	return core.Style{Width: core.Pt(size), MinWidth: core.Pt(size), Height: core.Pt(size), FlexShrink: core.Shrink(0),
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: 8}
}

func permissionText(value string, size core.Points, weight core.FontWeight, ink func() core.Color) core.Text {
	return core.Text{Content: value, Style: core.Style{FontSize: size, FontWeight: weight},
		StyleFunc: func() core.Style { return core.Style{Color: ink()} }}
}

func permissionGlyph(icon func() *core.SVG, size core.Points, ink func() core.Color) core.Node {
	glyph := tintedGlyph(icon, size, ink)
	glyph.TestID = "permission-glyph"
	glyph.Style.FlexShrink = core.Shrink(0)
	return glyph
}

func permissionPicker(cx *core.Scope, id, title, selected string, options []chat.Option, modes map[string]string, fullIDs map[string]bool, fullSelected, compact bool, change func(string)) core.Node {
	open := core.NewSignal(cx, false)
	warning := func() core.Color { return cx.Palette().Warning }
	textColor := func() core.Color { return palette(cx).foreground }
	muted := func() core.Color { return palette(cx).mutedText }
	triggerInk := muted
	if fullSelected {
		triggerInk = warning
	}
	rows := []core.Node{label(cx, options[0].Group, 12, true)}
	for _, opt := range options {
		ink, secondary, check := textColor, muted, textColor
		if fullIDs[opt.ID] {
			ink, secondary, check = warning, warning, warning
		}
		icon := permissionIcon(opt.ID, modes, fullIDs[opt.ID])
		lines := []core.Node{permissionText(opt.Label, 13, ui.Medium, ink)}
		if opt.Description != "" {
			lines = append(lines, permissionText(opt.Description, 12, ui.Regular, secondary))
		}
		children := []core.Node{
			tintedGlyph(icon, 16, secondary),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: lines},
		}
		if opt.ID == selected {
			children = append(children, tintedGlyph(lucide.Check, 14, check))
		}
		rows = append(rows, base.Button{Label: opt.Label, Selected: func() bool { return opt.ID == selected },
			Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(6, 8), CornerRadius: 6},
			StyleFunc: func() core.Style { return pressStyle(cx) },
			OnPress:   func(core.PressEvent) { open.Set(false); change(opt.ID) }, Children: children})
	}
	style := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(4, 8), Gap: 4, CornerRadius: 8}
	icon := permissionIcon(selected, modes, fullSelected)
	var trigger core.Node = core.Group{permissionGlyph(icon, 16, triggerInk), permissionText(title, 13, ui.Regular, triggerInk)}
	if compact {
		style = compactPermissionStyle()
		trigger = permissionGlyph(icon, 20, triggerInk)
	}
	return base.Popover{TestID: "composer-setting-" + id, Label: title, Open: open.Get, OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Placement: core.PlaceTop, Align: core.AlignStart, Offset: 4, Margin: 8,
		Style: style,
		StyleFunc: func() core.Style {
			if compact {
				return contextualIconStyle(cx)
			}
			st := pressStyle(cx)
			if open.Get() {
				st.Background = palette(cx).muted
			}
			return st
		},
		Trigger: trigger, Tooltip: tooltipCard(cx, label(cx, title, 12, false)),
		PopupStyleFunc: func() core.Style {
			return ui.FinOf(cx).Menu().Over(core.Style{Width: core.Pt(min(320, cx.Env().Window().Width-16)), CornerRadius: ui.RadiusCard, BorderWidth: 1})
		},
		Children: []core.Node{core.Scroll{Style: core.Style{MaxHeight: core.Pt(348), FlexShrink: core.Shrink(1)}, Children: []core.Node{core.View{Style: core.Style{Padding: core.All(6), Gap: 2}, Children: rows}}}}}
}
