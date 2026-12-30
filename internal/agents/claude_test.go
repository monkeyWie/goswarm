package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestClaudeHistory(t *testing.T) {
	ctx := t.Context()
	dir, root := t.TempDir(), t.TempDir()
	id := uuid.NewString()
	project := filepath.Join(root, "projects", "project")
	if err := os.MkdirAll(filepath.Join(project, "subagents"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, id+".jsonl")
	record := func(kind, key, parent, text string) string {
		data, _ := json.Marshal(map[string]any{"type": kind, "uuid": key, "parentUuid": parent, "sessionId": id, "cwd": dir, "message": map[string]string{"content": text}})
		return string(data) + "\n"
	}
	content := record("user", "a", "", "<system-reminder>private</system-reminder>Hello") + record("attachment", "b", "a", "hidden") + record("assistant", "c", "b", "old branch") + record("assistant", "d", "b", "current")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "subagents", uuid.NewString()+".jsonl"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	def := Catalog(nil)["claude-code"]
	if def.Protocol != "claude" || def.Command != "claude" || len(def.Env) != 0 {
		t.Fatal("Claude must use its own CLI")
	}
	def.Env = map[string]string{"CLAUDE_CONFIG_DIR": root}
	def.Command = filepath.Join(dir, "missing")
	p := New(ctx, "claude-code", def, t.TempDir(), nil)
	p.enabled = true
	p.probe = &claudeRuntime{host: p}
	defer p.Close()
	page, err := p.Sessions(ctx, "")
	if err != nil || len(page.Sessions) != 1 || page.Sessions[0].Title != "Hello" {
		t.Fatalf("discovery %+v %v", page, err)
	}
	local := page.Sessions[0].ID
	if len(p.sessions[local].Turns) > 0 {
		t.Fatal("eager load")
	}
	tr, err := p.Transcript(ctx, local, "")
	if err != nil || len(tr.Turns) != 1 || joinedAssistantText(tr.Turns[0].Items) != "current" || !p.sessions[local].claude.Started {
		t.Fatalf("history %+v %v", tr, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != content {
		t.Fatal("history read changed native session")
	}
	content += record("user", "e", "d", "followup") + record("assistant", "f", "e", "answer")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Second)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if err := p.discover(ctx); err != nil {
		t.Fatal(err)
	}
	tr, err = p.Transcript(ctx, local, "")
	if err != nil || len(tr.Turns) != 2 || joinedAssistantText(tr.Turns[1].Items) != "answer" {
		t.Fatalf("refresh %+v %v", tr, err)
	}
	if _, err := claudeHistory(ctx, strings.NewReader(content+"{"), id, dir); err == nil {
		t.Fatal("accepted truncated history")
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := p.probe.(*claudeRuntime).Discover(c); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestClaudeAttachmentsAndTools(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(path, []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	blocks, err := claudeContent("prompt", []provider.Attachment{{Name: "sample.txt"}, {Kind: "image", MIME: "image/png"}, {MIME: "application/pdf"}}, []string{path, path, path})
	if err != nil || len(blocks) != 4 {
		t.Fatal("missing attachments", err)
	}
	tools := claudeTools{}
	tools.item(claudeBlock{Type: "tool_use", Name: "Edit", ID: "edit"}, nil, nil)
	patch, _ := json.Marshal(map[string]any{"filePath": path, "structuredPatch": []any{map[string]any{"oldStart": 1, "newStart": 1, "oldLines": 1, "newLines": 1, "lines": []string{"-before", "+after"}}}})
	item, ok := tools.item(claudeBlock{Type: "tool_result", ToolID: "edit"}, patch, []string{dir})
	if !ok || len(item.FileChanges) != 1 || item.Status != "completed" {
		t.Fatal("missing completed edit")
	}
}

func TestClaudeCommandTitleRefresh(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	project := filepath.Join(root, "projects", "example")
	if err := os.MkdirAll(project, 0700); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	path := filepath.Join(project, id+".jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	parent := ""
	for _, text := range []string{"<command-name>/model</command-name><command-message>model</command-message>", "<local-command-stdout>Set model</local-command-stdout>", "hello"} {
		key := uuid.NewString()
		if err = enc.Encode(map[string]any{"type": "user", "uuid": key, "parentUuid": parent, "cwd": root, "sessionId": id, "message": map[string]string{"content": text}}); err != nil {
			t.Fatal(err)
		}
		parent = key
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	def := Catalog(nil)["claude-code"]
	def.Env = map[string]string{"CLAUDE_CONFIG_DIR": root}
	p := New(ctx, "claude-code", def, t.TempDir(), nil)
	defer p.Close()
	p.enabled = true
	p.probe = &claudeRuntime{host: p}
	page, err := p.Sessions(ctx, "")
	if err != nil || len(page.Sessions) != 1 || page.Sessions[0].Title != "hello" {
		t.Fatal("bad title", err)
	}
	row := page.Sessions[0]
	tr, err := p.Transcript(ctx, row.ID, "")
	if err != nil || len(tr.Turns) != 1 || tr.Turns[0].Items[0].Text != "hello" {
		t.Fatal("command metadata appeared in history", err)
	}
	p.sessions[row.ID].Session.Title = "<command-name>/model</command-name>"
	if err = p.discover(ctx); err != nil || p.sessions[row.ID].Session.Title != "hello" {
		t.Fatal("stale title", err)
	}
	if err = p.RenameSession(ctx, row.ID, "mine"); err != nil {
		t.Fatal(err)
	}
	if err = p.discover(ctx); err != nil || p.sessions[row.ID].Session.Title != "mine" {
		t.Fatal("user title overwritten", err)
	}
}
