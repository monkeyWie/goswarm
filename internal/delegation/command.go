package delegation

import (
	"context"
	"crypto/sha256"
	"strconv"
	"strings"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/swarm"
)

// Route is a fingerprint of the command arguments. Never retain a shell
// script or task text to establish a parent link.
type Route [sha256.Size]byte

// RunOptions is parsed identically for the CLI, listener and live command.
type RunOptions struct {
	Child     bool
	Device    string
	Agent     string
	Workspace string
	CWD       string
	Model     string
	Effort    string
	Profile   string
}

// SessionCommand is parsed identically for the CLI, listener and live command.
type SessionCommand struct {
	Action    string
	Device    string
	Agent     string
	Session   string
	Workspace string
	CWD       string
	Model     string
	Effort    string
	Turn      string
	After     string
	Turns     int
}

const MaxPlanNodes = 256

func validWorkspace(value string) bool {
	switch value {
	case "auto", "@current", "@device":
		return true
	}
	for selector := range strings.SplitSeq(value, ",") {
		key, ok := strings.CutPrefix(selector, "@repo-")
		if !ok || len(key) != 16 {
			return false
		}
		for _, c := range key {
			if !(c >= 'a' && c <= 'f' || c >= '0' && c <= '9') {
				return false
			}
		}
	}
	return true
}

func validArg(value string) bool {
	v := strings.TrimSpace(value)
	return v != "" && !strings.HasPrefix(v, "--") && !strings.ContainsRune(v, 0)
}

// Only routing data travels in argv. Bind every node to its position in the
// live command, including the immutable revision of each selected profile.
func ValidPlan(args []string) bool {
	if len(args) < 8 || len(args) > 2+MaxPlanNodes*3 || args[0] != "plan" || args[1] != "--child" || (len(args)-2)%3 != 0 {
		return false
	}
	for i := 2; i < len(args); i += 3 {
		if !validWorkspace(args[i+2]) {
			return false
		}
		if args[i] == "--profile" {
			if !swarm.ValidRoute(args[i+1]) {
				return false
			}
		} else if !validArg(args[i]) || !validArg(args[i+1]) {
			return false
		}
	}
	return true
}

func ParseRun(args []string) (RunOptions, bool) {
	var opts RunOptions
	if len(args) < 3 || args[0] != "run" {
		return opts, false
	}
	rest := args[1:]
	if len(rest) > 0 && rest[0] == "--child" {
		opts.Child = true
		rest = rest[1:]
	}
	if len(rest) < 2 {
		return RunOptions{}, false
	}
	if rest[0] == "--profile" {
		if !swarm.ValidRoute(rest[1]) {
			return RunOptions{}, false
		}
		opts.Profile = rest[1]
		rest = rest[2:]
		if len(rest) == 0 {
			return opts, true
		}
		if len(rest) != 2 {
			return RunOptions{}, false
		}
		switch rest[0] {
		case "--workspace":
			if !validArg(rest[1]) {
				return RunOptions{}, false
			}
			if strings.HasPrefix(rest[1], "@") && !validWorkspace(rest[1]) {
				return RunOptions{}, false
			}
			opts.Workspace = rest[1]
			return opts, true
		case "--cwd":
			if opts.Child || !validArg(rest[1]) {
				return RunOptions{}, false
			}
			opts.CWD = rest[1]
			return opts, true
		default:
			return RunOptions{}, false
		}
	}
	if len(rest) < 3 || !validArg(rest[0]) || !validArg(rest[1]) {
		return RunOptions{}, false
	}
	opts.Device, opts.Agent = rest[0], rest[1]
	rest = rest[2:]
	if rest[0] == "--cwd" {
		if opts.Child || len(rest) < 2 || !validArg(rest[1]) {
			return RunOptions{}, false
		}
		opts.CWD = rest[1]
		rest = rest[2:]
	} else {
		if !validArg(rest[0]) || strings.HasPrefix(rest[0], "@") && !validWorkspace(rest[0]) {
			return RunOptions{}, false
		}
		opts.Workspace = rest[0]
		rest = rest[1:]
	}
	if len(rest)%2 != 0 {
		return RunOptions{}, false
	}
	for i := 0; i < len(rest); i += 2 {
		flag, value := rest[i], rest[i+1]
		if !validArg(value) {
			return RunOptions{}, false
		}
		switch {
		case flag == "--profile" && len(rest) == 2 && opts.CWD == "" && swarm.ValidRoute(value):
			opts.Profile = value
		case flag == "--model" && opts.Model == "" && opts.Profile == "":
			opts.Model = strings.TrimSpace(value)
		case flag == "--effort" && opts.Effort == "" && opts.Profile == "":
			opts.Effort = strings.TrimSpace(value)
		default:
			return RunOptions{}, false
		}
	}
	return opts, true
}

