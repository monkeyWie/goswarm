//go:build (darwin && !ios) || (linux && !android)

package agentcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/delegation"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/swarm"
)

type flowHub struct {
	*eventHub
	mu      sync.Mutex
	serial  int
	inputs  map[string]string
	states  map[string]string
	loseAck bool
	moved   atomic.Bool
}

func (h *flowHub) Call(ctx context.Context, target string, r control.Request) (any, error) {
	if r.Session == "parent" && r.Method == "transcript" && h.moved.Load() {
		return provider.Transcript{Session: provider.Session{ID: "parent", CWD: "/changed"}, Turns: []provider.Turn{{ID: "active", Status: "inProgress"}}}, nil
	}
	if r.Method == "projects" || r.Method == "watch" || r.Method == "composer.settings" || r.Session == "parent" || r.Method == "providers" || r.Method == "approvals" {
		return h.eventHub.Call(ctx, target, r)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	switch r.Method {
	case "directory.workspace":
		return map[string]string{"path": "/remote"}, nil
	case "create":
		h.serial++
		return provider.Session{ID: fmt.Sprint("child-", h.serial)}, nil
	case "send":
		if _, exists := h.inputs[r.Session]; exists || !r.Delegated {
			return nil, errors.New("unexpected send")
		}
		h.sent.Add(1)
		h.inputs[r.Session] = r.Text
		h.states[r.Session] = "inProgress"
		if h.loseAck {
			return nil, errors.New("acknowledgement lost")
		}
		return nil, nil
	case "transcript":
		prompt := h.inputs[r.Session]
		return provider.Transcript{Session: provider.Session{ID: r.Session}, Turns: []provider.Turn{{ID: "t" + r.Session, Status: h.states[r.Session], Items: []provider.Item{
			{Role: "user", Text: prompt}, {Role: "tool", Text: "hidden tool data"}, {Role: "assistant", Type: "agentMessage", Text: "result-" + r.Session},
		}}}}, nil
	case "interrupt":
		h.states[r.Session] = "interrupted"
		h.log.Reset()
		return nil, nil
	}
	return nil, errors.New("unexpected operation")
}

func flowFixture(t *testing.T) (*Server, *flowHub, context.Context) {
	s, f, ctx := eventServer(t)
	h := &flowHub{eventHub: f, inputs: map[string]string{}, states: map[string]string{}}
	s = restartController(t, s, h)
	t.Setenv(delegation.Environment, delegation.Origin("claude-code", "parent"))
	return s, h, ctx
}

func waitNode(t *testing.T, ctx context.Context, s *Server, key, state string) Link {
	t.Helper()
	var snap Snapshot
	var err error
	for {
		prev := snap
		snap, err = s.Watch(ctx, snap.Revision)
		if err != nil {
			t.Fatal(key, state, err, prev.Links)
		}
		for _, l := range snap.Links {
			if l.Node != key {
				continue
			}
			if l.State == state {
				return l
			}
			if !active(l.State) {
				t.Fatalf("node %s was %s, wanted %s: %v", key, l.State, state, s.inspect(ctx, l.ID, false))
			}
		}
	}
}

func (h *flowHub) finish(node Link, status string) {
	h.mu.Lock()
	h.states[node.Session] = status
	h.mu.Unlock()
	h.log.Reset()
}

func sendPlan(t *testing.T, nodes []planNode, profile string) planResult {
	t.Helper()
	argv := []string{"plan", "--child"}
	for i := range nodes {
		if i == 0 && profile != "" {
			argv = append(argv, "--profile", profile, deviceWorkspace)
		} else {
			argv = append(argv, "remote", "codex", deviceWorkspace)
		}
	}
	input, _ := json.Marshal(planInput{Title: "  验证同步功能  ", Nodes: nodes})
	reply := execute(argv, strings.NewReader(string(input)))
	if reply.Error != "" {
		t.Fatal(reply.Error)
	}
	data, _ := json.Marshal(reply.Result)
	var res planResult
	if json.Unmarshal(data, &res) != nil || len(res.Tasks) != len(nodes) || res.Workflow == "" {
		t.Fatal("invalid response")
	}
	return res
}

func TestPlanParallelJoinAndRestart(t *testing.T) {
	s, h, ctx := flowFixture(t)
	h.loseAck = true
	profile, err := swarm.Save(ctx, s.db, swarm.Profile{Name: "Reviewer", Device: "remote", Agent: "codex", Role: "private role"})
	if err != nil {
		t.Fatal(err)
	}
	nodes := []planNode{
		{ID: "review", Title: "审查", Prompt: "private review"},
		{ID: "test", Title: "测试", Prompt: "private test"},
		{ID: "join", Title: "汇总", Prompt: "private join", DependsOn: []string{"test", "review"}},
	}
	h.approval.Store(true)
	plan := sendPlan(t, nodes, profile.Ref())
	review := waitNode(t, ctx, s, "review", "needsApproval")
	test := waitNode(t, ctx, s, "test", "needsApproval")
	join := waitNode(t, ctx, s, "join", "queued")
	if review.WorkflowTitle != "验证同步功能" || test.WorkflowTitle != review.WorkflowTitle || join.WorkflowTitle != review.WorkflowTitle || review.Title != "审查" {
		t.Fatal("missing plan title or changed node title")
	}
	if review.ProfileName != "Reviewer" || len(join.DependsOn) != 2 || join.Session != "" || join.Workflow != plan.Workflow || join.ID != plan.Tasks[2].Task {
		t.Fatal("wrong workflow projection")
	}
	snap, _ := s.Watch(ctx, "")
	body, _ := json.Marshal(snap)
	if strings.Contains(string(body), "private") || !s.RunningParents("claude-code")["parent"] {
		t.Fatal("leaked text or lost running parent")
	}
	h.approval.Store(false)
	h.finish(test, "completed")
	waitNode(t, ctx, s, "test", "completed")
	waitNode(t, ctx, s, "review", "inProgress")
	if h.sent.Load() != 2 {
		t.Fatal("ran join early")
	}
	s = restartController(t, s, h)
	waitNode(t, ctx, s, "review", "inProgress")
	waitNode(t, ctx, s, "join", "queued")
	h.finish(review, "completed")
	join = waitNode(t, ctx, s, "join", "inProgress")
	h.mu.Lock()
	text, role := h.inputs[join.Session], h.inputs[review.Session]
	h.mu.Unlock()
	if !strings.Contains(role, "private role") || !strings.Contains(text, "result-"+test.Session) || !strings.Contains(text, "result-"+review.Session) || strings.Contains(text, "hidden tool data") || strings.Contains(text, "private role") {
		t.Fatal("incorrect data transfer")
	}
	h.finish(join, "completed")
	waitNode(t, ctx, s, "join", "completed")
	if reply := s.wait(ctx, join.ID); reply.Error != "" || reply.Result.(taskResult).Answer != "result-"+join.Session {
		t.Fatal("wrong join result")
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM delegation_nodes WHERE pending IS NOT NULL").Scan(&n); err != nil || n != 0 {
		t.Fatal("retained queued prompt", err)
	}
	s = restartController(t, s, h)
	if restored := waitNode(t, ctx, s, "join", "completed"); restored.WorkflowTitle != "验证同步功能" {
		t.Fatal("lost plan title on restart")
	}
	if h.sent.Load() != 3 || s.activityLockedForTest().Running != 0 {
		t.Fatal("duplicated submission on restore")
	}
}

func (s *Server) activityLockedForTest() activity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activityLocked()
}

