//go:build (darwin && !ios) || (linux && !android)

package codex

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/events"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/store"
)

func installedRuntimeFixture(t *testing.T) (dir, wrapper string, started func() []string, kill func(string), stopped map[string]bool) {
	t.Helper()
	cli := os.Getenv("GOSWARM_TEST_CODEX_BINARY")
	if cli == "" {
		t.Skip("set GOSWARM_TEST_CODEX_BINARY to an installed CLI with local socket support")
	}
	dir = t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	t.Setenv("OPENAI_API_KEY", "fixture")
	t.Setenv("GOSWARM_FIXTURE_CLI", cli)
	pids := filepath.Join(dir, "started")
	t.Setenv("GOSWARM_FIXTURE_PIDS", pids)
	wrapper = filepath.Join(dir, "cli")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\ncase \" $* \" in *' --listen unix://'* ) echo $$ >> \"$GOSWARM_FIXTURE_PIDS\" ;; esac\nexec \"$GOSWARM_FIXTURE_CLI\" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	started = func() []string {
		data, _ := os.ReadFile(pids)
		return strings.Fields(string(data))
	}
	kill = func(pid string) {
		n, err := strconv.Atoi(pid)
		if err != nil || n <= 1 {
			t.Fatalf("unexpected fixture process %q", pid)
		}
		proc, err := os.FindProcess(n)
		if err == nil {
			_ = proc.Kill()
		}
	}
	stopped = map[string]bool{}
	t.Cleanup(func() {
		for _, pid := range started() {
			if !stopped[pid] {
				kill(pid)
			}
		}
	})
	return
}

func completeFixtureResponse(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range []string{
		`{"type":"response.created","response":{"id":"test"}}`,
		`{"type":"response.output_item.done","item":{"id":"answer","type":"message","role":"assistant","content":[{"type":"output_text","text":"fixture complete"}]}}`,
		`{"type":"response.completed","response":{"id":"test","status":"completed","output":[]}}`,
	} {
		fmt.Fprintf(w, "data: %s\n\n", event)
	}
}

