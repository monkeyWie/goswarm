package hubui

import (
	"regexp"
	"strings"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/messagecontent"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
)

// Use temporary inline slots so Markdown cannot reinterpret punctuation in
// picker labels. Slots never enter the transcript, clipboard or Agent input.
var targetSlot = textview.Extension{Name: "composer-target", Pattern: regexp.MustCompile("[\ue000-\ue0ff]")}

func (links messageLinks) userDocument(text string, spans provider.PromptSpans) textview.Document {
	markdown := func(s string) string { return messagecontent.UserMarkdown(strings.TrimRight(s, " \t\r\n")) }
	if len(spans) > 0 && spans.Valid(text) && !targetSlot.Pattern.MatchString(text) {
		links.targets = map[string]composerReference{}
		var b strings.Builder
		last := 0
		for i, span := range spans {
			b.WriteString(text[last:span.Start])
			last = span.End
			kind, agent, device := span.Kind, span.Agent, span.Device
			if kind == "" {
				if span.Label[0] == '@' {
					kind = "file"
				} else if route, ok := span.Route(text); ok {
					kind, agent, device = route.Kind(), route.Agent, route.Device
				}
			}
			if kind != "profile" && kind != "agent" && kind != "device" {
				b.WriteString(span.Label)
				continue
			}
			slot := string(rune(0xe000 + i))
			links.targets[slot] = composerReference{Kind: kind, Label: span.Label, Target: &control.ComposerTarget{Agent: agent, Device: device}}
			b.WriteString(slot)
		}
		b.WriteString(text[last:])
		source := markdown(b.String())
		doc := links.decorate(textview.Parse(source, targetSlot), source)
		if len(links.targets) == 0 {
			return doc
		}
		// Code fences, inline code and link destinations are literal text.
		// Fall back to the original labels if Markdown consumed any slot.
		links.targets = nil
	}
	source := markdown(spans.PlainText(text))
	return links.decorate(textview.Parse(source), source)
}

func (s *State) targetSpan(ref composerReference) core.Span {
	return core.Span{Content: ref.Label, Attachment: core.Func(func(cx *core.Scope) core.Node {
		return ref.chipView(cx, s, "message-reference-"+ref.Kind, false)
	})}
}
