package hubui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var draftModelFixture = []Object{{"id": "gemini-test", "name": "Gemini Test", "effort": Object{"id": "effort", "kind": "effort", "choices": []Object{{"id": "low"}, {"id": "high"}}}}}

// draftCatalogueAPI answers workspace model discovery. Queued lists are
// returned in order; afterwards the default list repeats.
type draftCatalogueAPI struct {
	API
	calls         atomic.Int32
	fail          atomic.Bool
	hold          chan struct{}
	mu            sync.Mutex
	lists         [][]Object
	workspace     string
	workspaceHold chan struct{}
}

func (a *draftCatalogueAPI) reply(lists ...[]Object) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lists = lists
}

func (a *draftCatalogueAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.call" && str(r, "method") == "directory.workspace" && a.workspace != "" {
		if a.workspaceHold != nil {
			select {
			case <-a.workspaceHold:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return Object{"path": a.workspace}, nil
	}
	if method != "client.call" || str(r, "method") != "models" || str(r, "session") != "" {
		return a.API.Call(ctx, method, p, target, r)
	}
	a.calls.Add(1)
	if a.hold != nil {
		select {
		case <-a.hold:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if a.fail.Load() {
		return nil, errors.New("private backend error")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.lists) == 0 {
		return draftModelFixture, nil
	}
	list := a.lists[0]
	a.lists = a.lists[1:]
	return list, nil
}

// await waits until the device has received the given number of discoveries.
func (a *draftCatalogueAPI) await(t *testing.T, calls int32) {
	t.Helper()
	for start := time.Now(); a.calls.Load() < calls; time.Sleep(time.Millisecond) {
		if time.Since(start) > 2*time.Second {
			t.Fatal("discovery did not reach the device", a.calls.Load())
		}
	}
}

// idle reports whether every discovery in the cache has finished.
func (c *draftModelCache) idle() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		if e.done != nil {
			return false
		}
	}
	return true
}

// finished reports whether this catalogue's running discovery has ended,
// including after the cache detached it.
func (e *draftCatalogue) finished(c *draftModelCache) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return e.done == nil
}

// waitFor polls a condition on the test goroutine.
func waitFor(t *testing.T, condition func() bool, what string, detail ...any) {
	t.Helper()
	for start := time.Now(); !condition(); time.Sleep(time.Millisecond) {
		if time.Since(start) > 2*time.Second {
			t.Fatal(what, detail)
		}
	}
}

// expire makes a cached list stale.
func (c *draftModelCache) expire(k composerDestination) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[modelCacheScope(k)].next = time.Now().Add(-time.Second)
}

func (c *draftModelCache) entry(k composerDestination) *draftCatalogue {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.entries[modelCacheScope(k)]
}

func TestDraftModelCacheScopes(t *testing.T) {
	var c draftModelCache
	c.life = t.Context()
	api := &draftCatalogueAPI{}
	k := composerDestination{"local", "antigravity", "/work"}
	for _, key := range []composerDestination{k, k, {"remote", k.agent, k.path}, {k.host, k.agent, "/other"}, {k.host, "pi", k.path}} {
		if v, err := c.read(t.Context(), api, key, false); err != nil || len(v) != 1 {
			t.Fatal(v, err)
		}
	}
	if api.calls.Load() != 3 {
		t.Fatal("wrong scope", api.calls.Load())
	}
	// Invalidation keeps a list usable and refreshes it on the next read.
	c.forget("remote")
	c.forget("local")
	if v, ok := c.lookup(api, k); !ok || len(v) != 1 {
		t.Fatal("invalidation discarded a usable list", v, ok)
	}
	waitFor(t, c.idle, "an invalidated list did not refresh", api.calls.Load())
	if api.calls.Load() != 4 {
		t.Fatal("an invalidated list did not refresh", api.calls.Load())
	}
	api.fail.Store(true)
	if v, err := c.read(t.Context(), api, k, true); err == nil || len(v) != 1 {
		t.Fatal("manual refresh used the cache or lost the list", v, err)
	}
	api.fail.Store(false)
	if v, err := c.read(t.Context(), api, k, false); err != nil || len(v) != 1 || api.calls.Load() != 5 {
		t.Fatal("a failed refresh discarded the list", v, err, api.calls.Load())
	}
}

