package agentcli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/delegation"
	"github.com/monkeyWie/goswarm/internal/device"
	"github.com/monkeyWie/goswarm/internal/provider"
)

type planInput struct {
	Title string     `json:"title"`
	Nodes []planNode `json:"nodes"`
}

type planNode struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	DependsOn []string `json:"dependsOn"`
	Prompt    string   `json:"prompt"`
	Model     string   `json:"model"`
	Effort    string   `json:"effort"`
}

// Stable topology outlives queued instructions. Task handles never appear
// in another Agent's input, even when that Agent depends on their results.
type nodeMeta struct {
	Workflow, WorkflowTitle, Key, Title string
	Order                               int
	DependsOn                           []string
}
type pendingNode struct {
	Args      []string
	Prompt    string
	Mode      provider.PermissionMode
	Workspace [32]byte
}
type reservation struct {
	id      string
	task    task
	pending pendingNode
}
type planHandle struct {
	Node  string `json:"node"`
	Task  string `json:"task"`
	State string `json:"state"`
}
type planResult struct {
	Workflow string       `json:"workflow"`
	Tasks    []planHandle `json:"tasks"`
}

var nodeKey = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_-]{0,31}$")

func validPlanTitle(title string) bool {
	return strings.TrimSpace(title) != "" && utf8.RuneCountInString(title) <= 60 &&
		strings.IndexFunc(title, unicode.IsControl) < 0 && !strings.ContainsAny(title, "\u2028\u2029")
}

func parsePlan(r request) (*planInput, error) {
	var input planInput
	d := json.NewDecoder(strings.NewReader(r.Prompt))
	d.DisallowUnknownFields()
	if !delegation.ValidPlan(r.Args) || len(r.Prompt) > planLimit || d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF || len(input.Nodes)*3+2 != len(r.Args) {
		return nil, fmt.Errorf("Provide 2–%d nodes and one literal device, Agent and workspace per node in the same order.", delegation.MaxPlanNodes)
	}
	if !validPlanTitle(input.Title) {
		return nil, errors.New("Provide a top-level title describing the overall goal in one line of up to 60 characters.")
	}
	input.Title = strings.TrimSpace(input.Title)
	deps := map[string][]string{}
	for i, n := range input.Nodes {
		_, exists := deps[n.ID]
		if !nodeKey.MatchString(n.ID) || exists || strings.TrimSpace(n.Prompt) == "" || strings.ContainsRune(n.Prompt, 0) || len(n.DependsOn) > 4 || !validPlanTitle(n.Title) {
			return nil, errors.New("Each node needs a unique ID, a short display title, a prompt and at most four dependencies.")
		}
		if r.Args[2+i*3] == "--profile" && (n.Model != "" || n.Effort != "") {
			return nil, errors.New("A profile cannot be combined with a model or effort override.")
		}
		deps[n.ID] = n.DependsOn
	}
	// Visiting an unfinished ancestor proves a cycle, including a self-edge.
	seen := map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if done, visiting := seen[id]; visiting {
			return done
		}
		edges, ok := deps[id]
		if !ok {
			return false
		}
		seen[id] = false
		unique := map[string]bool{}
		for _, key := range edges {
			if unique[key] || !visit(key) {
				return false
			}
			unique[key] = true
		}
		seen[id] = true
		return true
	}
	for key := range deps {
		if !visit(key) {
			return nil, errors.New("Missing, repeated or cyclic dependency. No nodes scheduled.")
		}
	}
	return &input, nil
}

func (s *Server) readyAgent(ctx context.Context, target, agent string) bool {
	var agents []provider.Status
	if s.call(ctx, target, control.Request{Method: "providers"}, &agents) != nil {
		return false
	}

	for _, a := range agents {
		if a.ID == agent && a.Enabled && a.Ready() && a.Capabilities.Create && a.Capabilities.Send {
			return true
		}
	}
	return false
}

// Completed handles remain available for status, follow-up and recovery.
// They do not occupy execution slots. Reserve the entire plan atomically.
const maxTaskHandles = 4096
const maxActiveTasks = delegation.MaxPlanNodes

