package hubui

import (
	"context"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/tokens"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type tokenAPI struct {
	API
	denied bool
}

func (a *tokenAPI) Call(ctx context.Context, method string, params Object, target string, r Object) (any, error) {
	if str(r, "method") != tokens.Method {
		return a.API.Call(ctx, method, params, target, r)
	}
	if a.denied {
		return tokens.Page{Denied: true}, nil
	}
	q := r["params"].(tokens.Query)
	p := tokens.Page{Epoch: target, After: 1}
	agent, id, model := "codex-app", "build", "GPT-5.4"
	if target != "local" {
		agent, id, model = "claude-code", "review", "Claude Sonnet 4.6"
	}
	for i := 0; i < 200; i++ {
		if i > 1 && i%6 == 1 {
			continue
		}
		row := tokens.Row{Key: tokens.Key{Day: q.First + int64(363-i)*86400, Agent: agent, Session: tokens.ID(id), Model: model}, Counts: tokens.Counts{Input: int64((i*7)%17+2) * 20000, Read: 24000, Output: 31000}}
		if i == 1 && target != "local" {
			row.Counts = tokens.Counts{Input: 300, Read: 150, Output: 50}
		}
		p.Rows = append(p.Rows, row)
	}
	return p, nil
}
func TestTokenPercent(t *testing.T) {
	for _, tc := range []struct {
		part, total int64
		want        string
	}{
		{1_150_000, 537_695_632, "0.2%"},
		{536_545_632, 537_695_632, "99.8%"},
		{1, 25_000, "0.004%"},
		{24_999, 25_000, "99.996%"},
		{1, 2, "50%"},
	} {
		if got := tokenPercent(tc.part, tc.total); got != tc.want {
			t.Errorf("%d/%d: got %s, want %s", tc.part, tc.total, got, tc.want)
		}
	}
}
func TestTokenHitRate(t *testing.T) {
	for _, tt := range []struct {
		counts tokens.Counts
		want   string
	}{
		{tokens.Counts{}, "—"},
		{tokens.Counts{Output: 42}, "—"},
		{tokens.Counts{Input: 1, Write: 4}, "0%"},
		{tokens.Counts{Read: 5, Output: 6}, "100%"},
		{tokens.Counts{Input: 3, Read: 3, Write: 2, Output: 90}, "37.5%"},
		{tokens.Counts{Input: 1, Read: 2}, "66.7%"},
	} {
		if got := tokenHitRate(tt.counts); got != tt.want {
			t.Errorf("%+v: got %s, want %s", tt.counts, got, tt.want)
		}
	}
	var combined tokens.Counts
	combined.Add(tokens.Counts{Input: 1})
	combined.Add(tokens.Counts{Read: 99})
	if got := tokenHitRate(combined); got != "99%" {
		t.Fatalf("weighted rate was %s", got)
	}
}

func TestTokenSnapshot(t *testing.T) {
	q := tokens.Calendar(time.Now())
	api := &tokenAPI{}
	snap, err := readTokens(t.Context(), api, "mac", q, tokenSnapshot{})
	if err != nil || len(snap.Rows) == 0 {
		t.Fatal(err)
	}
	second, err := readTokens(t.Context(), api, "mac", q, snap)
	if err != nil || len(snap.Rows) != len(second.Rows) {
		t.Fatal("duplicate", err)
	}
	api.denied = true
	denied, err := readTokens(t.Context(), api, "mac", q, snap)
	if err != nil || !denied.Denied || len(denied.Rows) > 0 {
		t.Fatal("access retained")
	}
}
func TestTokenIssuesBySource(t *testing.T) {
	m := locales.Current()
	row := tokens.Row{Key: tokens.Key{Agent: "codex-app", Session: tokens.ID("fixture")}, Counts: tokens.Counts{Input: 10}}
	data := &tokenData{
		sources: []tokenSource{
			{id: "good", online: true, supported: true},
			{id: "update", online: true},
			{id: "denied", online: true, supported: true},
			{id: "cached", online: true, supported: true},
			{id: "failed", online: true, supported: true},
			{id: "partial", online: true, supported: true},
		},
		reports: map[string]tokenSnapshot{
			"good":    {Epoch: "one", Rows: []tokens.Row{row}},
			"update":  {Epoch: "old", Rows: []tokens.Row{row}},
			"denied":  {Denied: true},
			"cached":  {Epoch: "two", Rows: []tokens.Row{row}, failed: true},
			"failed":  {failed: true},
			"partial": {Epoch: "three", Rows: []tokens.Row{row}, Partial: true},
		},
	}
	s := &State{}
	filter := tokenFilter{day: -1, period: 30}
	view := s.tokenOverview(data, filter, m)
	want := map[string]string{"update": m.TokenUpdate(), "denied": m.TokenDenied(), "cached": m.TokenSyncCached(), "failed": m.TokenSyncFailed(), "partial": m.TokenPartial()}
	if view.counts.Total() != 30 || len(view.issues) != len(want) {
		t.Fatalf("unexpected total or number of issues: %d, %d", view.counts.Total(), len(view.issues))
	}
	for _, issue := range view.issues {
		if issue.reason != want[issue.source.id] {
			t.Fatalf("unexpected reason for %s", issue.source.id)
		}
		delete(want, issue.source.id)
	}
	filter.target = "good"
	if local := s.tokenOverview(data, filter, m); len(local.issues) != 0 || local.counts.Total() != 10 {
		t.Fatal("other devices affected a single source")
	}
}

