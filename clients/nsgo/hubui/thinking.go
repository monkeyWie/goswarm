package hubui

import (
	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *State) thinking(cx *core.Scope, get func() Message) core.Node {
	active := func() bool { return get == nil || s.liveActivity(get()) }
	heading := core.NewMemo(cx, func() activitySummary {
		l := locales.For(cx)
		return activitySummary{kind: "think", title: choose(active(), l.ThinkingLabel(), l.ThinkingSummary())}
	})
	style := core.Style{MinWidth: core.Pt(0), Padding: core.Edges{Top: 4, Bottom: 12}}
	if get == nil {
		return core.View{Style: style, Children: []core.Node{activityHeadingView(cx, "thinking-status", nil, heading.Get, active)}}
	}
	id := core.Untracked(cx, get).ID
	open := core.NewSignal(cx, false)
	return core.View{TestID: "message-" + id, Style: style, Children: []core.Node{
		activityHeadingView(cx, "thinking-toggle-"+id, open, heading.Get, active),
		core.Show{When: open.Get, Then: func(cx *core.Scope) core.Node {
			// Render summary formatting without opening links or fetching images.
			body := ui.TextView{
				MarkdownFunc: func() string { return get().Text }, Selectable: true,
				Options:     textview.Options{Streaming: core.Untracked(cx, get).Live},
				RenderImage: func(cx *core.Scope, im textview.Image) core.Node { return label(cx, im.Alt, 13, true) },
				Styles:      textview.Styles{textview.PartRoot: core.Style{FontSize: 13, LineHeight: 21, MinWidth: core.Pt(0)}},
				StyleOf: func(part textview.Part) core.Style {
					switch part {
					case textview.PartRoot, textview.PartParagraph, textview.PartHeading, textview.PartLink:
						return core.Style{Color: palette(cx).mutedText}
					}
					return core.Style{}
				},
			}
			line := core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(7.5), Top: core.Pt(3), Bottom: core.Pt(3), Width: core.Pt(1)}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).border} }}
			return core.View{TestID: "thinking-body-" + id, Style: core.Style{MinWidth: core.Pt(0), Padding: core.Edges{Left: 25}}, Children: []core.Node{line, body}}
		}},
	}}
}
