// Package agentcli exposes a small, user-scoped local interface to the running controller.
package agentcli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/monkeyWie/goswarm/internal/delegation"
)

const promptLimit = 64 << 10
const planLimit = 1 << 20
const requestLimit = 3 << 20 // Escaped plan JSON plus literal routes and origin.
const responseLimit = 1 << 20
const timeout = 45 * time.Second

var commands = map[string]int{"exec": 1, "push": 3, "pull": 3, "discover": 0, "devices": 0, "agents": 1, "models": 2, "projects": 2, "match": 2, "run": 3, "retry": 1, "followup": 1, "wait": 1, "status": 1, "cancel": 1, "activity": 0, "fetch": 2}

type request struct {
	Args           []string
	Prompt         string
	Origin, Thread string
}
type response struct {
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

func inputLimit(command string) int {
	if command == "plan" {
		return planLimit
	}
	return promptLimit
}

func (r request) valid() bool {
	if len(r.Args) == 0 {
		return false
	}
	n, ok := commands[r.Args[0]]
	var sessionCmd delegation.SessionCommand
	var isSession bool
	if r.Args[0] == "plan" {
		if !delegation.ValidPlan(r.Args) {
			return false
		}
	} else if r.Args[0] == "wait" && len(r.Args) > 1 && r.Args[1] == "--any" {
		if len(r.Args) < 4 || len(r.Args) > 2+delegation.MaxPlanNodes {
			return false
		}
		seen := map[string]bool{}
		for _, id := range r.Args[2:] {
			if strings.TrimSpace(id) == "" || strings.HasPrefix(id, "--") || seen[id] {
				return false
			}
			seen[id] = true
		}
	} else if r.Args[0] == "run" {
		if _, valid := delegation.ParseRun(r.Args); !valid {
			return false
		}
	} else if r.Args[0] == "session" {
		var valid bool
		sessionCmd, valid = delegation.ParseSession(r.Args)
		if !valid {
			return false
		}
		isSession = true
	} else if !ok || len(r.Args) != n+1 {
		return false
	}
	for i, a := range r.Args[1:] {
		limit := 1024
		if directCommand(r.Args[0]) && i > 0 {
			limit = 8192
		}
		if strings.HasPrefix(a, repoPrefix) || (i > 0 && r.Args[i] == "--cwd") {
			limit = 8192
		}
		if a == "" || len(a) > limit || strings.ContainsRune(a, 0) {
			return false
		}
	}
	// Device Link carries the caller's origin only to place its status in the
	// conversation. An unverified origin never blocks or changes the operation.
	if directCommand(r.Args[0]) {
		if len(r.Origin) > 4096 || len(r.Thread) > 512 {
			return false
		}
		if r.Args[0] == "exec" {
			return len(r.Prompt) <= promptLimit && len(r.Prompt) > 0 && utf8.ValidString(r.Prompt)
		}
		return r.Prompt == ""
	}
	if isSession {
		if len(r.Origin) > 4096 || len(r.Thread) > 512 {
			return false
		}
		if sessionCmd.NeedsPrompt() {
			return strings.TrimSpace(r.Prompt) != "" && len(r.Prompt) <= promptLimit && utf8.ValidString(r.Prompt)
		}
		return r.Prompt == ""
	}
	if r.Args[0] != "plan" && r.Args[0] != "run" && r.Args[0] != "match" && !delegation.Continuation(r.Args) {
		return r.Prompt == "" && r.Origin == "" && r.Thread == ""
	}
	if len(r.Origin) > 4096 || len(r.Thread) > 512 {
		return false
	}
	if r.Args[0] == "match" || r.Args[0] == "retry" {
		return r.Prompt == ""
	}
	return strings.TrimSpace(r.Prompt) != "" && len(r.Prompt) <= inputLimit(r.Args[0]) && utf8.ValidString(r.Prompt)
}

// Run returns before NSGo acquires its single-instance lock or opens a window.
func Run(args []string, in io.Reader, out io.Writer) int {
	r := execute(args, in)
	if json.NewEncoder(out).Encode(r) != nil || r.Error != "" {
		return 1
	}
	return 0
}
func execute(args []string, in io.Reader) response {
	if len(args) == 0 || len(args) == 1 && (args[0] == "--help" || args[0] == "help") {
		return response{Result: []string{
			"exec DEVICE < command.json (Device Link, argv array and optional absolute cwd)", "push DEVICE LOCAL_FILE REMOTE_FILE", "pull DEVICE REMOTE_FILE LOCAL_FILE",
			"discover (connected devices with available Agents)", "devices", "agents DEVICE", "models DEVICE AGENT", "projects DEVICE AGENT",
			"match DEVICE AGENT (read-only remote matches for the verified parent workspace)",
			"run DEVICE AGENT (PROJECT|--cwd ABS|auto|@current|@device|SELECTOR) [--model ID_OR_NAME] [--effort LEVEL] < prompt.txt (create a standalone top-level session and send the first message)",
			"run --profile PROFILE_REF [--workspace WORKSPACE|--cwd ABS] < prompt.txt (create a standalone session from a profile)",
			"run --child DEVICE AGENT (PROJECT|auto|@current|@device|SELECTOR) [--model ID_OR_NAME] [--effort LEVEL] < prompt.txt (create a delegated child task)",
			"run --child --profile PROFILE_REF [--workspace WORKSPACE] < prompt.txt (create a delegated child task from a profile)",
			fmt.Sprintf("plan --child ROUTE ROUTE ... < plan.json (2-%d child routes: DEVICE AGENT WORKSPACE or --profile PROFILE_REF WORKSPACE, 1 MiB plan, 64 KiB per task)", delegation.MaxPlanNodes),
			`plan.json = {"title":"Design and implement a patch","nodes":[{"id":"design","title":"Design","prompt":"Design a patch"},{"id":"code","title":"Implement","dependsOn":["design"],"prompt":"Implement the design"}]}`,
			"session create DEVICE AGENT (PROJECT|--cwd ABS|auto|@current|@device|SELECTOR) [--model ID_OR_NAME] [--effort LEVEL] (create an empty standalone session)",
			"session status [--device DEVICE] [--agent AGENT] SESSION_ID",
			"session read [--device DEVICE] [--agent AGENT] SESSION_ID [--turns N]",
			"session send [--device DEVICE] [--agent AGENT] SESSION_ID [--model ID_OR_NAME] [--effort LEVEL] < prompt.txt",
			"session steer [--device DEVICE] [--agent AGENT] SESSION_ID [--turn TURN] < prompt.txt",
			"session queue [--device DEVICE] [--agent AGENT] SESSION_ID [--turn TURN] < prompt.txt",
			"session wait [--device DEVICE] [--agent AGENT] SESSION_ID [--turn TURN|--after PREV_TURN]",
			"session interrupt [--device DEVICE] [--agent AGENT] SESSION_ID [--turn TURN]",
			fmt.Sprintf("wait TASK | wait --any TASK TASK ... (2-%d distinct child task IDs)", delegation.MaxPlanNodes),
			"retry TASK | followup TASK < prompt.txt | status TASK | fetch TASK ATTACHMENT | cancel TASK",
			"activity (running tasks and waiters)", "install-skill", "uninstall-skill",
		}}
	}
	if len(args) == 1 && (args[0] == "install-skill" || args[0] == "uninstall-skill") {
		path, err := syncSkills(args[0] == "install-skill")
		if err != nil {
			return response{Error: "Could not update every Goswarm Skill entry. Check permissions and existing files."}
		}
		return response{Result: path}
	}
	r := request{Args: args}
	sc, isSession := delegation.ParseSession(args)
	if _, run := delegation.ParseRun(args); run || delegation.ValidPlan(args) || isSession && sc.NeedsPrompt() || len(args) == 2 && (args[0] == "exec" || args[0] == "followup") {
		limit := inputLimit(args[0])
		data, err := io.ReadAll(io.LimitReader(in, int64(limit)+1))
		if err != nil || len(data) > limit {
			if args[0] == "plan" {
				return response{Error: "Provide a plan of at most 1 MiB on stdin."}
			}
			return response{Error: "Provide a task of at most 64 KiB on stdin."}
		}
		r.Prompt = string(data)
	}
	if args[0] == "plan" || args[0] == "run" || args[0] == "match" || args[0] == "session" || delegation.Continuation(args) || delegation.Direct(args) {
		r.Origin = os.Getenv(delegation.Environment)
		if r.Origin == "" {
			r.Thread = os.Getenv("CODEX_THREAD_ID")
		}
	}
	if !r.valid() {
		return response{Error: "Invalid command or missing task on stdin. See Goswarm agent --help."}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := dial(ctx)
	if err != nil {
		return response{Error: "Start Goswarm on this computer and check its local connection."}
	}
	defer conn.Close()
	return exchange(conn, r)
}

func taskReadError(id, message string) response {
	return response{Result: map[string]string{"task": id}, Error: message}
}

func exchange(conn net.Conn, r request) response {
	budget := timeout
	sc, isSession := delegation.ParseSession(r.Args)
	if directCommand(r.Args[0]) || r.Args[0] == "wait" || r.Args[0] == "fetch" || isSession && sc.Action == "wait" {
		budget = taskLifetime
	}
	_ = conn.SetDeadline(time.Now().Add(budget + 3*time.Second))
	var reply response
	payload, err := json.Marshal(r)
	if err != nil || len(payload) >= requestLimit {
		return response{Error: "Request too large. Shorten the input or routes. Nothing was sent."}
	}
	if _, err := conn.Write(append(payload, '\n')); err != nil || json.NewDecoder(io.LimitReader(conn, responseLimit)).Decode(&reply) != nil {
		if isSession {
			if sc.WriteAction() {
				return response{Error: "No confirmed result. Check Goswarm before submitting any further changes."}
			}
			if sc.Action == "wait" {
				return response{Error: "Lost connection to Goswarm while waiting on the session. Check session status before taking further action."}
			}
			return response{Error: "Lost connection to Goswarm. Check that the app is running."}
		}
		switch r.Args[0] {
		case "plan", "run", "retry", "followup", "cancel", "exec", "push", "pull":
			return response{Error: "No confirmed result. Check Goswarm before submitting any further changes."}
		case "wait", "status", "fetch":
			if r.Args[0] == "wait" && r.Args[1] == "--any" {
				return waitAnyReadError(r.Args[2:], "Connection lost. Resume waiting on these same task IDs. Do not resubmit.")
			}
			return taskReadError(r.Args[1], "Lost connection to Goswarm while reading the task. Once reconnected, use agent wait TASK with the original task ID. Do not resubmit.")
		default:
			return response{Error: "Lost connection to Goswarm. Check that the app is running."}
		}
	}
	return reply
}
