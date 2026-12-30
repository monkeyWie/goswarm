package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestClaudeDesktopLocalHistory(t *testing.T) {
	for _, name := range []string{`Claude-Data\claude_pzs8sxrjxfjjc`, "Claude-3p"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("USERPROFILE", home)
			t.Setenv("LOCALAPPDATA", home)
			t.Setenv("APPDATA", filepath.Join(home, "roaming"))
			testClaudeDesktopLocalHistory(t, home, filepath.Join(home, name, "local-agent-mode-sessions"))
		})
	}
}

func TestClaudeDesktopWindowsAccess(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("APPDATA", filepath.Join(root, "roaming"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	store := filepath.Join(root, "Claude-3p", "local-agent-mode-sessions")
	bin := filepath.Join(root, "Claude-3p", "claude-code", "2.1.358", "build", "claude.exe")
	sessions := filepath.Join(root, "sessions")
	for _, dir := range []string{store, filepath.Dir(bin), sessions} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(bin, []byte("unsigned"), 0600); err != nil {
		t.Fatal(err)
	}
	def := Catalog(nil)["claude-code"]
	def.Env = map[string]string{"PATH": root}
	p := New(ctx, "claude-code", def, t.TempDir(), nil)
	defer p.Close()
	if cmd, ro, err := p.installation(ctx); err != nil || !ro || cmd != "" {
		t.Fatal("unsigned CLI must leave history read-only", cmd, ro, err)
	}
	p.def.Env["CLAUDE_CONFIG_DIR"] = root
	if len(p.desktopStores()) != 0 {
		t.Fatal("custom account included Desktop stores")
	}
	r := &claudeRuntime{host: p}
	id := uuid.NewString()
	pid := os.Getpid()
	path := filepath.Join(sessions, fmt.Sprintf("%d.json", pid))
	for _, status := range []string{"busy", "waiting", "unknown", "idle"} {
		data := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"entrypoint":"claude-desktop-3p","status":%q}`, pid, id, status)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		want := provider.WriteReadOnly
		if status == "idle" {
			want = provider.WriteAllowed
		}
		if got, err := r.SessionWriteAccess(ctx, id); err != nil || got != want {
			t.Fatal(status, got, err)
		}
		if got, err := r.SessionWriteAccess(ctx, uuid.NewString()); err != nil || got != provider.WriteAllowed {
			t.Fatal("blocked independent session")
		}
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := r.SessionWriteAccess(ctx, id); err == nil || got != provider.WriteUnconfirmed {
		t.Fatal("accepted incomplete registry")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got, err := r.SessionWriteAccess(ctx, id); err != nil || got != provider.WriteAllowed {
		t.Fatal("session remained locked")
	}
}
