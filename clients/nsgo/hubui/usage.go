package hubui

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type usageSource struct {
	target, id, name string
	revision         int64
	snapshotOnly     bool
}
type usageEntry struct {
	usageSource
	provider.Usage
	failed  bool
	loading bool
}
type usageView struct {
	entries []usageEntry
	pending int
}

func (s *State) usageSources() []usageSource {
	var sources []usageSource
	for _, device := range s.devices {
		target := str(device, "id")
		connected := s.connectionReady(target)
		agents := s.workspace(target).providers
		if target == "local" && len(s.localProviders) > 0 {
			agents = s.localProviders
		}
		// A paired device can be offline or still loading its catalogue when
		// the controller starts. Only its own persisted meters are eligible.
		var cached []string
		if !connected || len(agents) == 0 {
			for route, u := range s.usageSnapshots {
				if route.target == target && len(u.Windows) > 0 {
					cached = append(cached, route.provider)
				}
			}
			slices.Sort(cached)
		}
		for _, p := range agents {
			id := str(p, "id")
			if p["enabled"] == false {
				continue
			}
			live := connected && agentAvailable(p) && flag(object(p["capabilities"]), "usage")
			if !live && len(s.usageSnapshots[usageRoute{target, id}].Windows) == 0 {
				continue
			}
			sources = append(sources, usageSource{target: target, id: id, name: cmp.Or(str(p, "name"), s.providerName(target, id)), revision: number(p, "usageRevision"), snapshotOnly: !live})
		}
		for _, id := range cached {
			if !slices.ContainsFunc(agents, func(p Object) bool { return str(p, "id") == id }) {
				sources = append(sources, usageSource{target: target, id: id, name: s.providerName(target, id), snapshotOnly: true})
			}
		}
	}
	return sources
}

// Empty results (including API-key logins) share the Agent's loading slot.
// A known subscription or reading takes its place across all devices.
func (v usageView) displayPlans() ([]usageEntry, bool) {
	var order []string
	byAgent := map[string][]usageEntry{}
	for _, entry := range v.entries {
		if _, seen := byAgent[entry.id]; !seen {
			order = append(order, entry.id)
		}
		byAgent[entry.id] = append(byAgent[entry.id], entry)
	}
	slices.SortStableFunc(order, provider.CompareDefaultOrder)
	var plans []usageEntry
	partial := false
	for _, id := range order {
		entries := byAgent[id]
		first := len(plans)
		byAccount := map[string]int{}
		fallback := usageEntry{usageSource: entries[0].usageSource}
		for _, entry := range entries {
			if !entry.hasPlan() {
				fallback.loading = fallback.loading || entry.loading
				fallback.failed = fallback.failed || entry.failed
				if entry.Issue != "" && fallback.Issue == "" {
					fallback.usageSource, fallback.Usage = entry.usageSource, entry.Usage
				}
				continue
			}
			if entry.AccountKey != "" {
				if i, ok := byAccount[entry.AccountKey]; ok {
					prev := plans[i]
					if prev.empty() || len(entry.Windows) > 0 && (len(prev.Windows) == 0 || entry.ObservedAt > prev.ObservedAt ||
						entry.ObservedAt == prev.ObservedAt && prev.snapshotOnly && !entry.snapshotOnly) {
						plans[i] = entry
					}
					if entry.ObservedAt == prev.ObservedAt {
						plans[i].failed = prev.failed || entry.failed
					}
					plans[i].loading = prev.loading || entry.loading
					continue
				}
				byAccount[entry.AccountKey] = len(plans)
			}
			plans = append(plans, entry)
		}
		if len(plans) == first {
			plans = append(plans, fallback)
		} else if fallback.failed {
			// An unidentified device failed alongside a known account. Don't
			// attach its warning to the other device's successful reading.
			partial = true
		}
	}
	return plans, partial
}

func (e usageEntry) hasPlan() bool {
	return e.AccountKey != "" || e.Account != "" || e.Plan != "" || len(e.Windows) > 0
}

func (e usageEntry) empty() bool {
	return len(e.Windows) == 0 && e.Plan == "" && e.Issue == ""
}

// The freshest copy may come from another device on the next refresh.
type usageIdentity struct {
	agent, account, target string
}

