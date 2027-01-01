package hubui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type usageAPI struct {
	API
	offline    atomic.Bool
	reads      atomic.Int32
	otherReads atomic.Int32
	denied     atomic.Bool
	hold       map[string]chan struct{}
}

func (a *usageAPI) Call(ctx context.Context, method string, params Object, target string, r Object) (any, error) {
	if str(r, "method") != "usage" {
		return a.API.Call(ctx, method, params, target, r)
	}
	if gate := a.hold[str(r, "provider")]; gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if a.offline.Load() {
		return nil, errors.New("offline")
	}
	if str(r, "provider") == "zcode" {
		a.otherReads.Add(1)
		return Object{"accountKey": "zcode-account", "account": "z•••@example.com", "plan": "Pro", "observedAt": time.Now().UnixMilli(), "windows": []Object{
			{"minutes": 300, "usedPercent": 0},
			{"minutes": 10080, "usedPercent": 15, "resetsAt": time.Now().Add(4 * 24 * time.Hour).Unix()},
			{"name": "MCP", "monthly": true, "minutes": 0, "usedPercent": 1, "resetsAt": time.Now().Add(12 * 24 * time.Hour).Unix()},
		}}, nil
	}
	if str(r, "provider") == "antigravity" {
		options := object(r["params"])
		if a.denied.Load() {
			return Object{"issue": provider.UsageDenied, "accountKey": "google"}, nil
		}
		if flag(options, "identify") {
			return Object{"accountKey": "google", "needsRead": true}, nil
		}
		a.reads.Add(1)
		return Object{"accountKey": "google", "account": "m•••@gmail.com", "observedAt": time.Now().UnixMilli(), "cooldown": flag(options, "manual"), "windows": []Object{
			{"name": "Gemini", "minutes": 300, "usedPercent": 4.1, "resetsAt": time.Now().Add(time.Hour).Unix()},
			{"name": "Gemini", "minutes": 10080, "usedPercent": 21.3, "resetsAt": time.Now().Add(2 * 24 * time.Hour).Unix()},
			{"name": "Claude / GPT", "minutes": 300, "usedPercent": 85, "resetsAt": time.Now().Add(2 * time.Hour).Unix()},
			{"name": "Claude / GPT", "minutes": 10080, "usedPercent": 29},
		}}, nil
	}
	claude := str(r, "provider") == "claude-code"
	a.otherReads.Add(1)
	if target == "remote" && !claude {
		return Object{"accountKey": "codex-app", "plan": "Plus", "observedAt": time.Now().Add(-time.Minute).UnixMilli(), "windows": []Object{{"minutes": 300, "usedPercent": 100}}}, nil
	}
	return Object{"accountKey": str(r, "provider"), "plan": choose(claude, "Max 20x", "Pro"), "account": choose(claude, "a•••@example.com", "l•••@gmail.com"), "observedAt": time.Now().UnixMilli(), "windows": []Object{
		{"minutes": 300, "usedPercent": choose(claude, 84, 18), "resetsAt": time.Now().Add(time.Hour * 2).Unix()},
		{"minutes": 10080, "usedPercent": choose(claude, 24, 47), "resetsAt": time.Now().Add(time.Hour * 75).Unix()},
	}}, nil
}
func reopenUsage(app *nsgotest.App) {
	app.Press("id:usage-close")
	app.WaitForGone("id:usage-close", time.Second)
	activateTestControl(app, "usage")
	app.WaitFor("id:usage-close", time.Second)
}

