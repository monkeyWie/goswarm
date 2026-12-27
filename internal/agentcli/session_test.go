//go:build (darwin && !ios) || (linux && !android)

package agentcli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/delegation"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/swarm"
	"github.com/monkeyWie/goswarm/internal/workspace"
)

type sessionFixtureHub struct {
	mu           sync.Mutex
	devices      []map[string]any
	log          *provider.EventLog
	sessions     map[string]map[string]*fixtureSession // device -> agent:session -> state
	parentPerm   provider.PermissionMode
	parentChild  bool
	cwdValid     map[string]bool
	strictSteers atomic.Int32
	creates      atomic.Int32
	sends        atomic.Int32
	steers       atomic.Int32
	queues       atomic.Int32
	interrupts   atomic.Int32
}

type fixtureSession struct {
	session   provider.Session
	turns     []provider.Turn
	perm      provider.PermissionMode
	approvals []provider.Approval
	queue     *provider.MessageQueue
}

func newSessionFixtureHub() *sessionFixtureHub {
	return &sessionFixtureHub{
		devices: []map[string]any{
			{"id": "local", "connected": true, "name": "Local Mac"},
			{"id": "remote", "connected": true, "name": "Remote Box"},
		},
		log:        provider.NewEventLog(),
		sessions:   map[string]map[string]*fixtureSession{"local": {}, "remote": {}},
		parentPerm: provider.PermissionAsk,
		cwdValid:   map[string]bool{"/work/demo": true},
	}
}

func (h *sessionFixtureHub) put(device, agent string, fs *fixtureSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sessions[device] == nil {
		h.sessions[device] = map[string]*fixtureSession{}
	}
	fs.session.ProviderID = agent
	h.sessions[device][agent+":"+fs.session.ID] = fs
}

func (h *sessionFixtureHub) List() ([]map[string]any, error) {
	return h.devices, nil
}