func (p usageEntry) identity() usageIdentity {
	if !p.hasPlan() {
		return usageIdentity{agent: p.id}
	}
	if p.AccountKey != "" {
		return usageIdentity{agent: p.id, account: p.AccountKey}
	}
	return usageIdentity{agent: p.id, target: p.target}
}

func (s *State) usageButton(cx *core.Scope) core.Node {
	m := locales.For(cx)
	stats := core.NewSignal(cx, false)
	open := core.NewSignal(cx, false)
	reports := s.watchTokens(cx, func() bool { return open.Get() || stats.Get() })
	state := core.NewSignal(cx, &usageView{})
	var stop context.CancelFunc
	cancel := func() {
		if stop != nil {
			stop()
			stop = nil
		}
	}
	cx.Cleanup(cancel)
	load := func() {
		cancel()
		ctx, c := context.WithCancel(s.ctx)
		stop = c
		v := &usageView{}
		now := time.Now()
		for _, source := range s.usageSources() {
			r := usageRoute{source.target, source.id}
			item := usageEntry{usageSource: source, Usage: s.usageSnapshots[r], loading: !source.snapshotOnly && s.usageNeedsRead(source, now)}
			if item.loading {
				v.pending++
			}
			v.entries = append(v.entries, item)
		}
		state.Set(v)
		if v.pending == 0 {
			return
		}
		go readUsage(ctx, s.api, v.entries, true, func(i int, u provider.Usage, ok bool) {
			cx.Post(func() {
				if ctx.Err() != nil {
					return
				}
				next := *state.GetUntracked()
				// Devices may have been removed since the read started.
				idx := slices.IndexFunc(next.entries, func(e usageEntry) bool {
					return e.usageSource == v.entries[i].usageSource
				})
				if idx < 0 {
					return
				}
				next.entries = slices.Clone(next.entries)
				item := &next.entries[idx]
				if item.loading {
					next.pending--
				}
				item.loading = false
				item.failed = !ok
				if !s.connectionReady(item.target) || !ok {
					item.failed = true
					item.Usage = s.usageSnapshots[usageRoute{item.target, item.id}]
				} else {
					route := usageRoute{item.target, item.id}
					if u.ObservedAt == 0 && u.AccountKey == "" && u.Issue == "" && u.Plan == "" && len(u.Windows) == 0 && !u.NeedsRead {
						s.forgetUsage(item.target, item.id)
						item.Usage = provider.Usage{}
						s.changed()
					} else {
						s.observeUsage(route, u)
						item.Usage = s.usageSnapshots[route]
					}
				}
				state.Set(&next)
			})
		})
	}
	// Only removals invalidate the current panel. Newly available sources
	// participate in the next opening.
	cx.Effect(func() {
		if !open.Get() {
			return
		}
		s.read()
		next := *state.GetUntracked()
		removed := func(e usageEntry) bool { return s.networkDevice(e.target) == nil }
		if !slices.ContainsFunc(next.entries, removed) {
			return
		}
		next.entries = slices.DeleteFunc(slices.Clone(next.entries), removed)
		next.pending = 0
		for _, e := range next.entries {
			if e.loading {
				next.pending++
			}
		}
		state.Set(&next)
	})
	busy := func() bool { return state.Get().pending > 0 }
	setOpen := func(v bool, _ base.Reason) {
		if open.GetUntracked() == v {
			return
		}
		open.Set(v)
		if v {
			load()
		} else {
			cancel()
			state.Set(&usageView{})
		}
	}
	headerAction := func(cx *core.Scope, id string, title func() string, icon core.Node, size core.Points, onPress func()) core.View {
		btn := button(cx, id, "", nil, "ghost", onPress).(core.View)
		btn.LabelFunc = title
		btn.Tooltip = tooltipCard(cx, dynamicText(cx, title, 12, false))
		btn.Style.Width, btn.Style.Height, btn.Style.MinHeight = core.Pt(size), core.Pt(size), core.Pt(size)
		btn.Style.Padding, btn.Style.CornerRadius = core.All(0), 8
		btn.StyleFunc = func() core.Style {
			c := palette(cx)
			return core.Style{
				Color:        c.mutedText,
				Hover:        &core.Style{Background: c.muted, Color: c.foreground},
				Active:       &core.Style{Background: c.selected, Color: c.foreground},
				Disabled:     &core.Style{Color: c.mutedText, Opacity: core.Alpha(.8)},
				FocusVisible: &core.Style{OutlineWidth: 2, OutlineColor: c.focus},
			}
		}
		btn.Children = []core.Node{icon}
		return btn
	}
	body := func(cx *core.Scope, phone bool) core.Node {
		pad := core.Edges{Top: 10, Bottom: 12, Left: 16, Right: 16}
		if phone {
			pad = core.Edges{Top: 10, Bottom: 8, Right: 12}
		}
		return core.Func(func(cx *core.Scope) core.Node {
			// Only the countdown text observes the panel clock.
			now := core.NewSignal(cx, cx.WallTime())
			cx.Effect(func() {
				_ = now.Get()
				cx.AfterFunc(time.Minute, func() { now.Set(cx.WallTime()) })
			})
			type usagePage struct {
				items   []usageEntry
				partial bool
			}
			page := core.NewMemoFunc(cx, func() usagePage {
				items, partial := state.Get().displayPlans()
				return usagePage{items, partial}
			}, nil)
			items := func() []usageEntry { return page.Get().items }
			return core.Show{When: func() bool { return len(items()) != 0 }, Then: func(cx *core.Scope) core.Node {
				rows := core.Each(items, usageEntry.identity, func(cx *core.Scope, get func() usageEntry, index func() int) core.Node {
					divider := core.Show{When: func() bool { return index() > 0 }, Then: func(cx *core.Scope) core.Node { return usageDivider(cx) }}
					plan := core.Dynamic(func(cx *core.Scope) core.Node {
						return s.planView(cx, get(), now.Get)
					})
					return core.View{Style: core.Style{Gap: 10}, Children: []core.Node{divider, plan}}
				})
				stale := core.Show{When: func() bool { return page.Get().partial && !busy() }, Then: func(cx *core.Scope) core.Node {
					return row(tintedGlyph(lucide.TriangleAlert, 13, func() core.Color { return cx.Palette().Warning }), label(cx, m.UsageStale(), 12, true))
				}}
				return core.View{Style: core.Style{Padding: pad, Gap: 10}, Children: []core.Node{rows, stale}}
			}, Else: func(cx *core.Scope) core.Node {
				return s.usageEmptyState(cx)
			}}
		})
	}
	trigger := sidebarIconButton(cx, "usage", m.UsageTitle(), lucide.ChartNoAxesColumn, func() { setOpen(true, base.ReasonTriggerPress) })
	// Keep pointer events in the panel even when its contents resize.
	return core.Group{trigger, core.Show{When: stats.Get, Then: func(cx *core.Scope) core.Node {
		return s.tokenDialog(cx, reports, func() { stats.Set(false) })
	}}, core.Dynamic(func(cx *core.Scope) core.Node {
		win := cx.Env().Window()
		phone := win.Width < 430 || cx.Env().Idiom() == core.IdiomPhone
		btnSize := choose(phone, core.Points(44), 28)
		heading := label(cx, m.UsagePanelTitle(), 14, false)
		heading.Role, heading.Style.FontWeight = core.RoleHeader, core.FontWeightSemibold
		progress := core.Show{When: busy, Then: func(cx *core.Scope) core.Node {
			return s.loadingRing("usage-refreshing", m.UsageRefreshing(), 15)
		}}
		closeButton := headerAction(cx, "usage-close", m.CloseDialog, glyph(cx, lucide.X, 15), btnSize, func() { setOpen(false, base.ReasonTriggerPress) })
		divider := usageDivider(cx)
		link := button(cx, "token-stats-open", m.TokenStats(), lucide.ChartNoAxesColumn, "ghost", func() {
			stats.Set(true)
			setOpen(false, base.ReasonTriggerPress)
		}).(core.View)
		preview := core.Dynamic(func(cx *core.Scope) core.Node {
			if !open.Get() {
				return nil
			}
			total, known, loading := reports().todayTotal()
			if known && (total != 0 || !loading) {
				return label(cx, m.TokenTodayCount(compactTokens(total)), 12, true)
			}
			if loading {
				return s.loadingRing("token-preview-loading", m.TokenScan(), 14)
			}
			return nil
		})
		link.Children = append(link.Children, spacer(), preview, glyph(cx, lucide.ChevronRight, 15))
		link.Style.MinHeight = core.Pt(44)
		if phone {
			header := core.View{
				Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Padding: core.Edges{Top: 0, Bottom: 2}, FlexShrink: core.Shrink(0)},
				Children: []core.Node{heading, progress, spacer(), closeButton},
			}
			scroll := core.Scroll{
				TestID:   "usage-plans",
				Style:    core.Style{Margin: core.Edges{Right: -12}, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MaxHeight: core.Pt(min(520, win.Height*.68))},
				Children: []core.Node{body(cx, true)},
			}
			return bottomSheet(cx, base.Sheet{
				TestID:       "usage-dialog",
				Label:        m.UsageTitle(),
				Open:         open.Get,
				OnOpenChange: setOpen,
				Children:     []core.Node{header, divider, scroll, usageDivider(cx), link},
			})
		}
		panelWidth := min(336, win.Width-24)
		header := core.View{
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Padding: core.Edges{Top: 8, Bottom: 8, Left: 16, Right: 10}, FlexShrink: core.Shrink(0)},
			Children: []core.Node{heading, progress, spacer(), closeButton},
		}
		scroll := core.Scroll{
			TestID:   "usage-plans",
			Style:    core.Style{Width: core.Pt(panelWidth - 2), MaxHeight: core.Pt(min(540, win.Height*.76))},
			Children: []core.Node{body(cx, false)},
		}
		panelStyle := func() core.Style {
			c := palette(cx)
			shadowAlpha := choose(cx.Dark(), float32(.44), .12)
			ambientAlpha := choose(cx.Dark(), float32(.26), .05)
			return core.Style{
				Width:       core.Pt(panelWidth),
				Background:  c.elevated,
				BorderColor: c.border,
				Shadows: []core.BoxShadow{
					{Offset: core.Point{Y: 12}, Blur: 32, Color: core.RGB(0).Faded(shadowAlpha)},
					{Offset: core.Point{Y: 2}, Blur: 8, Color: core.RGB(0).Faded(ambientAlpha)},
				},
			}
		}
		layer := core.Style{
			AlignItems:     core.AlignStart,
			JustifyContent: core.JustifyEnd,
			Padding:        core.Edges{Left: max(12, min(s.sessionWidth.Get()-256, win.Width-panelWidth-12)), Bottom: 56},
		}
		return base.Dialog{
			TestID: "usage-dialog", Label: m.UsageTitle(), Open: open.Get, OnOpenChange: setOpen,
			LayerStyle: layer, BackdropStyle: core.Style{Background: core.RGB(0).Faded(.08)},
			PopupStyle:     core.Style{CornerRadius: 16, BorderWidth: 1, Overflow: core.Hidden},
			PopupStyleFunc: panelStyle,
			Children:       []core.Node{header, divider, scroll, usageDivider(cx), link},
		}
	})}
}