func TestUsagePanelLight(t *testing.T) { testUsagePanel(t, "light") }
func TestUsagePanelDark(t *testing.T)  { testUsagePanel(t, "dark") }
func TestUsagePanelPhone(t *testing.T) { testUsagePanel(t, "phone") }
func testUsagePanel(t *testing.T, theme string) {
	api := &usageAPI{API: newDemoAPI()}
	env := core.Environment{OS: core.OSMacOS, Locale: "zh-CN", Idiom: core.IdiomDesktop}
	size := nsgotest.Size(800, 700)
	if theme == "phone" {
		size = nsgotest.Size(320, 568)
		env.OS = core.OSAndroid
		env.Idiom = core.IdiomPhone
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = sidebarInteractionFixture(cx)
		s.api = api
		s.setAppearance(choose(theme == "dark", "dark", "light"))
		for _, id := range []string{"local", "remote"} {
			s.workspaces[id] = workspaceCache{providers: []Object{
				{"id": "zcode", "name": "ZCode", "state": "ready", "capabilities": Object{"usage": true}},
				{"id": "antigravity", "name": "Antigravity", "state": "ready", "capabilities": Object{"usage": true}},
				{"id": "codex-app", "name": "Codex", "state": "ready", "capabilities": Object{"usage": true}},
				{"id": "claude-code", "name": "Claude Code", "state": "ready", "capabilities": Object{"usage": true}},
			}}
		}
		return core.View{Style: fill.Merge(core.Style{Direction: core.Row, Background: palette(cx).background}), Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(320)}, Children: []core.Node{s.directory(cx)}}, spacer()}}
	}, size, nsgotest.WallTime(time.Now()), nsgotest.Environment(env))
	activateTestControl(app, "usage")
	app.WaitFor("id:usage-plan-codex-app", time.Second*3)
	app.WaitFor("id:usage-plan-claude-code", time.Second*3)
	app.WaitFor("text:82%", time.Second)
	if app.Exists("text:Plus") {
		t.Fatal("stale plan duplicated")
	}
	app.WaitUntil(time.Second, func() bool {
		return !app.Exists("id:usage-refreshing") && !app.Exists("id:usage-unavailable-antigravity")
	})
	if app.Exists("id:usage-refreshing") || app.Exists("id:usage-refresh") {
		t.Fatal("unexpected refresh control after loading")
	}
	app.WaitFor("text:Claude / GPT", time.Second)
	app.WaitFor("text:MCP · 每月", time.Second)
	app.WaitFor("text:99%", time.Second)
	app.WaitFor("text:96%", time.Second)
	app.WaitFor("text:79%", time.Second)
	if app.Find("id:usage-tier-codex-app").Text != "Pro" || app.Find("id:usage-tier-claude-code").Text != "Max 20x" || app.Exists("id:usage-tier-antigravity") {
		t.Fatal("headers should show only reported plan tiers")
	}
	tierText := app.Find("id:usage-tier-codex-app")
	tier := globalBounds(tierText.Parent)
	if tier.Size.Width <= tierText.Frame.Size.Width || tier.Size.Height <= tierText.Frame.Size.Height {
		t.Fatal("plan tag is missing padding", tier, tierText.Frame)
	}
	icon := globalBounds(app.Find("id:usage-info-codex-app"))
	if tier.Origin.X+tier.Size.Width > icon.Origin.X+icon.Size.Width/2 {
		t.Fatal("plan tier overlaps the information icon", tier, icon)
	}
	if app.Exists("text:95.9%") || app.Exists("text:78.7%") {
		t.Fatal("usage percentages must be rounded to whole numbers")
	}
	if api.reads.Load() != 1 {
		t.Fatal("duplicate quota request")
	}
	app.Advance(300 * time.Millisecond)
	if app.Exists("text:m•••@gmail.com") || app.Exists("id:usage-updated-antigravity") || app.Exists("id:usage-back") {
		t.Fatal("metadata should stay out of the quota list")
	}
	app.Screenshot("usage-" + theme)
	app.Press("id:usage-info-antigravity")
	app.WaitFor("id:usage-updated-antigravity", time.Second)
	app.Find("text:m•••@gmail.com")
	app.Screenshot("usage-info-" + theme)
	app.Press("id:usage-info-antigravity")
	app.WaitForGone("id:usage-updated-antigravity", time.Second)
	notice := func(revision int) {
		app.Post(func() {
			s.cx.Post(func() {
				for _, p := range s.workspaces["local"].providers {
					p["usageRevision"] = revision
				}
				s.changed()
			})
		})
	}
	reads := api.otherReads.Load()
	api.denied.Store(true)
	notice(1)
	app.Settle()
	if api.otherReads.Load() != reads || app.Exists("id:usage-refreshing") || app.Exists("id:usage-status-antigravity") {
		t.Fatal("provider revision started another read while Usage was open")
	}
	reopenUsage(app)
	app.WaitFor("id:usage-status-antigravity", time.Second)
	app.Find("id:usage-unavailable-antigravity")
	if !strings.Contains(app.Find("id:usage-status-antigravity").Props.Label, "访问受限") {
		t.Fatal("missing account recovery guidance")
	}
	app.Screenshot("usage-no-reading-" + theme)
	if app.Exists("id:usage-updated-antigravity") || app.Exists("text:访问受限，请检查账号后重新打开用量面板。") {
		t.Fatal("denied account still visible or warning was expanded by default")
	}
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:usage-refreshing") })
	api.denied.Store(false)
	app.Advance(400 * time.Millisecond)
	app.Settle()
	beforeOther := api.otherReads.Load()
	reopenUsage(app)
	app.WaitForGone("id:usage-status-antigravity", time.Second)
	app.WaitFor("text:Claude / GPT", time.Second)
	app.WaitForGone("id:usage-unavailable-antigravity", time.Second)
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:usage-refreshing") })
	if api.otherReads.Load() != beforeOther {
		t.Fatalf("reopening re-read cached providers within cooldown: before=%d after=%d", beforeOther, api.otherReads.Load())
	}
	if app.Exists("id:usage-status-antigravity") || app.Exists("id:usage-status-codex-app") || app.Exists("id:usage-status-zcode") || app.Exists("id:usage-status-claude-code") {
		t.Fatal("reopening displayed an unexpected cooldown status")
	}
	api.offline.Store(true)
	notice(2)
	reopenUsage(app)
	app.WaitFor("id:usage-status-codex-app", time.Second)
	if !app.Exists("text:82%") || app.Exists("text:部分套餐未能刷新") {
		t.Fatal("transport failure lost last snapshot or showed a duplicate warning")
	}
}

func TestUsageMultipleAccounts(t *testing.T) {
	const personal, work = "p•••@example.org", "w•••@example.net"
	now := time.Now()
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := sidebarInteractionFixture(cx)
		s.setAppearance("dark")
		for _, target := range []string{"local", "remote"} {
			s.workspaces[target] = workspaceCache{providers: []Object{
				{"id": "codex-app", "name": "Codex", "state": "ready", "capabilities": Object{"usage": true}},
			}}
		}
		s.observeUsage(usageRoute{"local", "codex-app"}, provider.Usage{
			AccountKey: "personal", Account: personal, ObservedAt: now.UnixMilli(),
			Windows: []provider.UsageWindow{{Minutes: 300, UsedPercent: 10}, {Minutes: 10080, UsedPercent: 5}},
		})
		s.observeUsage(usageRoute{"remote", "codex-app"}, provider.Usage{
			AccountKey: "work", Account: work, Issue: provider.UsageFailed, RetryAt: now.Add(time.Minute).UnixMilli(),
		})
		return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
	}, nsgotest.Size(800, 700), nsgotest.WallTime(now), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	activateTestControl(app, "usage")
	const info, warning = "id:usage-info-codex-app", "id:usage-status-codex-app"
	app.WaitFor(info, time.Second)
	app.WaitFor(warning, time.Second)
	app.Advance(300 * time.Millisecond)
	if len(app.Query("id:usage-plan-codex-app")) != 2 || app.Exists("text:"+personal) || app.Exists("text:"+work) {
		t.Fatal("two subscriptions should keep both emails out of their headers")
	}
	app.Screenshot("usage-multiple-accounts")
	if nsgotest.Target() == "" || nsgotest.Target() == "web" {
		app.Hover(info)
		app.Advance(500 * time.Millisecond)
		app.WaitFor("text:"+personal, time.Second)
		app.HoverOut()
		app.Advance(300 * time.Millisecond)
		app.WaitForGone("text:"+personal, time.Second)
	}
	app.Press(warning)
	app.WaitFor("text:"+work, time.Second)
	if app.Exists("text:" + personal) {
		t.Fatal("alert revealed the other subscription's email")
	}
	app.Press(warning)
	app.WaitForGone("text:"+work, time.Second)
}