func TestPlanFailureAndCancellation(t *testing.T) {
	s, h, ctx := flowFixture(t)
	sendPlan(t, []planNode{
		{ID: "bad", Title: "A", Prompt: "a"},
		{ID: "blocked", Title: "B", Prompt: "b", DependsOn: []string{"bad"}},
		{ID: "independent", Title: "C", Prompt: "c"},
		{ID: "cancel", Title: "D", Prompt: "d", DependsOn: []string{"independent"}},
		{ID: "skip", Title: "E", Prompt: "e", DependsOn: []string{"cancel"}},
	}, "")
	bad := waitNode(t, ctx, s, "bad", "inProgress")
	independent := waitNode(t, ctx, s, "independent", "inProgress")
	cancel := waitNode(t, ctx, s, "cancel", "queued")
	if reply := s.inspect(ctx, cancel.ID, true); reply.Error != "" || reply.Result.(taskResult).State != "cancelled" {
		t.Fatal(reply)
	}
	waitNode(t, ctx, s, "skip", "blocked")
	h.finish(bad, "failed")
	b := waitNode(t, ctx, s, "blocked", "blocked")
	if reply := s.wait(ctx, b.ID); reply.Error != "" || reply.Result.(taskResult).State != "blocked" {
		t.Fatal(reply)
	}
	h.finish(independent, "completed")
	waitNode(t, ctx, s, "independent", "completed")
	s = restartController(t, s, h)
	waitNode(t, ctx, s, "blocked", "blocked")
	waitNode(t, ctx, s, "cancel", "cancelled")
	if h.sent.Load() != 2 {
		t.Fatal("started invalid branch")
	}
}