func (s *State) usageEmptyState(cx *core.Scope) core.Node {
	badge := core.View{
		Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 999, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		StyleFunc: func() core.Style {
			return core.Style{Background: palette(cx).muted}
		},
		Children: []core.Node{tintedGlyph(lucide.ChartNoAxesColumn, 18, func() core.Color { return palette(cx).mutedText })},
	}
	message := label(cx, locales.For(cx).UsageEmpty(), 13, true)
	message.Style.TextAlign = core.TextAlignCenter
	return core.View{
		Style:    core.Style{MinHeight: core.Pt(164), Padding: core.Symmetric(24, 20), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, Gap: 10},
		Children: []core.Node{badge, message},
	}
}

func usageDivider(cx *core.Scope) core.View {
	return core.View{Style: core.Style{Height: core.Pt(1), FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
		return core.Style{Background: palette(cx).border.Faded(.7)}
	}}
}

const usageRingSize = 16

func usageRowHeight(cx *core.Scope) core.Points {
	return choose(ui.Touch(cx), core.Points(40), 20)
}

func (s *State) planView(cx *core.Scope, p usageEntry, now func() time.Time) core.Node {
	name := singleLine(cx, func() string { return p.name }, 13.5, false)
	name.Role, name.Style.FontWeight = core.RoleHeader, core.FontWeightSemibold
	header := []core.Node{agentGlyph(cx, p.id, 16), name, spacer()}
	if plan := strings.TrimSpace(p.Plan); plan != "" {
		tier := singleLine(cx, func() string { return plan }, 11, false)
		tier.TestID = "usage-tier-" + p.id
		tier.Style.FontWeight, tier.Style.LineHeight = core.FontWeightMedium, 15
		header = append(header, core.View{
			Style: core.Style{
				Direction: core.Row, MaxWidth: core.Pct(44), MinWidth: core.Pt(0), FlexShrink: core.Shrink(1),
				Padding: core.Symmetric(2, 7), CornerRadius: 10,
			},
			StyleFunc: func() core.Style { return core.Style{Background: palette(cx).selected} },
			Children:  []core.Node{tier},
		})
	}
	if info := s.usageInfo(cx, p); info != nil {
		header = append(header, info)
	}
	headerStyle := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, MinHeight: core.Pt(20)}
	rows := []core.Node{core.View{Style: headerStyle, Children: header}}
	if len(p.Windows) > 0 {
		rows = append(rows, s.usageWindowGroups(cx, p, now)...)
	} else if p.loading {
		rows = append(rows, usageSkeleton(cx, p.id))
	} else {
		rows = append(rows, usageMissingReading(cx, p.id))
	}
	return core.View{TestID: "usage-plan-" + p.id, Style: core.Style{Gap: 7}, Children: rows}
}

