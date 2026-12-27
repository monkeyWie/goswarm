package hubui

import (
	"fmt"
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func (s *State) networkDevice(id string) Object {
	for _, d := range s.devices {
		if str(d, "id") == id {
			return d
		}
	}
	return nil
}
func (s *State) networkValue(cx *core.Scope, id, key string) string {
	d := s.networkDevice(id)
	m := object(d["network"])
	if !flag(d, "connected") {
		return "—"
	}
	if key == "latencyMs" {
		rows, _ := (networkOverview{routes: objects(m["routes"])}).transportRows(locales.For(cx), false)
		for _, row := range rows {
			if row.state == "active" && row.latencyMs > 0 {
				return row.latencyText()
			}
		}
		return "—"
	}
	if m[key] == nil && key != "path" {
		return "—"
	}
	switch key {
	case "uploadBps", "downloadBps":
		return networkRate(number(m, key))
	case "connectedMs":
		if number(m, key) < 0 {
			return "—"
		}
		seconds := number(m, key) / 1000
		return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	case "lastProgressMs":
		if number(m, key) < 0 {
			return "—"
		}
		return locales.For(cx).SecondsAgo(int(number(m, key) / 1000))
	case "pendingRequests":
		return i18n.FormatInteger(i18n.Language(cx), float64(number(m, key)))
	case "path":
		if path := str(m, "activePath"); path != "" {
			if path == "离线" || path == "Disconnected" {
				return locales.For(cx).NetworkOffline()
			}
			if strings.HasPrefix(path, "Connecting") {
				return locales.For(cx).NetworkChecking()
			}
			return connectivity.PathLabel(path)
		}
		if path := str(d, "path"); path != "" {
			if path == "离线" || path == "Disconnected" {
				return locales.For(cx).NetworkOffline()
			}
			if strings.HasPrefix(path, "Connecting") {
				return locales.For(cx).NetworkChecking()
			}
			return connectivity.PathLabel(path)
		}
		return "—"
	}
	return "—"
}

// Bind values individually so presence updates do not rebuild dialogs or reset
// their focus and animations. This card reads existing controller-local state.
func (s *State) networkCard(cx *core.Scope, id string) core.Node {
	l := locales.For(cx)
	metric := func(key string, size core.Points) core.Text {
		v := singleLine(cx, func() string { s.read(); return s.networkValue(cx, id, key) }, size, false)
		v.TestID = "network-" + key
		v.Style.FontWeight = core.FontWeightSemibold
		return v
	}
	path := func() string { s.read(); return s.networkValue(cx, id, "path") }
	channel := singleLine(cx, func() string {
		kind, _, _ := strings.Cut(path(), " · ")
		switch kind {
		case "P2P":
			return l.NetworkDirect()
		case "Relay":
			return l.NetworkRelay()
		}
		return kind
	}, 16, false)
	channel.Style.FontWeight = core.FontWeightSemibold
	protocol := singleLine(cx, func() string { _, v, _ := strings.Cut(path(), " · "); return v }, 12, true)
	latency := row(label(cx, l.PathLatency(), 11, true), metric("latencyMs", 15)).(core.View)
	latency.Tooltip = tooltipCard(cx, label(cx, l.PathLatencyHint(), 12, false))
	rate := func(key, title string, icon func() *core.SVG) core.Node {
		return core.View{Label: title, Style: core.Style{Direction: core.Row, MinWidth: core.Pt(0), Gap: 5, AlignItems: core.AlignCenter}, Tooltip: tooltipCard(cx, label(cx, title, 12, false), label(cx, l.RateHint(), 12, true)), Children: []core.Node{glyph(cx, icon, 14), metric(key, 13)}}
	}
	return core.View{TestID: "active-channel-metrics", Style: core.Style{Padding: core.All(12), Gap: 10, CornerRadius: 10}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: []core.Node{
		row(channel, protocol, spacer(), latency),
		core.View{TestID: "network-grid", Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(2, minmax(0, 1fr))", Gap: 8}, Children: []core.Node{rate("uploadBps", l.UploadRate(), lucide.ArrowUp), rate("downloadBps", l.DownloadRate(), lucide.ArrowDown)}},
	}}
}

func (s *State) networkDetails(cx *core.Scope, id string) core.Node {
	l := locales.For(cx)
	v := core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(4, 8)}}
	for _, f := range []struct{ key, title string }{{"connectedMs", l.ConnectionTime()}, {"lastProgressMs", l.LastData()}, {"pendingRequests", l.PendingRequests()}} {
		value := singleLine(cx, func() string { s.read(); return s.networkValue(cx, id, f.key) }, 13, false)
		value.TestID = "network-" + f.key
		v.Children = append(v.Children, row(label(cx, f.title, 13, true), spacer(), value))
	}
	return v
}
func networkDisclosure(cx *core.Scope, open *core.Signal[bool], key, title string, body func(*core.Scope) core.Node) core.Node {
	toggle := core.View{TestID: key, Role: core.RoleButton, Label: title, Expanded: open.Get, ShowsExpanded: true, OnPress: func(core.PressEvent) { open.Set(!open.GetUntracked()) }, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(44), Padding: core.Symmetric(0, 8), CornerRadius: 8}, StyleFunc: func() core.Style { return pressStyle(cx) }, Children: []core.Node{label(cx, title, 13, false), spacer(), core.Dynamic(func(cx *core.Scope) core.Node {
		return glyph(cx, choose(open.Get(), lucide.ChevronDown, lucide.ChevronRight), 15)
	})}}
	return core.View{Children: []core.Node{toggle, core.Show{When: open.Get, Then: body}}}
}

func networkRate(bytes int64) string {
	if bytes >= 1<<20 {
		return fmt.Sprintf("%.1f MiB/s", float64(bytes)/(1<<20))
	}
	if bytes >= 1<<10 {
		return fmt.Sprintf("%.1f KiB/s", float64(bytes)/(1<<10))
	}
	return fmt.Sprintf("%d B/s", bytes)
}
func (s *State) networkSummary(id string) string {
	d := s.networkDevice(id)
	m := object(d["network"])
	if len(m) == 0 {
		return ""
	}
	// Fixed field names make copied diagnostics useful across UI languages.
	lines := []string{}
	for _, key := range []string{"responseMs", "lastResponseMs", "uploadBps", "downloadBps", "sentBytes", "receivedBytes", "pendingRequests", "lastProgressMs", "connectedMs"} {
		if value, ok := m[key]; ok {
			lines = append(lines, fmt.Sprintf("%s=%v", key, value))
		}
	}
	return strings.Join(lines, " ")
}
