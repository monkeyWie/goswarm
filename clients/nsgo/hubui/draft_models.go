package hubui

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// Age only limits how often a reader starts background discovery.
	draftModelRefreshInterval = 30 * time.Minute
	// A refresh that fails keeps the previous list and waits before trying again.
	draftModelRetry = 30 * time.Second
	// Destinations kept in memory and lists kept in the app storage.
	draftModelLimit = 32
	draftModelBytes = 256 << 10
)

// The home composer, Agent previews and project drafts all address a workspace.
// Never use a session's model choices, a user's selection or a permission here.
type draftModelCache struct {
	mu      sync.Mutex
	life    context.Context
	store   *core.Storage
	updated func()
	// persist hands a discovered list to the controller's goroutine, because
	// storage notifies reactive readers when it is written.
	persist func(composerDestination)
	entries map[composerDestination]*draftCatalogue
}

// A catalogue is reused across discoveries so a stale list stays readable.
// Its fields are read under the cache lock; a result is copied before use.
type draftCatalogue struct {
	done   chan struct{} // open while discovery runs
	next   time.Time     // earliest time a cached list refreshes again
	used   time.Time     // reads keep a frequently used workspace resident
	saved  time.Time     // last successful discovery, independent of reads
	models []Object
	err    error
}

const draftModelsPrefix = "draft-models/"
const homeWorkspacePrefix = "draft-model-home/"

func homeWorkspaceKey(host string) string {
	return homeWorkspacePrefix + url.QueryEscape(host)
}

// Only Agents with directory-specific discovery need separate results.
// Always send the actual directory to the host, even for a shared list.
func modelCacheScope(k composerDestination) composerDestination {
	if k.agent != "codex-app" && k.agent != "zcode" {
		k.path = ""
	}
	return k
}

func draftModelsKey(k composerDestination) string {
	return draftModelsPrefix + url.QueryEscape(k.host) + "/" + url.QueryEscape(k.agent) + "/" + url.QueryEscape(k.path)
}

// Each field is escaped, so the separators split them again.
func parseDraftModelsKey(key string) (composerDestination, bool) {
	parts := strings.Split(strings.TrimPrefix(key, draftModelsPrefix), "/")
	if len(parts) != 3 {
		return composerDestination{}, false
	}
	fields := make([]string, len(parts))
	for i, part := range parts {
		value, err := url.QueryUnescape(part)
		if err != nil {
			return composerDestination{}, false
		}
		fields[i] = value
	}
	return composerDestination{host: fields[0], agent: fields[1], path: fields[2]}, true
}

// open shows lists that an earlier launch discovered at once. They start
// stale, so the first reader refreshes them instead of waiting for them.
// It runs on the controller's goroutine, which also owns storage writes.
func (c *draftModelCache) open(cx *core.Scope, life context.Context, updated func(), persist func(composerDestination)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.life, c.updated, c.persist, c.entries = life, updated, persist, nil
	// Saving a list later must not re-run the owner that opened the cache.
	core.Untracked(cx, func() bool {
		store := cx.Storage()
		c.store = &store
		type saved struct {
			key    composerDestination
			models []Object
			at     int64
		}
		var lists []saved
		for _, key := range store.Keys() {
			if !strings.HasPrefix(key, draftModelsPrefix) {
				continue
			}
			var record struct {
				At     int64    `json:"at"`
				Models []Object `json:"models"`
			}
			dest, parsed := parseDraftModelsKey(key)
			raw, exists := store.GetItem(key)
			if !parsed || !exists || json.Unmarshal([]byte(raw), &record) != nil || len(record.Models) == 0 {
				store.RemoveItem(key)
				continue
			}
			lists = append(lists, saved{dest, record.Models, record.At})
		}
		slices.SortFunc(lists, func(a, b saved) int { return cmp.Compare(b.at, a.at) })
		c.entries = make(map[composerDestination]*draftCatalogue)
		for _, list := range lists {
			scope := modelCacheScope(list.key)
			if c.entries[scope] != nil || len(c.entries) >= draftModelLimit {
				store.RemoveItem(draftModelsKey(list.key))
				continue
			}
			at := time.UnixMilli(list.at)
			c.entries[scope] = &draftCatalogue{models: list.models, used: at, saved: at}
		}
		return true
	})
}

