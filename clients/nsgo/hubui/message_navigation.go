package hubui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/pkg/persistence"
	"github.com/nsgo-dev/nsgo/core"
)

const navigationTickHeight = 12

type messageNavigationTarget struct {
	id     string
	row    int
	stored persistence.Landmark
}

func messageNavigationTargets(rows []Message, height core.Points) []messageNavigationTarget {
	indices := []int{}
	for i := range rows {
		if rows[i].Role == "user" {
			indices = append(indices, i)
		}
	}
	n := min(len(indices), 24, max(1, int((height-48)/navigationTickHeight)))
	out := make([]messageNavigationTarget, n)
	for i := range n {
		index := 0
		if n > 1 {
			index = i * (len(indices) - 1) / (n - 1)
		}
		r := indices[index]
		out[i] = messageNavigationTarget{id: rows[r].ID, row: r}
	}
	return out
}

type messageNavigationPreview struct{ instruction, response string }

func navigationPreview(rows []Message, target messageNavigationTarget) messageNavigationPreview {
	if target.row < 0 {
		a := target.stored
		return messageNavigationPreview{navigationInstruction(a.Preview, a.HasAttachments), navigationSnippet(a.Response, 480)}
	}
	if target.row >= len(rows) || rows[target.row].ID != target.id {
		return messageNavigationPreview{}
	}
	user := rows[target.row]
	preview := messageNavigationPreview{instruction: navigationInstruction(messagePreviewText(user), len(user.Attachments) > 0)}
	for i := target.row + 1; i < len(rows); i++ {
		m := rows[i]
		if m.Role == "user" || user.Turn != "" && m.Turn != "" && m.Turn != user.Turn {
			return preview
		}
		if m.Role == "assistant" && strings.TrimSpace(m.Text) != "" {
			preview.response = navigationSnippet(messagePreviewText(m), 480)
			if preview.response != "" {
				return preview
			}
		}
	}
	// A page can end between an instruction and its reply.
	preview.response = navigationSnippet(target.stored.Response, 480)
	return preview
}

func navigationInstruction(text string, attachments bool) string {
	if instruction := navigationSnippet(text, 180); instruction != "" {
		return instruction
	}
	l := locales.Current()
	return choose(attachments, l.NavAttachmentMessage(), l.NavUserMessage())
}

// Bound preview layout work even for very large historical responses.
func navigationSnippet(text string, limit int) string {
	var out strings.Builder
	space, count := false, 0
	for _, r := range text {
		if unicode.IsSpace(r) {
			space = out.Len() > 0
			continue
		}
		if count >= limit {
			out.WriteRune('…')
			break
		}
		if space {
			out.WriteByte(' ')
			space = false
		}
		out.WriteRune(r)
		count++
	}
	return out.String()
}