func (h *sessionFixtureHub) Call(ctx context.Context, target string, r control.Request) (any, error) {
	if target == "local" && r.Session == "parent" {
		switch r.Method {
		case "transcript":
			return provider.Transcript{
				Session: provider.Session{ID: "parent", ProviderID: r.Provider, CWD: "/work/demo", Delegated: h.parentChild},
				Turns:   []provider.Turn{{ID: "parent-turn", Status: "inProgress"}},
			}, nil
		case "composer.settings":
			return []provider.ComposerControl{{
				ID: "permission", Kind: "permission", Selected: string(h.parentPerm), SelectedPermission: h.parentPerm,
				Choices: []provider.ComposerChoice{
					{ID: "read-only", PermissionMode: provider.PermissionReadOnly},
					{ID: "ask", PermissionMode: provider.PermissionAsk},
					{ID: "full", PermissionMode: provider.PermissionFull, FullAccess: true},
				},
			}}, nil
		}
	}
	switch r.Method {
	case "providers":
		return []provider.Status{
			{ID: "codex-app", Name: "Codex", Enabled: true, State: "ready", Capabilities: provider.Capabilities{
				Create: true, Send: true, Steer: true, QueueInput: true, Interrupt: true, History: true, ComposerSettings: true, ProjectList: true, ProjectCreate: true,
			}},
			{ID: "pi", Name: "Pi", Enabled: true, State: "ready", Capabilities: provider.Capabilities{
				Create: true, Send: true, Steer: true, QueueInput: true, Interrupt: true, History: true, ComposerSettings: true,
			}},
			{ID: "claude-code", Name: "Claude Code", Enabled: true, State: "ready", Capabilities: provider.Capabilities{
				Create: true, Send: true, QueueInput: true, Interrupt: true, History: true, ComposerSettings: true,
			}},
		}, nil
	case "directory.list":
		var params struct{ Path string }
		_ = json.Unmarshal(r.Params, &params)
		if !h.cwdValid[params.Path] {
			return nil, errors.New("not found")
		}
		return workspace.FolderPage{Path: params.Path}, nil
	case "directory.workspace":
		return workspace.Folder{Path: "/work/default"}, nil
	case "projects":
		return []provider.Project{{ID: "proj-1", Name: "Demo", Root: "/work/demo"}}, nil
	case "create":
		if r.Delegated {
			return nil, errors.New("unexpected delegated flag on standalone create")
		}
		h.creates.Add(1)
		id := "standalone-" + string(rune('0'+h.creates.Load()))
		fs := &fixtureSession{
			session: provider.Session{ID: id, CWD: r.Options.CWD, Model: r.Options.Model, Status: "idle"},
			perm:    provider.PermissionAsk,
		}
		h.put(target, r.Provider, fs)
		return fs.session, nil
	case "sessions":
		h.mu.Lock()
		defer h.mu.Unlock()
		var out []provider.Session
		for key, fs := range h.sessions[target] {
			if strings.HasPrefix(key, r.Provider+":") {
				out = append(out, fs.session)
			}
		}
		return provider.SessionPage{Sessions: out}, nil
	case "watch":
		if r.Probe {
			return h.log.Probe(ctx, r.Session, r.Epoch, r.After)
		}
		return h.log.Watch(provider.WithLifecycle(ctx), r.Session, r.Epoch, r.After)
	}

	h.mu.Lock()
	fs := h.sessions[target][r.Provider+":"+r.Session]
	h.mu.Unlock()
	if fs == nil {
		return nil, errors.New("session not found")
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	switch r.Method {
	case "transcript":
		turns := fs.turns
		if r.RecentTurns > 0 && len(turns) > r.RecentTurns {
			turns = turns[len(turns)-r.RecentTurns:]
		}
		return provider.Transcript{Session: fs.session, Turns: turns, Queue: fs.queue}, nil
	case "approvals":
		return fs.approvals, nil
	case "composer.settings":
		return []provider.ComposerControl{{
			ID: "permission", Kind: "permission", Selected: string(fs.perm), SelectedPermission: fs.perm,
			Choices: []provider.ComposerChoice{
				{ID: "read-only", PermissionMode: provider.PermissionReadOnly},
				{ID: "ask", PermissionMode: provider.PermissionAsk},
				{ID: "full", PermissionMode: provider.PermissionFull, FullAccess: true},
			},
		}}, nil
	case "composer.configure":
		var change provider.ComposerChange
		_ = json.Unmarshal(r.Params, &change)
		if change.Control == "permission" {
			fs.perm = provider.PermissionMode(change.Value)
		}
		return nil, nil
	case "send":
		if r.Delegated {
			return nil, errors.New("unexpected delegated send")
		}
		h.sends.Add(1)
		turnID := "turn-" + string(rune('0'+len(fs.turns)+1))
		fs.turns = append(fs.turns, provider.Turn{
			ID: turnID, Status: "inProgress",
			Items: []provider.Item{{Role: "user", Text: r.Text}},
		})
		fs.session.ActiveTurnID = turnID
		fs.session.Status = "running"
		return nil, nil
	case "steer":
		if !r.Strict {
			return nil, errors.New("expected strict steer")
		}
		h.strictSteers.Add(1)
		h.steers.Add(1)
		return nil, nil
	case "queue.add":
		h.queues.Add(1)
		if fs.queue == nil {
			fs.queue = &provider.MessageQueue{State: "ready"}
		}
		fs.queue.Messages = append(fs.queue.Messages, provider.QueuedMessage{ID: "q1", Text: r.Text})
		return nil, nil
	case "interrupt":
		h.interrupts.Add(1)
		fs.session.ActiveTurnID = ""
		fs.session.Status = "interrupted"
		if len(fs.turns) > 0 {
			fs.turns[len(fs.turns)-1].Status = "interrupted"
		}
		return nil, nil
	}
	return nil, errors.New("unsupported method: " + r.Method)
}

func TestStandaloneRunAndSessionCreate(t *testing.T) {
	s, _, ctx := eventServer(t)
	h := newSessionFixtureHub()
	s.hub = h

	// Standalone terminal run with --cwd creates a top-level session, no delegation_tasks.
	r := execute([]string{"run", "local", "codex-app", "--cwd", "/work/demo"}, strings.NewReader("hello standalone"))
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	res := r.Result.(map[string]any)
	if res["session"] != "standalone-1" || res["state"] != "submitted" || res["task"] != nil {
		t.Fatalf("unexpected standalone run result: %+v", res)
	}
	var taskCount int
	if err := s.db.QueryRow("SELECT count(*) FROM delegation_tasks").Scan(&taskCount); err != nil || taskCount != 0 {
		t.Fatalf("standalone run wrote delegation_tasks: %d %v", taskCount, err)
	}

	// Standalone terminal run with invalid --cwd fails without creating a session.
	if bad := execute([]string{"run", "local", "codex-app", "--cwd", "/missing"}, strings.NewReader("nope")); bad.Error == "" || h.creates.Load() != 1 {
		t.Fatalf("accepted missing cwd: %+v", bad)
	}
	if bad := execute([]string{"run", "local", "codex-app", "--cwd", "relative/dir"}, strings.NewReader("nope")); bad.Error == "" || h.creates.Load() != 1 {
		t.Fatalf("accepted relative cwd: %+v", bad)
	}

	// Standalone session create (no prompt, no send).
	created := execute([]string{"session", "create", "remote", "pi", "@device"}, nil)
	if created.Error != "" {
		t.Fatal(created.Error)
	}
	cr := created.Result.(map[string]any)
	if cr["session"] != "standalone-2" || cr["state"] != "created" || h.sends.Load() != 1 {
		t.Fatalf("unexpected session create result: %+v", cr)
	}

	// Standalone run from inside a parent session with --profile inherits permission and creates non-child session.
	p, err := swarm.Save(ctx, s.db, swarm.Profile{Name: "Solo", Device: "local", Agent: "codex-app"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(delegation.Environment, delegation.Origin("claude-code", "parent"))
	pr := execute([]string{"run", "--profile", p.Ref(), "--workspace", "@device"}, strings.NewReader("solo task"))
	if pr.Error != "" {
		t.Fatal(pr.Error)
	}
	pres := pr.Result.(map[string]any)
	if pres["session"] != "standalone-3" || pres["inheritedPermission"] != "ask" || pres["task"] != nil {
		t.Fatalf("unexpected standalone profile run: %+v", pres)
	}

	// Delegated child parent is blocked from spawning another standalone session.
	h.parentChild = true
	if blocked := execute([]string{"run", "local", "codex-app", "@device"}, strings.NewReader("nested")); blocked.Error == "" {
		t.Fatal("delegated child spawned another session")
	}
}

func TestCrossSessionControlAndResolution(t *testing.T) {
	s, _, _ := eventServer(t)
	h := newSessionFixtureHub()
	s.hub = h

	h.put("remote", "codex-app", &fixtureSession{
		session: provider.Session{ID: "sess-target", Title: "Target Chat", Status: "completed", Model: "gpt-5.4"},
		perm:    provider.PermissionAsk,
		turns: []provider.Turn{{
			ID: "turn-1", Status: "completed",
			Items: []provider.Item{
				{Role: "user", Text: "first question"},
				{Role: "tool", Text: "secret tool output"},
				{Role: "assistant", Type: "agentMessage", Text: "first answer"},
			},
		}},
	})
	h.put("local", "pi", &fixtureSession{
		session: provider.Session{ID: "sess-high", Title: "Full Access", Status: "idle"},
		perm:    provider.PermissionFull,
	})
	h.put("local", "codex-app", &fixtureSession{
		session: provider.Session{ID: "sess-ro", Title: "Read Only", Status: "idle", WriteAccess: provider.WriteReadOnly},
		perm:    provider.PermissionAsk,
	})
	h.put("local", "codex-app", &fixtureSession{
		session: provider.Session{ID: "sess-dup", Status: "idle"},
		perm:    provider.PermissionAsk,
	})
	h.put("remote", "pi", &fixtureSession{
		session: provider.Session{ID: "sess-dup", Status: "idle"},
		perm:    provider.PermissionAsk,
	})

	// Auto-resolve bare session ID across connected devices (even without DB cache).
	st := execute([]string{"session", "status", "sess-target"}, nil)
	if st.Error != "" {
		t.Fatal(st.Error)
	}
	stm := st.Result.(map[string]any)
	if stm["device"] != "remote" || stm["agent"] != "codex-app" || stm["lastTurn"] != "turn-1" {
		t.Fatalf("unexpected status: %+v", stm)
	}

	// Read excludes raw tool output and returns clean user/assistant messages.
	rd := execute([]string{"session", "read", "sess-target", "--turns", "2"}, nil)
	if rd.Error != "" {
		t.Fatal(rd.Error)
	}
	raw, _ := json.Marshal(rd.Result)
	if strings.Contains(string(raw), "secret tool output") || !strings.Contains(string(raw), "first answer") {
		t.Fatalf("unexpected read output: %s", string(raw))
	}

	// Ambiguous bare session ID requires --device/--agent.
	if amb := execute([]string{"session", "status", "sess-dup"}, nil); amb.Error == "" || !strings.Contains(amb.Error, "Multiple sessions match") {
		t.Fatalf("expected ambiguity error: %+v", amb)
	}
	if disamb := execute([]string{"session", "status", "--device", "remote", "--agent", "pi", "sess-dup"}, nil); disamb.Error != "" {
		t.Fatalf("explicit device/agent failed: %+v", disamb)
	}

	// From inside an active ask-level parent session:
	t.Setenv(delegation.Environment, delegation.Origin("claude-code", "parent"))

	// Self-control is rejected.
	h.put("local", "claude-code", &fixtureSession{session: provider.Session{ID: "parent", Status: "running"}, perm: provider.PermissionAsk})
	if self := execute([]string{"session", "status", "--device", "local", "--agent", "claude-code", "parent"}, nil); self.Error == "" || !strings.Contains(self.Error, "cannot control itself") {
		t.Fatalf("allowed self-control: %+v", self)
	}

	// Permission escalation (ask parent -> full target) is rejected on write.
	if esc := execute([]string{"session", "send", "sess-high"}, strings.NewReader("escalate")); esc.Error == "" || !strings.Contains(esc.Error, "permissions exceed") {
		t.Fatalf("allowed permission escalation: %+v", esc)
	}

	// Read-only target is rejected on write.
	if ro := execute([]string{"session", "send", "sess-ro"}, strings.NewReader("write")); ro.Error == "" || !strings.Contains(ro.Error, "read-only") {
		t.Fatalf("allowed write to read-only session: %+v", ro)
	}

	// Send to idle ask-level target succeeds and returns previousTurn.
	sent := execute([]string{"session", "send", "sess-target"}, strings.NewReader("add tests"))
	if sent.Error != "" {
		t.Fatal(sent.Error)
	}
	sm := sent.Result.(map[string]any)
	if sm["state"] != "submitted" || sm["previousTurn"] != "turn-1" {
		t.Fatalf("unexpected send result: %+v", sm)
	}

	// Sending again while busy is rejected cleanly.
	if busy := execute([]string{"session", "send", "sess-target"}, strings.NewReader("again")); busy.Error == "" || !strings.Contains(busy.Error, "currently running") {
		t.Fatalf("allowed send while busy: %+v", busy)
	}

	// Strict steer & queue succeed while active turn is running.
	steered := execute([]string{"session", "steer", "sess-target", "--turn", "turn-2"}, strings.NewReader("focus on edge cases"))
	if steered.Error != "" || h.strictSteers.Load() != 1 {
		t.Fatalf("steer failed: %+v", steered)
	}
	if wrongTurn := execute([]string{"session", "steer", "sess-target", "--turn", "turn-99"}, strings.NewReader("stale")); wrongTurn.Error == "" {
		t.Fatal("accepted mismatched --turn on steer")
	}
	queued := execute([]string{"session", "queue", "sess-target", "--turn", "turn-2"}, strings.NewReader("then run vet"))
	if queued.Error != "" || h.queues.Load() != 1 {
		t.Fatalf("queue failed: %+v", queued)
	}

	// session wait --after turn-1 waits until turn-2 completes.
	waitDone := make(chan response, 1)
	go func() {
		waitDone <- execute([]string{"session", "wait", "sess-target", "--after", "turn-1"}, nil)
	}()
	time.Sleep(50 * time.Millisecond)
	h.mu.Lock()
	fs := h.sessions["remote"]["codex-app:sess-target"]
	fs.session.ActiveTurnID = ""
	fs.session.Status = "completed"
	fs.turns[1].Status = "completed"
	fs.turns[1].Items = append(fs.turns[1].Items, provider.Item{Role: "assistant", Type: "agentMessage", Text: "tests added"})
	h.mu.Unlock()
	h.log.Publish(provider.StreamEvent{SessionID: "sess-target", Kind: "turn", TurnID: "turn-2", Status: "completed"})

	select {
	case wr := <-waitDone:
		if wr.Error != "" {
			t.Fatal(wr.Error)
		}
		wm := wr.Result.(map[string]any)
		if wm["turn"] != "turn-2" || wm["state"] != "completed" || wm["answer"] != "tests added" {
			t.Fatalf("unexpected wait result: %+v", wm)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("session wait timed out")
	}

	// Steer on idle session is rejected.
	if idleSteer := execute([]string{"session", "steer", "sess-target"}, strings.NewReader("too late")); idleSteer.Error == "" {
		t.Fatal("steered an idle session")
	}

	// Interrupt active turn succeeds.
	h.mu.Lock()
	fs.session.ActiveTurnID = "turn-3"
	fs.session.Status = "running"
	fs.turns = append(fs.turns, provider.Turn{ID: "turn-3", Status: "inProgress"})
	h.mu.Unlock()
	stopRes := execute([]string{"session", "interrupt", "sess-target", "--turn", "turn-3"}, nil)
	if stopRes.Error != "" || h.interrupts.Load() != 1 {
		t.Fatalf("interrupt failed: %+v", stopRes)
	}
}