func TestUsageWarningDesktop(t *testing.T) { testUsageWarning(t, false) }
func TestUsageWarningPhone(t *testing.T)   { testUsageWarning(t, true) }

func testUsageWarning(t *testing.T, phone bool) {
	api := &cachedPlanAPI{API: newDemoAPI(), result: make(chan provider.Usage, 1)}
	route := usageRoute{"local", "antigravity"}
	cached := quotaSample(54, time.Now().Add(time.Hour).Unix())
	cached.ObservedAt = time.Now().Add(-time.Hour).UnixMilli()
	cached.Windows[0].Name = "Gemini"
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = sidebarInteractionFixture(cx)
		s.api = api
		s.devices = s.devices[:1]
		s.workspaces["local"] = workspaceCache{providers: []Object{{"id": "antigravity", "name": "Antigravity", "state": "ready", "capabilities": Object{"usage": true}}}}
		s.setAppearance(choose(phone, "light", "dark"))
		s.observeUsage(route, cached)
		return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
	}, nsgotest.WallTime(time.Now()), nsgotest.Size(choose(phone, core.Points(320), 800), 600), nsgotest.Environment(core.Environment{OS: choose(phone, core.OSAndroid, core.OSMacOS), Idiom: choose(phone, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN"}))
	const warning, reason, info = "id:usage-status-antigravity", "当前版本或登录方式不支持查询额度", "id:usage-info-antigravity"
	activateTestControl(app, "usage")
	app.WaitFor("id:usage-refreshing", time.Second)
	stamp := app.Find(info).Props.Label
	api.result <- provider.Usage{Issue: provider.UsageUnsupported, AccountKey: choose(phone, "", cached.AccountKey)}
	app.WaitFor(warning, time.Second)
	app.Advance(350 * time.Millisecond)
	check := func() {
		t.Helper()
		app.Find("text:46%")
		if !strings.Contains(app.Find(warning).Props.Label, stamp) || app.Exists("text:"+reason) || app.Exists("id:usage-unavailable-antigravity") {
			t.Fatal("unsupported refresh lost cached reading or displayed the reason inline")
		}
	}
	check()
	app.Screenshot("usage-warning-" + choose(phone, "phone", "desktop"))
	// Background macOS test windows intentionally suppress hover previews.
	if !phone && nsgotest.Target() != "macos" {
		app.Hover(warning)
		app.Advance(500 * time.Millisecond)
		app.WaitFor("text:"+reason, time.Second)
		app.HoverOut()
		app.Advance(300 * time.Millisecond)
		app.WaitForGone("text:"+reason, time.Second)
	}
	app.Press(warning)
	app.WaitFor("id:usage-reason-antigravity", time.Second)
	app.Advance(300 * time.Millisecond)
	if app.Find("id:usage-reason-antigravity").Text != reason {
		t.Fatal("incorrect refresh warning")
	}
	app.Screenshot("usage-reason-" + choose(phone, "phone", "desktop"))
	app.Key("escape")
	app.WaitForGone("id:usage-reason-antigravity", time.Second)
	app.Press("id:usage-close")
	app.WaitForGone("id:usage-plan-antigravity", time.Second)
	app.Post(func() { s.cx.Post(s.loadUsageSnapshots) })
	app.Settle()
	if api.calls.Load() != 1 || usageForSchedule(s.usageSnapshots[route], "gemini").Known {
		t.Fatal("unsupported data triggered a background read or a quota decision")
	}
	activateTestControl(app, "usage")
	app.WaitFor("id:usage-refreshing", time.Second)
	app.Find("text:46%")
	api.result <- quotaSample(12, time.Now().Add(time.Hour).Unix())
	app.WaitFor("text:88%", time.Second)
	if app.Exists(warning) || app.Find(info).Props.Label == stamp {
		t.Fatal("successful refresh did not replace warning and timestamp")
	}
}

func TestUsagePanelLoadingLight(t *testing.T) { testUsagePanelLoading(t, "light") }
func TestUsagePanelLoadingDark(t *testing.T)  { testUsagePanelLoading(t, "dark") }

func testUsagePanelLoading(t *testing.T, theme string) {
	release := make(chan struct{})
	api := &usageAPI{
		API:  newDemoAPI(),
		hold: map[string]chan struct{}{"antigravity": release, "claude-code": release},
	}
	env := core.Environment{OS: core.OSMacOS, Locale: "zh-CN", Idiom: core.IdiomDesktop}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = sidebarInteractionFixture(cx)
		s.api = api
		s.setAppearance(theme)
		for _, id := range []string{"local", "remote"} {
			s.workspaces[id] = workspaceCache{providers: []Object{
				{"id": "zcode", "name": "ZCode", "state": "ready", "capabilities": Object{"usage": true}},
				{"id": "antigravity", "name": "Antigravity", "state": "ready", "capabilities": Object{"usage": true}},
				{"id": "codex-app", "name": "Codex", "state": "ready", "capabilities": Object{"usage": true}},
				{"id": "claude-code", "name": "Claude Code", "state": "ready", "capabilities": Object{"usage": true}},
			}}
		}
		return core.View{Style: fill.Merge(core.Style{Direction: core.Row, Background: palette(cx).background}), Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(320)}, Children: []core.Node{s.directory(cx)}}, spacer()}}
	}, nsgotest.WallTime(time.Now()), nsgotest.Size(800, 700), nsgotest.Environment(env))
	activateTestControl(app, "usage")
	// Fast Agents resolve immediately while slow Agents stay visible with skeletons.
	app.WaitFor("id:usage-plan-zcode", 3*time.Second)
	app.WaitFor("id:usage-plan-antigravity", 3*time.Second)
	app.WaitFor("id:usage-skeleton-antigravity", 3*time.Second)
	app.WaitFor("text:99%", 3*time.Second)
	if app.Exists("id:usage-skeleton-zcode") {
		t.Fatal("loaded Agent kept skeletons")
	}
	app.WaitFor("id:usage-refreshing", time.Second)
	if app.Exists("id:usage-refreshing-antigravity") || app.Exists("id:usage-refreshing-claude-code") {
		t.Fatal("Agent rows repeated the panel loading indicator")
	}
	if app.Exists("id:usage-refresh") || app.Find("id:usage-refreshing").Props.Label != "正在刷新额度" {
		t.Fatal("expected a labelled progress indicator without a refresh button")
	}
	app.Advance(240 * time.Millisecond)
	if nsgotest.Target() == "" && app.Find("id:usage-refreshing").Animated.Rotate == 0 {
		t.Fatal("progress ring wasn't rotating")
	}
	app.Screenshot("usage-loading-" + theme)
	if nsgotest.Target() == "" {
		env.ReduceMotion = true
		app.SetEnvironment(env)
		app.Advance(200 * time.Millisecond)
		if app.Find("id:usage-refreshing").Animated.Rotate != 0 || app.Find("id:usage-refreshing").Props.Label != "正在刷新额度" {
			t.Fatal("reduced motion should stop rotation and keep the busy state")
		}
	}
	close(release)
	app.WaitUntil(3*time.Second, func() bool {
		return !app.Exists("id:usage-skeleton-antigravity") && !app.Exists("id:usage-refreshing")
	})
	app.WaitFor("text:Claude / GPT", time.Second)
	if app.Exists("id:usage-refreshing") || app.Exists("id:usage-refresh") {
		t.Fatal("header refresh did not return to idle")
	}
}

