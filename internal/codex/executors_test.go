package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/events"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/rpc"
)

func TestForkDoesNotSubmitWithUnconfirmedLogin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	p := New(config.Config{DataDir: t.TempDir()}, "", events.New())
	var writes atomic.Int32
	var failed, opaque atomic.Bool
	backendFixture(t, p, func(m rpc.Message) (any, *rpc.Error) {
		switch m.Method {
		case "config/read":
			if failed.Load() {
				return nil, &rpc.Error{Code: -32000, Message: "fixture"}
			}
			if opaque.Load() {
				return json.RawMessage(`{"config":{"cli_auth_credentials_store":"keyring"}}`), nil
			}
			return json.RawMessage(`{"config":{"cli_auth_credentials_store":"file"}}`), nil
		case "thread/fork", "thread/start":
			writes.Add(1)
			return json.RawMessage(`{"thread":{"id":"branch"}}`), nil
		}
		t.Error("unexpected method", m.Method)
		return nil, nil
	})
	p.runtimes = map[*rpc.Client]privateExecutor{p.client: {login: currentLogin()}}
	// Hold the startup gate to model a busy or unavailable fresh executor.
	p.connectMu.Lock()
	defer p.connectMu.Unlock()
	reject := func(ctx context.Context) {
		t.Helper()
		if _, err := p.ForkSession(ctx, "source"); err == nil || writes.Load() != 0 {
			t.Fatal("submitted a fork without current credentials")
		}
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	reject(canceled)
	failed.Store(true)
	reject(t.Context())
	failed.Store(false)
	opaque.Store(true)
	reject(t.Context())
	if _, err := p.Create(t.Context(), provider.CreateOptions{CWD: home, PortableFork: true}); err != provider.ErrUnavailable || writes.Load() != 0 {
		t.Fatal("portable fork did not wait for current credentials", err)
	}
	opaque.Store(false)
	path := filepath.Join(home, "auth.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	reject(t.Context())
	p.runtimes[p.client] = privateExecutor{login: currentLogin()}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reject(t.Context())
	p.runtimes[p.client] = privateExecutor{login: currentLogin()}
	if _, err := p.ForkSession(t.Context(), "source"); err != nil || writes.Load() != 1 {
		t.Fatal("explicit retry did not recover", err)
	}
}

func TestLoginSwitchKeepsSessionsAndApprovalsSeparate(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	p := New(config.Config{DataDir: t.TempDir()}, "", events.New())
	writer := func(want string) *rpc.Client {
		backendFixture(t, p, func(m rpc.Message) (any, *rpc.Error) {
			var args struct{ ThreadID string }
			if json.Unmarshal(m.Params, &args) != nil || args.ThreadID != want {
				t.Error("crossed executor boundary", m.Method)
			}
			switch m.Method {
			case "turn/start":
				return map[string]any{}, nil
			case "thread/read":
				return json.RawMessage(`{"thread":{"id":"source","status":{"type":"active"}}}`), nil
			}
			t.Error("unexpected method", m.Method)
			return nil, nil
		})
		return p.client
	}
	old, current := writer("source"), writer("branch")
	p.runtimes = map[*rpc.Client]privateExecutor{old: {}, current: {slot: 1}}
	p.created = map[string]*rpc.Client{"source": old, "branch": current}
	for id, c := range p.created {
		if err := p.Send(t.Context(), id, "fixture"); err != nil {
			t.Fatal(err)
		}
		p.observeFrom(c, rpc.Message{ID: rawJSON(1), Method: "item/commandExecution/requestApproval", Params: rawJSON(map[string]string{"threadId": id})}, nil)
	}
	p.observeFrom(old, rpc.Message{Method: "serverRequest/resolved", Params: json.RawMessage(`{"threadId":"source","requestId":1}`)}, nil)
	p.observeFrom(old, rpc.Message{Method: "thread/closed", Params: json.RawMessage(`{"threadId":"branch"}`)}, nil)
	p.clearRuntime(old)
	approvals := p.Approvals()
	if len(approvals) != 1 || approvals[0].SessionID != "branch" || !p.isCreatedThread("branch") {
		t.Fatal("unrelated executor cleared the branch")
	}
	if err := p.Send(t.Context(), "branch", "fixture"); err != nil {
		t.Fatal(err)
	}
}
