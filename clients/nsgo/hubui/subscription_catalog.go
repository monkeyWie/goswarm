package hubui

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// Offers arrive in level order. Prefer the next available upgrade for a
// subscriber, but always honor an explicit selection for the current term.
func billingSelection(status Object, plans []Object, term, chosen string) ([]Object, Object) {
	var visible []Object
	var selected, current, next Object
	for _, p := range plans {
		if number(object(object(p["offers"])[term]), "due") <= 0 {
			continue
		}
		visible = append(visible, p)
		id := str(p, "id")
		if id == chosen {
			selected = p
		}
		if id == str(status, "plan") {
			current = p
		}
		if next == nil && number(p, "level") > number(status, "planLevel") && flag(p, "purchasable") {
			next = p
		}
	}
	if selected == nil && flag(status, "renewing") && str(status, "scheduledPlan") == "" {
		selected = next
	}
	if selected == nil {
		selected = current
	}
	if selected == nil && len(visible) > 0 {
		selected = visible[0]
	}
	return visible, selected
}

func billingText(cx *core.Scope, value string, size core.Points) core.Text {
	t := label(cx, value, size, false)
	t.Style.FontWeight = core.FontWeightSemibold
	t.Style.FlexShrink = core.Shrink(1)
	t.Style.MinWidth = core.Pt(0)
	return t
}

func billingTerms(cx *core.Scope, term string, q Object) string {
	l := locales.For(cx)
	year := strings.HasSuffix(term, "year")
	period := choose(year, l.BillingYear(), l.BillingMonth())
	if strings.HasPrefix(term, "once_") {
		return l.BillingPass(period)
	}
	price := dollars(number(q, "renewal"))
	switch n := number(q, "introPeriods"); n {
	case 0:
		return choose(year, l.BillingRenewYear(price), l.BillingRenewMonth(price))
	case 1:
		return choose(year, l.BillingAfterYear(price), l.BillingAfterMonth(price))
	default:
		return l.BillingIntro(period, fmt.Sprint(n), price)
	}
}

func billingUnit(cx *core.Scope, q Object, annual, once bool) string {
	l := locales.For(cx)
	if once {
		return choose(annual, l.BillingYearPass(), l.BillingMonthPass())
	}
	if number(q, "introPeriods") == 1 {
		return choose(annual, l.BillingFirstYear(), l.BillingFirstMonth())
	}
	return choose(annual, l.BillingPerYear(), l.BillingPerMonth())
}

func billingTiers(cx *core.Scope, plans []Object, active, current, term string, chooseTier func(string)) core.Node {
	l := locales.For(cx)
	multi := len(plans) > 1
	annual, once := strings.HasSuffix(term, "year"), strings.HasPrefix(term, "once_")
	var cards []core.Node
	for _, p := range plans {
		id, name := str(p, "id"), str(p, "name")
		q := object(object(p["offers"])[term])
		base, due := number(q, "base"), number(q, "due")
		save := savings(base, due)
		unit := billingUnit(cx, q, annual, once)
		title := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}}
		if icon := planMark(markLevel(id, number(p, "level"))); icon != nil {
			title.Children = append(title.Children, glyph(cx, icon, choose(multi, core.Points(19), core.Points(25))))
		}
		title.Children = append(title.Children, billingText(cx, name, choose(multi, core.Points(16), core.Points(23))))
		price := billingText(cx, dollars(due), choose(multi, core.Points(21), core.Points(26)))
		price.Style.FlexShrink = core.Shrink(0)
		price.Style.LineHeight = price.Style.FontSize * 1.25
		old := label(cx, dollars(base), choose(multi, core.Points(12), core.Points(14)), true)
		old.Style.TextDecoration = core.TextDecorationLineThrough
		unitText := label(cx, unit, 12, true)
		amount := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignBaseline, Gap: 4, MaxWidth: core.Pct(100)}, Children: []core.Node{price, unitText}}
		if !multi {
			if save != "" {
				amount.Children = append([]core.Node{old}, amount.Children...)
			}
			return core.View{TestID: "billing-price", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 6, Padding: core.Symmetric(4, 0)}, Children: []core.Node{title, amount}}
		}
		selected := active == id
		dot := glyph(cx, choose(selected, lucide.CircleDot, lucide.Circle), 16).(core.Icon)
		dot.StyleFunc = func() core.Style {
			return core.Style{Color: choose(selected, deviceAccent(cx), palette(cx).border)}
		}
		title.Children = append(title.Children, spacer(), dot)
		info := choose(annual, l.BillingYearlyRenewal(), l.BillingMonthlyRenewal())
		if once {
			info = l.BillingNoRenewal()
		}
		var caption core.Node
		if id == current {
			info = l.BillingCurrent()
		} else if save != "" {
			info = l.BillingSave(save)
			caption = core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 5}, Children: []core.Node{old, label(cx, info, 12, true)}}
		}
		if caption == nil {
			caption = label(cx, info, 12, true)
		}
		card := button(cx, "billing-tier-"+id, name+", "+dollars(due)+" "+unit+", "+info, nil, "ghost", func() { chooseTier(id) }).(core.View)
		card.Selected = func() bool { return selected }
		card.Style = core.Style{FlexBasis: core.Pct(47), FlexGrow: 1, MinWidth: core.Pt(0), Padding: core.Symmetric(10, 11), CornerRadius: 14, Gap: 5, BorderWidth: 1}
		card.StyleFunc = func() core.Style {
			c := palette(cx)
			return pressStyle(cx).Merge(core.Style{BorderColor: choose(selected, c.foreground, c.border)})
		}
		card.Children = []core.Node{title, amount, caption}
		cards = append(cards, card)
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 9}, Children: cards}
}