type usageLookupAPI struct {
	API
	remote                  provider.Usage
	local                   provider.Usage
	localReads, remoteReads atomic.Int32
}

func (a *usageLookupAPI) Call(ctx context.Context, _ string, _ Object, target string, r Object) (any, error) {
	if !flag(r, "fresh") || str(r, "method") != "usage" {
		return nil, errors.New("unexpected request")
	}
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return nil, errors.New("usage UI added a redundant timeout")
	}
	u, reads := a.local, &a.localReads
	if target == "remote" {
		u, reads = a.remote, &a.remoteReads
	}
	if !flag(object(r["params"]), "identify") {
		reads.Add(1)
		u.NeedsRead = false
		u.Plan = "Plus"
	}
	return u, nil
}

func TestUsageDiscovery(t *testing.T) {
	cold := provider.Usage{AccountKey: "A", NeedsRead: true}
	unknown := provider.Usage{NeedsRead: true}
	for _, tc := range []struct {
		name                    string
		local, remote           provider.Usage
		localReads, remoteReads int32
		plans                   int
	}{
		{"one request", cold, cold, 1, 0, 1},
		{"different accounts", cold, provider.Usage{AccountKey: "B", NeedsRead: true}, 1, 1, 2},
		{"missing identity", unknown, unknown, 1, 1, 2},
		{"warm remote", cold, provider.Usage{AccountKey: "A", Plan: "Pro"}, 0, 0, 1},
		{"turn on remote", provider.Usage{AccountKey: "A", Plan: "Pro"}, provider.Usage{AccountKey: "A", Changed: true, NeedsRead: true}, 0, 1, 1},
		{"blocked remote", cold, provider.Usage{AccountKey: "A", Issue: provider.UsageDenied}, 0, 0, 1},
		{"limited remote", cold, provider.Usage{AccountKey: "A", Issue: provider.UsageLimited}, 0, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &usageLookupAPI{local: tc.local, remote: tc.remote}
			sources := []usageSource{{target: "remote", id: "codex-app"}, {target: "local", id: "codex-app"}}
			v := usageView{entries: make([]usageEntry, len(sources))}
			readUsage(t.Context(), api, []usageEntry{{usageSource: sources[0], loading: true}, {usageSource: sources[1], loading: true}}, false, func(i int, u provider.Usage, ok bool) {
				v.entries[i] = usageEntry{usageSource: sources[i], Usage: u, failed: !ok}
			})
			plans, failed := v.displayPlans()
			if failed || v.entries[0].failed || v.entries[1].failed || len(plans) != tc.plans || api.localReads.Load() != tc.localReads || api.remoteReads.Load() != tc.remoteReads {
				t.Fatalf("local %d remote %d plans %d", api.localReads.Load(), api.remoteReads.Load(), len(plans))
			}
		})
	}
}

func TestUsageAgentOrderAcrossDevices(t *testing.T) {
	v := usageView{entries: []usageEntry{
		{usageSource: usageSource{target: "local", id: "antigravity"}, loading: true},
		{usageSource: usageSource{target: "local", id: "zcode"}, loading: true},
		{usageSource: usageSource{target: "remote", id: "codex-app"}, loading: true},
		{usageSource: usageSource{target: "remote", id: "claude-code"}, loading: true},
	}}
	checkOrder := func() {
		t.Helper()
		plans, _ := v.displayPlans()
		want := []string{"codex-app", "claude-code", "antigravity", "zcode"}
		if len(plans) != len(want) {
			t.Fatal("missing Agent", plans)
		}
		for i, id := range want {
			if plans[i].id != id {
				t.Fatalf("position %d: got %s, want %s", i, plans[i].id, id)
			}
		}
	}
	checkOrder()
	for _, i := range []int{1, 0, 3, 2} {
		v.entries[i].loading = false
		v.entries[i].Usage = provider.Usage{AccountKey: "account", Plan: "Pro"}
		checkOrder()
	}
	v.entries[2].loading = true
	checkOrder()
}

func TestUsageKeepsPositionWhenRemoteHasNewerQuota(t *testing.T) {
	v := usageView{entries: []usageEntry{
		{Usage: provider.Usage{AccountKey: "first"}},
		{Usage: provider.Usage{AccountKey: "other", Plan: "Plus"}},
		{Usage: provider.Usage{AccountKey: "first", Plan: "Pro", ObservedAt: 2}},
	}}
	plans, _ := v.displayPlans()
	if len(plans) != 2 || plans[0].Plan != "Pro" || plans[1].Plan != "Plus" {
		t.Fatal("device choice reordered subscriptions")
	}
}

