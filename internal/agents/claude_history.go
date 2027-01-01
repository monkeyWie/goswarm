package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

var errClaudeHistory = errors.New("无法读取 Claude Code 原会话，请刷新会话列表")

type claudeRecord struct {
	Type, UUID, ParentUUID, SessionID, Cwd, Timestamp, CustomTitle, AITitle, Summary string
	Error                                                                            json.RawMessage
	APIError                                                                         string
	APIErrorStatus                                                                   int
	APIErrorParams                                                                   claudeErrorParams
	IsSidechain, IsMeta, IsApiErrorMessage                                           bool
	Message                                                                          claudeMessage
	ToolUseResult                                                                    json.RawMessage
}

func (r *claudeRuntime) projects() (string, error) {
	return ClaudeProjects(r.host.def.Env)
}

func ClaudeProjects(env map[string]string) (string, error) {
	dir, ok := env["CLAUDE_CONFIG_DIR"]
	if !ok {
		dir = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".claude")
	}
	if !filepath.IsAbs(dir) {
		return "", errClaudeHistory
	}
	return filepath.Join(dir, "projects"), nil
}

// Only direct <project>/<uuid>.jsonl entries are conversations. Nested files
// belong to subagents. Never follow links out of the user's transcript tree.
func (r *claudeRuntime) files(ctx context.Context, visit func(string, string) error) error {
	root, err := r.projects()
	if err != nil {
		return err
	}
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return errClaudeHistory
		}
		if d.IsDir() {
			if path != root && filepath.Dir(path) != root {
				return fs.SkipDir
			}
			return nil
		}
		id, ok := strings.CutSuffix(d.Name(), ".jsonl")
		if !ok || !d.Type().IsRegular() || filepath.Dir(path) == root || len(id) != 36 || uuid.Validate(id) != nil {
			return nil
		}
		return visit(path, id)
	})
}
func (r *claudeRuntime) Discover(ctx context.Context) ([]nativeSession, error) {
	var sessions []nativeSession
	var seen = map[string]bool{}
	// A failed activity check must not hide readable history. Recheck on send.
	locked, activityErr := r.busyCodeSessions(ctx)
	err := visitClaudeDesktop(ctx, r.host.desktopStores(), "", func(_ *os.Root, row nativeSession, _ string) error {
		if len(sessions) >= 10000 {
			return errClaudeHistory
		}
		if !seen[row.ID] {
			sessions = append(sessions, row)
			seen[row.ID] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = r.files(ctx, func(path, id string) error {
		if len(sessions) >= 10000 {
			return errClaudeHistory
		}
		f, err := os.Open(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return errClaudeHistory
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return errClaudeHistory
		}
		row := nativeSession{ID: id, UpdatedAt: info.ModTime().UnixMilli(), RecencyAt: info.ModTime().UnixMilli()}
		row.WriteAccess = provider.WriteAllowed
		if r.historyOnly || activityErr != nil || locked[id] {
			row.WriteAccess = provider.WriteReadOnly
		}
		// Keep enumeration independent of transcript size. Read the first prompt
		// and recent title changes without decoding tool output from the middle.
		var custom, generated string
		const window = 64 << 10
		for _, off := range []int64{0, max(0, info.Size()-window)} {
			scan := bufio.NewScanner(io.NewSectionReader(f, off, window))
			scan.Buffer(nil, window+1)
			for scan.Scan() {
				var m claudeRecord
				if json.Unmarshal(scan.Bytes(), &m) != nil || m.SessionID != id || m.IsSidechain || m.IsMeta {
					continue
				}
				if m.Type == "custom-title" && m.CustomTitle != "" {
					custom = m.CustomTitle
				}
				if m.Type == "ai-title" && m.AITitle != "" {
					generated = m.AITitle
				}
				if m.Type != "user" && m.Type != "assistant" {
					continue
				}
				if row.CWD == "" && filepath.IsAbs(m.Cwd) {
					row.CWD = m.Cwd
				}
				if row.CreatedAt == 0 {
					if t, e := time.Parse(time.RFC3339Nano, m.Timestamp); e == nil {
						row.CreatedAt = t.UnixMilli()
					}
				}
				if row.Title == "" && m.Type == "user" {
					row.Title = claudeText(m.Message.blocks(), true)
				}
			}
			if scan.Err() != nil {
				return errClaudeHistory
			}
			if info.Size() <= window {
				break
			}
		}
		if row.CWD == "" {
			return nil
		}
		if custom != "" {
			row.Title = custom
		} else if generated != "" {
			row.Title = generated
		}
		row.Title = claudeTitle(row.Title)
		sessions = append(sessions, row)
		return nil
	})
	return sessions, err
}

func claudeTitle(text string) string {
	title := []rune(strings.Join(strings.Fields(text), " "))
	if len(title) == 0 {
		return "Claude Code"
	}
	return string(title[:min(len(title), 120)])
}

// CLI slash commands and their local output are persisted as user messages.
// Leave ordinary prose and code samples containing these tags untouched.
func claudeCommand(text string) bool {
	text = strings.TrimSpace(text)
	for _, tag := range []string{"<command-name>", "<command-message>", "<local-command-stdout>", "<local-command-stderr>", "<local-command-caveat>"} {
		if strings.HasPrefix(text, tag) {
			return true
		}
	}
	return false
}

func claudeText(blocks []claudeBlock, user bool) string {
	var out strings.Builder
	for _, b := range blocks {
		if b.Type != "text" {
			continue
		}
		text := b.Text
		if user {
			for strings.HasPrefix(strings.TrimSpace(text), "<system-reminder>") {
				_, rest, ok := strings.Cut(text, "</system-reminder>")
				if !ok {
					break
				}
				text = strings.TrimSpace(rest)
			}
		}
		if user && claudeCommand(text) {
			continue
		}
		out.WriteString(text)
	}
	return out.String()
}

func (r *claudeRuntime) loadHistory(ctx context.Context) error {
	if strings.HasPrefix(r.native, claudeDesktopPrefix) {
		var file *os.File
		err := visitClaudeDesktop(ctx, r.host.desktopStores(), r.native, func(root *os.Root, _ nativeSession, log string) error {
			if file != nil {
				return errClaudeHistory
			}
			var err error
			file, err = root.Open(log)
			if err != nil {
				return errClaudeHistory
			}
			return nil
		})
		if file != nil {
			defer file.Close()
		}
		if err != nil {
			return err
		}
		if file == nil {
			return errClaudeHistory
		}
		return r.replay(ctx, file, r.native[strings.LastIndexByte(r.native, ':')+1:])
	}
	var file string
	err := r.files(ctx, func(path, id string) error {
		if id == r.native {
			file = path
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return err
	}
	if file == "" {
		return errClaudeHistory
	}
	f, err := os.Open(file)
	if err != nil {
		return errClaudeHistory
	}
	defer f.Close()
	return r.replay(ctx, f, r.native)
}

func (r *claudeRuntime) replay(ctx context.Context, f *os.File, sessionID string) error {
	info, err := f.Stat()
	if err != nil || info.Size() > 256<<20 {
		return errClaudeHistory
	}
	turns, err := claudeHistory(ctx, io.LimitReader(f, info.Size()), sessionID, r.cwd)
	if err != nil {
		return err
	}
	p := r.host
	if err := p.retainReplayIDs(ctx, r.localID, turns); err != nil {
		return err
	}
	p.replaceHistory(r.localID, turns)
	p.mu.Lock()
	s := p.sessions[r.localID]
	s.claude.Started = true
	s.claude.Modified = info.ModTime().UnixMilli()
	p.mu.Unlock()
	return nil
}

// Follow the current parent chain. Intermediate attachments and progress
// records may link two visible messages, but are never displayed themselves.
func claudeHistory(ctx context.Context, src io.Reader, id, cwd string) ([]provider.Turn, error) {
	records := map[string]claudeRecord{}
	tip := ""
	scan := bufio.NewScanner(src)
	scan.Buffer(nil, 32<<20)
	for scan.Scan() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var m claudeRecord
		if len(scan.Bytes()) == 0 {
			continue
		}
		if json.Unmarshal(scan.Bytes(), &m) != nil || len(records) >= 100000 {
			return nil, errClaudeHistory
		}
		if m.UUID == "" || m.IsSidechain || m.SessionID != id {
			continue
		}
		if m.Type == "user" || m.Type == "assistant" {
			tip = m.UUID
		} else {
			m.Message = claudeMessage{}
		}
		records[m.UUID] = m
	}
	if scan.Err() != nil || tip == "" {
		return nil, errClaudeHistory
	}
	var chain []string
	for tip != "" {
		m, ok := records[tip]
		if !ok {
			break
		}
		if len(chain) >= len(records) {
			return nil, errClaudeHistory
		}
		chain = append(chain, tip)
		tip = m.ParentUUID
	}
	slices.Reverse(chain)
	var turns []provider.Turn
	tools := claudeTools{}
	for _, key := range chain {
		m := records[key]
		if m.IsMeta || m.Type != "user" && m.Type != "assistant" {
			continue
		}
		blocks := m.Message.blocks()
		text := claudeText(blocks, m.Type == "user")
		stamp, _ := time.Parse(time.RFC3339Nano, m.Timestamp)
		var ms *int64
		if !stamp.IsZero() {
			ms = ptr(stamp.UnixMilli())
		}
		if m.Type == "user" && text != "" {
			user := provider.Item{ID: m.UUID, Type: "userMessage", Role: "user", Text: text, TimestampMS: ms}
			turns = append(turns, provider.Turn{ID: m.UUID, Status: "completed", Items: []provider.Item{user}})
		}
		if len(turns) == 0 {
			continue
		}
		t := &turns[len(turns)-1]
		if ms != nil {
			t.RecencyAt = max(t.RecencyAt, *ms)
		}
		if m.Type == "assistant" {
			// A retry can replace a synthetic error with a real answer. Never
			// install historical rate windows into the current login's Usage.
			var kind string
			if len(m.Error) > 0 {
				_ = json.Unmarshal(m.Error, &kind)
			}
			if m.IsApiErrorMessage || kind != "" || m.APIError != "" || m.APIErrorStatus >= 400 {
				failure := claudeRejection{
					Kind: kind, API: m.APIError, Status: m.APIErrorStatus,
					Reason: m.APIErrorParams.Reason, LimitLine: isClaudeLimitLine(text),
				}
				t.Status, t.FailureCode = "failed", failure.code(m.APIErrorParams.Rate)
				continue
			}
			t.Status, t.FailureCode = "completed", ""
		}
		if m.Type == "assistant" && text != "" {
			t.Items = append(t.Items, provider.Item{ID: m.UUID, Type: "agentMessage", Role: "assistant", Text: text, TimestampMS: ms})
		}
		for _, b := range blocks {
			if item, ok := tools.item(b, m.ToolUseResult, []string{cwd}); ok {
				upsertTool(t, item)
			}
		}
	}
	if len(turns) == 0 {
		return nil, errClaudeHistory
	}
	return turns, nil
}
