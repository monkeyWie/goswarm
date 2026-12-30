//go:build (darwin && !ios) || windows

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

func testClaudeDesktopLocalHistory(t *testing.T, home, store string) {
	ctx := context.Background()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	profile := filepath.Join(store, "profile", "account")
	local, id := uuid.NewString(), uuid.NewString()
	logDir := filepath.Join(profile, local[:8], ".claude", "projects", "session")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path string, data any) {
		b, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	meta := map[string]any{"sessionId": "local_" + local, "cliSessionId": id, "title": "Desktop title", "userSelectedFolders": []string{home}}
	path := filepath.Join(profile, "local_"+local+".json")
	write(path, meta)
	write(filepath.Join(logDir, id+".jsonl"), map[string]any{"uuid": "a", "type": "user", "sessionId": id, "message": map[string]string{"content": "fixture"}})
	write(filepath.Join(profile, local[:8], "audit.jsonl"), map[string]string{"type": "private"})
	def := Catalog(nil)["claude-code"]
	p := New(ctx, "claude-code", def, t.TempDir(), nil)
	p.enabled = true
	p.probe = &claudeRuntime{host: p}
	p.caps = p.probe.Capabilities()
	defer p.Close()
	page, err := p.Sessions(ctx, "")
	if err != nil || len(page.Sessions) != 1 {
		t.Fatal("expected one desktop session", err)
	}
	row := page.Sessions[0]
	if row.SourceKind != "cowork" || row.Title != "Desktop title" || row.CWD != home || row.WriteAccess != provider.WriteReadOnly {
		t.Fatal("missing Desktop metadata")
	}
	tr, err := p.Transcript(ctx, row.ID, "")
	if err != nil || len(tr.Turns) != 1 || tr.Turns[0].Items[0].Text != "fixture" {
		t.Fatal("failed to read Desktop history", err)
	}
	if err = p.Send(ctx, row.ID, "no"); !errors.Is(err, provider.ErrSessionReadOnly) {
		t.Fatal("unexpected write", err)
	}
	if err = p.ConfigureComposer(ctx, row.ID, provider.ComposerChange{Control: "permission", Value: "full"}); !errors.Is(err, provider.ErrSessionReadOnly) {
		t.Fatal("unexpected configure", err)
	}
	meta["isArchived"] = true
	write(path, meta)
	if err = p.discover(ctx); err != nil {
		t.Fatal(err)
	}
	page, err = p.Sessions(ctx, "")
	if err != nil || len(page.Sessions) != 0 {
		t.Fatal("archived conversation remained visible")
	}
}