func TestUsageCodexSubscriptionVisibility(t *testing.T) {
	local := usageEntry{usageSource: usageSource{target: "local", id: "codex-app"},
		Usage: provider.Usage{AccountKey: "personal", Account: "p•••@example.com", Plan: "Plus", Windows: []provider.UsageWindow{{Minutes: 300, UsedPercent: 9}}}}
	remote := usageSource{target: "remote", id: "codex-app"}
	for _, tc := range []struct {
		name            string
		u               provider.Usage
		alone, together int
	}{
		{"API key", provider.Usage{}, 1, 1},
		{"anonymous error", provider.Usage{Issue: provider.UsageFailed}, 1, 1},
		{"unknown login", provider.Usage{Issue: provider.UsageUnsupported}, 1, 1},
		{"second account temporarily unavailable", provider.Usage{AccountKey: "work", Issue: provider.UsageFailed}, 1, 2},
		{"second plan", provider.Usage{AccountKey: "work", Plan: "Pro"}, 1, 2},
		{"unidentified reading", provider.Usage{Windows: []provider.UsageWindow{{Minutes: 300, UsedPercent: 70}}}, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := usageEntry{usageSource: remote, Usage: tc.u}
			plans, partial := (usageView{entries: []usageEntry{other}}).displayPlans()
			if partial || len(plans) != tc.alone || tc.alone == 1 && plans[0].Issue != tc.u.Issue {
				t.Fatal("incorrect single-device result", plans)
			}
			for _, entries := range [][]usageEntry{{local, other}, {other, local}} {
				plans, partial = (usageView{entries: entries}).displayPlans()
				if partial || len(plans) != tc.together || tc.together == 1 && (plans[0].AccountKey != "personal" || plans[0].Issue != "") {
					t.Fatal("incorrect multi-device result", plans)
				}
			}
		})
	}
}

func TestUsageDisplayPlansCollapsesMultiDevicePlaceholderAndRefresh(t *testing.T) {
	v := usageView{
		pending: 3,
		entries: []usageEntry{
			{usageSource: usageSource{target: "local", id: "codex-app", name: "Codex"}, loading: false, Usage: provider.Usage{AccountKey: "a", Plan: "Pro", Windows: []provider.UsageWindow{{Minutes: 300, UsedPercent: 20}}}},
			{usageSource: usageSource{target: "local", id: "antigravity", name: "Antigravity"}, loading: true},
			{usageSource: usageSource{target: "remote", id: "antigravity", name: "Antigravity"}, loading: true},
		},
	}
	items, failed := v.displayPlans()
	if failed || len(items) != 2 || items[0].id != "codex-app" || items[0].loading || items[1].id != "antigravity" || !items[1].loading {
		t.Fatalf("unexpected display items while loading: %+v failed=%t", items, failed)
	}
	// Refresh keeps populated meters visible.
	v.entries[0].loading = true
	items, _ = v.displayPlans()
	if len(items) != 2 || !items[0].loading || len(items[0].Windows) != 1 || items[0].Plan != "Pro" || !items[1].loading {
		t.Fatalf("reopening lost cached data: %+v", items)
	}
	for i := range v.entries {
		v.entries[i].loading = false
		v.entries[i].failed = true
	}
	items, failed = v.displayPlans()
	if failed || len(items) != 2 || !items[1].failed || items[1].loading || items[1].id != "antigravity" {
		t.Fatal("unreachable devices should leave one inline warning per Agent", items)
	}
	v.entries[2].Usage = v.entries[0].Usage
	v.entries[2].failed = false
	items, failed = v.displayPlans()
	if !failed || len(items) != 2 || items[1].failed || len(items[1].Windows) != 1 {
		t.Fatal("unidentified failure should be separate from a healthy account", items)
	}
}

func TestUsageEmptySourcesShareOneStableSlotPerAgent(t *testing.T) {
	for _, id := range []string{"codex-app", "zcode", "claude-code"} {
		v := usageView{entries: []usageEntry{
			{usageSource: usageSource{id: id, target: "local"}, loading: true},
			{usageSource: usageSource{id: id, target: "remote"}, loading: true},
		}}
		check := func(loading bool, issue string) {
			t.Helper()
			plans, partial := v.displayPlans()
			if partial || len(plans) != 1 || plans[0].identity() != (usageIdentity{agent: id}) ||
				plans[0].loading != loading || plans[0].Issue != issue {
				t.Fatalf("unexpected %s placeholder: %+v", id, plans)
			}
		}
		check(true, "")
		v.entries[0].loading = false
		check(true, "")
		v.entries[1].loading = false
		check(false, "")
		v.entries[1].Issue = provider.UsageUnsupported
		check(false, provider.UsageUnsupported)
		v.entries[0].Usage = provider.Usage{Plan: "Pro"}
		if plans, partial := v.displayPlans(); partial || len(plans) != 1 || plans[0].Plan != "Pro" || plans[0].Issue != "" {
			t.Fatalf("unavailable source displaced %s plan: %+v", id, plans)
		}
	}
}

type cachedPlanAPI struct {
	API
	calls  atomic.Int32
	result chan provider.Usage
}