func TestTokenPanel(t *testing.T) {
	for _, mode := range []string{"light", "dark", "phone"} {
		t.Run(mode, func(t *testing.T) {
			env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}
			size := nsgotest.Size(960, 840)
			if mode == "phone" {
				env.Idiom = core.IdiomPhone
				env.OS = core.OSAndroid
				size = nsgotest.Size(340, 730)
			}
			if mode == "dark" {
				env.Locale = "en"
			}
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s := sidebarInteractionFixture(cx)
				s.devices[0]["tokenUsage"] = true
				s.devices[1]["tokenUsage"] = true
				s.devices[1]["platform"] = "linux"
				s.devices = append(s.devices, Object{"id": "old", "name": "Windows Studio", "platform": "windows", "connected": true, "tokenUsage": false})
				s.api = &tokenAPI{API: &usageAPI{API: newDemoAPI()}}
				s.setAppearance(choose(mode == "dark", "dark", "light"))
				if mode == "dark" {
					s.setAccent("blue")
				}
				return core.View{Style: fill.Merge(core.Style{Direction: core.Row, Background: palette(cx).background}), Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(320)}, Children: []core.Node{s.directory(cx)}}, spacer()}}
			}, size, nsgotest.WallTime(time.Now()), nsgotest.Environment(env))
			activateTestControl(app, "usage")
			app.WaitFor("id:token-stats-open >> text:"+choose(mode == "dark", "Today 190K", "今日 190K"), 2*time.Second)
			app.Screenshot("token-preview-" + mode)
			activateTestControl(app, "token-stats-open")
			app.WaitFor("id:tokens-grid", 3*time.Second)
			app.WaitFor("id:tokens-row-1", 3*time.Second)
			today := choose(mode == "dark", "Today · Details", "今日明细")
			app.WaitFor("text:"+today, time.Second)
			app.WaitFor("text:"+choose(mode == "dark", "190,000 tokens", "190,000 Tokens"), time.Second)
			app.WaitFor("id:tokens-hit-rate >> text:37.5%", time.Second)
			breakdown := func() core.Bounds { return globalBounds(app.Find("id:tokens-breakdown")) }
			two := breakdown()
			app.Screenshot("token-stats-" + mode)
			activateTestControl(app, "tokens-issues")
			app.WaitFor("text:Windows Studio", time.Second)
			app.Screenshot("token-stats-info-" + mode)
			activateTestControl(app, "tokens-issues")
			activateTestControl(app, "tokens-range-7")
			app.WaitFor("text:"+choose(mode == "dark", "Last 7 days · Details", "近 7 天明细"), time.Second)
			if app.Exists("id:tokens-hit-rate >> text:37.5%") {
				t.Fatal("cache hit rate did not update with period")
			}
			activateTestControl(app, "tokens-range-30")
			app.WaitFor("text:"+choose(mode == "dark", "Last 30 days · Details", "近 30 天明细"), time.Second)
			activateTestControl(app, "tokens-range-1")
			app.WaitFor("text:"+choose(mode == "dark", "190,000 tokens", "190,000 Tokens"), time.Second)
			activateTestControl(app, "tokens-day-0")
			app.WaitFor("id:tokens-row-0 >> text:99.8%", time.Second)
			app.WaitFor("id:tokens-row-1 >> text:0.2%", time.Second)
			app.Screenshot("token-stats-day-" + mode)
			activateTestControl(app, "tokens-range-1")
			app.WaitFor("text:"+today, time.Second)
			activateTestControl(app, "tokens-tab-2")
			app.WaitFor("id:tokens-report >> text:Linux Studio", time.Second)
			app.WaitFor("id:tokens-report >> id:host-platform-remote", time.Second)
			app.Screenshot("token-stats-devices-" + mode)
			activateTestControl(app, "tokens-device")
			app.WaitFor("id:tokens-source-old", time.Second)
			activateTestControl(app, "tokens-source-old")
			app.WaitFor("id:tokens-empty", time.Second)
			activateTestControl(app, "tokens-device")
			activateTestControl(app, "tokens-source-local")
			app.WaitFor("id:tokens-grid", time.Second)
			activateTestControl(app, "tokens-tab-0")
			app.WaitFor("id:tokens-row-0", time.Second)
			app.Settle()
			if one := breakdown(); app.Exists("id:tokens-row-1") || one.Size.Height != two.Size.Height || one.Size.Height < 2*globalBounds(app.Find("id:tokens-row-0")).Size.Height {
				t.Fatalf("unexpected list height: one %v, two %v", one, two)
			}
			app.Screenshot("token-stats-single-" + mode)
			activateTestControl(app, "tokens-row-0")
			app.WaitFor("id:tokens-breakdown >> text:37.5%", time.Second)
		})
	}
}

