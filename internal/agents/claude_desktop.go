package agents

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

// Desktop's local agent owns a private workspace, permissions and transcript.
// Keep it distinct even when the CLI store contains the same conversation UUID.
const claudeDesktopPrefix = "desktop:"

type claudeDesktopMeta struct {
	SessionID, CLISessionID, Title string
	CreatedAt, LastActivityAt      int64
	IsArchived                     bool
	UserSelectedFolders            []string
}

func (p *Provider) desktopStores() []string {
	// A custom home is an explicit account boundary.
	if p.id != "claude-code" || p.def.Env["CLAUDE_CONFIG_DIR"] != "" || os.Getenv("CLAUDE_CONFIG_DIR") != "" {
		return nil
	}
	return claudeDesktopStores()
}

func (r *claudeRuntime) SessionWriteAccess(ctx context.Context, native string) (provider.WriteAccess, error) {
	if r.historyOnly || strings.HasPrefix(native, claudeDesktopPrefix) {
		return provider.WriteReadOnly, ctx.Err()
	}
	locked, err := r.busyCodeSessions(ctx)
	if err != nil {
		return provider.WriteUnconfirmed, err
	}
	if locked[native] {
		return provider.WriteReadOnly, nil
	}
	return provider.WriteAllowed, ctx.Err()
}

func (r *claudeRuntime) busyCodeSessions(ctx context.Context) (map[string]bool, error) {
	projects, err := r.projects()
	if err != nil {
		return nil, err
	}
	return claudeBusySessions(ctx, filepath.Join(filepath.Dir(projects), "sessions"), true)
}

type desktopVisit func(*os.Root, nativeSession, string) error

// Read only Cowork descriptors and matching transcripts.
func visitClaudeDesktop(ctx context.Context, stores []string, native string, visit desktopVisit) error {
	for _, store := range stores {
		root, err := os.OpenRoot(store)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return errClaudeHistory
		}
		err = scanClaudeDesktop(ctx, root, native, visit)
		root.Close()
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}
func scanClaudeDesktop(ctx context.Context, root *os.Root, native string, visit desktopVisit) error {
	return fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return errClaudeHistory
		}
		depth := strings.Count(path, "/")
		if d.IsDir() {
			if depth >= 2 {
				return fs.SkipDir
			}
			return nil
		}
		if depth != 2 || !d.Type().IsRegular() || !strings.HasPrefix(d.Name(), "local_") || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		local := strings.TrimSuffix(d.Name(), ".json")
		if native != "" && !strings.HasPrefix(native, claudeDesktopPrefix+local+":") {
			return nil
		}
		suffix := strings.TrimPrefix(local, "local_")
		if len(suffix) != 36 || uuid.Validate(suffix) != nil {
			return nil
		}
		f, err := root.Open(filepath.FromSlash(path))
		if err != nil {
			return nil
		}
		var m claudeDesktopMeta
		err = json.NewDecoder(io.LimitReader(f, 4<<20)).Decode(&m)
		f.Close()
		if err != nil || m.IsArchived || m.SessionID != local || len(m.CLISessionID) != 36 || uuid.Validate(m.CLISessionID) != nil {
			return nil
		}
		workspace := filepath.Join(filepath.Dir(filepath.FromSlash(path)), suffix[:8])
		log := filepath.Join(workspace, ".claude", "projects", "session", m.CLISessionID+".jsonl")
		info, err := root.Lstat(log)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return nil
		}
		row := nativeSession{ID: claudeDesktopPrefix + local + ":" + m.CLISessionID, Title: claudeTitle(m.Title), CreatedAt: m.CreatedAt, UpdatedAt: max(info.ModTime().UnixMilli(), m.LastActivityAt), WriteAccess: provider.WriteReadOnly}
		row.RecencyAt = row.UpdatedAt
		for _, folder := range m.UserSelectedFolders {
			if filepath.IsAbs(folder) {
				row.CWD = folder
				break
			}
		}
		if native != "" && row.ID != native {
			return nil
		}
		return visit(root, row, log)
	})
}
