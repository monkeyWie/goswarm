package hubui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/tokens"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type tokenFilter struct {
	target                  string
	period, day, tab, limit int
	expanded                string
}
type tokenGroup struct {
	id, name string
	tokens.Counts
	children map[string]*tokenGroup
}
type tokenView struct {
	daily       [tokens.Days]int64
	groups      map[string]*tokenGroup
	sessions    map[string]bool
	counts      tokens.Counts
	busy, known bool
	issues      []tokenIssue
	active      int
}

type tokenIssue struct {
	source  tokenSource
	reason  string
	warning bool
}

func (s *State) tokenIssues(cx *core.Scope, issues []tokenIssue) []core.Node {
	rows := make([]core.Node, 0, len(issues))
	for _, issue := range issues {
		name := singleLine(cx, func() string { return issue.source.name }, 13, false)
		name.Style.FlexGrow = 1
		reason := label(cx, issue.reason, 12, true)
		reason.Style.WhiteSpace = core.WhiteSpaceNormal
		rows = append(rows, core.View{Style: core.Style{MaxWidth: core.Pt(tooltipMaxWidth(cx) - 2*tooltipInset), Gap: 4}, Children: []core.Node{
			row(s.hostGlyph(cx, issue.source.id, 14), name), reason,
		}})
	}
	return rows
}

func (s *State) tokenIssueInfo(cx *core.Scope, issues []tokenIssue) core.Node {
	if len(issues) == 0 {
		return core.Group{}
	}
	var lines []string
	warning := false
	for _, issue := range issues {
		lines = append(lines, issue.source.name+" · "+issue.reason)
		warning = warning || issue.warning
	}
	return usageInfoPopover(cx, "tokens-issues", choose(warning, lucide.CircleAlert, lucide.Info), warning, strings.Join(lines, "\n"), func() []core.Node {
		return s.tokenIssues(cx, issues)
	})
}

func exactTokens(n int64) string {
	value := strconv.FormatInt(n, 10)
	for i := len(value) - 3; i > 0; i -= 3 {
		value = value[:i] + "," + value[i:]
	}
	return value
}

func compactTokens(n int64) string {
	for i, unit := range []int64{1e12, 1e9, 1e6, 1e3} {
		if n >= unit {
			return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", float64(n)/float64(unit)), "0"), ".") + []string{"T", "B", "M", "K"}[i]
		}
	}
	return strconv.FormatInt(n, 10)
}
func tokenDay(day int64, offset int) string {
	return time.Unix(day-int64(offset)*86400, 0).UTC().Format("01/02")
}

// Compute the share of input tokens served from cache after aggregation.
// Cache writes count toward input, but only reads are hits.
func tokenHitRate(c tokens.Counts) string {
	return tokenPercent(c.Read, c.Input+c.Read+c.Write)
}

func tokenPercent(part, total int64) string {
	if total <= 0 {
		return "—"
	}
	// Keep a significant digit for small shares and their complements.
	digits := 1
	for edge := 100 * float64(min(part, total-part)) / float64(total); edge > 0 && edge < 0.1; edge *= 10 {
		digits++
	}
	value := strconv.FormatFloat(100*float64(part)/float64(total), 'f', digits, 64)
	return strings.TrimRight(strings.TrimRight(value, "0"), ".") + "%"
}

