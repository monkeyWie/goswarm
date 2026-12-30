//go:build unix || windows

package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestClaudeSessionRemoval(t *testing.T) {
	ctx := t.Context()
	config, work := t.TempDir(), t.TempDir()
	project := filepath.Join(config, "projects", "fixture")
	write := func(path string, v any) {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	record := func(id string) any {
		return map[string]any{"type": "user", "uuid": uuid.NewString(), "sessionId": id, "cwd": work, "message": map[string]string{"content": "sample"}}
	}
	id, other := uuid.NewString(), uuid.NewString()
	log, kept := filepath.Join(project, id+".jsonl"), filepath.Join(project, other+".jsonl")
	child := filepath.Join(project, id, "subagents", "agent-fixture.jsonl")
	write(log, record(id))
	write(kept, record(other))
	write(child, record(id))
	def := Catalog(nil)["claude-code"]
	def.Env = map[string]string{"CLAUDE_CONFIG_DIR": config}
	p := New(ctx, "claude-code", def, t.TempDir(), nil)
	defer p.Close()
	r := &claudeRuntime{host: p}
	p.enabled = true
	p.probe = r
	p.caps = r.Capabilities()
	p.caps.SessionDetach = true
	page, err := p.Sessions(ctx, "")
	if err != nil || len(page.Sessions) != 2 || !p.caps.SessionDelete {
		t.Fatal("discovery", err)
	}
	local := discoveredID(p.id, id)
	if err := p.RemoveSession(ctx, discoveredID(p.id, other), provider.RemovalOptions{}); err != nil {
		t.Fatal(err)
	}
	remove := func() error { return p.RemoveSession(ctx, local, provider.RemovalOptions{DeleteOriginal: true}) }
	refused := func() {
		t.Helper()
		if err := remove(); err == nil {
			t.Fatal("unexpected delete")
		}
		if p.removed[local] || p.sessions[local].removing {
			t.Fatal("refusal hid session")
		}
		for _, path := range []string{log, kept, child} {
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
		}
	}
	duplicate := filepath.Join(config, "projects", "another", id+".jsonl")
	write(duplicate, record(id))
	refused()
	if err := os.Remove(duplicate); err != nil {
		t.Fatal(err)
	}
	write(log, record(other))
	refused()
	write(log, record(id))
	if err := r.deleteSession(ctx, id, t.TempDir()); err == nil {
		t.Fatal("wrong working directory")
	}
	if err := r.deleteSession(ctx, claudeDesktopPrefix+"local_fixture:"+id, work); !errors.Is(err, provider.ErrSessionReadOnly) {
		t.Fatal("Cowork writable")
	}
	r.historyOnly = true
	refused()
	r.historyOnly = false
	{
		pid := os.Getpid()
		registry := filepath.Join(config, "sessions", fmt.Sprintf("%d.json", pid))
		for _, entry := range []string{"claude-desktop-3p", "cli"} {
			write(registry, map[string]any{"pid": pid, "entrypoint": entry, "sessionId": id, "status": "waiting"})
			refused()
		}
		write(registry, map[string]any{"pid": pid, "entrypoint": "claude-desktop", "sessionId": id, "status": "idle"})
	}
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{log, filepath.Join(project, id)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("native data remains", path, err)
		}
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("detached entry lost", err)
	}
	if err := p.discover(ctx); err != nil {
		t.Fatal(err)
	}
	if page, err = p.Sessions(ctx, ""); err != nil || len(page.Sessions) != 0 {
		t.Fatal("removed session reappeared", err)
	}
}

func TestClaudeDeleteRejectsLink(t *testing.T) {
	root, work := t.TempDir(), t.TempDir()
	project := filepath.Join(root, "projects", "fixture")
	if err := os.MkdirAll(project, 0700); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	data, _ := json.Marshal(map[string]string{"type": "user", "sessionId": id, "cwd": work})
	log := filepath.Join(project, id+".jsonl")
	if err := os.WriteFile(log, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(work, filepath.Join(project, id)); err != nil {
		t.Skip(err)
	}
	def := Catalog(nil)["claude-code"]
	def.Env = map[string]string{"CLAUDE_CONFIG_DIR": root}
	r := &claudeRuntime{host: &Provider{def: def}}
	if err := r.deleteSession(t.Context(), id, work); err == nil {
		t.Fatal("followed side directory link")
	}
	if _, err := os.Stat(log); err != nil {
		t.Fatal(err)
	}
}
