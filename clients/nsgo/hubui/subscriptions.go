package hubui

import (
	"context"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *State) upgradeTitle(cx *core.Scope) string {
	for _, p := range objects(s.accountStatus["paidPlans"]) {
		if number(p, "level") == 100 && str(p, "name") != "" && str(p, "name") != "Pro" {
			return locales.For(cx).BillingUpgrade(str(p, "name"))
		}
	}
	return locales.For(cx).UpgradePro()
}

func (s *State) compactProButton(cx *core.Scope, id string, press func()) core.View {
	title := s.upgradeTitle(cx)
	b := button(cx, id, title, nil, "ghost", press).(core.View)
	// Keep the full touch target around the smaller visible control.
	b.Style.Padding = core.All(0)
	if ui.Touch(cx) {
		b.Style.MinHeight = core.Pt(44)
	}
	text := label(cx, title, 12, false)
	text.Style.FontWeight = core.FontWeightMedium
	chip := row(text).(core.View)
	if icon := s.upgradeMark(); icon != nil {
		chip.Children = []core.Node{core.Icon{SVG: icon(), Style: buttonIconStyle()}, text}
	}
	chip.Style.Gap, chip.Style.CornerRadius = 5, 8
	chip.Style.Padding = core.Symmetric(5, 9)
	chip.StyleFunc = func() core.Style { return core.Style{Background: palette(cx).muted, Color: deviceAccent(cx)} }
	b.Children = []core.Node{chip}
	return b
}

func (s *State) billingEntry(cx *core.Scope, settings bool) core.Node {
	level := core.NewMemo(cx, func() int64 { s.read(); return s.currentMarkLevel() })
	return core.Show{When: s.hasOfficialAccount, Then: func(cx *core.Scope) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			return button(cx, "account-billing", locales.For(cx).BillingPlans(), planMark(level.Get()), "outline", func() {
				if settings {
					s.openSettingsDialog("subscriptions")
				} else {
					s.plans()
				}
			})
		})
	}}
}
func (s *State) plans() { s.replaceDialog("subscriptions") }
func (s *State) paidMembership() bool {
	plan := str(s.accountStatus, "plan")
	return plan != "" && plan != "free"
}

// This exact selection is bound to a single-use billing ticket. No device
// credentials or offer data are sent in the browser's initial HTTP request.
func checkoutSelection(id, term, current string, quote Object) string {
	values := url.Values{"plan": {id}, "term": {term}, "from": {current}}
	for _, field := range []string{"base", "due", "renewal", "introPeriods"} {
		values.Set(field, fmt.Sprint(number(quote, field)))
	}
	return values.Encode()
}

// Timing and amounts come from the same server quote. A refreshed token
// alone must not dismiss the review while the account is being polled.
func upgradeTiming(status, quote Object, now int64) string {
	if str(quote, "token") == "" || number(quote, "expiresAt") <= now || (flag(status, "renewing") && number(status, "renewalAt")-now <= 3600) {
		return ""
	}
	switch timing := str(quote, "timing"); timing {
	case "immediate":
		return timing
	case "next_period":
		if flag(status, "renewing") {
			return timing
		}
	}
	return ""
}

func upgradePriceRow(cx *core.Scope, title, value string, total bool) core.Node {
	key := label(cx, title, 14, !total)
	key.Style.FlexShrink = core.Shrink(1)
	amount := label(cx, value, 14, false)
	if total {
		amount = label(cx, value, 22, false)
		amount.Style.FontWeight = core.FontWeightSemibold
		key.Style.FontWeight = core.FontWeightSemibold
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 8}, Children: []core.Node{key, amount}}
}

func upgradeSelection(selection, timing string, status Object, level int64) string {
	fields := url.Values{}
	fields.Set("timing", timing)
	fields.Set("end", fmt.Sprint(number(status, "periodEnd")))
	fields.Set("renewalAt", fmt.Sprint(number(status, "renewalAt")))
	fields.Set("priorPurchase", str(status, "purchase"))
	fields.Set("renewing", fmt.Sprint(flag(status, "renewing")))
	fields.Set("level", fmt.Sprint(level))
	return selection + "&" + fields.Encode()
}