func (s *Server) canStartLocked(count int) bool {
	for _, t := range s.tasks {
		if active(t.state) {
			count++
		}
	}
	return count <= maxActiveTasks
}

func (s *Server) canReserveLocked(count int) bool {
	return len(s.tasks)+count <= maxTaskHandles && s.canStartLocked(count)
}

// Pin the parent workspace before a delayed dispatch. The host still
// revalidates checkout identity at creation, including after a restart.
func planWorkspace(source provider.Session) [32]byte {
	data, _ := json.Marshal([]any{source.CWD, source.ProjectAssigned, source.Project})
	return sha256.Sum256(data)
}

func (s *Server) plan(ctx context.Context, r request) response {
	input, err := parsePlan(r)
	if err != nil {
		return response{Error: err.Error()}
	}
	parent, source := s.parent(ctx, r)
	if parent.session == "" || source.Delegated {
		return response{Error: "A plan requires a verified active parent and literal destinations."}
	}
	mode, err := s.parentPermission(ctx, parent)
	if err != nil {
		return response{Error: err.Error()}
	}
	now := time.Now()
	result := planResult{Workflow: device.Random()}
	jobs := make([]reservation, len(input.Nodes))
	workspaceID := planWorkspace(source)
	for i, n := range input.Nodes {
		route := r.Args[2+3*i : 5+3*i]
		target, agent, workspace := route[0], route[1], route[2]
		args := []string{"run", "--child", target, agent, workspace}
		var name string
		if target == "--profile" {
			p, _, err := s.resolveProfile(ctx, agent, "")
			if err != nil {
				return response{Error: "A profile changed or was removed. Select it again. No nodes scheduled."}
			}
			target, agent, name = p.Device, p.Agent, p.Name
			args = []string{"run", "--child", target, agent, workspace, "--profile", route[1]}
		} else {
			if n.Model != "" {
				args = append(args, "--model", n.Model)
			}
			if n.Effort != "" {
				args = append(args, "--effort", n.Effort)
			}
		}
		if !(request{Args: args, Prompt: n.Prompt}).valid() {
			return response{Error: "Invalid plan route, prompt or settings. No nodes scheduled."}
		}
		meta := &nodeMeta{Workflow: result.Workflow, WorkflowTitle: input.Title, Key: n.ID, Title: strings.TrimSpace(n.Title), DependsOn: n.DependsOn, Order: i}
		t := task{node: meta, profileName: name, parent: parent, state: "queued", created: now, expiry: now.Add(taskLifetime), target: target, agent: agent}
		id := device.Random()
		jobs[i] = reservation{id, t, pendingNode{args, n.Prompt, mode, workspaceID}}
		result.Tasks = append(result.Tasks, planHandle{n.ID, id, t.state})
	}
	s.mu.Lock()
	life := s.delegation
	if life == nil || s.quitting || !s.canReserveLocked(len(jobs)) {
		s.mu.Unlock()
		return response{Error: "Agent Swarm is unavailable or the task limit was reached."}
	}
	// Reserve capacity without exposing an uncommitted graph.
	for _, j := range jobs {
		s.tasks[j.id] = task{target: j.task.target, state: "preparing", expiry: j.task.expiry}
	}
	s.mu.Unlock()
	err = s.savePlan(ctx, jobs)
	s.mu.Lock()
	if err != nil || life.Err() != nil || life != s.delegation {
		for _, j := range jobs {
			delete(s.tasks, j.id)
		}
		s.signalLocked()
		s.mu.Unlock()
		return response{Error: "Could not confirm plan admission. Inspect Goswarm before taking further action."}
	}
	for _, j := range jobs {
		s.tasks[j.id] = j.task
	}
	s.signalLocked()
	s.mu.Unlock()
	for _, j := range jobs {
		if len(j.task.node.DependsOn) == 0 {
			go s.schedule(life, j, &source)
		} else {
			go s.schedule(life, j, nil)
		}
	}
	return response{Result: result}
}