func (a *cachedPlanAPI) Call(ctx context.Context, method string, params Object, target string, r Object) (any, error) {
	if str(r, "method") != "usage" {
		return a.API.Call(ctx, method, params, target, r)
	}
	a.calls.Add(1)
	select {
	case u := <-a.result:
		return u, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func checkUsagePlaceholderAlignment(t *testing.T, app *nsgotest.App, icon string) {
	t.Helper()
	header := globalBounds(app.Find(icon))
	center := header.Origin.X + header.Size.Width/2
	for _, dash := range app.Query("text:-") {
		b := globalBounds(dash)
		if offset := b.Origin.X + b.Size.Width/2 - center; offset < -0.5 || offset > 0.5 {
			t.Fatalf("placeholder offset from header icon: %v", offset)
		}
	}
}

func TestUsageMissingReading(t *testing.T) {
	api := &cachedPlanAPI{API: newDemoAPI(), result: make(chan provider.Usage, 1)}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := sidebarInteractionFixture(cx)
		s.api = api
		s.devices = s.devices[:1]
		s.workspaces["local"] = workspaceCache{providers: []Object{
			{"id": "codex-app", "name": "Codex", "state": "ready", "capabilities": Object{"usage": true}},
		}}
		s.setAppearance("dark")
		return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
	}, nsgotest.Size(800, 700), nsgotest.WallTime(time.Now()), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	const unavailable, alert = "id:usage-unavailable-codex-app", "id:usage-status-codex-app"
	activateTestControl(app, "usage")
	for _, tc := range []struct {
		issue, text string
	}{
		{provider.UsageUnsupported, "当前版本或登录方式不支持查询额度"},
		{provider.UsageFailed, "暂时无法获取额度，请重新打开用量面板。"},
		{provider.UsageLimited, "请求过于频繁，请稍后再试。"},
		{"", "暂未提供额度数据"},
	} {
		app.WaitFor("id:usage-refreshing", time.Second)
		app.Find("id:usage-skeleton-codex-app")
		height := app.Find("id:usage-plan-codex-app").Frame.Size.Height
		u := provider.Usage{Issue: tc.issue}
		if tc.issue == "" {
			u.AccountKey = "personal"
		}
		api.result <- u
		app.WaitForGone("id:usage-refreshing", time.Second)
		app.Find(unavailable)
		if got := app.Find("id:usage-plan-codex-app").Frame.Size.Height; got != height {
			t.Fatalf("card height changed from %v to %v after loading", height, got)
		}
		if len(app.Query("text:-")) != 2 || app.Exists("text:暂无数据") || app.Exists("id:usage-skeleton-codex-app") || app.Exists("text:5 小时") || app.Exists("text:每周") || app.Exists("text:0%") || app.Exists("text:100%") {
			t.Fatal("expected two empty values without unreported limits")
		}
		info := choose(tc.issue == "", "id:usage-info-codex-app", alert)
		checkUsagePlaceholderAlignment(t, app, info)
		if app.Find(info).Props.Label != tc.text || app.Exists("text:"+tc.text) {
			t.Fatal("missing reading details should be available from the header icon", tc.issue)
		}
		if tc.issue == provider.UsageUnsupported {
			app.Advance(300 * time.Millisecond)
			app.Screenshot("usage-missing-codex")
		}
		reopenUsage(app)
	}
	app.WaitFor("id:usage-refreshing", time.Second)
	height := app.Find("id:usage-plans").Frame.Size.Height
	api.result <- provider.Usage{}
	app.WaitForGone("id:usage-refreshing", time.Second)
	app.Find(unavailable)
	app.Find("id:usage-info-codex-app")
	if app.Find("id:usage-plans").Frame.Size.Height != height || len(app.Query("text:-")) != 2 || app.Exists(alert) || app.Exists("text:暂无可查看的套餐用量") {
		t.Fatal("API-only Codex should keep a single neutral card at its loading height")
	}
	reopenUsage(app)
	app.WaitFor("id:usage-refreshing", time.Second)
	api.result <- quotaSample(12, time.Now().Add(time.Hour).Unix())
	app.WaitFor("text:88%", time.Second)
	if app.Exists(unavailable) || app.Exists("id:usage-skeleton-codex-app") || app.Exists(alert) || app.Exists("id:usage-refreshing") {
		t.Fatal("successful refresh did not restore normal quota display")
	}
}

func TestUsageRetryTimePhone(t *testing.T) {
	api := &cachedPlanAPI{API: newDemoAPI(), result: make(chan provider.Usage, 1)}
	now := time.Now()
	retry := now.Add(5 * time.Minute).UTC()
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := sidebarInteractionFixture(cx)
		s.api, s.timezone = api, time.UTC
		s.devices = s.devices[:1]
		s.workspaces["local"] = workspaceCache{providers: []Object{
			{"id": "codex-app", "name": "Codex", "state": "ready", "capabilities": Object{"usage": true}},
		}}
		s.setAppearance("light")
		return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
	}, nsgotest.Size(320, 568), nsgotest.WallTime(now), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US"}))
	activateTestControl(app, "usage")
	app.WaitFor("id:usage-skeleton-codex-app", time.Second)
	height := app.Find("id:usage-plan-codex-app").Frame.Size.Height
	api.result <- provider.Usage{Issue: provider.UsageFailed, RetryAt: retry.UnixMilli()}
	app.WaitFor("id:usage-status-codex-app", time.Second)
	app.Find("id:usage-unavailable-codex-app")
	app.Find("text:Limit")
	app.Find("text:Reset time")
	if app.Find("id:usage-plan-codex-app").Frame.Size.Height != height || len(app.Query("text:-")) != 2 || app.Exists("text:No data") {
		t.Fatal("phone card should retain the loading height and show two empty values")
	}
	checkUsagePlaceholderAlignment(t, app, "id:usage-status-codex-app")
	text := app.Find("id:usage-status-codex-app").Props.Label
	if !strings.Contains(text, retry.Format("01/02 15:04:05")) {
		t.Fatal("missing retry time", text)
	}
	app.Advance(300 * time.Millisecond)
	app.Screenshot("usage-retry-phone")
	app.Press("id:usage-status-codex-app")
	app.WaitFor("id:usage-reason-codex-app", time.Second)
	if app.Find("id:usage-reason-codex-app").Text != text {
		t.Fatal("tap did not reveal the retry time")
	}
	app.Screenshot("usage-retry-details-phone")
	app.Press("id:usage-status-codex-app")
	app.WaitForGone("id:usage-reason-codex-app", time.Second)
	reopenUsage(app)
	app.Settle()
	if api.calls.Load() != 1 || app.Exists("id:usage-refreshing") || !app.Exists("id:usage-unavailable-codex-app") {
		t.Fatal("reopening ignored retry time")
	}
}