// openDraftModels lets a list refreshed in the background reach the composers
// that show it, and keeps discovered lists for the next launch.
func (s *State) openDraftModels(cx *core.Scope) {
	s.draftModels.open(cx, s.ctx, func() {
		s.cx.Post(func() {
			if s.ctx.Err() == nil {
				s.modelCatalogueRevision++
				s.changed()
			}
		})
	}, func(k composerDestination) {
		s.cx.Post(func() {
			if s.ctx.Err() == nil {
				s.draftModels.save(k)
			}
		})
	})
}

// forget invalidates a device after a disconnection or a local backend
// restart. Discovery already running may predate the change, so it is
// detached: only readers already waiting for it see its result.
func (c *draftModelCache) forget(host string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if k.host == host {
			// A late result belongs to the old connection. Keep the last
			// successful catalogue available to readers of the new one.
			if len(e.models) == 0 {
				delete(c.entries, k)
			} else if e.done != nil {
				c.entries[k] = &draftCatalogue{models: e.models, used: e.used, saved: e.saved}
			} else {
				e.next = time.Time{}
			}
		}
	}
}

// forgetStored drops what a removed device left in the app storage. It runs
// on the controller's goroutine, like every other storage write.
func (c *draftModelCache) forgetStored(host string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	maps.DeleteFunc(c.entries, func(k composerDestination, _ *draftCatalogue) bool { return k.host == host })
	if c.store == nil {
		return
	}
	prefix := draftModelsPrefix + url.QueryEscape(host) + "/"
	c.store.RemoveItem(homeWorkspaceKey(host))
	for _, key := range c.store.Keys() {
		if strings.HasPrefix(key, prefix) {
			c.store.RemoveItem(key)
		}
	}
}

// Keep the model identities and supported effort levels while a new
// directory resolves its own defaults. Published lists are immutable.
func sharedModelChoices(models []Object) []Object {
	rows := slices.Clone(models)
	for i, m := range rows {
		effort := object(m["effort"])
		if !flag(m, "default") && len(effort) == 0 {
			continue
		}
		row := copyObject(m)
		delete(row, "default")
		if len(effort) > 0 {
			control := copyObject(effort)
			delete(control, "selected")
			delete(control, "selectedLabel")
			delete(control, "selectedEffort")
			row["effort"] = control
		}
		rows[i] = row
	}
	return rows
}

// Prefer a confirmed directory, then the device catalogue. If the only
// snapshots came from projects, borrow choices from the latest one.
// Never persist a preview as a successful discovery. The caller holds mu.
func (c *draftModelCache) cached(k composerDestination) []Object {
	if e := c.entries[modelCacheScope(k)]; e != nil && len(e.models) > 0 {
		e.used = time.Now()
		return e.models
	}
	var latest *draftCatalogue
	for scope, e := range c.entries {
		if scope.host != k.host || scope.agent != k.agent || len(e.models) == 0 {
			continue
		}
		if scope.path == "" {
			latest = e
			break
		}
		if latest == nil || e.saved.After(latest.saved) {
			latest = e
		}
	}
	if latest == nil {
		return nil
	}
	latest.used = time.Now()
	return sharedModelChoices(latest.models)
}

// Never use the previously confirmed folder as a send destination.
func (c *draftModelCache) homePreview(host, agent string) []Object {
	var path string
	if c.store != nil {
		path, _ = c.store.GetItem(homeWorkspaceKey(host))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cached(composerDestination{host, agent, path})
}

// A cached list stays visible even when a fork requires fresh discovery.
func (c *draftModelCache) lookup(api API, k composerDestination) ([]Object, bool) {
	return c.lookupForDraft(api, k, false)
}

func (c *draftModelCache) lookupForDraft(api API, k composerDestination, force bool) ([]Object, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lookupLocked(api, k, force)
}

func (c *draftModelCache) lookupLocked(api API, k composerDestination, force bool) ([]Object, bool) {
	models := c.cached(k)
	if len(models) == 0 {
		return nil, false
	}
	e := c.entries[modelCacheScope(k)]
	if e == nil {
		e = c.insert(k)
	}
	if force {
		e.next = time.Time{}
	}
	c.refresh(api, k, e)
	return models, true
}

// read returns a cached list at once. Only a first discovery and a manual
// refresh wait for the device; they share a discovery that is already running.
func (c *draftModelCache) read(ctx context.Context, api API, k composerDestination, refresh bool) ([]Object, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		if !refresh {
			if models, ok := c.lookupLocked(api, k, false); ok {
				c.mu.Unlock()
				return models, nil
			}
		}
		e := c.entries[modelCacheScope(k)]
		if e != nil && e.done != nil {
			done := e.done
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-done:
			}
			// A later discovery may already be writing this catalogue again.
			c.mu.Lock()
			models, failure := c.result(k, e), e.err
			c.mu.Unlock()
			// A reader's discovery ends with its reader. Another reader starts one.
			if errors.Is(failure, context.Canceled) && ctx.Err() == nil {
				continue
			}
			return models, failure
		}
		if e == nil {
			e = c.insert(k)
		}
		e.done = make(chan struct{})
		c.mu.Unlock()
		return c.discover(ctx, api, k, e, false)
	}
}

