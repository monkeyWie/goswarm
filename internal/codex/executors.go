package codex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/rpc"
	"github.com/monkeyWie/goswarm/internal/system"
)

// The app-server caches login credentials for the life of its process, even
// across new proxy connections. Its account/read refreshes OAuth tokens but
// does not pick up a different login or a replaced API key. Leave credential
// contents and the choice of account entirely to Codex.
type loginState struct {
	file  os.FileInfo
	known bool
}

func currentLogin() loginState {
	info, err := os.Stat(filepath.Join(codexProjectHome(), "auth.json"))
	return loginState{info, err == nil && info.Mode().IsRegular() || errors.Is(err, os.ErrNotExist)}
}

func (a loginState) same(b loginState) bool {
	if !a.known || !b.known {
		return false
	}
	if a.file == nil || b.file == nil {
		return a.file == b.file
	}
	return os.SameFile(a.file, b.file) && a.file.Size() == b.file.Size() && a.file.ModTime().Equal(b.file.ModTime())
}

// A stable, bounded set of socket names lets Goswarm reattach to work that
// spans a login change and a host restart. Slots contain no account IDs.
const maxPrivateExecutors = 8

type privateExecutor struct {
	history  *historyReader
	slot     int
	endpoint string
	login    loginState
	started  time.Time
	starting int
}

func (p *Provider) attachedLocked(c *rpc.Client) bool {
	_, ok := p.runtimes[c]
	return c != nil && (c == p.client || ok) && c.Alive()
}

// An existing writer always wins over the default for new threads.
func (p *Provider) threadBackendLocked(id string) *rpc.Client {
	if c := p.created[id]; p.attachedLocked(c) {
		return c
	}
	if c := p.loaded[id]; p.attachedLocked(c) {
		return c
	}
	return p.client
}

// connectMu serializes discovery and process startup. Network and process
// operations never hold the lock used by independent thread requests.
func (p *Provider) attachExecutors(ctx context.Context, cli string) error {
	p.mu.Lock()
	p.reconnect = false
	var attached [maxPrivateExecutors]bool
	for c, state := range p.runtimes {
		attached[state.slot] = c.Alive()
	}
	p.mu.Unlock()
	var failed error
	free := -1
	for slot := range maxPrivateExecutors {
		if attached[slot] {
			continue
		}
		path, err := privateSocketPath(p.cfg.DataDir, slot)
		if err != nil {
			return err
		}
		if _, err = os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			p.mu.Lock()
			p.finishRecoveryLocked(slot)
			p.mu.Unlock()
			if free == -1 {
				free = slot
			}
			continue
		}
		if err != nil {
			return err
		}
		if _, err = p.attachExecutor(ctx, cli, slot, false); err != nil {
			failed = err
		}
	}
	p.mu.Lock()
	p.reconnect = p.reconnect || failed != nil
	ready := p.client != nil && p.client.Alive()
	p.mu.Unlock()
	if ready {
		return nil
	}
	if failed != nil {
		return failed
	}
	if free == -1 {
		return provider.ErrUnavailable
	}
	_, err := p.attachExecutor(ctx, cli, free, true)
	return err
}

func (p *Provider) attachExecutor(ctx context.Context, cli string, slot int, fresh bool) (*rpc.Client, error) {
	path, err := privateSocketPath(p.cfg.DataDir, slot)
	if err != nil {
		return nil, err
	}
	state := privateExecutor{slot: slot, login: currentLogin(), started: time.Now()}
	observe, publish := p.runtimeObserver()
	c, endpoint, err := privateRuntime(ctx, cli, path, fresh, observe)
	if err != nil {
		return nil, err
	}
	state.endpoint = endpoint
	var loaded map[string]*rpc.Client
	if endpoint == "local-socket" {
		loaded, err = loadedRuntimeThreads(ctx, c)
		if err != nil {
			_ = c.Close()
			return nil, err
		}
		state.history = newHistoryReader(c, func(ctx context.Context, large bool) (*rpc.Client, error) {
			return rpc.DialLocalHistory(ctx, privateTransport(cli, path), large)
		})
		if !fresh {
			// A proxy can reconnect long after the server read its credentials.
			state.login.known = false
			if socket, err := os.Stat(path); err == nil {
				state.started = socket.ModTime()
				state.login.known = state.login.file != nil && state.login.file.ModTime().Before(state.started)
			}
		}
	}
	p.mu.Lock()
	if p.runtimes == nil {
		p.runtimes = make(map[*rpc.Client]privateExecutor)
	}
	if p.loaded == nil {
		p.loaded = make(map[string]*rpc.Client)
	}
	for id := range loaded {
		p.loaded[id] = c
	}
	p.finishRecoveryLocked(slot)
	p.runtimes[c] = state
	if fresh || p.client == nil || !p.client.Alive() || p.runtimes[p.client].started.Before(state.started) {
		p.client, p.endpoint = c, endpoint
		p.usageCache.Invalidate()
		p.notifyReadyWaitersLocked()
		p.lastError = ""
	}
	publish(c)
	p.mu.Unlock()
	go func() {
		<-c.Done()
		p.clearRuntime(c)
	}()
	return c, nil
}