func TestUsageOfflineSnapshot(t *testing.T) {
	api := &cachedPlanAPI{API: newDemoAPI(), result: make(chan provider.Usage, 1)}
	now := time.Now()
	cached := quotaSample(10, now.Add(time.Hour).Unix())
	cached.Plan, cached.Account = "Plus", "p•••@example.org"
	cached.ObservedAt = now.Add(-2 * provider.UsageTTL).UnixMilli()
	cached.Windows = append(cached.Windows, provider.UsageWindow{Minutes: 10080, UsedPercent: 5, ResetsAt: now.Add(6 * 24 * time.Hour).Unix()})
	route := usageRoute{"remote", "codex-app"}
	codex := workspaceCache{providers: []Object{{"id": "codex-app", "state": "ready", "name": "Codex", "capabilities": Object{"usage": true}}}}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		prior := sidebarInteractionFixture(cx)
		prior.observeUsage(route, cached)
		prior.observeUsage(usageRoute{"local", "codex-app"}, provider.Usage{Issue: provider.UsageFailed, RetryAt: now.Add(time.Hour).UnixMilli()})
		s = sidebarInteractionFixture(cx)
		s.api = api
		s.setAppearance("dark")
		s.devices[1]["connected"] = false
		s.workspaces["local"] = codex
		delete(s.workspaces, "remote")
		return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
	}, nsgotest.WallTime(now), nsgotest.Size(800, 700), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	activateTestControl(app, "usage")
	app.WaitFor("text:90%", time.Second)
	app.Find("text:95%")
	app.Find("text:Plus")
	const warning = "id:usage-status-codex-app"
	if len(app.Query("id:usage-plan-codex-app")) != 1 || app.Exists("id:usage-skeleton-codex-app") ||
		!strings.Contains(app.Find(warning).Props.Label, "显示上次记录") {
		t.Fatal("offline snapshot was missing, duplicated or presented as live")
	}
	app.Advance(300 * time.Millisecond)
	app.Screenshot("usage-offline-cached")
	reopenUsage(app)
	app.Settle()
	if api.calls.Load() != 0 || !app.Exists("text:90%") {
		t.Fatal("refresh queried an offline device or discarded its reading")
	}
	app.Post(func() {
		s.cx.Post(func() {
			s.devices[1]["connected"] = true
			s.workspaces["remote"] = codex
			s.changed()
		})
	})
	app.Settle()
	if api.calls.Load() != 0 || app.Exists("id:usage-refreshing") || !app.Exists("text:90%") {
		t.Fatal("reconnection changed the open panel")
	}
	reopenUsage(app)
	app.WaitFor("id:usage-refreshing", time.Second)
	app.Find("text:90%")
	api.result <- quotaSample(12, now.Add(time.Hour).Unix())
	app.WaitFor("text:88%", time.Second)
	if app.Exists(warning) || app.Exists("text:90%") || api.calls.Load() != 1 {
		t.Fatal("reconnection failed to replace the cached reading")
	}
	app.Post(func() {
		s.cx.Post(func() {
			s.devices = s.devices[:1]
			s.changed()
		})
	})
	app.WaitForGone("text:88%", time.Second)
}

func TestUsagePersistentRefresh(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			api := &cachedPlanAPI{API: newDemoAPI(), result: make(chan provider.Usage, 1)}
			route := usageRoute{"local", "codex-app"}
			cached := quotaSample(54, time.Now().Add(time.Hour).Unix())
			cached.Plan, cached.Account = "Plus", "l•••@gmail.com"
			cached.ObservedAt = time.Now().Add(-provider.UsageTTL - time.Minute).UnixMilli()
			var s *State
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				prior := sidebarInteractionFixture(cx)
				prior.observeUsage(route, cached)
				s = sidebarInteractionFixture(cx)
				s.devices = s.devices[:1]
				s.workspaces["local"] = workspaceCache{providers: []Object{{"id": "codex-app", "state": "ready", "name": "Codex", "capabilities": Object{"usage": true}}}}
				s.api = api
				s.setAppearance(theme)
				return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
			}, nsgotest.WallTime(time.Now()), nsgotest.Size(320, 640), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: choose(theme == "dark", "zh-CN", "en-US")}))
			activateTestControl(app, "usage")
			app.WaitFor("id:usage-refreshing", time.Second)
			initial := app.Find("id:usage-info-codex-app").Props.Label
			if !strings.Contains(initial, "Plus") {
				t.Fatal("missing plan details", initial)
			}
			if app.Exists("id:usage-skeleton-codex-app") || !app.Exists("text:46%") {
				t.Fatal("warm cache discarded meters")
			}
			app.Advance(300 * time.Millisecond)
			app.Screenshot("usage-refreshing-" + theme)
			limited := provider.Usage{Issue: provider.UsageLimited, RetryAt: time.Now().Add(5 * time.Minute).UnixMilli()}
			api.result <- limited
			app.WaitFor("id:usage-status-codex-app", time.Second)
			if !strings.Contains(app.Find("id:usage-status-codex-app").Props.Label, initial) || app.Exists("id:usage-refreshing") {
				t.Fatal("failed query advanced last updated time")
			}
			if !strings.Contains(app.Find("id:usage-status-codex-app").Props.Label, "Plus") {
				t.Fatal("missing cached plan details")
			}
			app.Screenshot("usage-limited-" + theme)
			reopenUsage(app)
			app.Settle()
			if api.calls.Load() != 1 || app.Exists("id:usage-unavailable-codex-app") {
				t.Fatal("refresh bypassed backoff")
			}
			app.Press("id:usage-close")
			app.WaitForGone("id:usage-plan-codex-app", time.Second)
			app.Post(func() {
				s.cx.Post(func() {
					newest := cached
					newest.ObservedAt = time.Now().UnixMilli()
					s.observeUsage(route, newest)
					s.loadUsageSnapshots()
				})
			})
			app.Settle()
			activateTestControl(app, "usage")
			app.WaitFor("id:usage-info-codex-app", time.Second)
			if app.Exists("id:usage-refreshing") || app.Exists("id:usage-status-codex-app") || api.calls.Load() != 1 {
				t.Fatal("fresh cache requested again")
			}
			reopenUsage(app)
			app.Settle()
			if app.Exists("id:usage-refreshing") || app.Exists("id:usage-status-codex-app") || api.calls.Load() != 1 {
				t.Fatal("reopening disturbed cache within 30-second cooldown")
			}
			app.Press("id:usage-close")
			app.WaitForGone("id:usage-plan-codex-app", time.Second)
			app.Post(func() {
				s.cx.Post(func() {
					warm := cached
					warm.ObservedAt = time.Now().Add(-time.Minute).UnixMilli()
					s.forgetUsage("local", "codex-app")
					s.observeUsage(route, warm)
					s.loadUsageSnapshots()
				})
			})
			app.Settle()
			activateTestControl(app, "usage")
			app.WaitFor("id:usage-info-codex-app", time.Second)
			app.WaitFor("id:usage-refreshing", time.Second)
			if app.Exists("id:usage-skeleton-codex-app") || !app.Exists("text:46%") {
				t.Fatal("reopening discarded meters")
			}
			api.result <- provider.Usage{Issue: provider.UsageDenied, AccountKey: cached.AccountKey}
			app.WaitFor("id:usage-status-codex-app", time.Second)
			app.Find("id:usage-unavailable-codex-app")
			if strings.Contains(app.Find("id:usage-status-codex-app").Props.Label, "Plus") || app.Exists("id:usage-info-codex-app") || app.Exists("text:46%") {
				t.Fatal("rejected account retained old data")
			}
		})
	}
}