func (s *State) messageNavigation(cx *core.Scope, rows *core.Memo[[]Message], viewport *core.Signal[core.Size], navigate func(int)) core.Node {
	targets := core.NewMemoFunc(cx, func() []messageNavigationTarget {
		if s.snapshots != nil && s.snapshots.storage != nil {
			s.read()
		}
		view := rows.Get()
		height := viewport.Get().Height
		if !flag(s.transcript, "_localOlder") || len(s.landmarks) == 0 {
			return messageNavigationTargets(view, height)
		}
		indices := map[string]int{}
		for i, v := range view {
			indices[v.ID] = i
		}
		out := []messageNavigationTarget{}
		for _, i := range persistence.Samples(len(s.landmarks), min(24, max(1, int((height-48)/navigationTickHeight)))) {
			a := s.landmarks[i]
			row, ok := indices[a.ID]
			if !ok {
				row = -1
			}
			out = append(out, messageNavigationTarget{id: a.ID, row: row, stored: a})
		}
		return out
	}, slices.Equal[[]messageNavigationTarget])
	hover := core.NewSignal(cx, float32(-100))
	// One floating surface follows the selected tick. Only the first entry
	// waits. A short grace period bridges leave/enter events on adjacent ticks.
	active, show := hoverPreview(cx, "")
	var pointer, focused string
	var stop func() bool
	cancel := func() {
		if stop != nil {
			stop()
			stop = nil
		}
	}
	cx.Cleanup(cancel)
	selectTick := func(next string) {
		cancel()
		show(next)
	}
	enter := func(next string) {
		if !cx.Env().Desktop() {
			return
		}
		pointer = next
		cancel()
		if core.Untracked(cx, active) != "" {
			show(next)
			return
		}
		stop = cx.AfterFunc(60*time.Millisecond, func() { stop = nil; show(next) })
	}
	leave := func(prev string) {
		if pointer != prev {
			return
		}
		pointer = ""
		cancel()
		hover.Set(-100)
		if core.Untracked(cx, active) != "" {
			stop = cx.AfterFunc(45*time.Millisecond, func() { stop = nil; show(focused) })
		}
	}
	selected := core.NewMemo(cx, func() int {
		t := active()
		if t == "" {
			return -1
		}
		return slices.IndexFunc(targets.Get(), func(item messageNavigationTarget) bool { return item.id == t })
	})
	preview := core.NewMemo(cx, func() messageNavigationPreview {
		i := selected.Get()
		if i < 0 || i >= len(targets.Get()) {
			return messageNavigationPreview{}
		}
		return navigationPreview(rows.Get(), targets.Get()[i])
	})
	popup := core.Show{When: func() bool { return selected.Get() >= 0 }, Then: func(cx *core.Scope) core.Node {
		cx.OnKey("escape", func() { selectTick("") })
		return navigationOverlay(cx, func() core.Points {
			// The ticks are centered as a group in the timeline. Keep the
			// full preview inside short viewports, including the end ticks.
			dy := core.Points(2*selected.Get()+1-len(targets.Get())) * navigationTickHeight / 2
			limit := max(0, viewport.Get().Height/2-64)
			return max(-limit, min(limit, dy))
		}, viewport, preview)
	}}
	return core.View{TestID: "message-navigation", PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(4), Width: core.Pt(44), JustifyContent: core.JustifyCenter}, Children: []core.Node{
		popup, core.View{Style: core.Style{MaxHeight: core.Pt(288)}, Children: []core.Node{
			core.Each(targets.Get, func(t messageNavigationTarget) string { return t.id }, func(cx *core.Scope, target func() messageNavigationTarget, index func() int) core.Node {
				id := fmt.Sprintf("message-tick-%s", target().id)
				button := target().id
				move := func(e core.MouseEvent) { hover.Set(float32(index()) + float32(e.Position.Y/navigationTickHeight) - .5) }
				cx.Cleanup(func() {
					if pointer == button {
						cancel()
						pointer = ""
						hover.Set(-100)
					}
					if focused == button {
						focused = ""
					}
					if core.Untracked(cx, active) == button {
						show("")
					}
				})
				return core.View{TestID: id, Role: core.RoleButton, Label: locales.For(cx).JumpToMessage(),
					AccessibilityDescriptionFunc: func() string {
						if active() != button {
							return ""
						}
						p := preview.Get()
						return strings.TrimSpace(p.instruction + " " + p.response)
					},
					OnFocus: func() { focused = button; selectTick(button) },
					OnBlur: func() {
						if focused == button {
							focused = ""
							selectTick(pointer)
						}
					},
					OnMouseEnter: func(e core.MouseEvent) { move(e); enter(button) }, OnMouseMove: move,
					OnMouseLeave: func(core.MouseEvent) { leave(button) },
					OnPress: func(core.PressEvent) {
						selectTick("")
						t := target()
						if t.row >= 0 {
							navigate(t.row)
						} else {
							s.openLandmark(t.stored, navigate)
						}
					},
					Style: core.Style{Height: core.Pt(navigationTickHeight), Width: core.Pt(44), JustifyContent: core.JustifyCenter, Padding: core.Edges{Left: 8}},
					StyleFunc: func() core.Style {
						return core.Style{FocusVisible: pressStyle(cx).FocusVisible, Active: &core.Style{Opacity: core.Alpha(.6)}}
					},
					Children: []core.Node{core.View{TestID: id + "-bar", Style: core.Style{Width: core.Pt(9), Height: core.Pt(2), CornerRadius: 1, TransformOrigin: core.ObjectPosition{X: core.PositionAxis{Offset: core.Pct(0)}, Y: core.PositionAxis{Offset: core.Pct(50)}}}, StyleFunc: func() core.Style {
						distance := float64(float32(index()) - hover.Get())
						wave := float32(math.Exp(-distance * distance / 3))
						st := core.Style{Background: palette(cx).foreground, Opacity: core.Alpha(.3 + .7*wave), Transform: core.Transform{ScaleX: 1 + 2*wave}}
						if !cx.Env().ReduceMotion() {
							st.Transition = core.Transition{Duration: 140 * time.Millisecond, Easing: core.EaseOut, Properties: core.TransitionTransform | core.TransitionOpacity}
						}
						return st
					}}},
				}
			}),
		}},
	}}
}

func navigationOverlay(cx *core.Scope, offset func() core.Points, viewport *core.Signal[core.Size], preview *core.Memo[messageNavigationPreview]) core.Node {
	// Keep the preview in the timeline so moving it never opens a native panel.
	return core.View{PointerEvents: core.PointerEventsNone, AccessibilityElementsHidden: func() bool { return true },
		Style: core.Style{Position: core.Absolute, Left: core.Pt(56), Top: core.Pct(50), Padding: core.All(16), CornerRadius: 14, BorderWidth: 1},
		StyleFunc: func() core.Style {
			c := palette(cx)
			return core.Style{Transform: core.Transform{TranslateY: offset(), TranslateYPercent: -50}, Width: core.Pt(min(340, max(120, viewport.Get().Width-80))), Background: c.muted, Color: c.foreground, BorderColor: c.border, Shadows: []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 18, Color: core.RGB(0).Faded(.15)}}}
		},
		Children: []core.Node{core.View{TestID: "message-navigation-preview", Style: core.Style{Gap: 8}, Children: []core.Node{
			core.Text{TestID: "navigation-instruction", ContentFunc: func() string { return preview.Get().instruction }, MaxLines: 1, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightMedium}},
			core.Show{When: func() bool { return preview.Get().response != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: "navigation-response", ContentFunc: func() string { return preview.Get().response }, MaxLines: 3, Style: core.Style{FontSize: 12, LineHeight: 19}, StyleFunc: func() core.Style { return core.Style{Color: palette(cx).mutedText} }}
			}},
		}}},
	}
}