func TestDraftModelCacheFirstFailureIsNotCached(t *testing.T) {
	var c draftModelCache
	c.life = t.Context()
	api := &draftCatalogueAPI{}
	api.fail.Store(true)
	k := composerDestination{"local", "antigravity", "/work"}
	if v, err := c.read(t.Context(), api, k, false); err == nil || len(v) != 0 {
		t.Fatal("a failed first discovery returned a list", v, err)
	}
	if _, ok := c.lookup(api, k); ok {
		t.Fatal("a failed first discovery was cached")
	}
	api.fail.Store(false)
	if v, err := c.read(t.Context(), api, k, false); err != nil || len(v) != 1 || api.calls.Load() != 2 {
		t.Fatal("a reader did not discover again", v, err, api.calls.Load())
	}
}

func TestDraftModelCacheCancellation(t *testing.T) {
	var c draftModelCache
	c.life = t.Context()
	api := &draftCatalogueAPI{hold: make(chan struct{})}
	k := composerDestination{"local", "antigravity", "/work"}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan error, 2)
	go func() { _, err := c.read(ctx, api, k, false); done <- err }()
	api.await(t, 1)
	waiter, stop := context.WithTimeout(ctx, 15*time.Millisecond)
	defer stop()
	if _, err := c.read(waiter, api, k, false); err != context.DeadlineExceeded || api.calls.Load() != 1 {
		t.Fatal("duplicate discovery or blocked cancellation", err)
	}
	close(api.hold)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := c.read(ctx, api, k, false); err != nil || api.calls.Load() != 1 {
		t.Fatal("lost successful result", err)
	}
}

func TestDraftModelCacheRefreshesInBackground(t *testing.T) {
	var c draftModelCache
	c.life = t.Context()
	var updates atomic.Int32
	c.updated = func() { updates.Add(1) }
	api := &draftCatalogueAPI{}
	k := composerDestination{"local", "antigravity", "/work"}
	next := []Object{{"id": "gemini-next", "name": "Gemini Next"}}
	if _, err := c.read(t.Context(), api, k, false); err != nil {
		t.Fatal(err)
	}
	api.hold = make(chan struct{})
	api.reply(next)
	c.expire(k)
	// A stale list never waits for the device.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	v, err := c.read(ctx, api, k, false)
	cancel()
	if err != nil || len(v) != 1 || str(v[0], "id") != "gemini-test" {
		t.Fatal("a stale list waited for discovery", v, err)
	}
	api.await(t, 2)
	if v, ok := c.lookup(api, k); !ok || str(v[0], "id") != "gemini-test" || api.calls.Load() != 2 {
		t.Fatal("reading a refreshing list started another discovery", v, api.calls.Load())
	}
	if updates.Load() != 0 {
		t.Fatal("reported a refresh before it finished")
	}
	close(api.hold)
	waitFor(t, func() bool { return c.idle() && updates.Load() == 1 }, "background refresh did not finish")
	if e := c.entry(k); updates.Load() != 1 || len(e.models) != 1 || str(e.models[0], "id") != "gemini-next" {
		t.Fatal("background refresh did not replace the list", e.models, updates.Load())
	}
	// Empty discovery results cannot erase a known list or repeatedly trigger discovery.
	api.reply(nil)
	c.expire(k)
	c.lookup(api, k)
	waitFor(t, c.idle, "empty refresh did not finish")
	if models, ok := c.lookup(api, k); !ok || len(models) != 1 || str(models[0], "id") != "gemini-next" || updates.Load() != 1 {
		t.Fatal("empty refresh cleared the cached list", models)
	}
	// A current list is reused without discovery.
	if _, err := c.read(t.Context(), api, k, false); err != nil || api.calls.Load() != 3 {
		t.Fatal("a current list refreshed again", err, api.calls.Load())
	}
	// While a manual refresh is running, other readers neither wait for it
	// nor start another discovery.
	api.hold = make(chan struct{})
	api.reply(next)
	ctx, cancel = context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	refreshed := make(chan error, 1)
	go func() { _, err := c.read(ctx, api, k, true); refreshed <- err }()
	api.await(t, 4)
	c.expire(k)
	quick, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if v, err := c.read(quick, api, k, false); err != nil || str(v[0], "id") != "gemini-next" || api.calls.Load() != 4 {
		t.Fatal("a reader waited for a running manual refresh or started another discovery", v, err, api.calls.Load())
	}
	close(api.hold)
	if err := <-refreshed; err != nil || api.calls.Load() != 4 {
		t.Fatal("manual refresh did not finish", err, api.calls.Load())
	}
	// An unchanged list leaves the composers alone.
	api.hold = nil
	api.reply(next)
	c.expire(k)
	c.lookup(api, k)
	waitFor(t, c.idle, "background refresh did not finish")
	if updates.Load() != 1 || api.calls.Load() != 5 {
		t.Fatal("an unchanged refresh was reported", updates.Load(), api.calls.Load())
	}
}