func TestUsageSnapshotIdentityAndRemoval(t *testing.T) {
	route := usageRoute{"https://example.org|host/a", "codex-app"}
	app, s := conversationFixture(t, newDemoAPI(), 390, Object{}, true)
	app.Post(func() {
		u := quotaSample(100, time.Now().Add(time.Hour).Unix())
		u.ObservedAt = time.Now().Add(-48 * time.Hour).UnixMilli()
		s.observeUsage(route, u)
		s.loadUsageSnapshots()
		if s.usageSnapshots[route].ObservedAt != u.ObservedAt {
			t.Error("expired snapshot removed")
		}
		s.observeUsage(route, provider.Usage{AccountKey: "different", Issue: provider.UsageLimited})
		if len(s.usageSnapshots[route].Windows) != 0 {
			t.Error("account retained another user's meters")
		}
		s.forgetUsage(route.target, "")
		s.loadUsageSnapshots()
		if _, ok := s.usageSnapshots[route]; ok {
			t.Error("removed device restored")
		}
	})
	app.Settle()
}

func TestUsageResetCountdown(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := sidebarInteractionFixture(cx)
		s.setAppearance("dark")
		s.devices = s.devices[:1]
		s.workspaces["local"] = workspaceCache{providers: []Object{
			{"id": "antigravity", "name": "Antigravity", "state": "ready", "capabilities": Object{"usage": true}},
		}}
		s.observeUsage(usageRoute{"local", "antigravity"}, provider.Usage{
			AccountKey: "google", Account: "a•••@example.com", ObservedAt: now.UnixMilli(),
			Windows: []provider.UsageWindow{
				{Name: "Gemini Models", Minutes: 7 * 24 * 60, UsedPercent: 1, ResetsAt: now.Add(101 * time.Hour).Unix()},
				{Name: "Gemini Models", Minutes: 300, UsedPercent: 2, ResetsAt: now.Add(285 * time.Minute).Unix()},
				{Name: "Claude / GPT", Minutes: 300, UsedPercent: 100, ResetsAt: now.Add(time.Minute).Unix()},
			},
		})
		return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
	}, nsgotest.Size(720, 640), nsgotest.WallTime(now), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en-US"}))
	app.Press("id:usage")
	app.WaitFor("text:Gemini Models", 2*time.Second)
	app.Find("text:4d 5h")
	app.Find("text:4h 45m")
	app.Find("text:1m")
	app.Advance(300 * time.Millisecond)
	weekly := globalBounds(app.Find("text:Weekly"))
	reset := globalBounds(app.Find("text:4d 5h"))
	left := globalBounds(app.Find("text:99%"))
	if reset.Origin.Y != weekly.Origin.Y || left.Origin.Y != weekly.Origin.Y || reset.Origin.X < weekly.Origin.X+weekly.Size.Width || left.Origin.X < reset.Origin.X+reset.Size.Width {
		t.Fatal("usage labels and remaining quota overlap", weekly, reset, left)
	}
	app.Screenshot("usage-countdown-en")
	if nsgotest.Target() == "" {
		app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en-US", Lifecycle: core.LifecycleActive})
		app.Hover("text:4d 5h")
		app.Advance(time.Second)
		app.WaitFor("text:Reset time "+platformLocalTime(now.Add(101*time.Hour)).Format("2006/01/02 15:04:05"), time.Second)
	}
	app.Advance(time.Minute)
	app.WaitFor("text:4h 44m", time.Second)
	app.Find("text:Reset due")
	app.Find("text:0%")
}

func TestUsageResetTimePhoneLight(t *testing.T) { testUsageResetTimePhone(t, "light") }
func TestUsageResetTimePhoneDark(t *testing.T)  { testUsageResetTimePhone(t, "dark") }

func testUsageResetTimePhone(t *testing.T, theme string) {
	zh := theme == "light"
	now := time.Date(2026, 12, 31, 15, 30, 12, 0, time.UTC)
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := sidebarInteractionFixture(cx)
		s.setAppearance(theme)
		s.timezone = controllerTimezone("Asia/Shanghai", 8*3600)
		s.devices = s.devices[:1]
		s.workspaces["local"] = workspaceCache{providers: []Object{
			{"id": "codex-app", "name": "Codex", "state": "ready", "capabilities": Object{"usage": true}},
		}}
		u := quotaSample(12, now.Add(90*time.Minute).Unix())
		u.Plan = "Plus"
		u.Windows = append(u.Windows, provider.UsageWindow{Minutes: 10080, UsedPercent: 20, ResetsAt: now.Add(48 * time.Hour).Unix()})
		s.observeUsage(usageRoute{"local", "codex-app"}, u)
		return core.View{Style: fill.Merge(core.Style{Background: palette(cx).background}), Children: []core.Node{s.directory(cx)}}
	}, nsgotest.Size(320, 568), nsgotest.WallTime(now), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: choose(zh, "zh-CN", "en-US")}))
	activateTestControl(app, "usage")
	timer := choose(zh, "text:1小时30分", "text:1h 30m")
	prefix := choose(zh, "text:重置时间 ", "text:Reset time ")
	first := prefix + "2027/01/01 01:00:12"
	app.WaitFor(timer, time.Second)
	app.Press(timer)
	app.WaitFor(first, time.Second)
	app.Screenshot("usage-reset-phone-" + theme)
	app.Press(timer)
	app.WaitForGone(first, time.Second)
	app.Press("text:80%")
	app.WaitFor(prefix+"2027/01/02 23:30:12", time.Second)
}