func (s *State) usageWindowGroups(cx *core.Scope, p usageEntry, now func() time.Time) []core.Node {
	var groups []core.Node
	var lastTitle string
	var rows []core.Node
	for _, w := range p.Windows {
		title := ""
		if p.id == "antigravity" {
			title, w.Name = w.Name, ""
		}
		if lastTitle != title && len(rows) > 0 {
			groups = append(groups, core.View{Style: core.Style{Gap: 5}, Children: rows})
			rows = nil
		}
		if len(rows) == 0 && title != "" {
			heading := label(cx, title, 12, true)
			heading.Role, heading.Style.FontWeight = core.RoleHeader, core.FontWeightSemibold
			heading.Style.LineHeight = 17
			rows = append(rows, heading)
		}
		rows = append(rows, s.usageMeter(cx, w, now))
		lastTitle = title
	}
	if len(rows) > 0 {
		groups = append(groups, core.View{Style: core.Style{Gap: 5}, Children: rows})
	}
	return groups
}

func (s *State) usageIssueText(cx *core.Scope, p usageEntry) string {
	m := locales.For(cx)
	retry := func() string {
		return s.localTime(time.UnixMilli(p.RetryAt)).Format("01/02 15:04:05")
	}
	switch p.Issue {
	case provider.UsageLimited:
		if p.RetryAt > 0 {
			return m.UsageLimited(retry())
		}
		return m.UsageRateLimited()
	case provider.UsageDenied:
		return m.UsageDenied()
	case provider.UsageUnsupported:
		return m.UsageUnsupported()
	}
	if p.RetryAt > 0 {
		return m.UsageRetryAfter(retry())
	}
	return m.UsageFailed()
}