func ParseSession(args []string) (SessionCommand, bool) {
	var cmd SessionCommand
	if len(args) < 3 || args[0] != "session" {
		return cmd, false
	}
	cmd.Action = args[1]
	rest := args[2:]
	if cmd.Action == "create" {
		if len(rest) < 3 || !validArg(rest[0]) || !validArg(rest[1]) {
			return SessionCommand{}, false
		}
		cmd.Device, cmd.Agent = rest[0], rest[1]
		rest = rest[2:]
		if rest[0] == "--cwd" {
			if len(rest) < 2 || !validArg(rest[1]) {
				return SessionCommand{}, false
			}
			cmd.CWD = rest[1]
			rest = rest[2:]
		} else {
			if !validArg(rest[0]) || strings.HasPrefix(rest[0], "@") && !validWorkspace(rest[0]) {
				return SessionCommand{}, false
			}
			cmd.Workspace = rest[0]
			rest = rest[1:]
		}
		if len(rest)%2 != 0 {
			return SessionCommand{}, false
		}
		for i := 0; i < len(rest); i += 2 {
			flag, value := rest[i], rest[i+1]
			if !validArg(value) {
				return SessionCommand{}, false
			}
			switch {
			case flag == "--model" && cmd.Model == "":
				cmd.Model = strings.TrimSpace(value)
			case flag == "--effort" && cmd.Effort == "":
				cmd.Effort = strings.TrimSpace(value)
			default:
				return SessionCommand{}, false
			}
		}
		return cmd, true
	}
	switch cmd.Action {
	case "status", "read", "send", "steer", "queue", "wait", "interrupt":
	default:
		return SessionCommand{}, false
	}
	for i := 0; i < len(rest); {
		a := rest[i]
		if !strings.HasPrefix(a, "--") {
			if cmd.Session != "" || !validArg(a) {
				return SessionCommand{}, false
			}
			cmd.Session = a
			i++
			continue
		}
		if i+1 >= len(rest) || !validArg(rest[i+1]) {
			return SessionCommand{}, false
		}
		val := rest[i+1]
		switch {
		case a == "--device" && cmd.Device == "":
			cmd.Device = val
		case a == "--agent" && cmd.Agent == "":
			cmd.Agent = val
		case a == "--turn" && cmd.Turn == "" && cmd.After == "" && (cmd.Action == "steer" || cmd.Action == "queue" || cmd.Action == "wait" || cmd.Action == "interrupt"):
			cmd.Turn = val
		case a == "--after" && cmd.After == "" && cmd.Turn == "" && cmd.Action == "wait":
			cmd.After = val
		case a == "--turns" && cmd.Turns == 0 && cmd.Action == "read":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 || n > 30 {
				return SessionCommand{}, false
			}
			cmd.Turns = n
		case a == "--model" && cmd.Model == "" && cmd.Action == "send":
			cmd.Model = strings.TrimSpace(val)
		case a == "--effort" && cmd.Effort == "" && cmd.Action == "send":
			cmd.Effort = strings.TrimSpace(val)
		default:
			return SessionCommand{}, false
		}
		i += 2
	}
	if cmd.Session == "" {
		return SessionCommand{}, false
	}
	if cmd.Action == "read" && cmd.Turns == 0 {
		cmd.Turns = 3
	}
	return cmd, true
}