func TestPlanTitle(t *testing.T) {
	r := request{Args: []string{"plan", "--child", "remote", "codex", "auto", "remote", "codex", "auto"}}
	for _, title := range []string{"", "  ", "a\nb", "a\u2028b", strings.Repeat("测", 61), strings.Repeat("测", 60)} {
		input, err := json.Marshal(planInput{Title: title, Nodes: []planNode{
			{ID: "a", Title: "First", Prompt: "one"}, {ID: "b", Title: "Second", Prompt: "two"},
		}})
		if err != nil {
			t.Fatal(err)
		}
		r.Prompt = string(input)
		_, err = parsePlan(r)
		if (err == nil) != (title == strings.Repeat("测", 60)) {
			t.Fatalf("unexpected validation for %q: %v", title, err)
		}
	}
}

func TestPlanValidation(t *testing.T) {
	s, h, ctx := flowFixture(t)
	for _, tc := range []struct {
		id   string
		deps []string
		back bool
	}{
		{"a", nil, false}, {"b", []string{"a", "a"}, false}, {"b", []string{"z"}, false}, {"b", []string{"a"}, true}, {"b", []string{"b"}, false},
	} {
		nodes := []planNode{{ID: "a", Title: "A", Prompt: "a"}, {ID: tc.id, Title: "B", Prompt: "b", DependsOn: tc.deps}}
		if tc.back {
			nodes[0].DependsOn = []string{"b"}
		}
		data, _ := json.Marshal(planInput{Title: "  验证同步功能  ", Nodes: nodes})
		r := request{Args: []string{"plan", "--child", "remote", "codex", "auto", "remote", "codex", "auto"}, Prompt: string(data), Origin: delegation.Origin("claude-code", "parent")}
		if reply := s.plan(ctx, r); reply.Error == "" {
			t.Fatal("accepted invalid graph", tc)
		}
	}
	if snap, _ := s.Watch(ctx, ""); len(snap.Links) != 0 || h.sent.Load() != 0 {
		t.Fatal("partial plan")
	}
}

func TestPlanRecheckDestination(t *testing.T) {
	for _, scenario := range []string{"changed workspace", "stale profile", "changed input"} {
		t.Run(scenario, func(t *testing.T) {
			s, h, ctx := flowFixture(t)
			p, err := swarm.Save(ctx, s.db, swarm.Profile{Name: "Worker", Agent: "codex", Device: "remote"})
			if err != nil {
				t.Fatal(err)
			}
			sendPlan(t, []planNode{{ID: "last", Title: "Implement", Prompt: "implement", DependsOn: []string{"first"}}, {ID: "first", Title: "Design", Prompt: "design"}}, p.Ref())
			first := waitNode(t, ctx, s, "first", "inProgress")
			waitNode(t, ctx, s, "last", "queued")
			switch scenario {
			case "changed workspace":
				h.moved.Store(true)
			case "stale profile":
				p.Role = "new instructions"
				if _, err := swarm.Save(ctx, s.db, p); err != nil {
					t.Fatal(err)
				}
			case "changed input":
				h.mu.Lock()
				h.inputs[first.Session] = "takeover"
				h.mu.Unlock()
			}
			h.finish(first, "completed")
			state := "unsent"
			if scenario == "changed input" {
				state = "blocked"
			}
			last := waitNode(t, ctx, s, "last", state)
			if r := s.inspect(ctx, last.ID, false); r.Result.(taskResult).Problem == "" || h.sent.Load() != 1 {
				t.Fatal("unsafe release", r)
			}
		})
	}
}