func billingBanner(cx *core.Scope, q Object, lang string, singleTier bool) core.Node {
	l := locales.For(cx)
	banner := object(q["banner"])
	title, copyText := str(object(banner["title"]), lang), str(object(banner["copy"]), lang)
	save := savings(number(q, "base"), number(q, "due"))
	if title == "" && copyText == "" && (!singleTier || save == "") {
		return nil
	}
	heading := row(glyph(cx, lucide.Tag, 14)).(core.View)
	heading.Style.Gap = 6
	if title != "" {
		heading.Children = append(heading.Children, billingText(cx, title, 13))
	}
	if singleTier && save != "" {
		if title != "" {
			heading.Children = append(heading.Children, spacer())
		}
		heading.Children = append(heading.Children, billingText(cx, l.BillingSave(save), 12))
	}
	panel := core.View{TestID: "billing-banner", Style: core.Style{Padding: core.Symmetric(11, 13), CornerRadius: 12, Gap: 5}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: []core.Node{heading}}
	if copyText != "" {
		panel.Children = append(panel.Children, label(cx, copyText, 13, true))
	}
	return panel
}

type benefitRow struct {
	valued bool
	title  string
	cells  []Object
}

func termBenefits(plan Object, term string) []Object {
	if terms, ok := plan["termFeatures"]; ok {
		return objects(object(terms)[term])
	}
	return objects(plan["features"])
}

// IDs align the columns. The service supplies both the full pricing line and
// a compact label for typed values, including their unit and reset interval.
func compareBenefits(plans []Object, term, lang string) (different []benefitRow, shared []string, complete bool) {
	index := map[string]int{}
	var rows []benefitRow
	for i, p := range plans {
		for _, feature := range termBenefits(p, term) {
			id, text := str(feature, "id"), str(feature, lang)
			if id == "" || text == "" {
				return nil, nil, false
			}
			title := text
			valued := str(feature, "type") == "quantity" || str(feature, "type") == "choice"
			if valued {
				title = str(object(feature["name"]), lang)
				if title == "" || str(object(feature["display"]), lang) == "" || feature["value"] == nil {
					return nil, nil, false
				}
			}
			j, exists := index[id]
			if !exists {
				j = len(rows)
				index[id] = j
				rows = append(rows, benefitRow{valued: valued, title: title, cells: make([]Object, len(plans))})
			}
			if rows[j].cells[i] != nil || rows[j].title != title || rows[j].valued != valued {
				return nil, nil, false
			}
			rows[j].cells[i] = feature
		}
	}
	for _, r := range rows {
		same := true
		first := r.cells[0]
		for _, cell := range r.cells {
			if cell == nil || !reflect.DeepEqual(cell["value"], first["value"]) || str(cell, lang) != str(first, lang) {
				same = false
				break
			}
		}
		if same {
			shared = append(shared, str(first, lang))
		} else {
			different = append(different, r)
		}
	}
	return different, shared, true
}