func (c SessionCommand) NeedsPrompt() bool {
	return c.Action == "send" || c.Action == "steer" || c.Action == "queue"
}

func (c SessionCommand) WriteAction() bool {
	return c.Action == "create" || c.Action == "send" || c.Action == "steer" || c.Action == "queue" || c.Action == "interrupt"
}

func Continuation(args []string) bool {
	return len(args) == 2 && (args[0] == "retry" || args[0] == "followup") && args[1] != ""
}

// Direct reports Device Link commands. Their stdin carries the exec argv.
func Direct(args []string) bool {
	return len(args) == 2 && args[0] == "exec" || len(args) == 4 && (args[0] == "push" || args[0] == "pull")
}

func CommandRoute(args []string) Route {
	if _, ok := ParseRun(args); ok || ValidPlan(args) || Continuation(args) || len(args) == 3 && args[0] == "match" || Direct(args) {
		return sha256.Sum256([]byte(strings.Join(args, "\x00")))
	}
	if _, ok := ParseSession(args); ok {
		return sha256.Sum256([]byte(strings.Join(args, "\x00")))
	}
	return Route{}
}

func ActiveRoute(item provider.Item) Route {
	if item.Type != "commandExecution" || item.Role != "tool" || (item.Status != "inProgress" && item.Status != "running") {
		return Route{}
	}
	for _, a := range item.Activities {
		if a.Kind != "command" || !strings.Contains(a.Detail, "agent") {
			continue
		}
		if route := literalRoute(a.Detail); route != (Route{}) {
			return route
		}
	}
	return Route{}
}

// Codex reports a command line, while the listener receives argv. A remote
// device ID contains a literal '|' inside quotes. Only an unquoted operator
// separates commands. Read literal arguments without evaluating shell code.
func literalRoute(line string) Route {
	const operators = "|;&<>\r\n"
	var words [4 + MaxPlanNodes*3]string // executable, agent, plan, --child and destination triples
	n := 0
	route := func() Route {
		if n < 4 || n > len(words) || words[1] != "agent" {
			return Route{}
		}
		name := strings.ReplaceAll(words[0], "\\", "/")
		name = name[strings.LastIndexByte(name, '/')+1:]
		if !strings.EqualFold(name, "Goswarm") && !strings.EqualFold(name, "Goswarm.exe") {
			return Route{}
		}
		return CommandRoute(words[2:n])
	}
	for len(line) > 0 {
		line = strings.TrimLeft(line, " \t")
		if line == "" {
			break
		}
		if strings.IndexByte(operators, line[0]) >= 0 {
			if r := route(); r != (Route{}) {
				return r
			}
			n, line = 0, line[1:]
			continue
		}
		var word string
		if q := line[0]; q == '\'' || q == '"' {
			end := strings.IndexByte(line[1:], q)
			if end < 0 {
				return Route{}
			}
			word, line = line[1:1+end], line[2+end:]
		} else {
			end := strings.IndexAny(line, " \t\"'"+operators)
			if end < 0 {
				end = len(line)
			}
			word, line = line[:end], line[end:]
		}
		if line != "" && strings.IndexByte(" \t"+operators, line[0]) < 0 {
			// A concatenated or escaped argument cannot prove a literal route.
			n = len(words) + 1
		}
		if n < len(words) {
			words[n] = word
		}
		n++
	}
	return route()
}

type commandCheckKey struct{}

// CommandCheck travels only through the synchronous in-process transcript
// read. Its result is never serialized or attached to stored history.
type CommandCheck struct {
	Session      string
	Route        Route
	VerifiedTurn string
}

func WithCommandCheck(ctx context.Context, check *CommandCheck) context.Context {
	return context.WithValue(ctx, commandCheckKey{}, check)
}

func CheckFor(ctx context.Context) *CommandCheck {
	check, _ := ctx.Value(commandCheckKey{}).(*CommandCheck)
	return check
}