type previewRead struct {
	ctx   context.Context
	query tokens.Query
	reply chan tokens.Page
}
type previewTokenAPI struct {
	API
	reads chan previewRead
}

func (a *previewTokenAPI) Call(ctx context.Context, method string, params Object, target string, r Object) (any, error) {
	if str(r, "method") != tokens.Method {
		return a.API.Call(ctx, method, params, target, r)
	}
	read := previewRead{ctx, r["params"].(tokens.Query), make(chan tokens.Page, 1)}
	select {
	case a.reads <- read:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case p := <-read.reply:
		return p, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestTokenPreviewRefresh(t *testing.T) {
	api := &previewTokenAPI{&usageAPI{API: newDemoAPI()}, make(chan previewRead, 4)}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = sidebarInteractionFixture(cx)
		s.timezone = time.UTC
		s.devices[0]["tokenUsage"] = true
		s.api = api
		return core.View{Style: fill, Children: []core.Node{s.directory(cx)}}
	}, nsgotest.Size(340, 730), nsgotest.WallTime(time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	open := func() previewRead {
		t.Helper()
		activateTestControl(app, "usage")
		app.WaitUntil(2*time.Second, func() bool { return len(api.reads) > 0 })
		return <-api.reads
	}
	reply := func(r previewRead, total int64) {
		r.reply <- tokens.Page{Epoch: "host", After: r.query.After + 1, Rows: []tokens.Row{{Key: tokens.Key{
			Day: r.query.First + (tokens.Days-1)*86400, Agent: "codex-app", Session: tokens.ID("test"),
		}, Counts: tokens.Counts{Input: total}}}}
	}
	if len(api.reads) != 0 {
		t.Fatal("closed panel started a token read")
	}
	first := open()
	app.WaitFor("id:token-preview-loading", time.Second)
	app.Post(func() {
		s.cx.Post(func() {
			s.devices[1]["name"] = "Renamed Studio"
			s.changed()
		})
	})
	app.Settle()
	if first.ctx.Err() != nil || len(api.reads) != 0 {
		t.Fatal("device change restarted the opening read")
	}
	reply(first, 12000)
	app.WaitFor("id:token-stats-open >> text:今日 12K", time.Second)
	activateTestControl(app, "usage-close")
	app.WaitForGone("id:usage-dialog", time.Second)
	second := open()
	if second.query.Epoch != "host" || second.query.After != 1 {
		t.Fatal("reopen did not resume cached report")
	}
	app.WaitFor("id:token-stats-open >> text:今日 12K", time.Second)
	reply(second, 23000)
	app.WaitFor("id:token-stats-open >> text:今日 23K", time.Second)
	activateTestControl(app, "usage-close")
	app.WaitForGone("id:usage-dialog", time.Second)
	third := open()
	activateTestControl(app, "token-stats-open")
	app.WaitFor("id:tokens-grid", time.Second)
	if third.ctx.Err() != nil || len(api.reads) != 0 {
		t.Fatal("details replaced an in-flight refresh")
	}
	reply(third, 34000)
	app.WaitFor("text:34,000 Tokens", time.Second)
	app.Advance(2 * time.Minute)
	app.Settle()
	if len(api.reads) != 0 || !app.Exists("text:34,000 Tokens") {
		t.Fatal("details changed the snapshot at midnight")
	}
	app.Key("Escape")
	app.WaitForGone("id:tokens-dialog", time.Second)
	nextDay := open()
	if nextDay.query.First != third.query.First+86400 || nextDay.query.After != 0 {
		t.Fatal("reopen did not refresh the calendar")
	}
	nextDay.reply <- tokens.Page{Epoch: "host", Scanning: true}
	app.WaitFor("id:token-stats-open >> text:今日 0", time.Second)
	activateTestControl(app, "token-stats-open")
	app.WaitFor("id:tokens-grid", time.Second)
	if app.Exists("id:tokens-loading") || len(api.reads) != 0 {
		t.Fatal("host indexing kept the panel loading or started a second read")
	}
	app.Key("Escape")
	app.WaitForGone("id:tokens-dialog", time.Second)
	last := open()
	activateTestControl(app, "usage-close")
	app.WaitUntil(time.Second, func() bool { return last.ctx.Err() != nil })
}