func addGroup(groups map[string]*tokenGroup, id, name string, c tokens.Counts) *tokenGroup {
	g := groups[id]
	if g == nil {
		g = &tokenGroup{id: id, name: name, children: map[string]*tokenGroup{}}
		groups[id] = g
	}
	g.Add(c)
	return g
}
func sortedGroups(groups map[string]*tokenGroup) []*tokenGroup {
	a := make([]*tokenGroup, 0, len(groups))
	for _, g := range groups {
		a = append(a, g)
	}
	slices.SortFunc(a, func(a, b *tokenGroup) int {
		return cmp.Or(cmp.Compare(b.Total(), a.Total()), cmp.Compare(a.name, b.name), cmp.Compare(a.id, b.id))
	})
	return a
}
func (s *State) tokenOverview(data *tokenData, f tokenFilter, m locales.Messages) tokenView {
	v := tokenView{groups: map[string]*tokenGroup{}, sessions: map[string]bool{}}
	names := map[string]string{}
	for _, ss := range s.sessions {
		names[str(ss, "deviceId")+"/"+s.sessionAgent(ss)+"/"+tokens.ID(str(ss, "id"))] = str(ss, "title")
	}
	used := map[string]bool{}
	for _, src := range data.sources {
		if f.target != "" && src.id != f.target {
			continue
		}
		r := data.reports[src.id]
		if src.online && !src.supported {
			v.issues = append(v.issues, tokenIssue{src, m.TokenUpdate(), false})
			continue
		}
		v.busy = v.busy || data.pending[src.id]
		switch {
		case r.Denied:
			v.issues = append(v.issues, tokenIssue{src, m.TokenDenied(), false})
			continue
		case r.failed && src.online:
			v.issues = append(v.issues, tokenIssue{src, choose(r.Epoch == "", m.TokenSyncFailed(), m.TokenSyncCached()), true})
		case r.Partial:
			v.issues = append(v.issues, tokenIssue{src, m.TokenPartial(), true})
		}
		if r.Epoch == "" || used[r.Epoch] {
			continue
		}
		used[r.Epoch] = true
		v.known = true
		for _, item := range r.Rows {
			d := int((data.today - item.Day) / 86400)
			if d < 0 || d >= tokens.Days {
				continue
			}
			v.daily[d] += item.Total()
			if f.day >= 0 && d != f.day || f.day < 0 && d >= f.period {
				continue
			}
			session := src.id + "/" + item.Agent + "/" + item.Session
			agent := s.providerName(src.id, item.Agent)
			model := cmp.Or(item.Model, m.TokenUnknown())
			name := cmp.Or(names[src.id+"/"+item.Agent+"/"+item.Local], names[session], agent+" · "+item.Session[:min(8, len(item.Session))])
			keys := [4]string{item.Agent, model, src.id, session}
			labels := [4]string{agent, model, src.name, name}
			v.counts.Add(item.Counts)
			v.sessions[session] = true
			g := addGroup(v.groups, keys[f.tab], labels[f.tab], item.Counts)
			if f.tab != 3 {
				addGroup(g.children, session, name, item.Counts)
			} else {
				addGroup(g.children, model, src.name+" · "+model, item.Counts)
			}
		}
	}
	for d, n := range v.daily {
		if n > 0 && (f.day < 0 && d < f.period || d == f.day) {
			v.active++
		}
	}
	return v
}
func (s *State) tokenDialog(cx *core.Scope, read func() *tokenData, close func()) core.Node {
	m := locales.For(cx)
	filter := core.NewSignal(cx, tokenFilter{period: 1, day: -1, limit: 20})
	set := func(f tokenFilter) { f.expanded = ""; f.limit = 20; filter.Set(f) }
	selectDevice := settingsSelectMenu(cx, "tokens-device", m.TokenDevice(), func() string { return filter.Get().target }, func() []settingsMenuOption {
		opts := []settingsMenuOption{{id: "tokens-all", label: m.TokenAllDevices(), icon: lucide.MonitorSmartphone}}
		for _, src := range read().sources {
			opts = append(opts, settingsMenuOption{id: "tokens-source-" + src.id, value: src.id, label: src.name, icon: func() *core.SVG { return s.hostIcon(cx, src.id) }})
		}
		return opts
	}, func(id string) { f := filter.GetUntracked(); f.target = id; set(f) }).(base.Menu)
	menuStyle := selectDevice.StyleFunc
	selectDevice.StyleFunc = func() core.Style {
		style := menuStyle()
		style.MaxWidth = core.Pt(min(180, max(94, cx.Env().Window().Width-234)))
		return style
	}
	cx.Effect(func() {
		f := filter.Get()
		if f.target != "" && !slices.ContainsFunc(read().sources, func(src tokenSource) bool { return src.id == f.target }) {
			f.target = ""
			set(f)
		}
	})
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		data, f := read(), filter.Get()
		v := s.tokenOverview(data, f, m)
		if !v.known || v.busy && v.counts.Total() == 0 && len(v.groups) == 0 && v.daily == ([tokens.Days]int64{}) {
			nodes := s.tokenIssues(cx, v.issues)
			if len(nodes) == 0 {
				nodes = []core.Node{label(cx, m.TokenUnavailable(), 14, true)}
			}
			if v.busy {
				nodes = []core.Node{s.loadingRing("tokens-loading", m.TokenScan(), 23), label(cx, m.TokenScan(), 13, true)}
			}
			return core.View{TestID: "tokens-empty", Style: core.Style{MinHeight: core.Pt(230), Gap: 10, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: nodes}
		}
		return s.tokenContent(cx, data.today, v, f, set, filter.Set)
	})
	nodes := []core.Node{content}
	win := cx.Env().Window()
	if !ui.Touch(cx) {
		nodes = []core.Node{core.Scroll{TestID: "tokens-scroll", Style: core.Style{MaxHeight: core.Pt(max(130, win.Height-150)), MinHeight: core.Pt(0), FlexShrink: core.Shrink(1)}, Children: []core.Node{core.View{Style: core.Style{Gap: 12, Padding: core.Edges{Right: 4}}, Children: nodes}}}}
	}
	header := dialogHeader(cx, "tokens-close", m.TokenStats(), close, selectDevice)
	return modalWithHeader(cx, ui.Dialog{TestID: "tokens-dialog", Label: m.TokenStats(), Open: func() bool { return true }, OnOpenChange: func(v bool, _ base.Reason) {
		if !v {
			close()
		}
	}, Style: core.Style{Width: core.Pt(min(628, win.Width-24)), Gap: 12}, Children: nodes}, header)
}
func tokenChoice(cx *core.Scope, id, name, value string, selected bool, action func()) core.Node {
	text := label(cx, name, 12, !selected)
	text.MaxLines = 1
	nodes := []core.Node{text}
	if value != "" {
		n := label(cx, value, choose(cx.Env().Window().Width < 410, core.Points(16), 21), false)
		n.Style.FontWeight = core.FontWeightSemibold
		n.MaxLines = 1
		nodes = append(nodes, n)
	}
	return core.View{TestID: id, Role: core.RoleButton, Label: strings.TrimSpace(name + " " + value), OnPress: func(core.PressEvent) { action() },
		Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), MinHeight: core.Pt(choose(ui.Touch(cx), core.Points(44), 34)), CornerRadius: 8, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.Symmetric(5, 1)},
		StyleFunc: func() core.Style {
			st := pressStyle(cx)
			if selected {
				st.Background = palette(cx).elevated
			}
			return st
		}, Children: nodes}
}
func tokenStrip(cx *core.Scope, nodes []core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Padding: core.All(3), Gap: 2, CornerRadius: 10}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: nodes}
}
func (s *State) tokenContent(cx *core.Scope, today int64, v tokenView, f tokenFilter, set, update func(tokenFilter)) core.Node {
	m := locales.For(cx)
	var sums, tabs []core.Node
	scope := ""
	for i, n := range []int{1, 7, 30} {
		var total int64
		for _, val := range v.daily[:n] {
			total += val
		}
		name := []string{m.TokenToday(), m.TokenWeek(), m.TokenMonth()}[i]
		if n == f.period {
			scope = name
		}
		sums = append(sums, tokenChoice(cx, "tokens-range-"+strconv.Itoa(n), name, compactTokens(total), f.day < 0 && n == f.period, func() { next := f; next.period = n; next.day = -1; set(next) }))
	}
	if f.day >= 0 {
		scope = tokenDay(today, f.day)
	}
	for i, name := range []string{m.TokenAgent(), m.TokenModel(), m.TokenDevice(), m.TokenSession()} {
		tabs = append(tabs, tokenChoice(cx, "tokens-tab-"+strconv.Itoa(i), name, "", i == f.tab, func() { next := f; next.tab = i; set(next) }))
	}
	day := func(d int) { next := f; next.day = d; set(next) }
	headline := []core.Node{label(cx, m.TokenDetails(scope), 14, false), spacer()}
	for i, icon := range []func() *core.SVG{lucide.ChevronLeft, lucide.ChevronRight} {
		current := f.day
		if current < 0 && f.period == 1 {
			current = 0
		}
		next := current + 1 - 2*i
		b := button(cx, "tokens-day-"+strconv.Itoa(i), "", nil, "ghost", func() { day(next) }).(core.View)
		b.Label = []string{m.TokenPrevious(), m.TokenNext()}[i]
		b.Style.Padding = core.All(0)
		b.Style.Width = core.Pt(choose(ui.Touch(cx), core.Points(44), 32))
		b.Children = []core.Node{glyph(cx, icon, 16)}
		b.Disabled = func() bool { return next < 0 || next >= tokens.Days }
		headline = append(headline, b)
	}
	nodes := []core.Node{tokenStrip(cx, sums)}
	nodes = append(nodes, tokenHeatmap(cx, v.daily, today, f.day, day, s.tokenIssueInfo(cx, v.issues)), usageDivider(cx), row(headline...))
	amount := label(cx, m.TokenCount(exactTokens(v.counts.Total())), 16, false)
	amount.Style.FontWeight = core.FontWeightSemibold
	caption := label(cx, m.TokenActive(v.active, len(v.sessions)), 12, true)
	if cx.Env().Window().Width < 430 {
		nodes = append(nodes, core.View{Children: []core.Node{amount, caption}})
	} else {
		nodes = append(nodes, row(amount, spacer(), caption))
	}
	nodes = append(nodes, tokenMix(cx, v.counts), tokenStrip(cx, tabs))
	nodes = append(nodes, s.tokenBreakdown(cx, v, f, update))
	return core.View{TestID: "tokens-report", Style: core.Style{Gap: choose(cx.Env().Window().Width < 430, core.Points(6), 10)}, Children: nodes}
}