const billingManagementPath = "/account?source=client#plans"

// Only a ticket with an explicit, matching purchase selection can start
// checkout. A billing-only ticket always opens the restricted account UI.
func nativeBillingURL(path, selection string, issued Object) string {
	ticket := str(issued, "ticket")
	if ticket == "" {
		return ""
	}
	if str(issued, "checkout") != selection {
		return ""
	}
	if selection != "" {
		path = "/checkout#checkout=" + url.QueryEscape(selection)
	}
	return billingURL(path, ticket)
}

func billingURL(path, ticket string) string {
	if ticket == "" {
		return officialServiceOrigin + path
	}
	if len(ticket) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(ticket); err != nil {
		return ""
	}
	// Fragments stay out of HTTP requests and referrers. The website removes
	// the ticket before exchanging it for a limited billing session.
	return officialServiceOrigin + path + "&ticket=" + ticket
}

func dollars(c int64) string {
	if c%100 == 0 {
		return fmt.Sprintf("$%d", c/100)
	}
	return fmt.Sprintf("$%d.%02d", c/100, c%100)
}
func savings(base, due int64) string {
	if base <= due || due <= 0 {
		return ""
	}
	pct := min(int64(99), ((base-due)*100+base/2)/base)
	if pct == 0 {
		return "<1%"
	}
	return fmt.Sprintf("%d%%", pct)
}

// Tier names are the primary navigation. Keep billing choices visually
// compact without shrinking the tappable area on phones.
func billingChoice(cx *core.Scope, id, title string, selected bool, press func()) core.Node {
	v := button(cx, "billing-"+id, title, nil, "ghost", press).(core.View)
	v.Style.Padding = core.All(0)
	v.Style.MinHeight = core.Pt(choose(ui.Touch(cx), core.Points(44), core.Points(30)))
	v.Selected = func() bool { return selected }
	t := label(cx, title, 12, !selected)
	if selected {
		t.Style.FontWeight = core.FontWeightSemibold
	}
	v.Children = []core.Node{core.View{Style: core.Style{CornerRadius: 7, Padding: core.Symmetric(7, 6), MinWidth: core.Pt(44), AlignItems: core.AlignCenter}, StyleFunc: func() core.Style {
		if selected {
			return core.Style{Background: palette(cx).selected}
		}
		return core.Style{}
	}, Children: []core.Node{t}}}
	return v
}

func (s *State) membershipHeading(cx *core.Scope, title string, level int64) core.Node {
	text := label(cx, title, 14, false)
	text.Style.FontWeight = core.FontWeightSemibold
	text.Style.FlexShrink = core.Shrink(1)
	if icon := planMark(level); icon != nil {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{glyph(cx, icon, 17), text}}
	}
	return text
}

func (s *State) subscriptionsDialog(cx *core.Scope, close func()) core.Node {
	return s.subscriptionPanel(cx, close, false)
}