// One header control keeps account details and refresh errors available on
// hover, keyboard focus and tap without adding a footer to every plan.
func (s *State) usageInfo(cx *core.Scope, p usageEntry) core.Node {
	m := locales.For(cx)
	warning := !p.loading && (p.snapshotOnly || p.failed || p.Issue != "")
	var lines []string
	if p.snapshotOnly {
		lines = append(lines, m.UsageCached())
	} else if warning {
		lines = append(lines, s.usageIssueText(cx, p))
	} else if !p.loading && len(p.Windows) == 0 {
		lines = append(lines, m.UsageNoReading())
	}
	if account := strings.TrimSpace(strings.Join([]string{p.Account, p.Plan}, " ")); account != "" {
		lines = append(lines, account)
	}
	if p.ObservedAt > 0 {
		at := s.localTime(time.UnixMilli(p.ObservedAt))
		lines = append(lines, m.UsageUpdated(at.Format("2006/01/02 15:04:05")))
	}
	if len(lines) == 0 {
		return nil
	}
	id, icon := "usage-info-"+p.id, lucide.Info
	if warning {
		id, icon = "usage-status-"+p.id, lucide.CircleAlert
	}
	content := func() []core.Node {
		var nodes []core.Node
		for i, line := range lines {
			t := label(cx, line, 12, i > 0)
			if warning && i == 0 {
				t.TestID = "usage-reason-" + p.id
			}
			if p.ObservedAt > 0 && i == len(lines)-1 {
				t.TestID = "usage-updated-" + p.id
			}
			nodes = append(nodes, t)
		}
		return nodes
	}
	return usageInfoPopover(cx, id, icon, warning, strings.Join(lines, "\n"), content)
}

