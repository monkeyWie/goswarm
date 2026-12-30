package hubui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *State) networkDevice(id string) Object {
	for _, d := range s.devices {
		if str(d, "id") == id {
			return d
		}
	}
	return nil
}

type connectionMetrics struct {
	relay                     bool
	method                    string
	latency, upload, download string
}

// Accept only transport identifiers produced by the native and browser
// clients. Never use a dial ID, endpoint, or unrecognized suffix as a label.
var panelRoutes = [...]string{
	"P2P · UDP", "P2P · TCP", "P2P · WebRTC",
	"Relay · UDP", "Relay · TCP", "Relay · WSS", "Relay · WebSocket",
}

func routeLabel(l locales.Messages, path string) string {
	path = connectivity.PathLabel(path)
	if !slices.Contains(panelRoutes[:], path) {
		return ""
	}
	kind, protocol, _ := strings.Cut(path, " · ")
	if kind == "P2P" {
		return l.NetworkDirect(protocol)
	}
	return l.NetworkRelay(protocol)
}

// Multiple dials may share a transport. Track only counts, so a failed
// sibling never removes a route that is still being tried.
type routeAttempts [len(panelRoutes)]int

func (r *routeAttempts) observe(path, state string) {
	i := slices.Index(panelRoutes[:], connectivity.PathLabel(path))
	if i < 0 {
		return
	}
	switch state {
	case "running":
		r[i]++
	case "success", "warning":
		r[i] = max(0, r[i]-1)
	}
}

func (r routeAttempts) next(start int) int {
	for step := 0; step < len(r); step++ {
		i := (start + step) % len(r)
		if r[i] > 0 {
			return i
		}
	}
	return -1
}

func connectionStats(l locales.Messages, d Object) connectionMetrics {
	m := object(d["network"])
	stats := connectionMetrics{latency: "—"}
	selectedPath := str(m, "activePath")
	if selectedPath == "" {
		selectedPath = str(d, "path")
	}
	for _, r := range objects(m["routes"]) {
		if str(r, "state") != "active" {
			continue
		}
		selectedPath = str(r, "path")
		if ms := number(r, "latencyMs"); ms > 0 {
			stats.latency = fmt.Sprintf("%d ms", ms)
		}
		break
	}
	stats.method = routeLabel(l, selectedPath)
	stats.relay = strings.HasPrefix(selectedPath, "Relay · ")
	stats.upload, stats.download = networkRate(m, "uploadBps"), networkRate(m, "downloadBps")
	return stats
}

func networkRate(m Object, key string) string {
	if m[key] == nil || number(m, key) < 0 {
		return "—"
	}
	n := float64(number(m, key))
	for _, unit := range []string{"B/s", "KB/s", "MB/s", "GB/s", "TB/s"} {
		if n < 1000 {
			if n < 10 && unit != "B/s" {
				return fmt.Sprintf("%.1f %s", n, unit)
			}
			return fmt.Sprintf("%.0f %s", n, unit)
		}
		n /= 1000
	}
	return "—"
}