func (s *State) subscriptionPanel(cx *core.Scope, close func(), paired bool) core.Node {
	cx.Effect(s.refreshAccountOnOpen)
	l := locales.For(cx)
	cycle := core.NewSignal(cx, "month")
	single := core.NewSignal(cx, false)
	chosen := core.NewSignal(cx, "")
	expanded := core.NewSignal(cx, false)
	lang := choose(strings.HasPrefix(i18n.Language(cx), "zh"), "zh", "en")
	owner, cancel := context.WithCancel(s.ctx)
	cx.Cleanup(cancel)
	pending := core.NewSignal(cx, "")
	review := core.NewSignal(cx, "")
	link := func(cx *core.Scope, id, title, variant, path string, icon func() *core.SVG, checkout string) core.Node {
		return busyButton(cx, id, title, icon, variant, func() bool { return pending.Get() == id }, func() {
			if s.actionPending("billing-open") || pending.GetUntracked() != "" || !s.hasOfficialAccount() {
				return
			}
			if id == "billing-confirm-upgrade" {
				fields, err := url.ParseQuery(checkout)
				var expires int64
				if err == nil {
					fmt.Sscan(fields.Get("expiresAt"), &expires)
				}
				if expires <= time.Now().Unix() {
					review.Set("")
					s.showNotice(l.BillingQuoteExpired())
					s.refreshAccountOnOpen()
					return
				}
			}
			open := func(raw string) {
				s.cx.OpenURL(raw, func(ok bool) {
					if !ok {
						s.showNotice(s.messages().OpenRemoteDesktopFailed())
					}
				})
			}
			if isWeb() && checkout == "" {
				open(billingURL(path, ""))
				return
			}
			prefix, origin := s.accountEndpoint()
			if !isOfficialService(origin) {
				s.showNotice(l.BillingOpenFailed())
				return
			}
			generation, name := s.accountGeneration, s.clientName
			pending.Set(id)
			s.runActionResult(owner, "billing-open", false, func(ctx context.Context) (any, error) {
				return s.api.Call(ctx, prefix+"billing", Object{"service": origin, "name": name, "checkout": checkout}, "", nil)
			}, func(v any, err error) {
				if owner.Err() != nil {
					return
				}
				pending.Set("")
				_, current := s.accountEndpoint()
				if generation != s.accountGeneration || current != origin || !s.hasOfficialAccount() {
					return
				}
				raw := nativeBillingURL(path, checkout, object(v))
				if err != nil || raw == "" {
					s.showNotice(l.BillingOpenFailed())
					return
				}
				open(raw)
			})
		})
	}
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		s.read()
		if paired && flag(s.accountStatus, "linked") && str(s.accountStatus, "plan") == "" {
			body := s.loadingRing("relay-plans-loading", l.BillingPlans(), 20)
			if !s.accountStatusLoading {
				body = label(cx, l.BillingPlansFailed(), 13, true)
			}
			return core.View{Style: core.Style{MinHeight: core.Pt(96), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{body}}
		}
		if !s.hasOfficialAccount() {
			return label(cx, l.SignInTitle(), 14, true)
		}
		redeem := link(cx, "billing-redeem", l.BillingRedeem(), "ghost", "/account?source=client#redeem", nil, "")
		current := str(s.accountStatus, "plan")
		paid := s.paidMembership()
		end := number(s.accountStatus, "periodEnd")
		renewing := flag(s.accountStatus, "renewing")
		currentName := str(s.accountStatus, "planName")
		scheduled := str(s.accountStatus, "scheduledPlan")
		var header, footer []core.Node
		if !s.accountStatusLoading && s.accountReadFailures > 0 {
			header = append(header, label(cx, l.BillingPlansFailed(), 13, true))
		}
		if paired {
			header = append(header, label(cx, l.PairedRelayGuide(), 13, true))
		}
		if paid && currentName != "" {
			membership := []core.Node{s.membershipHeading(cx, l.BillingCurrent()+" · "+currentName, s.currentMarkLevel())}
			date := l.BillingNoExpiry()
			if next := number(s.accountStatus, "renewalAt"); next > 0 {
				date = l.BillingNext(time.Unix(next, 0).Local().Format("2006-01-02"))
			} else if end > 0 {
				date = l.BillingUntil(time.Unix(end, 0).Local().Format("2006-01-02 15:04"))
			}
			membership = append(membership, label(cx, date, 12, true))
			header = append(header, core.View{TestID: "billing-membership", Style: core.Style{Gap: 4}, Children: membership})
		}
		if scheduled != "" {
			header = append(header, s.membershipHeading(cx, l.BillingScheduled(scheduled), markLevel("", number(s.accountStatus, "scheduledPlanLevel"))))
		}
		links := []core.Node{}
		if paid {
			links = append(links, link(cx, "billing-manage", l.BillingManage(), "ghost", billingManagementPath, nil, ""))
		}
		links = append(links, redeem)
		for i, n := range links {
			link := n.(core.View)
			link.Style.Padding = core.Symmetric(4, 4)
			link.Style.Gap = 4
			if ui.Touch(cx) {
				link.Style.MinHeight = core.Pt(44)
			}
			links[i] = link
		}
		footer = append(footer, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifyCenter, Gap: 8}, Children: links})
		render := func(items ...core.Node) core.Node {
			return core.View{Style: core.Style{Gap: 10}, Children: append(append(header, items...), footer...)}
		}
		plans := objects(s.accountStatus["paidPlans"])
		if len(plans) == 0 {
			if paid {
				return render()
			}
			return render(link(cx, "billing-view", l.BillingView(), "outline", billingManagementPath, nil, ""))
		}
		// Resolve one purchase type and interval across all paid tiers.
		offers := Object{}
		for _, tier := range plans {
			for k, v := range object(tier["offers"]) {
				if number(object(v), "due") > 0 {
					offers[k] = v
				}
			}
		}
		has := func(k string) bool { return offers[k] != nil }
		recurring := has("month") || has("year")
		pass := has("once_month") || has("once_year")
		once := pass && (single.Get() || !recurring)
		prefix := choose(once, "once_", "")
		selected := cycle.Get()
		if !has(prefix + selected) {
			selected = choose(has(prefix+"month"), "month", "year")
		}
		annual := has(prefix+"month") && has(prefix+"year")
		var children []core.Node
		var choices []core.Node
		group := func(a, b core.Node) {
			choices = append(choices, core.View{Style: core.Style{Direction: core.Row, Gap: 1}, Children: []core.Node{a, b}})
		}
		if recurring && pass {
			group(billingChoice(cx, "auto", l.BillingAuto(), !once, func() { single.Set(false); cycle.Set(selected) }), billingChoice(cx, "once", l.BillingOnce(), once, func() { single.Set(true); cycle.Set(selected) }))
		}
		if annual {
			yearly := l.BillingYear()
			if n := savings(number(object(offers[prefix+"month"]), "base")*12, number(object(offers[prefix+"year"]), "base")); len(plans) == 1 && n != "" {
				yearly += " · " + l.BillingSave(n)
			}
			group(billingChoice(cx, "month", l.BillingMonth(), selected == "month", func() { cycle.Set("month") }), billingChoice(cx, "year", yearly, selected == "year", func() { cycle.Set("year") }))
		}
		if len(choices) > 0 {
			children = append(children, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, JustifyContent: core.JustifySpaceBetween}, Children: choices})
		}
		term := prefix + selected
		visible, selectedPlan := billingSelection(s.accountStatus, plans, term, chosen.Get())
		if selectedPlan == nil {
			return render()
		}
		id, name := str(selectedPlan, "id"), str(selectedPlan, "name")
		q := object(object(selectedPlan["offers"])[term])
		children = append(children, billingTiers(cx, visible, id, current, term, chosen.Set))
		if banner := billingBanner(cx, q, lang, len(visible) == 1); banner != nil {
			children = append(children, banner)
		}
		children = append(children, billingBenefits(cx, object(s.accountStatus["freePlan"]), selectedPlan, visible, term, lang, expanded)...)
		period := choose(selected == "month", l.BillingMonth(), l.BillingYear())
		available := flag(selectedPlan, "purchasable")
		detail := billingTerms(cx, term, q)
		higher := id != current && number(selectedPlan, "level") > number(s.accountStatus, "planLevel")
		extend := paid && current == id && end > 0 && !renewing && once
		switch {
		case scheduled != "":
		case paid && id != current && !higher:
			if end > 0 {
				children = append(children, label(cx, l.BillingLower(), 13, true))
			}
		case paid && id == current && !extend:
			// The management link below remains available for an active subscription.
		case !available:
			children = append(children, label(cx, l.BillingClosed(), 13, true))
		case paid && renewing && once:
			children = append(children, label(cx, l.BillingSwitchAuto(), 13, true))
		default:
			action, title := "billing-checkout", choose(once, l.BillingOneTimeReview(name), l.BillingReview(name))
			if extend {
				action, title = "billing-extend", l.BillingExtend()
			} else if paid {
				action, title = "billing-upgrade", l.BillingUpgrade(str(selectedPlan, "name"))
			}
			selection := checkoutSelection(id, term, current, q)
			var primary core.View

			if action == "billing-upgrade" {
				quote := object(q["upgradeQuote"])
				now := time.Now().Unix()
				timing := upgradeTiming(s.accountStatus, quote, now)
				if timing == "" {
					if renewing && number(s.accountStatus, "renewalAt")-now <= 3600 {
						return render(append(children, label(cx, l.BillingSwitchLocked(), 13, true))...)
					}
					if !s.accountStatusLoading && s.accountReadFailures == 0 {
						children = append(children, label(cx, l.BillingQuoteUnavailable(), 13, true))
					}
					return render(children...)
				}
				level := number(selectedPlan, "level")
				selection = upgradeSelection(selection, timing, s.accountStatus, level)
				icon := planMark(markLevel(id, level))
				first, credit, payable, n := number(quote, "first"), number(quote, "credit"), number(quote, "payable"), number(quote, "introPeriods")
				reviewKey := fmt.Sprintf("%s/%d/%d/%d/%d", selection, first, credit, payable, n)
				if review.Get() == reviewKey {
					explanation := l.BillingSwitchPass()
					switch {
					case timing == "next_period":
						explanation = l.BillingSwitchLater(time.Unix(number(s.accountStatus, "renewalAt"), 0).Local().Format("2006-01-02"))
					case renewing:
						explanation = l.BillingSwitchNow()
					case end == 0:
						explanation = l.BillingSwitchGrant()
					case str(s.accountStatus, "purchase") == "subscription":
						explanation = l.BillingSwitchEnd()
					}
					if n > 1 {
						detail = l.BillingQuotePeriods(period, fmt.Sprint(n), dollars(first), dollars(number(q, "renewal")))
					}
					lines := []core.Node{
						s.membershipHeading(cx, l.BillingSwitchTitle(currentName, str(selectedPlan, "name")), level),
						upgradePriceRow(cx, l.BillingQuotePrice(), dollars(number(q, "base")), false),
					}
					if off := number(q, "base") - first; off > 0 {
						title := choose(first < number(q, "due"), l.BillingQuoteCarry(), l.BillingQuoteDiscount())
						lines = append(lines, upgradePriceRow(cx, title, "−"+dollars(off), false))
					}
					if credit > 0 {
						lines = append(lines, upgradePriceRow(cx, l.BillingQuoteCredit(), "−"+dollars(credit), false))
					}
					if timing == "next_period" {
						lines = append(lines, upgradePriceRow(cx, l.BillingQuoteNext(), dollars(first), false))
					}
					selection += "&" + url.Values{"quoteToken": {str(quote, "token")}, "expiresAt": {fmt.Sprint(number(quote, "expiresAt"))}}.Encode()
					lines = append(lines, sectionDivider(cx), upgradePriceRow(cx, l.BillingQuoteDue(), dollars(payable), true),
						label(cx, detail, 13, true), label(cx, explanation, 14, false),
						link(cx, "billing-confirm-upgrade", l.BillingConfirmUpgrade(), "primary", "", nil, selection),
						button(cx, "billing-cancel-upgrade", l.DialogCancel(), nil, "ghost", func() {
							if pending.GetUntracked() == "" {
								review.Set("")
							}
						}),
					)
					return core.View{TestID: "billing-upgrade-review", Style: core.Style{Gap: 12}, Children: lines}
				}
				primary = button(cx, action, title, icon, "primary", func() { review.Set(reviewKey) }).(core.View)
				detail = l.BillingQuoteDue() + " " + dollars(payable) + " · " + detail
			} else {
				primary = link(cx, action, title, "primary", "", nil, selection).(core.View)
			}
			primary.Style.MinHeight = core.Pt(46)
			caption := label(cx, detail, 12, true)
			caption.Style.TextAlign = core.TextAlignCenter
			children = append(children, primary, caption)
		}
		return render(children...)
	})
	var body core.Node = content
	if !ui.Touch(cx) {
		body = core.Scroll{Style: core.Style{MaxHeight: core.Pt(580), FlexShrink: core.Shrink(1)}, Children: []core.Node{content}}
	}
	d := ui.Dialog{TestID: "subscriptions", Title: l.BillingPlans(), Open: func() bool { return true }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			close()
		}
	}, Style: core.Style{Width: core.Pt(420), MaxWidth: core.Pct(96), MaxHeight: core.Pct(92), Padding: core.All(22), Gap: 16, CornerRadius: 18}, Children: []core.Node{body}}
	return modalWithHeader(cx, d, dialogHeader(cx, "billing-close", l.BillingPlans(), close))
}