func usageInfoPopover(cx *core.Scope, id string, icon func() *core.SVG, warning bool, description string, content func() []core.Node) core.Node {
	popup := usageDetailsPopover(cx, content)
	size := choose(ui.Touch(cx), core.Points(40), 24)
	popup.TestID, popup.Label = id, description
	inset := (usageRingSize - size) / 2
	popup.Style = core.Style{Width: core.Pt(size), Height: core.Pt(size), Margin: core.Symmetric(inset, inset), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: size / 2, FlexShrink: core.NoShrink}
	popup.Trigger = tintedGlyph(icon, 14, func() core.Color { return choose(warning, cx.Palette().Warning, palette(cx).mutedText) })
	return popup
}

func usageDetailsPopover(cx *core.Scope, content func() []core.Node) base.Popover {
	tip := tooltipCard(cx, content()...)
	open := core.NewSignal(cx, false)
	tipOpen, change := tip.Open, tip.OnOpenChange
	tip.Open = func() bool { return !open.Get() && tipOpen() }
	tip.OnOpenChange = func(show bool, why base.Reason) { change(show && !open.GetUntracked(), why) }
	return base.Popover{
		Open: open.Get, Tooltip: tip,
		OnOpenChange: func(show bool, why base.Reason) { change(false, why); open.Set(show) },
		Placement:    tip.Placement, Offset: tip.Offset, Margin: tip.Margin, PopupStyle: tip.PopupStyle, PopupStyleFunc: tip.PopupStyleFunc,
		StyleFunc: func() core.Style { return pressStyle(cx) },
		Children:  content(),
	}
}

func usageResetText(m locales.Messages, remaining time.Duration) string {
	if remaining <= 0 {
		return m.UsageResetDue()
	}
	minutes := int(math.Ceil(remaining.Minutes()))
	hours := minutes / 60
	switch {
	case hours >= 24 && hours%24 != 0:
		return m.UsageResetDaysHours(hours/24, hours%24)
	case hours >= 24:
		return m.UsageResetDays(hours / 24)
	case hours > 0 && minutes%60 != 0:
		return m.UsageResetHoursMinutes(hours, minutes%60)
	case hours > 0:
		return m.UsageResetHours(hours)
	default:
		return m.UsageResetMinutes(minutes)
	}
}

func (s *State) usageMeter(cx *core.Scope, w provider.UsageWindow, now func() time.Time) core.Node {
	m := locales.For(cx)
	name := m.UsageLimit()
	switch {
	case w.Monthly:
		name = m.UsageMonthly()
	case w.Minutes == 7*24*60:
		name = m.UsageWeekly()
	case w.Minutes > 0 && w.Minutes%60 == 0:
		name = m.UsageHours(int(w.Minutes / 60))
	case w.Minutes > 0:
		name = m.UsageMinutes(int(w.Minutes))
	}
	if w.Name != "" {
		name = strings.TrimSpace(w.Name + " · " + name)
	}
	percent := max(0, min(100, 100-w.UsedPercent))
	amount := strconv.Itoa(int(math.Round(percent)))
	reading := usageReading(cx, percent, m.UsagePercent(amount))
	description := name + " " + m.UsageRemaining(amount)
	if w.ResetsAt <= 0 {
		row := usageMeterRow(cx, name, spacer(), reading)
		row.Accessible, row.Label = true, description
		return row
	}
	reset := time.Unix(w.ResetsAt, 0)
	duration := func() string { return usageResetText(m, reset.Sub(now())) }
	exact := func() string {
		s.read()
		return m.UsageResetAt(s.localTime(reset).Format("2006/01/02 15:04:05"))
	}
	popup := usageDetailsPopover(cx, func() []core.Node {
		return []core.Node{dynamicText(cx, exact, 12, false)}
	})
	popup.LabelFunc = func() string {
		relative := m.UsageResetDue()
		if reset.After(now()) {
			relative = m.UsageResetIn(duration())
		}
		return description + " " + relative + " " + exact()
	}
	popup.Style = core.Style{CornerRadius: 6}
	popup.Trigger = usageMeterRow(cx, name, usageTimer(cx, duration), reading)
	return popup
}

