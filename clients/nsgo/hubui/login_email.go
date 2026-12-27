package hubui

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	emailMenuOffset core.Points = 4
	emailMenuMargin core.Points = 8
)

// These are completion hints only. A custom domain always remains editable.
func emailSuggestions(value string) []base.SuggestItem {
	local, suffix, _ := strings.Cut(value, "@")
	if local == "" || strings.ContainsAny(value, " \t\r\n") || strings.Contains(suffix, "@") {
		return nil
	}
	suffix = strings.ToLower(suffix)
	var items []base.SuggestItem
	for _, domain := range []string{"gmail.com", "qq.com", "163.com", "outlook.com", "icloud.com", "hotmail.com", "126.com", "foxmail.com", "yahoo.com", "proton.me"} {
		if suffix == domain {
			return nil
		}
		address := local + "@" + domain
		if strings.HasPrefix(domain, suffix) && len(address) <= 254 {
			items = append(items, base.SuggestItem{ID: domain, Label: address})
		}
	}
	return items
}

func emailMenuMaxHeight(cx *core.Scope, touch bool, anchor core.Bounds) core.Points {
	if !touch {
		return 192
	}
	const target core.Points = 240
	if anchor.Size.Height <= 0 {
		return target
	}
	safe := cx.Env().SafeArea()
	kb := max(cx.Env().KeyboardHeight(), 0)
	topLimit := max(safe.Top, 0) + emailMenuMargin
	bottomLimit := cx.Env().Window().Height - max(kb, safe.Bottom) - emailMenuMargin
	roomAbove := max(0, anchor.Origin.Y-emailMenuOffset-topLimit)
	roomBelow := max(0, bottomLimit-(anchor.Origin.Y+anchor.Size.Height+emailMenuOffset))
	room := roomAbove
	if roomBelow > roomAbove {
		room = roomBelow
	}
	if room <= 0 {
		return 102
	}
	return min(target, room)
}

func loginField(input formInput) core.Node {
	input.Style = core.Style{Height: core.Pt(46), FontSize: 15, CornerRadius: 11,
		Padding: core.Symmetric(0, 14), MinWidth: core.Pt(0)}
	return input
}