// Exercises the installed transport with an isolated Codex home and a delayed
// local model response. The wrapper records only the fixture server's own PID.
func TestInstalledPrivateRuntimeRetainsTurn(t *testing.T) {
	dir, wrapper, started, kill, stopped := installedRuntimeFixture(t)
	accepted, release := make(chan struct{}, 1), make(chan struct{})
	finish := sync.OnceFunc(func() { close(release) })
	var requests atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		select {
		case accepted <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		completeFixtureResponse(w)
	}))
	defer model.Close()
	defer finish()
	settings := fmt.Sprintf("model = \"fixture\"\nmodel_provider = \"fixture\"\n[model_providers.fixture]\nname = \"Fixture\"\nwire_api = \"responses\"\nbase_url = %q\n", model.URL+"/v1")
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{DataDir: filepath.Join(dir, "hub"), CodexCLI: wrapper}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	connect := func() *Provider {
		p := New(cfg, "", events.New())
		if err := p.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = p.Close() })
		if p.endpoint != "local-socket" {
			t.Fatal("expected persistent runtime")
		}
		return p
	}
	first := connect()
	thread, err := first.Create(ctx, provider.CreateOptions{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Send(ctx, thread.ID, "fixture request"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-accepted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	first.Close()
	second := connect()
	if len(started()) != 1 || second.loadedRuntimeClient(thread.ID) == nil {
		t.Fatal("new controller did not recover original owner")
	}
	if _, err := second.Probe(ctx, thread.ID, "", 0); err != nil {
		t.Fatal(err)
	}
	if !second.isCreatedThread(thread.ID) {
		t.Fatal("original owner did not subscribe to the active turn")
	}
	finish()
	for {
		transcript, err := second.Transcript(ctx, thread.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(transcript.Turns) == 1 && transcript.Turns[0].Status == "completed" {
			found := false
			for _, item := range transcript.Turns[0].Items {
				found = found || item.Text == "fixture complete"
			}
			if !found || requests.Load() != 1 {
				t.Fatal("turn response lost or request replayed")
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
	if err := second.RestartRuntime(ctx); err != nil {
		t.Fatalf("restart reattached executor: %v", err)
	}
	stopped[started()[0]] = true
	if len(started()) != 2 || started()[0] == started()[1] {
		t.Fatal("manual restart reused the old executor")
	}
	if models, err := second.ProjectModels(ctx, dir); err != nil || len(models) == 0 {
		t.Fatalf("new executor has no model catalogue: %v", err)
	}
	second.Close()
	stopped[started()[1]] = true
	kill(started()[1])
	connect()
	if len(started()) != 3 {
		t.Fatal("lost server was not replaced")
	}
}

func TestInstalledPrivateLateFollowUp(t *testing.T) {
	dir, wrapper, started, _, _ := installedRuntimeFixture(t)
	var requests atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		completeFixtureResponse(w)
	}))
	defer model.Close()
	settings := fmt.Sprintf("model = \"fixture\"\nmodel_provider = \"fixture\"\n[model_providers.fixture]\nname = \"Fixture\"\nwire_api = \"responses\"\nbase_url = %q\n", model.URL+"/v1")
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cfg := config.Config{DataDir: filepath.Join(dir, "hub"), CodexCLI: wrapper}
	p := New(cfg, "", events.New())
	defer p.Close()
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	thread, err := p.Create(ctx, provider.CreateOptions{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	waitCompleted := func(count int) provider.Turn {
		t.Helper()
		for {
			history, err := p.Transcript(ctx, thread.ID, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(history.Turns) == count && history.Turns[count-1].Status == "completed" {
				return history.Turns[count-1]
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
	if err := p.Send(ctx, thread.ID, "fixture first"); err != nil {
		t.Fatal(err)
	}
	first := waitCompleted(1)
	if err := p.Steer(provider.WithStrictSteer(ctx), thread.ID, first.ID, "strict"); !errors.Is(err, provider.ErrTurnChanged) {
		t.Fatalf("expected an explicit stale-turn rejection, got %v", err)
	}
	if err := p.Steer(ctx, thread.ID, first.ID, "fixture follow-up"); err != nil {
		t.Fatal(err)
	}
	next := waitCompleted(2)
	deliveries := 0
	for _, item := range next.Items {
		if item.Role == "user" && strings.TrimSpace(item.Text) == "fixture follow-up" {
			deliveries++
		}
	}
	if requests.Load() != 2 || next.ID == first.ID || deliveries != 1 {
		t.Fatalf("expected one new turn, got %d model requests, same turn %t, %d matching inputs", requests.Load(), next.ID == first.ID, deliveries)
	}

	// The phone still shows the first turn as live. The host reattaches to
	// the same executor after another controller has finished the second.
	p.Close()
	p = New(cfg, "", events.New())
	defer p.Close()
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if len(started()) != 1 || p.loadedRuntimeClient(thread.ID) == nil {
		t.Fatal("expected to reconnect to the existing thread")
	}
	db, err := store.Open(filepath.Join(dir, "receipts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	d := control.Dispatcher{Providers: map[string]provider.Provider{thread.ProviderID: p}, Execute: db.Execute}
	phone := control.WithRemoteIdentity(ctx, "phone")
	req := control.Request{ID: "one-press", Method: "steer", Provider: thread.ProviderID,
		Session: thread.ID, Turn: first.ID, Text: "fixture remote follow-up"}
	for range 2 { // A duplicate transport delivery must use the original receipt.
		if resp := d.HandleRemote(phone, req); resp.Error != "" {
			t.Fatalf("remote follow-up rejected: %s %s", resp.Code, resp.Error)
		}
	}
	third := waitCompleted(3)
	deliveries = 0
	for _, item := range third.Items {
		if item.Role == "user" && strings.TrimSpace(item.Text) == req.Text {
			deliveries++
		}
	}
	if requests.Load() != 3 || third.ID == first.ID || third.ID == next.ID || deliveries != 1 {
		t.Fatalf("expected one remote delivery, got %d requests and %d inputs", requests.Load(), deliveries)
	}
}

func TestRestartRejectsUnrelatedSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	// Use a short rendezvous even when the default macOS temp path is long.
	dir, err := os.MkdirTemp("/tmp", "rh-sock-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	target := filepath.Join(dir, "s")
	listener, err := net.Listen("unix", target)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := stopPrivateListener(t.Context(), "codex", path, func() { t.Fatal("unrelated listener was detached") }); !errors.Is(err, errPrivateOwner) {
		t.Fatalf("unexpected identity check: %v", err)
	}
}

// Real app-server, synthetic credentials and loopback-only model. Checking
// thread/fork's model fields alone misses the executor's cached authorization.
func TestInstalledForkUsesCurrentLogin(t *testing.T) {
	dir, wrapper, started, _, _ := installedRuntimeFixture(t)
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("CODEX_API_KEY", "")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	requests := make(chan bool, 12)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- r.Header.Get("Authorization") == "Bearer fixture-new":
		default:
			t.Error("unexpected requests")
		}
		completeFixtureResponse(w)
	}))
	defer model.Close()
	settings := fmt.Sprintf(`model = "fixture"
model_provider = "fixture"
cli_auth_credentials_store = "file"
[model_providers.fixture]
name = "Fixture"
wire_api = "responses"
base_url = %q
requires_openai_auth = true
`, model.URL+"/v1")
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	login := func(name string) {
		path := filepath.Join(dir, "auth.json")
		if err := os.WriteFile(path+".tmp", []byte(`{"auth_mode":"apikey","OPENAI_API_KEY":"fixture-`+name+`"}`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
	}
	connect := func() *Provider {
		p := New(config.Config{DataDir: filepath.Join(dir, "hub"), CodexCLI: wrapper}, "", events.New())
		if err := p.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = p.Close() })
		return p
	}
	send := func(p *Provider, id string, wantNew bool, turns int) {
		t.Helper()
		if err := p.Send(ctx, id, "fixture request"); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-requests:
			if got != wantNew {
				t.Fatal("request used the wrong login")
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		for {
			history, err := p.Transcript(ctx, id, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(history.Turns) == turns && history.Turns[turns-1].Status == "completed" {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal("inherited or completed turns missing")
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
	login("old")
	p := connect()
	source, err := p.Create(ctx, provider.CreateOptions{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	send(p, source.ID, false, 1)
	login("new")
	branch, err := p.ForkSession(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	sourceDir, _ := filepath.EvalSymlinks(source.CWD)
	branchDir, err := filepath.EvalSymlinks(branch.CWD)
	if err != nil || branch.ID == source.ID || branchDir != sourceDir {
		t.Fatalf("lost fork identity or cwd %q, %q", source.CWD, branch.CWD)
	}
	send(p, branch.ID, true, 2)
	send(p, source.ID, false, 2)
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	reconnected := connect()
	send(reconnected, branch.ID, true, 3)
	fresh, err := reconnected.Create(ctx, provider.CreateOptions{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	send(reconnected, fresh.ID, true, 1)
	if len(started()) != 2 || len(requests) != 0 {
		t.Fatal("unexpected executor or replay", len(started()), len(requests))
	}
}