func (s *State) tokenBreakdown(cx *core.Scope, v tokenView, f tokenFilter, update func(tokenFilter)) core.Node {
	m := locales.For(cx)
	win := cx.Env().Window()
	rowHeight := choose(ui.Touch(cx), core.Points(44), 38)
	const gap = 4
	// Reserve a few rows across tabs without pushing a short screen to scroll.
	rows := core.Points(3)
	if win.Width < 590 || win.Height < 700 {
		rows = 2
	}
	height := rows*rowHeight + (rows-1)*gap
	var nodes []core.Node
	groups := sortedGroups(v.groups)
	if len(groups) == 0 {
		empty := emptySearchResults(cx, "tokens-no-rows", m.TokenEmpty())
		empty.Style.MinHeight = core.Pt(height)
		nodes = append(nodes, empty)
	}
	for i, g := range groups[:min(f.limit, len(groups))] {
		open := f.expanded == g.id
		b := button(cx, "tokens-row-"+strconv.Itoa(i), "", nil, "ghost", func() { next := f; next.expanded = choose(open, "", g.id); update(next) }).(core.View)
		share := tokenPercent(g.Total(), v.counts.Total())
		b.Label = g.name + " " + compactTokens(g.Total()) + " " + share
		b.Style.MinHeight = core.Pt(rowHeight)
		b.Style.Padding = core.Symmetric(5, 3)
		title := singleLine(cx, func() string { return g.name }, 13, false)
		title.Style.FlexGrow = 1
		b.Children = []core.Node{title, label(cx, compactTokens(g.Total()), 13, false), label(cx, share, 12, true), glyph(cx, choose(open, lucide.ChevronDown, lucide.ChevronRight), 14)}
		switch f.tab {
		case 0:
			b.Children = append([]core.Node{agentGlyph(cx, g.id, 16)}, b.Children...)
		case 2:
			b.Children = append([]core.Node{s.hostGlyph(cx, g.id, 16)}, b.Children...)
		}
		nodes = append(nodes, b)
		if open {
			var detail []core.Node
			if f.tab == 3 {
				for j, n := range []int64{g.Input, g.Output, g.Read, g.Write} {
					detail = append(detail, row(label(cx, []string{m.TokenInput(), m.TokenOutput(), m.TokenRead(), m.TokenWrite()}[j], 12, true), spacer(), label(cx, exactTokens(n), 12, false)))
				}
			}
			detail = append(detail, row(label(cx, m.TokenCacheHitRate(), 12, true), spacer(), label(cx, tokenHitRate(g.Counts), 12, false)))
			list := sortedGroups(g.children)
			for _, child := range list[:min(f.limit, len(list))] {
				t := singleLine(cx, func() string { return child.name }, 12, true)
				t.Style.FlexGrow = 1
				detail = append(detail, row(t, label(cx, compactTokens(child.Total()), 12, false)))
			}
			if len(list) > f.limit {
				detail = append(detail, button(cx, "tokens-child-more", m.TokenMore(), nil, "ghost", func() { next := f; next.limit += 20; update(next) }))
			}
			nodes = append(nodes, core.View{Style: core.Style{Gap: 7, Padding: core.All(10), CornerRadius: 10}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: detail})
		}
	}
	if len(groups) > f.limit {
		nodes = append(nodes, button(cx, "tokens-more", m.TokenMore(), nil, "ghost", func() { next := f; next.limit += 20; update(next) }))
	}
	return core.View{TestID: "tokens-breakdown", Style: core.Style{MinHeight: core.Pt(height), Gap: gap}, Children: nodes}
}