// refresh starts discovery for a stale list. It outlives the reader that
// found it and reports through updated.
func (c *draftModelCache) refresh(api API, k composerDestination, e *draftCatalogue) {
	e.used = time.Now()
	if e.done != nil || e.used.Before(e.next) {
		return
	}
	e.done = make(chan struct{})
	life := c.life
	if life == nil {
		life = context.Background()
	}
	go func() {
		_, _ = c.discover(life, api, k, e, true)
	}()
}

// A failed or empty manual refresh can be sharing an in-flight discovery
// for a new directory. Its readers still need the device choices.
func (c *draftModelCache) result(k composerDestination, e *draftCatalogue) []Object {
	if len(e.models) == 0 && c.entries[modelCacheScope(k)] == e {
		return c.cached(k)
	}
	return e.models
}

// discover records one result for its reader and for later ones. A refresh
// that fails never replaces the previous list with an error.
func (c *draftModelCache) discover(ctx context.Context, api API, k composerDestination, e *draftCatalogue, background bool) ([]Object, error) {
	var models []Object
	var err error
	if k.path == "" {
		// Member profiles have no project. Only these lookups can fall back
		// to discovery in the device's default directory.
		models, err = swarmModels(ctx, api, k.host, k.agent)
	} else {
		var v any
		v, err = rpc(ctx, api, k.host, k.agent, "", "models", Object{"fresh": true, "options": Object{"cwd": k.path}})
		models = objects(v)
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	c.mu.Lock()
	previous := e.models
	e.err = err
	close(e.done)
	e.done = nil
	scope := modelCacheScope(k)
	current := c.entries[scope] == e
	switch {
	case errors.Is(err, context.Canceled):
		// Its reader left before anything was learned.
	case err != nil || len(models) == 0:
		if current && len(c.result(k, e)) == 0 {
			delete(c.entries, scope)
		} else {
			e.next = time.Now().Add(draftModelRetry)
		}
	default:
		e.models, e.next = models, time.Now().Add(draftModelRefreshInterval)
		e.used = time.Now()
		e.saved = e.used
	}
	// Copy the result: a later discovery of this catalogue writes these again.
	result := c.result(k, e)
	success := current && err == nil && len(models) > 0
	keep := success && c.persist != nil
	notify := background && success && !reflect.DeepEqual(previous, result) && c.updated != nil
	c.mu.Unlock()
	if keep {
		c.persist(scope)
	}
	if notify {
		c.updated()
	}
	return result, err
}

// save keeps a discovered list for the next launch. Storage notifies its
// reactive readers, so it must be written on the controller's goroutine.
func (c *draftModelCache) save(k composerDestination) {
	if c.store == nil {
		return
	}
	c.mu.Lock()
	// A queued write may run after another discovery or device removal.
	e := c.entries[k]
	if e == nil || len(e.models) == 0 {
		c.mu.Unlock()
		return
	}
	models := e.models
	c.mu.Unlock()
	record, err := json.Marshal(struct {
		At     int64    `json:"at"`
		Models []Object `json:"models"`
	}{time.Now().UnixMilli(), models})
	if err != nil || len(record) > draftModelBytes {
		return
	}
	_ = c.store.SetItem(draftModelsKey(k), string(record))
}

func (c *draftModelCache) insert(k composerDestination) *draftCatalogue {
	k = modelCacheScope(k)
	if c.entries == nil {
		c.entries = make(map[composerDestination]*draftCatalogue)
	}
	if c.entries[k] == nil && len(c.entries) >= draftModelLimit {
		// Evict by use, independently of the background refresh schedule.
		var oldest composerDestination
		var stale *draftCatalogue
		for key, e := range c.entries {
			if e.done == nil && (stale == nil || e.used.Before(stale.used)) {
				oldest, stale = key, e
			}
		}
		delete(c.entries, oldest)
	}
	e := &draftCatalogue{}
	c.entries[k] = e
	return e
}
