package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

// Match the Agent SDK's local deleteSession scope. The CLI's rm command
// manages background worktrees and purge targets an entire project.
func (r *claudeRuntime) deleteSession(ctx context.Context, native, cwd string) error {
	if r.historyOnly || strings.HasPrefix(native, claudeDesktopPrefix) {
		return provider.ErrSessionReadOnly
	}
	if len(native) != 36 || uuid.Validate(native) != nil || !filepath.IsAbs(cwd) {
		return errClaudeHistory
	}
	projects, err := r.projects()
	if err != nil {
		return err
	}
	// UUIDs are unique across projects. Refuse duplicates instead of choosing
	// the first file encountered or deriving a path from an untrusted cwd.
	var project string
	err = r.files(ctx, func(path, id string) error {
		if id != native {
			return nil
		}
		if project != "" {
			return errClaudeHistory
		}
		project = filepath.Base(filepath.Dir(path))
		return nil
	})
	if err != nil {
		return err
	}
	if project == "" {
		return errClaudeHistory
	}
	root, err := os.OpenRoot(projects)
	if err != nil {
		return errClaudeHistory
	}
	defer root.Close()
	dir, err := root.Lstat(project)
	if err != nil || !dir.IsDir() {
		return errClaudeHistory
	}
	folder, err := root.OpenRoot(project)
	if err != nil {
		return errClaudeHistory
	}
	defer folder.Close()
	name := native + ".jsonl"
	info, err := folder.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return errClaudeHistory
	}
	f, err := folder.Open(name)
	if err != nil {
		return errClaudeHistory
	}
	valid := claudeTranscriptMatches(ctx, f, native, cwd)
	f.Close()
	if !valid {
		return errClaudeHistory
	}
	busy, err := claudeBusySessions(ctx, filepath.Join(filepath.Dir(projects), "sessions"), false)
	if err != nil {
		return err
	}
	if busy[native] {
		return provider.ErrSessionReadOnly
	}
	side, err := folder.Lstat(native)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || !side.IsDir()) {
		return errClaudeHistory
	}
	now, err := folder.Lstat(name)
	if err != nil || !os.SameFile(info, now) || info.Size() != now.Size() || !info.ModTime().Equal(now.ModTime()) {
		return errClaudeHistory
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := folder.Remove(name); err != nil {
		return errClaudeHistory
	}
	// After unlinking the transcript any failure is a partial mutation.
	if side != nil {
		current, err := folder.Lstat(native)
		if err != nil || !os.SameFile(side, current) || folder.RemoveAll(native) != nil {
			return &removalOutcomeUnknown{errClaudeHistory}
		}
	}
	return nil
}

func claudeTranscriptMatches(ctx context.Context, f *os.File, native, cwd string) bool {
	scan := bufio.NewScanner(io.LimitReader(f, 32<<20))
	scan.Buffer(nil, 32<<20)
	for scan.Scan() {
		if ctx.Err() != nil {
			return false
		}
		var m struct {
			Type, SessionID, Cwd string
			IsSidechain, IsMeta  bool
		}
		if len(scan.Bytes()) == 0 {
			continue
		}
		if json.Unmarshal(scan.Bytes(), &m) != nil {
			return false
		}
		if m.IsSidechain || m.IsMeta || m.Type != "user" && m.Type != "assistant" {
			continue
		}
		return m.SessionID == native && filepath.Clean(m.Cwd) == filepath.Clean(cwd)
	}
	return false
}