func TestDraftModelCacheKeepsListAfterFailedRefresh(t *testing.T) {
	var c draftModelCache
	c.life = t.Context()
	var updates atomic.Int32
	c.updated = func() { updates.Add(1) }
	api := &draftCatalogueAPI{}
	k := composerDestination{"local", "antigravity", "/work"}
	if _, err := c.read(t.Context(), api, k, false); err != nil {
		t.Fatal(err)
	}
	api.hold = make(chan struct{})
	api.fail.Store(true)
	c.expire(k)
	if v, ok := c.lookup(api, k); !ok || len(v) != 1 {
		t.Fatal("a failing refresh hid the list", v, ok)
	}
	api.await(t, 2)
	close(api.hold)
	waitFor(t, c.idle, "background refresh did not finish")
	if v, ok := c.lookup(api, k); !ok || len(v) != 1 || api.calls.Load() != 2 || updates.Load() != 0 {
		t.Fatal("a failed refresh retried at once, discarded the list or was reported", v, ok, api.calls.Load(), updates.Load())
	}
	// A manual refresh is how a reader learns about the failure.
	if v, err := c.read(t.Context(), api, k, true); err == nil || len(v) != 1 || api.calls.Load() != 3 {
		t.Fatal("manual refresh hid the failure or the list", v, err, api.calls.Load())
	}
	api.fail.Store(false)
	if v, err := c.read(t.Context(), api, k, true); err != nil || len(v) != 1 || api.calls.Load() != 4 {
		t.Fatal("manual refresh did not recover", v, err, api.calls.Load())
	}
}

func TestDraftModelCacheForgetDuringDiscovery(t *testing.T) {
	var c draftModelCache
	c.life = t.Context()
	var updates atomic.Int32
	c.updated = func() { updates.Add(1) }
	api := &draftCatalogueAPI{}
	k := composerDestination{"local", "antigravity", "/work"}
	if _, err := c.read(t.Context(), api, k, false); err != nil {
		t.Fatal(err)
	}
	running := c.entry(k)
	api.hold = make(chan struct{})
	api.reply([]Object{{"id": "gemini-outdated", "name": "Gemini Outdated"}})
	c.expire(k)
	c.lookup(api, k)
	api.await(t, 2)
	// The Agent changed while its list was being fetched.
	c.forget("local")
	close(api.hold)
	waitFor(t, func() bool { return running.finished(&c) }, "the detached discovery did not finish")
	if e := c.entry(k); e == nil || e == running || len(e.models) != 1 || str(e.models[0], "id") != "gemini-test" || updates.Load() != 0 {
		t.Fatal("lost the previous list or applied a disconnected result", e, updates.Load())
	}
	api.hold = make(chan struct{})
	if v, ok := c.lookup(api, k); !ok || len(v) != 1 || str(v[0], "id") != "gemini-test" {
		t.Fatal("reconnecting blocked a cached list", v)
	}
	api.await(t, 3)
	close(api.hold)
	waitFor(t, c.idle, "reconnect refresh did not finish")
}

// Storage notifies reactive readers, so the app writes it on the graph's
// goroutine. The cache hands a discovered list to that goroutine.
func storeDraftModels(cx *core.Scope, c *draftModelCache) func(composerDestination) {
	return func(k composerDestination) {
		cx.Post(func() { c.save(k) })
	}
}

