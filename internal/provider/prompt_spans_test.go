package provider

import (
	"strings"
	"testing"
)

func TestPromptSpanRequiresAnExactAnnotatedRoute(t *testing.T) {
	profile := strings.Repeat("1", 32) + "." + strings.Repeat("a", 32)
	for _, route := range []PromptRoute{
		{Device: "local"},
		{Agent: "pi", Device: "Mac \"Mini\", profile=\"" + profile + "\""},
		{Agent: "codex-app", Device: "https://host|peer", Profile: profile},
	} {
		for _, plan := range []bool{false, true} {
			label := "#分组 *A*"
			expanded := route.Expand(label, plan)
			if !strings.Contains(expanded, "load the goswarm skill") || strings.Contains(expanded, "agent run") || strings.Contains(expanded, "agent plan") {
				t.Fatalf("unexpected expanded prompt: %q", expanded)
			}
			prefix := "先 " + expanded + "\n请 "
			text := prefix + expanded
			span := PromptSpan{Start: len(prefix), End: len(text), Label: label}
			if got, ok := span.Route(text); !ok || got != route {
				t.Fatalf("route did not round trip: %v", route)
			}
			if (PromptSpans{span}).PlainText(text) != prefix+label {
				t.Fatal("pasted command changed")
			}
			for _, bad := range []PromptSpans{nil, {span, span}, {{Start: -1, End: 0, Label: label}}, {{Start: span.Start, End: span.End + 1, Label: label}}, {{Start: span.Start, End: span.End - 1, Label: label}}, {{Start: span.Start, End: span.End, Label: "#other"}}} {
				if bad.PlainText(text) != text {
					t.Fatal("invalid annotations concealed user input")
				}
			}
			future := prefix + label + " (Future Host Wording v2, anything=1)"
			typed := PromptSpan{Start: len(prefix), End: len(future), Label: label, Kind: route.Kind()}
			if !typed.Valid(future) || (PromptSpans{typed}).PlainText(future) != prefix+label {
				t.Fatalf("typed display span rejected future host wording: %q", future)
			}
			unexpanded := prefix + label
			clean := PromptSpan{Start: len(prefix), End: len(unexpanded), Label: label, Kind: route.Kind()}
			if !clean.Valid(unexpanded) || (PromptSpans{clean}).PlainText(unexpanded) != unexpanded {
				t.Fatalf("typed display span rejected clean label: %q", unexpanded)
			}
			multiline := prefix + label + " (line1\nline2)"
			if (PromptSpan{Start: len(prefix), End: len(multiline), Label: label, Kind: route.Kind()}).Valid(multiline) {
				t.Fatal("multiline span should be rejected")
			}
			if (PromptSpan{Start: len(prefix), End: len(future), Label: label, Kind: "unknown"}).Valid(future) {
				t.Fatal("unknown span kind should be rejected")
			}
		}
	}
}