func benefitTable(cx *core.Scope, plans []Object, active, lang string, rows []benefitRow) core.Node {
	l := locales.For(cx)
	table := core.View{TestID: "billing-comparison"}
	for i := -1; i < len(rows); i++ {
		header := i < 0
		title := l.BillingCompare()
		if !header {
			title = rows[i].title
		}
		text := label(cx, title, 13, false)
		if header {
			text.Style.FontWeight = core.FontWeightSemibold
		}
		line := core.View{Style: core.Style{Direction: core.Row, MinHeight: core.Pt(36)}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pct(choose(len(plans) == 2, float32(42), float32(32))), JustifyContent: core.JustifyCenter, Padding: core.Edges{Right: 4, Top: 6, Bottom: 6}}, Children: []core.Node{text}},
		}}
		for j, plan := range plans {
			id, name := str(plan, "id"), str(plan, "name")
			if id == "free" {
				name = l.BillingFree()
			}
			selected := id == active
			cell := core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, Padding: core.Symmetric(5, 2)}}
			// Leave space for localized quantities and option names in a three-tier comparison.
			if len(plans) == 3 && id == "free" {
				cell.Style.FlexGrow = 0.75
			}
			if selected {
				cell.StyleFunc = func() core.Style { return core.Style{Background: palette(cx).muted} }
				if header {
					cell.Style.CornerRadii = core.Corners{TopLeft: 9, TopRight: 9}
				}
				if i == len(rows)-1 {
					cell.Style.CornerRadii = core.Corners{BottomLeft: 9, BottomRight: 9}
				}
			}
			value := name
			if !header {
				f := rows[i].cells[j]
				switch {
				case f == nil:
					value = "—"
					cell.Label = title + ", " + name + ", " + l.BillingExcluded()
				case rows[i].valued:
					value = str(object(f["display"]), lang)
					cell.Label = title + ", " + name + ", " + value
				default:
					value = ""
					cell.Label = title + ", " + name + ", " + l.BillingIncluded()
					check := glyph(cx, lucide.Check, 16).(core.Icon)
					check.StyleFunc = func() core.Style { return core.Style{Color: deviceAccent(cx)} }
					cell.Children = []core.Node{check}
				}
			}
			if value != "" {
				t := label(cx, value, choose(len(plans) > 2 && !header, core.Points(12), core.Points(13)), id == "free" || value == "—")
				t.Style.TextAlign, t.Style.MaxWidth = core.TextAlignCenter, core.Pct(100)
				if header || selected && value != "—" {
					t.Style.FontWeight = core.FontWeightSemibold
				}
				cell.Children = []core.Node{t}
			}
			line.Children = append(line.Children, cell)
		}
		table.Children = append(table.Children, line, sectionDivider(cx))
	}
	if len(plans) > 3 {
		table.Style.Width = core.Pt(core.Points(98 * len(plans)))
		return core.Scroll{Horizontal: true, Children: []core.Node{table}}
	}
	return table
}

func billingBenefits(cx *core.Scope, free, selected Object, visible []Object, term, lang string, expanded *core.Signal[bool]) []core.Node {
	l := locales.For(cx)
	plans := append([]Object{free}, visible...)
	rows, shared, complete := compareBenefits(plans, term, lang)
	var items []core.Node
	if !complete || str(free, "id") != "free" {
		// An incomplete catalog cannot establish differences or shared benefits.
		for _, f := range termBenefits(selected, term) {
			t := label(cx, str(f, lang), 13, false)
			t.Style.FlexShrink = core.Shrink(1)
			items = append(items, row(glyph(cx, lucide.Check, 15), t))
		}
		return items
	}
	if len(rows) > 0 {
		items = append(items, benefitTable(cx, plans, str(selected, "id"), lang, rows))
	}
	if len(shared) > 0 {
		open := expanded.Get()
		toggle := button(cx, "billing-shared", l.BillingShared(), nil, "ghost", func() { expanded.Set(!open) }).(core.View)
		toggle.Expanded = expanded.Get
		toggle.Style.Padding = core.Symmetric(5, 0)
		toggle.Style.MinHeight = core.Pt(44)
		arrow := glyph(cx, choose(open, lucide.ChevronUp, lucide.ChevronDown), 14).(core.Icon)
		arrow.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).mutedText} }
		toggle.Children = []core.Node{label(cx, l.BillingShared(), 13, true), spacer(), arrow}
		items = append(items, toggle)
		if open {
			for _, title := range shared {
				t := label(cx, title, 13, true)
				t.Style.FlexShrink = core.Shrink(1)
				items = append(items, row(label(cx, "·", 14, true), t))
			}
		}
	}
	if len(items) == 0 {
		return nil
	}
	return []core.Node{core.View{Style: core.Style{Gap: 2}, Children: items}}
}