func (s *State) networkCard(cx *core.Scope, id string) core.Node {
	l := locales.For(cx)
	sample := core.NewMemo(cx, func() connectionMetrics { s.read(); return connectionStats(l, s.networkDevice(id)) })
	metric := func(key, title string, icon func() *core.SVG, read func() string) core.Node {
		value := singleLine(cx, read, 15, false)
		value.TestID = "network-" + key
		value.Style.FontWeight = core.FontWeightSemibold
		value.Style.MaxWidth = core.Pct(100)
		symbol := glyph(cx, icon, 13).(core.Icon)
		symbol.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).mutedText} }
		caption := row(symbol, label(cx, title, 12, true)).(core.View)
		caption.Style.Gap = 4
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: 4, AlignItems: core.AlignCenter}, Children: []core.Node{caption, value}}
	}
	split := func() core.Node {
		v := divider(cx).(core.View)
		v.Style.Height = core.Pt(28)
		return v
	}
	band := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(15, 0), CornerRadius: 12}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: []core.Node{
		metric("latencyMs", l.PathLatency(), lucide.Activity, func() string { return sample.Get().latency }), split(),
		metric("uploadBps", l.Upload(), lucide.ArrowUp, func() string { return sample.Get().upload }), split(),
		metric("downloadBps", l.NetworkDownload(), lucide.ArrowDown, func() string { return sample.Get().download }),
	}}
	route := core.Show{When: func() bool { return sample.Get().method != "" }, Then: func(cx *core.Scope) core.Node {
		text := dynamicText(cx, func() string { return sample.Get().method }, 14, false)
		text.TestID = "connection-route"
		text.Style.TextAlign = core.TextAlignCenter
		text.Style.FontWeight = core.FontWeightSemibold
		text.Style.FlexShrink = core.Shrink(1)
		text.Style.MinWidth = core.Pt(0)
		relay := core.NewMemo(cx, func() bool { return sample.Get().relay })
		diagram := core.Dynamic(func(cx *core.Scope) core.Node { return connectionDiagram(cx, relay.Get(), false) })
		return core.View{Style: core.Style{Padding: core.Symmetric(5, 0), Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{diagram, text}}
	}}
	return core.View{TestID: "active-channel-metrics", Style: core.Style{Gap: 12}, Children: []core.Node{route, band}}
}

func controllerGlyph(cx *core.Scope) core.Node {
	controller := lucide.Laptop
	switch cx.Env().Idiom() {
	case core.IdiomPhone:
		controller = lucide.Smartphone
	case core.IdiomTablet:
		controller = lucide.Tablet
	}
	return glyph(cx, controller, 26)
}

// The moving point illustrates the route, independent of throughput. Both
// relay segments share a native animation clock, with no UI-loop polling.
func connectionDiagram(cx *core.Scope, relay, broken bool) core.Node {
	phase := core.NewAnimatedValue(cx, 0)
	moving := !broken && !ui.ReduceMotion(cx)
	if moving {
		cx.StartAnimation(core.ValueKeyframes(phase, core.KeyframeTiming{
			Duration: 2400 * time.Millisecond, Easing: core.BezierEasing(core.EaseInOut), Iterations: core.Forever,
		}, core.Stops(0, 1, 0)...), nil)
	}
	// Clip a single traveling point into the two visible spans at a relay.
	span := func(start, width int) core.Node {
		line := core.View{Style: core.Style{Height: core.Pt(1.5), CornerRadius: 1}, StyleFunc: func() core.Style {
			return core.Style{Background: palette(cx).mutedText.Faded(.42)}
		}}
		children := []core.Node{line}
		if moving {
			children = append(children, core.View{Style: core.Style{
				Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(1), Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4,
				Animated: &core.AnimatedStyle{TranslateX: ui.Lerp(phase, float64(-start), float64(149-start))},
			}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).brand} }})
		}
		return core.View{Style: core.Style{Width: core.Pt(core.Points(width)), Height: core.Pt(9), Overflow: core.Hidden, JustifyContent: core.JustifyCenter}, Children: children}
	}
	nodes := []core.Node{controllerGlyph(cx)}
	if relay || broken {
		center := glyph(cx, choose(broken, lucide.Unlink, lucide.Server), 22).(core.Icon)
		center.TestID = choose(broken, "connection-link-broken", "connection-relay-icon")
		nodes = append(nodes, span(0, 59), center, span(97, 59))
	} else {
		nodes = append(nodes, span(0, 156))
	}
	nodes = append(nodes, glyph(cx, lucide.Monitor, 26))
	return core.View{TestID: "connection-diagram", ImportantForAccessibility: core.ImportantNoHideDescendants,
		Style: core.Style{Direction: core.Row, Gap: 8, JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, MinHeight: core.Pt(36)}, Children: nodes}
}