func TestDraftModelCachePersistence(t *testing.T) {
	var cx *core.Scope
	app := startRenderedView(t, func(scope *core.Scope) core.Node {
		cx = scope
		return core.View{}
	}, nsgotest.Size(320, 240))
	api := &draftCatalogueAPI{}
	k := composerDestination{"local", "antigravity", "/work/a & b"}
	first := &draftModelCache{}
	app.Post(func() {
		cx.Storage().SetItem(draftModelsPrefix+"broken", "{")
		cx.Storage().SetItem(homeWorkspaceKey(k.host), k.path)
		first.open(cx, t.Context(), nil, storeDraftModels(cx, first))
		if _, err := first.read(t.Context(), api, k, false); err != nil {
			t.Error(err)
		}
	})
	app.Settle()
	if kept := previewValue(app, func() bool { _, ok := cx.Storage().GetItem(draftModelsKey(modelCacheScope(k))); return ok }); !kept {
		t.Fatal("a discovered list was not kept")
	}
	// A later launch shows the list at once and refreshes it as stale.
	second := &draftModelCache{}
	shown, served, cleaned := []Object(nil), false, false
	app.Post(func() {
		second.open(cx, t.Context(), nil, storeDraftModels(cx, second))
		_, broken := cx.Storage().GetItem(draftModelsPrefix + "broken")
		cleaned = !broken
		shown, served = second.lookup(api, k)
	})
	app.Settle()
	waitFor(t, second.idle, "background refresh did not finish")
	if !cleaned || !served || len(shown) != 1 || api.calls.Load() != 2 {
		t.Fatal("a kept list was not shown at once with a refresh, or an unreadable one survived", cleaned, served, shown, api.calls.Load())
	}
	app.Post(func() { second.forgetStored("local") })
	app.Settle()
	if remaining := previewValue(app, func() int {
		n := 0
		for _, key := range cx.Storage().Keys() {
			if strings.HasPrefix(key, draftModelsPrefix) || strings.HasPrefix(key, homeWorkspacePrefix) {
				n++
			}
		}
		return n
	}); remaining != 0 {
		t.Fatal("a removed device left lists in the app storage", remaining)
	}
}