func tokenMix(cx *core.Scope, c tokens.Counts) core.Node {
	m := locales.For(cx)
	compact := cx.Env().Window().Width < 430
	column := core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}
	var bar, legend []core.Node
	for i, n := range []int64{c.Input, c.Output, c.Read + c.Write} {
		style := func() core.Style {
			p := palette(cx)
			return core.Style{Background: []core.Color{p.foreground, p.brand, p.mutedText}[i]}
		}
		if n > 0 {
			bar = append(bar, core.View{Style: core.Style{FlexGrow: float32(n) / float32(c.Total()), FlexBasis: core.Pt(0)}, StyleFunc: style})
		}
		tag := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: choose(compact, core.Points(4), 8)}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 2}, StyleFunc: style},
			label(cx, []string{m.TokenInput(), m.TokenOutput(), m.TokenCache()}[i], 12, true),
		}}
		legend = append(legend, core.View{Style: column, Children: []core.Node{tag, label(cx, compactTokens(n), 13, false)}})
	}
	rate := tokenHitRate(c)
	legend = append(legend, core.View{TestID: "tokens-hit-rate", Style: column, Label: m.TokenCacheHitRate() + " " + rate, Children: []core.Node{
		label(cx, choose(compact, m.TokenHitRate(), m.TokenCacheHitRate()), 12, true), label(cx, rate, 13, false),
	}})
	return core.View{Style: core.Style{Gap: 7}, Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, Height: core.Pt(6), Gap: 2, CornerRadius: 3, Overflow: core.Hidden}, Children: bar}, row(legend...)}}
}
func tokenColors(p tones, dark bool) [5]core.Color {
	paper, ink := p.background, p.foreground
	if dark {
		paper, ink = ink, paper
	}
	return [5]core.Color{p.border, ui.Mix(paper, p.brand, .23), ui.Mix(paper, p.brand, .53), ui.Mix(paper, p.brand, .9), ui.Mix(p.brand, ink, choose[float32](dark, .18, .35))}
}
func tokenHeatmap(cx *core.Scope, values [tokens.Days]int64, today int64, picked int, selectDay func(int), info core.Node) core.Node {
	m := locales.For(cx)
	hover := core.NewSignal(cx, -1)
	high := slices.Max(values[:])
	cols := 52
	if cx.Env().Window().Width < 590 {
		cols = 26
	}
	h := core.Points(77 * (52 / cols))
	var width float32
	locate := func(p core.Point) int {
		step := min(float32(11), width/float32(cols))
		if step <= 0 {
			return -1
		}
		x := int(math.Floor(float64((float32(p.X) - (width-step*float32(cols))/2) / step)))
		y := int(float32(p.Y) / 11)
		if x < 0 || x >= cols || y < 0 || y >= int(h/11) {
			return -1
		}
		return tokens.Days - 1 - (y/7*cols*7 + x*7 + y%7)
	}
	selected := func() int {
		if h := hover.Get(); h >= 0 {
			return h
		}
		return picked
	}
	chart := core.Canvas{Style: core.Style{FlexGrow: 1}, Draw: func(d *core.Drawing, size core.Size) {
		width = float32(size.Width)
		step := min(float32(11), width/float32(cols))
		side := min(float32(8), step*.75)
		start := (width - step*float32(cols)) / 2
		colors := tokenColors(palette(cx), cx.Dark())
		index := selected()
		for day, n := range values {
			pos := tokens.Days - 1 - day
			x := start + step*(float32(pos/7%cols)+.5) - side/2
			y := 11*float32(pos/(7*cols)*7+pos%7) + (11-side)/2
			level := 0
			if n > 0 {
				level = 1
				for _, p := range []float64{.16, .36, .62} {
					if float64(n)/float64(high) > p {
						level++
					}
				}
			}
			d.BeginPath().RoundRect(x, y, side, side, 1.6).SetFillColor(colors[level]).Fill()
			if day == index {
				d.BeginPath().RoundRect(x-1, y-1, side+2, side+2, 2).SetStrokeColor(palette(cx).foreground).SetLineWidth(1).Stroke()
			}
		}
	}}
	grid := core.View{TestID: "tokens-grid", Style: core.Style{Height: core.Pt(h), Width: core.Pct(100)}, Children: []core.Node{chart},
		OnMouseMove: func(e core.MouseEvent) { hover.Set(locate(e.Position)) }, OnMouseLeave: func(core.MouseEvent) { hover.Set(-1) },
		OnPress: func(e core.PressEvent) {
			if n := locate(e.Position); n >= 0 {
				selectDay(choose(n == picked, -1, n))
			}
		},
		OnTouch: func(e core.TouchEvent) {
			if len(e.Touches) > 0 && e.Phase == core.TouchMove {
				hover.Set(locate(e.Touches[0].Position))
			}
			if e.Phase == core.TouchCancel || e.Phase == core.TouchEnd {
				hover.Set(-1)
			}
		},
	}
	hint := dynamicText(cx, func() string {
		n := selected()
		if n < 0 {
			return m.TokenYear()
		}
		return tokenDay(today, n) + " · " + m.TokenCount(compactTokens(values[n]))
	}, 12, true)
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{row(label(cx, m.TokenDaily(), 13, false), info, spacer(), hint), grid, row(label(cx, tokenDay(today, 363), 11, true), spacer(), label(cx, tokenDay(today, 0), 11, true))}}
}