// Match the two loading rows without inventing quota periods or percentages.
func usageMissingReading(cx *core.Scope, id string) core.Node {
	m := locales.For(cx)
	field := func(name string) core.Node {
		value := label(cx, m.UsageMissingValue(), 12.5, true)
		value.Style.Width, value.Style.TextAlign = core.Pt(usageRingSize), core.TextAlignCenter
		return usageMeterRow(cx, name, spacer(), value)
	}
	return core.View{
		TestID: "usage-unavailable-" + id, Accessible: true, Label: m.UsageNoReading(),
		Style: core.Style{Gap: 5}, Children: []core.Node{field(m.UsageLimit()), field(m.UsageResetLabel())},
	}
}

// Reserve the same column widths as populated meters. Use one progress
// indicator even when several Agents load together.
func usageSkeleton(cx *core.Scope, id string) core.Node {
	block := func(w, h core.Points) core.Node {
		return core.View{
			Style:     core.Style{Width: core.Pt(w), Height: core.Pt(h), CornerRadius: h / 2},
			StyleFunc: func() core.Style { return core.Style{Background: palette(cx).foreground.Faded(.11)} },
		}
	}
	meter := func(labelWidth, timerWidth core.Points) core.Node {
		return core.View{
			Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter, Height: core.Pt(usageRowHeight(cx))},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pct(34)}, Children: []core.Node{block(labelWidth, 10)}},
				block(timerWidth, 10), spacer(), block(32, 10), block(usageRingSize, usageRingSize),
			},
		}
	}
	return core.View{
		TestID: "usage-skeleton-" + id, Accessible: true, Label: locales.For(cx).UsageRefreshing(),
		Style: core.Style{Gap: 5}, Children: []core.Node{meter(48, 66), meter(34, 50)},
	}
}

func usageTimer(cx *core.Scope, duration func() string) core.Node {
	countdown := singleLine(cx, duration, 12, true)
	countdown.Style.FontVariant = core.FontTabularNums
	countdown.Style.LineHeight = 18
	return core.View{Style: fill.Merge(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}),
		Children: []core.Node{tintedGlyph(lucide.Clock, 12, func() core.Color { return palette(cx).mutedText }), countdown}}
}

func usageMeterRow(cx *core.Scope, name string, timer, reading core.Node) core.View {
	title := singleLine(cx, func() string { return name }, 12.5, false)
	title.Style.LineHeight = 18
	title.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).readingText} }
	// Match the column starts across Agents, even for windows with no reset.
	period := core.View{Style: core.Style{Width: core.Pct(34), MinWidth: core.Pt(0)}, Children: []core.Node{title}}
	return core.View{
		Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinHeight: core.Pt(usageRowHeight(cx))},
		Children: []core.Node{period, timer, reading}}
}

func usageReading(cx *core.Scope, percent float64, value string) core.Node {
	figure := label(cx, value, 12.5, false)
	figure.Style.FontVariant = core.FontTabularNums
	figure.Style.LineHeight, figure.Style.FlexShrink = 18, core.NoShrink
	ink := func() core.Color {
		switch {
		case percent <= 5:
			return cx.Palette().Danger
		case percent <= 20:
			return cx.Palette().Warning
		default:
			return palette(cx).brand
		}
	}
	if percent <= 20 {
		figure.StyleFunc = func() core.Style { return core.Style{Color: ink()} }
	}
	// The text carries the value for assistive technology. The ring is a
	// static reading of remaining capacity, including a truly empty track.
	ring := core.Canvas{
		Style: core.Style{Width: core.Pt(usageRingSize), Height: core.Pt(usageRingSize), FlexShrink: core.NoShrink},
		Draw: func(d *core.Drawing, size core.Size) {
			x, y := float32(size.Width)/2, float32(size.Height)/2
			r := min(x, y) - 1
			if r <= 0 {
				return
			}
			d.SetLineWidth(2)
			d.BeginPath().Arc(x, y, r, 0, 2*math.Pi, false).SetStrokeColor(palette(cx).foreground.Faded(.15)).Stroke()
			if percent > 0 {
				const start = -math.Pi / 2
				d.BeginPath().Arc(x, y, r, start, float32(start+2*math.Pi*percent/100), false).SetStrokeColor(ink()).Stroke()
			}
		},
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, FlexShrink: core.NoShrink}, Children: []core.Node{figure, ring}}
}
