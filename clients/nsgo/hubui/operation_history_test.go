package hubui

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"github.com/monkeyWie/goswarm/pkg/persistence"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type historyFeed struct{ API }

func (f historyFeed) Call(ctx context.Context, m string, p Object, target string, r Object) (any, error) {
	if m != "client.call" || str(r, "method") != control.OperationHistory {
		return f.API.Call(ctx, m, p, target, r)
	}
	op := Object{"parentAgent": str(r, "provider"), "parentSession": str(r, "session"), "parentTurn": "fixture", "target": "remote", "kind": "exec", "state": "completed", "name": "test", "id": "second", "order": 2}
	if str(r, "cursor") == "" {
		return Object{"operations": []Object{op}, "next": "2"}, nil
	}
	op["id"], op["order"] = "first", 1
	return Object{"operations": []Object{op}}, nil
}

func TestOperationHistorySelection(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.api = historyFeed{s.api}
		s.activitySources = map[string]*activitySource{"local": {history: "initial"}}
		s.selected = s.sessions[0]
		s.rebuildMessages()
		return s.workspaceView(cx)
	})
	app.WaitFor("id:device-link-first", 2*time.Second)
	app.Press("id:device-link-toggle-first")
	app.WaitFor("id:device-operation-second", time.Second)
	app.Post(func() { s.selected = nil; s.rebuildMessages(); s.changed() })
	app.WaitForGone("id:device-link-first", time.Second)
	if previewValue(app, func() int { return len(s.operationHistory) }) != 0 {
		t.Fatal("retained history after leaving session")
	}
	app.Post(func() { s.selected = s.sessions[0]; s.rebuildMessages(); s.changed() })
	app.WaitFor("id:device-link-first", 2*time.Second)
}

type cachedActivityFeed struct {
	API
	db      *appdb.Handle
	updates chan Object
	ops     []Object
}

func (*cachedActivityFeed) CanHost() bool { return false }

func (f *cachedActivityFeed) SaveList(ctx context.Context, k persistence.Session, kind persistence.ReadKind, list []persistence.Object) error {
	return f.db.SaveList(ctx, k, kind, list)
}

func (f *cachedActivityFeed) LoadList(ctx context.Context, k persistence.Session, kind persistence.ReadKind) ([]persistence.Object, error) {
	return f.db.LoadList(ctx, k, kind)
}

func (f *cachedActivityFeed) Call(ctx context.Context, method string, params Object, target string, req Object) (any, error) {
	if method == "client.call" && target == "remote" {
		switch str(req, "method") {
		case control.AgentActivityWatch:
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case batch := <-f.updates:
				return batch, nil
			}
		case control.OperationHistory:
			return Object{"operations": f.ops}, nil
		}
	}
	return f.API.Call(ctx, method, params, target, req)
}