func loginEmailField(cx *core.Scope, value func() string, change func(string), title string, disabled func() bool, submit func()) core.Node {
	ref := new(core.Ref)
	expanded := core.NewSignal(cx, false)
	focused := core.NewSignal(cx, false)
	touch := ui.Touch(cx)
	mounted := true
	cx.Cleanup(func() { mounted = false })
	// Feed the entire draft as one query, including before the user types @.
	// Accepting replaces the address once, even when editing in the middle.
	suggest := core.NewSuggest(cx, core.SuggestOptions{
		Triggers: []core.SuggestTrigger{{Text: "@", AtStart: true}},
		OnAccept: func(_, _ int, value string) {
			change(value)
			end := core.UTF16Len(value)
			ref.SetSelection(end, end)
		},
	})
	anchor := func() {
		if !mounted {
			return
		}
		if b, ok := ref.Bounds(); ok {
			suggest.SetAnchor(b)
		}
	}
	feed := func(v string) {
		anchor()
		if !suggest.Open() {
			// A new edit or arrow press starts a fresh query after acceptance or Escape.
			suggest.Sync("")
		}
		query := "@" + v
		end := core.UTF16Len(query)
		suggest.Feed(query, core.TextRange{Start: end, End: end})
	}
	isDisabled := func() bool { return disabled != nil && disabled() }
	cx.Effect(func() {
		if isDisabled() {
			suggest.Close()
		}
	})
	cx.Effect(func() {
		_ = cx.Env().Window()
		_ = cx.Env().SafeArea()
		_ = cx.Env().KeyboardHeight()
		if focused.Get() || suggest.Open() {
			ref.Measure(func(_, page core.Bounds, ok bool) {
				if mounted && ok {
					suggest.SetAnchor(page)
				}
			})
		}
	})
	input := formInput{Ref: ref, TestID: "account-email", Label: title, Placeholder: "name@example.com", KeyboardType: core.KeyboardEmail,
		AutoComplete: core.AutoCompleteEmail, NoAutoCorrect: true, Role: core.RoleCombobox, Expanded: expanded.Get,
		ActiveDescendantFunc: suggest.ActiveDescendant, ControlsFunc: suggest.Controls,
		Value: value, Disabled: disabled, OnSubmit: func(string) { submit() },
		OnLayout:            func(core.Bounds) { anchor() },
		OnFocus:             func() { focused.Set(true); suggest.SetFocused(true); anchor() },
		OnBlur:              func() { focused.Set(false); suggest.SetFocused(false) },
		OnCaretMove:         func(core.CaretEvent) { anchor() },
		OnCompositionChange: func(e core.Composition) { suggest.SetComposing(e.Composing) },
		OnChange: func(v string) {
			change(v)
			feed(v)
		},
	}
	// Let desktop users reopen dismissed suggestions with Up/Down while the
	// field still holds a completable address.
	reopen := core.Show{When: func() bool {
		return focused.Get() && !suggest.Open() && !suggest.Composing() && !isDisabled() && len(emailSuggestions(value())) > 0
	}, Then: func(cx *core.Scope) core.Node {
		for _, key := range []string{"down", "up"} {
			cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, func() { feed(value()) })
		}
		return nil
	}}
	// Bottom sheets sit directly above the software keyboard on touch devices,
	// so opening upward keeps multiple candidates visible and clear of the IME.
	menu := base.SuggestList{
		Suggest:   suggest,
		Items:     emailSuggestions,
		Label:     title,
		TestID:    "account-email-options",
		Placement: choose(touch, core.PlaceTop, core.PlaceBottom),
		Align:     core.AlignStart,
		Offset:    emailMenuOffset,
		Margin:    emailMenuMargin,
		OnOpen:    func() { expanded.Set(true) },
		OnClose:   func() { expanded.Set(false) },
		PopupStyleFunc: func() core.Style {
			c := palette(cx)
			bounds := suggest.Anchor()
			shadowAlpha := float32(choose(cx.Dark(), 0.36, 0.16))
			st := core.Style{
				Width:        core.Pt(bounds.Size.Width),
				MaxHeight:    core.Pt(emailMenuMaxHeight(cx, touch, bounds)),
				Padding:      core.All(4),
				CornerRadius: 11,
				BorderWidth:  1,
				Background:   c.elevated,
				BorderColor:  c.border,
				Color:        c.foreground,
				Shadows:      []core.BoxShadow{ui.Shadow(0, 6, 20, 0, ui.Black(shadowAlpha))},
			}
			if cx.Env().IncreaseContrast() {
				st.BorderColor = c.mutedText
			}
			return st
		},
		ItemStyle: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			MinHeight:      core.Pt(choose(touch, core.Points(44), 36)),
			Padding:        core.Symmetric(4, 10),
			CornerRadius:   7,
			JustifyContent: core.JustifyStart,
		},
		ItemStyleFunc: func() core.Style {
			c := palette(cx)
			focusAlpha := float32(choose(cx.Dark(), 0.14, 0.09))
			if cx.Env().IncreaseContrast() {
				focusAlpha = float32(choose(cx.Dark(), 0.22, 0.16))
			}
			highlight := core.Style{Background: c.readingText.Faded(focusAlpha)}
			pressed := core.Style{Background: c.readingText.Faded(focusAlpha + 0.06)}
			return core.Style{
				Color:  c.foreground,
				Focus:  &highlight,
				Active: &pressed,
			}
		},
		RenderItem: func(item base.SuggestItem, index int) core.Node {
			return core.Text{
				TestID:   "account-email-option-" + strconv.Itoa(index),
				Content:  item.Label,
				MaxLines: 1,
				Style: core.Style{
					FontSize:   choose(touch, core.Points(15), 14),
					LineHeight: choose(touch, core.Points(20), 19),
					FlexGrow:   1,
					FlexShrink: core.Shrink(1),
					MinWidth:   core.Pt(0),
				},
				StyleFunc: func() core.Style { return core.Style{Color: palette(cx).foreground} },
			}
		},
	}
	return core.Group{loginField(input), reopen, menu}
}