func (p *Provider) creationBackend(ctx context.Context, fork bool) (*rpc.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	c := p.client
	state, managed := p.runtimes[c]
	p.mu.Unlock()
	if c == nil || !c.Alive() {
		return nil, provider.ErrUnavailable
	}
	if !managed {
		return c, nil
	}
	if !currentLogin().known {
		return nil, provider.ErrUnavailable
	}
	// Keyring changes have no observable file revision. Let a newly started
	// Codex resolve the selected account for a fork without exporting a token.
	opaque := false
	if fork {
		var out struct {
			Config *struct {
				Store string `json:"cli_auth_credentials_store"`
			}
		}
		if err := c.Call(ctx, "config/read", map[string]bool{"includeLayers": false}, &out); err != nil || out.Config == nil {
			return nil, provider.ErrUnavailable
		}
		opaque = out.Config.Store != "" && out.Config.Store != "file"
	}
	if !opaque && state.login.same(currentLogin()) {
		return c, nil
	}
	if !p.connectMu.TryLock() {
		return nil, provider.ErrUnavailable
	}
	defer p.connectMu.Unlock()
	setup, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	p.mu.Lock()
	c = p.client
	state, managed = p.runtimes[c]
	var used [maxPrivateExecutors]*rpc.Client
	for client, runtime := range p.runtimes {
		used[runtime.slot] = client
	}
	p.mu.Unlock()
	if !managed || !c.Alive() {
		return nil, provider.ErrUnavailable
	}
	if !opaque && state.login.same(currentLogin()) {
		return c, nil
	}
	cli := system.FindCLI(p.cfg.CodexCLI, system.FindApp(p.cfg.CodexApp))
	if cli == "" {
		return nil, provider.ErrUnavailable
	}
	for slot, other := range used {
		if other != nil {
			// Retire only an older, empty process. A terminal turn is not
			// evidence that the executor has released all of its threads.
			if other == c || !p.retireEmpty(setup, cli, other) {
				continue
			}
		}
		path, err := privateSocketPath(p.cfg.DataDir, slot)
		if err != nil {
			return nil, err
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		next, err := p.attachExecutor(setup, cli, slot, true)
		if err != nil {
			return nil, provider.ErrUnavailable
		}
		p.mu.Lock()
		login := p.runtimes[next].login
		p.mu.Unlock()
		if !login.same(currentLogin()) {
			return nil, provider.ErrUnavailable
		}
		return next, nil
	}
	return nil, provider.ErrUnavailable
}

// The caller holds connectMu. After a newer executor is selected, only
// requests for already loaded threads can reach this one.
func (p *Provider) retireEmpty(ctx context.Context, cli string, c *rpc.Client) bool {
	p.mu.Lock()
	state, ok := p.runtimes[c]
	empty := ok && c != p.client && state.starting == 0
	for _, threads := range []map[string]*rpc.Client{p.created, p.loaded} {
		for _, owner := range threads {
			if owner == c {
				empty = false
				break
			}
		}
	}
	p.mu.Unlock()
	if !empty || state.endpoint == "local-socket" && !canStopPrivateListener {
		return false
	}
	loaded, err := loadedRuntimeThreads(ctx, c)
	return err == nil && len(loaded) == 0 && p.stopExecutor(ctx, cli, c, state) == nil
}

// A fork is not in the loaded directory until Codex acknowledges it.
func (p *Provider) reserveCreation(c *rpc.Client) (func(), error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c != p.client || !c.Alive() {
		return nil, provider.ErrUnavailable
	}
	state, ok := p.runtimes[c]
	if !ok {
		return func() {}, nil
	}
	state.starting++
	p.runtimes[c] = state
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if state, ok := p.runtimes[c]; ok {
			state.starting--
			p.runtimes[c] = state
		}
	}, nil
}

func (p *Provider) finishRecoveryLocked(slot int) {
	for id, pending := range p.recovering {
		if pending == slot {
			delete(p.recovering, id)
		}
	}
}

// Losing one proxy must not discard other writers' approvals or projections.
func (p *Provider) clearRuntime(c *rpc.Client) {
	p.observeMu.Lock()
	defer p.observeMu.Unlock()
	p.mu.Lock()
	state, ok := p.runtimes[c]
	if !ok {
		p.mu.Unlock()
		return
	}
	delete(p.runtimes, c)
	p.reconnect = true
	b := p.ipc
	ids := map[string]bool{}
	for _, threads := range []map[string]*rpc.Client{p.created, p.loaded} {
		for id, owner := range threads {
			if owner == c {
				if state.endpoint == "local-socket" {
					if p.recovering == nil {
						p.recovering = make(map[string]int)
					}
					p.recovering[id] = state.slot
				}
				delete(threads, id)
				delete(p.composerSettings, id)
				ids[id] = true
			}
		}
	}
	for key, a := range p.pending {
		if ids[a.approval.SessionID] && (a.route == "service" || a.route == serverQuestionRoute) {
			delete(p.pending, key)
		}
	}
	p.mu.Unlock()
	if b != nil {
		b.mu.Lock()
		for id := range ids {
			delete(b.owned, id)
		}
		b.mu.Unlock()
	}
	for id := range ids {
		stream := p.stream()
		stream.mu.Lock()
		stream.clearItems(id + "/")
		stream.mu.Unlock()
		stream.log.Publish(provider.StreamEvent{Kind: "snapshot", SessionID: id})
	}
}