func TestActivityCardsSurviveDisconnectAndOfflineCache(t *testing.T) {
	db, err := appdb.Open(filepath.Join(t.TempDir(), "controller.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	updates := make(chan Object, 4)
	op := Object{
		"id": "op-1", "parentAgent": "codex-app", "parentSession": "review", "parentTurn": "fixture",
		"kind": "exec", "target": "other", "deviceName": "Build Box", "platform": "linux",
		"name": "go", "state": "completed", "exitCode": 0, "order": 1, "created": 1000, "finished": 1500,
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.api = &cachedActivityFeed{API: s.api, db: db, updates: updates, ops: []Object{op}}
		s.selected = s.sessions[1]
		s.selected["providerId"] = "codex-app"
		s.target = "remote"
		s.transcript = Object{"turns": []Object{{"id": "fixture", "status": "inProgress", "items": []Object{
			{"id": "q", "role": "user", "text": "执行设计与远程检查。"},
			{"id": "a", "role": "assistant", "text": "已提交子任务并运行远程命令。"},
		}}}}
		s.rebuildMessages()
		s.observeAgentActivity()
		return s.workspaceView(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Locale: "zh-CN", Idiom: core.IdiomPhone}))

	updates <- Object{
		"revision": "rev-1",
		"history":  "hist-1",
		"links": []Object{
			{
				"id": "active-child", "profileName": "最强大脑", "parentAgent": "codex-app", "parentSession": "review", "parentTurn": "fixture",
				"target": "local", "agent": "codex-app", "session": "child-1", "state": "inProgress", "active": true, "created": 1000,
			},
			{
				"id": "done-child", "profileName": "代码审查", "parentAgent": "codex-app", "parentSession": "review", "parentTurn": "fixture",
				"target": "local", "agent": "claude-code", "session": "child-2", "state": "completed", "active": false, "created": 2000,
			},
		},
	}

	app.WaitFor("id:delegation-active-child >> text:运行中", 3*time.Second)
	app.WaitFor("id:delegation-done-child >> text:代码审查", 2*time.Second)
	app.WaitFor("id:device-link-op-1 >> text:Build Box", 2*time.Second)

	// Wait until both controller caches have persisted.
	app.WaitUntil(2*time.Second, func() bool {
		links, _ := db.LoadList(context.Background(), persistence.Session{Env: "remote"}, persistence.ActivityLinkList)
		ops, _ := db.LoadList(context.Background(), persistence.Session{Env: "remote", Provider: "codex-app", ID: "review"}, persistence.OperationList)
		return len(links) == 2 && len(ops) == 1
	})

	// Simulate transient network disconnect: cards must remain visible.
	app.Post(func() {
		s.devices[1]["connected"] = false
		s.observeAgentActivity()
		s.changed()
	})
	app.WaitFor("id:delegation-active-child >> text:重新连接中", 2*time.Second)
	app.Find("id:delegation-done-child >> text:代码审查")
	app.Find("id:device-link-op-1 >> text:Build Box")

	// Navigate to the child session while disconnected: return-to-parent card must remain visible.
	app.Post(func() {
		s.selected = Object{"id": "child-1", "deviceId": "remote", "providerId": "codex-app", "title": "最强大脑"}
		s.target = "remote"
		s.transcript = Object{"turns": []Object{{"id": "child-turn", "status": "completed", "items": []Object{{"id": "c1", "role": "assistant", "text": "设计完成。"}}}}}
		s.rebuildMessages()
		s.changed()
	})
	app.WaitFor("id:delegation-active-child >> text:返回主会话", 2*time.Second)

	// Cold offline reopen on a fresh State instance must hydrate cached cards from SQLite.
	offline := startRenderedView(t, func(cx *core.Scope) core.Node {
		st := workspaceLayoutFixture(cx)
		st.devices[1]["connected"] = false
		st.api = &cachedActivityFeed{API: st.api, db: db, updates: make(chan Object)}
		st.selected = st.sessions[1]
		st.selected["providerId"] = "codex-app"
		st.target = "remote"
		st.transcript = Object{"turns": []Object{{"id": "fixture", "status": "completed", "items": []Object{
			{"id": "q", "role": "user", "text": "执行设计与远程检查。"},
			{"id": "a", "role": "assistant", "text": "已提交子任务并运行远程命令。"},
		}}}}
		st.rebuildMessages()
		st.observeAgentActivity()
		return st.workspaceView(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Locale: "zh-CN", Idiom: core.IdiomPhone}))

	offline.WaitFor("id:delegation-active-child >> text:重新连接中", 3*time.Second)
	offline.WaitFor("id:delegation-done-child >> text:代码审查", 2*time.Second)
	offline.WaitFor("id:device-link-op-1 >> text:Build Box", 2*time.Second)

	// Forgetting the remote environment clears its cached cards in SQLite.
	if err := db.ForgetHistory(context.Background(), "remote"); err != nil {
		t.Fatal(err)
	}
	if links, err := db.LoadList(context.Background(), persistence.Session{Env: "remote"}, persistence.ActivityLinkList); err != nil || len(links) != 0 {
		t.Fatalf("links survived ForgetHistory: %v %v", links, err)
	}
	if ops, err := db.LoadList(context.Background(), persistence.Session{Env: "remote", Provider: "codex-app", ID: "review"}, persistence.OperationList); err != nil || len(ops) != 0 {
		t.Fatalf("operations survived ForgetHistory: %v %v", ops, err)
	}
}
