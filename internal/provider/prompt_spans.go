package provider

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/monkeyWie/goswarm/internal/swarm"
)

// PromptSpan records one picker selection, including repeated selections.
// Offsets are UTF-8 byte positions in the accompanying text, end exclusive.
// Target is a 1-based index into control.Request.Targets on incoming requests
// before host-side expansion; stored and echoed spans omit Target and carry
// Kind ("profile", "agent", "device" or "file") with optional Agent/Device
// presentation metadata.
type PromptSpan struct {
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Label  string `json:"label"`
	Kind   string `json:"kind,omitempty"`
	Agent  string `json:"agent,omitempty"`
	Device string `json:"device,omitempty"`
	Target int    `json:"target,omitempty"`
}

type PromptSpans []PromptSpan

// PromptRoute is the public part of an expanded reference. A display span
// never authorizes delegation or supplies a profile's private instructions.
type PromptRoute struct {
	Agent, Device, Profile string
}

func (r PromptRoute) Kind() string {
	switch {
	case r.Profile != "":
		return "profile"
	case r.Agent != "":
		return "agent"
	default:
		return "device"
	}
}

func (r PromptRoute) Expand(label string, multiple bool) string {
	if r.Agent == "" {
		return fmt.Sprintf("%s (Goswarm Device Link — load the goswarm skill, device=%q)", label, r.Device)
	}
	action := "delegate"
	if multiple {
		action = "delegate multiple tasks"
	}
	profile := ""
	if r.Profile != "" {
		profile = fmt.Sprintf(", profile=%q", r.Profile)
	}
	return fmt.Sprintf("%s (Goswarm Agent Swarm — load the goswarm skill to %s, agent=%q, device=%q%s)", label, action, r.Agent, r.Device, profile)
}

func ValidSpanBounds(text string, start, end int, label string) (string, bool) {
	if start < 0 || end <= start || end > len(text) || end-start > 32<<10 ||
		!utf8.RuneStart(text[start]) || (end < len(text) && !utf8.RuneStart(text[end])) ||
		len(label) < 2 || len(label) > 8192 || strings.ContainsAny(label, "\r\n\x00") {
		return "", false
	}
	return text[start:end], true
}

func ValidFileSpan(value, label string) bool {
	if len(label) < 2 || label[0] != '@' || !strings.HasPrefix(value, "@\"") {
		return false
	}
	file, err := strconv.Unquote(value[1:])
	return err == nil && (label == "@"+path.Base(file) || label == "@"+path.Base(file)+"/")
}

// Route checks only an explicitly annotated range against the host's current
// expansion format. Native clients such as Codex App can edit text while
// retaining stale elements; require an exact round trip before trusting them.
func (s PromptSpan) Route(text string) (PromptRoute, bool) {
	var r PromptRoute
	value, ok := ValidSpanBounds(text, s.Start, s.End, s.Label)
	if !ok {
		return r, false
	}
	if s.Label[0] == '@' {
		return r, ValidFileSpan(value, s.Label)
	}
	body, ok := strings.CutPrefix(value, s.Label)
	if !ok || s.Label[0] != '#' {
		return r, false
	}
	if rest, ok := strings.CutPrefix(body, " (Goswarm Device Link — load the goswarm skill, "); ok {
		_, _ = fmt.Sscanf(rest, "device=%q)", &r.Device)
	} else {
		rest, ok := strings.CutPrefix(body, " (Goswarm Agent Swarm — load the goswarm skill to delegate multiple tasks, ")
		if !ok {
			rest, ok = strings.CutPrefix(body, " (Goswarm Agent Swarm — load the goswarm skill to delegate, ")
		}
		if !ok {
			return r, false
		}
		if n, _ := fmt.Sscanf(rest, "agent=%q, device=%q", &r.Agent, &r.Device); n != 2 || r.Agent == "" {
			return r, false
		}
		tail, ok := strings.CutPrefix(rest, fmt.Sprintf("agent=%q, device=%q", r.Agent, r.Device))
		if !ok {
			return r, false
		}
		if tail != ")" {
			var ref string
			if n, _ := fmt.Sscanf(tail, ", profile=%q)", &ref); n != 1 || !swarm.ValidRoute(ref) {
				return r, false
			}
			r.Profile = ref
		}
	}
	return r, r.Device != "" && (value == r.Expand(s.Label, false) || value == r.Expand(s.Label, true))
}

// Valid checks display spans structurally without coupling controllers to the
// host's exact prompt wording inside a target's parenthetical expansion.
func (s PromptSpan) Valid(text string) bool {
	value, ok := ValidSpanBounds(text, s.Start, s.End, s.Label)
	if !ok {
		return false
	}
	if s.Label[0] == '@' {
		return (s.Kind == "" || s.Kind == "file") && ValidFileSpan(value, s.Label)
	}
	if s.Label[0] != '#' {
		return false
	}
	switch s.Kind {
	case "profile", "agent", "device":
		return value == s.Label ||
			strings.HasPrefix(value, s.Label+" (") && strings.HasSuffix(value, ")") && !strings.ContainsAny(value, "\r\n\x00")
	case "":
		_, ok := s.Route(text)
		return ok
	default:
		return false
	}
}

func (spans PromptSpans) Valid(text string) bool {
	if len(spans) > 256 {
		return false
	}
	end := 0
	for _, s := range spans {
		if s.Start < end || !s.Valid(text) {
			return false
		}
		end = s.End
	}
	return true
}

func (spans PromptSpans) PlainText(text string) string {
	if len(spans) == 0 || !spans.Valid(text) {
		return text
	}
	var out strings.Builder
	last := 0
	for _, s := range spans {
		out.WriteString(text[last:s.Start])
		out.WriteString(s.Label)
		last = s.End
	}
	out.WriteString(text[last:])
	return out.String()
}

type promptSpansKey struct{}

func WithPromptSpans(ctx context.Context, spans PromptSpans) context.Context {
	if len(spans) == 0 {
		return ctx
	}
	return context.WithValue(ctx, promptSpansKey{}, spans)
}

func SelectedSpans(ctx context.Context) PromptSpans {
	spans, _ := ctx.Value(promptSpansKey{}).(PromptSpans)
	return spans
}