func TestPlanPermissionCeiling(t *testing.T) {
	for _, tc := range []struct{ before, after, want provider.PermissionMode }{
		{provider.PermissionFull, provider.PermissionReadOnly, provider.PermissionReadOnly},
		{provider.PermissionAsk, provider.PermissionFull, provider.PermissionAsk},
		{provider.PermissionAcceptEdits, provider.PermissionAutoReview, provider.PermissionAsk},
		{provider.PermissionFull, "", ""},
	} {
		if mode := planPermission(tc.before, tc.after); mode != tc.want {
			t.Fatal(tc, mode)
		}
	}
}

// Exercise the actual listener, durable reservations and lifecycle watchers
// without submitting any work to a real Agent.
func TestFullSwarm(t *testing.T) {
	s, h, _ := flowFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	const count = 256
	nodes := make([]planNode, count)
	for i := range nodes {
		nodes[i] = planNode{ID: fmt.Sprintf("n%d", i), Title: "Parallel task", Prompt: strings.Repeat("x", 400)}
	}
	plan := sendPlan(t, nodes, "")
	args := []string{"wait", "--any"}
	for _, job := range plan.Tasks {
		args = append(args, job.Task)
	}
	if !(request{Args: args}).valid() || (request{Args: append(args, "overflow")}).valid() {
		t.Fatal("unexpected wait batch limit")
	}
	var snap Snapshot
	for {
		var err error
		snap, err = s.Watch(ctx, snap.Revision)
		if err != nil {
			t.Fatal(err)
		}
		started := 0
		for _, l := range snap.Links {
			if !l.Active {
				t.Fatalf("unexpected %s state for %s", l.State, l.Node)
			}
			if l.State == "inProgress" {
				started++
			}
		}
		if started == count {
			break
		}
	}
	if h.sent.Load() != count {
		t.Fatal("not all children started")
	}
	if r := execute([]string{"run", "--child", "remote", "codex", "project"}, strings.NewReader("extra")); !strings.Contains(r.Error, "task limit") || h.sent.Load() != count {
		t.Fatalf("overflow: %v", r.Error)
	}
	h.finish(snap.Links[0], "completed")
	if reply := execute(args, strings.NewReader("")); reply.Error != "" || reply.Result.(map[string]any)["task"] != snap.Links[0].ID {
		t.Fatalf("waiting for full plan: %v", reply)
	}
	launch(t)
	if h.sent.Load() != count+1 {
		t.Fatal("completion did not release capacity")
	}
	s = restartController(t, s, h)
	restored, err := s.Watch(ctx, "")
	if err != nil || len(restored.Links) != count+1 || h.sent.Load() != count+1 {
		t.Fatalf("restored %d links, %d sends: %v", len(restored.Links), h.sent.Load(), err)
	}
}

// Shutdown can cancel a completed prerequisite's monitor before the scheduler
// for a queued sibling has noticed cancellation.
func TestPlanShutdownKeepsPrerequisites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		life, cancel := context.WithCancel(t.Context())
		join := task{state: "queued", node: &nodeMeta{Workflow: "plan", Key: "join", DependsOn: []string{"test", "review"}}}
		s := &Server{changed: make(chan struct{}), tasks: map[string]task{
			"test":   {state: "completed", node: &nodeMeta{Workflow: "plan", Key: "test"}},
			"review": {state: "inProgress", node: &nodeMeta{Workflow: "plan", Key: "review"}},
			"join":   join,
		}}
		s.expireTask(life, "test", time.Now().Add(taskLifetime))
		cancel()
		synctest.Wait()
		if _, wait, problem := s.dependencies(reservation{id: "join", task: join}); problem != "" || wait == nil {
			t.Fatalf("shutdown invalidated queued join: %s", problem)
		}
	})
}