func TestDraftModelRecoveryPhone(t *testing.T)   { testDraftModelRecovery(t, true) }
func TestDraftModelRecoveryDesktop(t *testing.T) { testDraftModelRecovery(t, false) }
func testDraftModelRecovery(t *testing.T, phone bool) {
	t.Helper()
	var s *State
	api := &draftCatalogueAPI{}
	api.fail.Store(true)
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		api.API = s.api
		s.api = api
		w := s.workspaces["local"]
		w.providers = append(w.providers, Object{"id": "antigravity", "name": "Antigravity", "enabled": true, "state": "ready", "capabilities": Object{"create": true, "send": true, "composerSettings": true}})
		s.workspaces["local"] = w
		if phone {
			s.setAppearance("dark")
		}
		return s.workspaceView(cx)
	}, nsgotest.Size(choose(phone, core.Points(350), 1024), 760), nsgotest.Environment(core.Environment{OS: choose(phone, core.OSAndroid, core.OSMacOS), Idiom: choose(phone, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN"}))
	app.Post(func() {
		s.selectSession(s.newProjectDraft(projectLocation{Target: "local", Provider: "antigravity", Path: "/work/design"}))
	})
	app.WaitUntil(time.Second, func() bool { d := s.projectDraft(s.selected); return d != nil && d.modelsFailed })
	app.Post(func() { s.draft.Set("keep draft") })
	app.WaitFor("id:model-selector", time.Second)
	app.Press("id:model-selector")
	app.WaitFor("id:model-search-empty >> text:模型加载失败，请检查网络和登录状态后重新打开模型列表。", time.Second)
	app.Screenshot("draft-models-error-" + choose(phone, "phone-dark", "desktop-light"))
	api.fail.Store(false)
	if app.Exists("id:refresh-models") {
		t.Fatal("unexpected refresh button")
	}
	app.Key("escape")
	app.WaitForGone("id:model-panel", time.Second)
	app.Press("id:model-selector")
	app.WaitFor("role:button Gemini Test", time.Second)
	app.Press("role:button Gemini Test")
	app.WaitFor("id:effort-stop-high", time.Second)
	app.Screenshot("draft-models-recovered-" + choose(phone, "phone-dark", "desktop-light"))
	if d := s.projectDraft(s.selected); d.Model != "gemini-test" || d.Effort != "" || d.modelsFailed || api.calls.Load() != 3 {
		t.Fatal("lost selection or invented effort", api.calls.Load())
	}
}

func TestDraftModelCachedListPhone(t *testing.T)   { testDraftModelCachedList(t, true) }
func TestDraftModelCachedListDesktop(t *testing.T) { testDraftModelCachedList(t, false) }

// A list that was discovered before is never loaded again: a stale one is
// shown at once while the device is busy, and the refresh replaces it in place.
func testDraftModelCachedList(t *testing.T, phone bool) {
	t.Helper()
	var s *State
	api := &draftCatalogueAPI{}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		api.API = s.api
		s.api = api
		s.openDraftModels(cx)
		w := s.workspaces["local"]
		w.providers = append(w.providers, Object{"id": "antigravity", "name": "Antigravity", "enabled": true, "state": "ready", "capabilities": Object{"create": true, "send": true, "composerSettings": true}})
		s.workspaces["local"] = w
		if phone {
			s.setAppearance("dark")
		}
		return s.workspaceView(cx)
	}, nsgotest.Size(choose(phone, core.Points(350), 1024), 760), nsgotest.Environment(core.Environment{OS: choose(phone, core.OSAndroid, core.OSMacOS), Idiom: choose(phone, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN"}))
	key := composerDestination{"local", "antigravity", "/work/design"}
	api.reply([]Object{{"id": "gemini-a", "name": "Gemini A", "default": true}, {"id": "gemini-b", "name": "Gemini B"}})
	if v, err := s.draftModels.read(t.Context(), api, key, false); err != nil || len(v) != 2 {
		t.Fatal("first discovery", v, err)
	}
	api.hold = make(chan struct{})
	api.reply([]Object{{"id": "gemini-a", "name": "Gemini A", "default": true}, {"id": "gemini-b", "name": "Gemini B"}, {"id": "gemini-c", "name": "Gemini C"}})
	s.draftModels.expire(key)
	// State belongs to the graph's goroutine; read it there as well.
	draft := func() *projectDraft {
		return previewValue(app, func() *projectDraft { return s.projectDraft(s.selected) })
	}
	models := func() []Object { return previewValue(app, func() []Object { return s.models }) }
	model := func() string { return previewValue(app, func() string { return s.model }) }
	app.Post(func() {
		s.selectSession(s.newProjectDraft(projectLocation{Target: "local", Provider: "antigravity", Path: "/work/design"}))
	})
	app.Settle()
	api.await(t, 2)
	if d := draft(); d == nil || d.modelsLoading || d.modelsFailed || len(models()) != 2 {
		t.Fatal("a stale list was loaded again instead of refreshed", d)
	}
	app.Post(func() { s.draft.Set("send without waiting") })
	app.WaitFor("id:send-message", time.Second)
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:send-message").Props.Disabled })
	app.Press("id:model-selector")
	app.WaitFor("role:button Gemini B", time.Second)
	if app.Exists("id:loading-agent-models") || api.calls.Load() != 2 {
		t.Fatal("opening blocked on a cached list or duplicated discovery")
	}
	app.Screenshot("draft-models-cached-" + choose(phone, "phone-dark", "desktop-light"))
	app.Press("role:button Gemini B")
	app.WaitUntil(time.Second, func() bool { return model() == "gemini-b" })
	close(api.hold)
	app.WaitFor("role:button Gemini C", time.Second)
	if d := draft(); d == nil || d.Model != "gemini-b" || model() != "gemini-b" || d.modelsLoading {
		t.Fatal("the refresh disturbed the selection or left loading state", d)
	}
	if !app.Find("role:button Gemini B").Props.Selected || app.Exists("id:models-refreshing") {
		t.Fatal("the selection or the idle refresh control did not survive")
	}
	app.Screenshot("draft-models-refreshed-" + choose(phone, "phone-dark", "desktop-light"))
}

func TestHomeModelCachedList(t *testing.T) {
	var s *State
	api := &draftCatalogueAPI{workspace: "/host/home/project"}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		api.API = s.api
		s.api = api
		s.openDraftModels(cx)
		s.showHome()
		w := s.workspaces["local"]
		w.providers = append(w.providers, Object{"id": "antigravity", "name": "Antigravity", "enabled": true, "state": "ready", "capabilities": Object{"create": true, "send": true, "composerSettings": true}})
		s.workspaces["local"] = w
		return s.workspaceView(cx)
	}, nsgotest.Size(1024, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	// State belongs to the graph's goroutine; read it there as well.
	home := func() *modelBrowse {
		return previewValue(app, func() *modelBrowse { return s.homeModels.GetUntracked() })
	}
	app.WaitUntil(3*time.Second, func() bool {
		pick := home()
		return pick != nil && !pick.loading && pick.err == "" && len(pick.models) == 1
	})
	// The home composer picks the first Agent that can create a session.
	first := home()
	key := composerDestination{first.source, first.agent, first.workspace}
	if first.workspace != "/host/home/project" || api.calls.Load() != 1 {
		t.Fatal("first discovery", first, api.calls.Load())
	}
	app.Type("id:home-input", "send without waiting")
	// Coming back after the list went stale must not load it again.
	api.hold = make(chan struct{})
	api.reply([]Object{{"id": "gemini-next", "name": "Gemini Next"}})
	s.draftModels.expire(key)
	app.Post(func() { s.localRuntimeRevision++; s.changed() })
	app.Settle()
	api.await(t, 2)
	if pick := home(); pick == nil || pick.loading || pick.err != "" || len(pick.models) != 1 || str(pick.models[0], "id") != "gemini-test" || pick.workspace != "/host/home/project" {
		t.Fatal("a stale home list was loaded again", pick)
	}
	if app.Find("id:home-send").Props.Disabled {
		t.Fatal("a background refresh blocked sending")
	}
	app.Press("id:model-selector")
	app.WaitFor("role:button Gemini Test", time.Second)
	if app.Exists("id:loading-agent-models") || app.Find("id:home-send").Props.Disabled || api.calls.Load() != 2 {
		t.Fatal("opening the picker blocked sending or duplicated discovery")
	}
	app.Screenshot("home-models-cached-desktop-light")
	close(api.hold)
	app.WaitFor("role:button Gemini Next", time.Second)
	if pick := home(); pick.loading || pick.err != "" || len(pick.models) != 1 || str(pick.models[0], "id") != "gemini-next" || pick.workspace != "/host/home/project" {
		t.Fatal("the refresh did not reach the home composer", pick)
	}
	if app.Exists("role:button Gemini Test") || app.Find("id:home-send").Props.Disabled {
		t.Fatal("the refreshed home composer kept a stale row or blocked sending")
	}
}

func TestHomeModelCacheBeforeWorkspaceResolution(t *testing.T) {
	var s *State
	api := &draftCatalogueAPI{workspace: "/device/home", workspaceHold: make(chan struct{}), hold: make(chan struct{})}
	key := composerDestination{"local", "antigravity", api.workspace}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		api.API, s.api = s.api, api
		s.showHome()
		w := s.workspaces[key.host]
		w.providers = append(w.providers, Object{"id": key.agent, "name": "Antigravity", "enabled": true, "state": "ready", "capabilities": Object{"create": true, "send": true, "composerSettings": true}})
		s.workspaces[key.host] = w
		s.homeChoice = composerDestination{host: key.host, agent: key.agent}
		s.setAppearance("dark")
		// A project was visited before Home ever resolved a default folder.
		cx.Storage().SetItem(draftModelsKey(composerDestination{key.host, key.agent, "/previous"}), `{"at":1,"models":[{"id":"gemini-test","name":"Gemini Test","effort":{"id":"effort","choices":[{"id":"low"},{"id":"high"}]}}]}`)
		s.openDraftModels(cx)
		return s.workspaceView(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	home := func() *modelBrowse {
		return previewValue(app, func() *modelBrowse { return s.homeModels.GetUntracked() })
	}
	app.WaitFor("id:model-selector", time.Second)
	app.Press("id:model-selector")
	app.WaitFor("role:button Gemini Test", time.Second)
	if pick := home(); pick.loading || pick.workspace != "" || api.calls.Load() != 0 || app.Exists("id:loading-agent-models") || app.Exists("id:models-refreshing") {
		t.Fatal("the cached preview waited for the device or used an unconfirmed path", pick)
	}
	app.Press("role:button Gemini Test")
	app.WaitFor("id:effort-stop-high", time.Second)
	app.Drag("id:effort-thumb", core.Point{X: app.Find("id:composer-setting-effort").Bounds().Size.Width})
	app.WaitUntil(time.Second, func() bool { return home().effort == "high" })
	app.Screenshot("home-models-before-workspace-phone-dark")
	close(api.workspaceHold)
	api.await(t, 1)
	app.WaitUntil(time.Second, func() bool { return home().workspace == key.path })
	if pick := home(); pick.model != "gemini-test" || pick.effort != "high" || pick.loading {
		t.Fatal("resolving the workspace overwrote the user's selection", pick)
	}
	api.reply([]Object{draftModelFixture[0], {"id": "new-model", "name": "New Model"}})
	close(api.hold)
	app.WaitFor("role:button New Model", 2*time.Second)
	if pick := home(); pick.model != "gemini-test" || pick.effort != "high" || pick.loading || api.calls.Load() != 1 {
		t.Fatal("a background refresh overwrote the user's selection or ran twice", pick)
	}
}

func TestHomeModelLoadingIndicators(t *testing.T) {
	var s *State
	api := &draftCatalogueAPI{workspace: "/home", hold: make(chan struct{})}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		api.API, s.api = s.api, api
		s.showHome()
		s.setAppearance("light")
		return s.workspaceView(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	app.WaitFor("id:model-selector", time.Second)
	app.Press("id:model-selector")
	app.WaitFor("id:loading-agent-models", time.Second)
	if app.Exists("id:models-refreshing") {
		t.Fatal("initial load showed two indicators")
	}
	app.Screenshot("home-models-first-load-phone-light")
	close(api.hold)
	app.WaitFor("role:button Gemini Test", time.Second)
	api.hold = make(chan struct{})
	if app.Exists("id:refresh-models") {
		t.Fatal("unexpected refresh button")
	}
	app.Key("escape")
	app.WaitForGone("id:model-panel", time.Second)
	app.Press("id:model-selector")
	app.WaitFor("id:models-refreshing", time.Second)
	if app.Exists("id:loading-agent-models") || !app.Exists("role:button Gemini Test") {
		t.Fatal("reopening replaced a visible list")
	}
	app.Screenshot("home-models-reopen-phone-light")
	close(api.hold)
	app.WaitForGone("id:models-refreshing", time.Second)
	app.Find("role:button Gemini Test")
}

func TestDeviceModelListAcrossProjects(t *testing.T) {
	c := &draftModelCache{life: t.Context()}
	api := &draftCatalogueAPI{}
	first := composerDestination{"local", "codex-app", "/first"}
	second := composerDestination{first.host, first.agent, "/second"}
	api.reply([]Object{{"id": "shared", "name": "Shared", "default": true, "imageInput": true, "effort": Object{
		"id": "effort", "selected": "high", "selectedLabel": "High", "selectedEffort": "high", "choices": []Object{{"id": "low"}, {"id": "high"}},
	}}})
	if _, err := c.read(t.Context(), api, first, false); err != nil {
		t.Fatal(err)
	}
	api.hold = make(chan struct{})
	api.reply([]Object{{"id": "second-default", "default": true}})
	for range 2 {
		rows, ok := c.lookup(api, second)
		if !ok || len(rows) != 1 || str(rows[0], "id") != "shared" || !flag(rows[0], "imageInput") {
			t.Fatal("another project lost the device catalogue", rows)
		}
		effort := object(rows[0]["effort"])
		if flag(rows[0], "default") || len(objects(effort["choices"])) != 2 || str(effort, "selected") != "" || str(effort, "selectedLabel") != "" || str(effort, "selectedEffort") != "" {
			t.Fatal("project defaults leaked or choices were lost", rows)
		}
	}
	if rows, _ := c.lookup(api, first); !flag(rows[0], "default") || str(object(rows[0]["effort"]), "selected") != "high" {
		t.Fatal("sharing the list mutated the original", rows)
	}
	api.await(t, 2)
	close(api.hold)
	waitFor(t, c.idle, "directory discovery did not finish")
	if rows, _ := c.lookup(api, second); str(rows[0], "id") != "second-default" || !flag(rows[0], "default") || api.calls.Load() != 2 {
		t.Fatal("missing directory default or duplicate discovery", rows, api.calls.Load())
	}
	if rows, _ := c.lookup(api, first); str(rows[0], "id") != "shared" || !flag(rows[0], "default") {
		t.Fatal("directory default overwritten", rows)
	}
	for _, dest := range []composerDestination{{"remote", first.agent, first.path}, {first.host, "pi", first.path}} {
		if _, ok := c.lookup(api, dest); ok {
			t.Fatal("device or Agent boundary was crossed")
		}
	}
}

func TestDeviceModelPriorityAndRecovery(t *testing.T) {
	c := &draftModelCache{life: t.Context()}
	api := &draftCatalogueAPI{}
	device := composerDestination{host: "remote", agent: "zcode"}
	special := composerDestination{device.host, device.agent, "/special"}
	other := composerDestination{device.host, device.agent, "/other"}
	api.reply([]Object{{"id": "global"}}, []Object{{"id": "custom", "default": true}})
	for _, dest := range []composerDestination{device, special} {
		if _, err := c.read(t.Context(), api, dest, true); err != nil {
			t.Fatal(err)
		}
	}
	c.forget(device.host)
	api.fail.Store(true)
	for _, tc := range []struct {
		dest composerDestination
		want string
	}{{special, "custom"}, {other, "global"}} {
		rows, ok := c.lookup(api, tc.dest)
		if !ok || len(rows) != 1 || str(rows[0], "id") != tc.want {
			t.Fatal("incorrect cache priority", rows)
		}
	}
	waitFor(t, c.idle, "failed discoveries did not finish")
	if rows, ok := c.lookup(api, other); !ok || str(rows[0], "id") != "global" || api.calls.Load() != 4 {
		t.Fatal("failed directory refresh lost the device list or retried immediately", rows, api.calls.Load())
	}
	api.fail.Store(false)
	api.reply(nil, []Object{{"id": "recovered"}})
	for _, want := range []string{"global", "recovered"} {
		rows, err := c.read(t.Context(), api, other, true)
		if err != nil || len(rows) != 1 || str(rows[0], "id") != want {
			t.Fatal("manual refresh lost the preview or failed to recover", rows, err)
		}
	}
}

func TestModelPickerRestoredAcrossProjects(t *testing.T) {
	for _, fork := range []bool{false, true} {
		t.Run(choose(fork, "fork", "agent-preview"), func(t *testing.T) {
			var s *State
			api := &draftCatalogueAPI{hold: make(chan struct{})}
			key := composerDestination{"local", "antigravity", "/another/project"}
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				cx.Storage().SetItem(draftModelsKey(key), `{"at":2,"models":[{"id":"gemini-test","name":"Gemini Test","effort":{"id":"effort","choices":[{"id":"low"},{"id":"high"}]}}]}`)
				s = workspaceLayoutFixture(cx)
				api.API, s.api = s.api, api
				w := s.workspaces[key.host]
				w.providers = append(w.providers, Object{"id": key.agent, "name": "Antigravity", "enabled": true, "state": "ready", "capabilities": Object{"create": true, "send": true, "composerSettings": true}})
				s.workspaces[key.host] = w
				s.setAppearance(choose(fork, "light", "dark"))
				return s.workspaceView(cx)
			}, nsgotest.Size(choose(fork, core.Points(360), 1024), 760), nsgotest.Environment(core.Environment{OS: choose(fork, core.OSAndroid, core.OSMacOS), Idiom: choose(fork, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN"}))
			if fork {
				app.Post(func() {
					s.selectSession(s.newProjectDraft(projectLocation{Target: key.host, Provider: key.agent, Path: "/work/design", History: &switchHistory{Messages: []quotedMessage{{"user", "fixture"}}}}))
				})
				app.WaitFor("id:draft-folder", time.Second)
				app.Type("id:chat-input", "keep draft")
			}
			app.WaitFor("id:model-selector", time.Second)
			app.Press("id:model-selector")
			if !fork {
				app.Press("id:project-agent-antigravity")
			}
			api.await(t, 1)
			app.Settle()
			if app.Exists("id:loading-agent-models") || !app.Exists("role:button Gemini Test") {
				t.Fatal("a project change blocked on discovery despite a persisted device list")
			}
			app.Press("role:button Gemini Test")
			app.WaitFor("id:effort-stop-high", time.Second)
			app.Screenshot("device-models-" + choose(fork, "fork-phone-light", "preview-desktop-dark"))
			api.reply([]Object{draftModelFixture[0], {"id": "new-model", "name": "New Model"}})
			close(api.hold)
			app.WaitFor("role:button New Model", 2*time.Second)
			if !app.Find("role:button Gemini Test").Props.Selected || api.calls.Load() != 1 {
				t.Fatal("refresh disturbed the selection or fetched twice")
			}
		})
	}
}
