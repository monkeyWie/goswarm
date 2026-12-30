//go:build darwin && !ios

package agents

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestClaudeDesktopLocalHistory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	testClaudeDesktopLocalHistory(t, home, filepath.Join(home, "Library", "Application Support", "Claude-3p", "local-agent-mode-sessions"))
}

func TestClaudeCodeResumeAndCoworkReadOnly(t *testing.T) {
	ctx := t.Context()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	base := filepath.Join(home, "Library", "Application Support", "Claude")
	store := filepath.Join(base, "local-agent-mode-sessions")
	profile := filepath.Join(store, "profile", "account")
	local, id := uuid.NewString(), uuid.NewString()
	workspace := filepath.Join(profile, local[:8])
	outputs := filepath.Join(workspace, "outputs")
	log := filepath.Join(workspace, ".claude", "projects", "session", id+".jsonl")
	pid := strconv.Itoa(os.Getpid())
	status := filepath.Join(home, ".claude", "sessions", pid+".json")
	codeLog := filepath.Join(home, ".claude", "projects", "fixture", id+".jsonl")
	command := filepath.Join(base, "claude-code", "2.1.100", "build", "claude.app", "Contents", "MacOS", "claude")
	for _, dir := range []string{filepath.Dir(codeLog), outputs, filepath.Dir(status), filepath.Dir(log), filepath.Dir(command)} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	meta := filepath.Join(profile, "local_"+local+".json")
	write(meta, `{"sessionId":"local_`+local+`","cliSessionId":"`+id+`","cwd":"`+outputs+`","model":"fixture"}`)
	write(log, `{"type":"user","sessionId":"`+id+`","uuid":"initial","message":{"content":"first"}}`)
	def := Catalog(nil)["claude-code"]
	def.Env = map[string]string{"PATH": "/usr/bin:/bin", "STATUS_FILE": status, "PID": pid, "EXPECTED_CWD": outputs, "EXPECTED_ID": id}
	start := func() *Provider {
		p := New(ctx, "claude-code", def, t.TempDir(), nil)
		t.Cleanup(func() { p.Close() })
		if err := p.Start(ctx); err != nil {
			t.Fatal(err)
		}
		return p
	}
	readonly := start()
	page, err := readonly.Sessions(ctx, "")
	if err != nil || len(page.Sessions) != 1 || page.Sessions[0].WriteAccess != provider.WriteReadOnly || readonly.Status(ctx).Capabilities.Create {
		t.Fatal("missing history-only fallback", err)
	}
	sid := page.Sessions[0].ID
	if _, err := readonly.Transcript(ctx, sid, ""); err != nil {
		t.Fatal(err)
	}
	if err := readonly.Send(ctx, sid, "blocked"); !errors.Is(err, provider.ErrSessionReadOnly) {
		t.Fatal(err)
	}
	const fixture = `#!/bin/sh
set -eu
IFS= read -r init
case " $* " in
 *" --no-session-persistence "*) echo '{"type":"control_response","response":{"subtype":"success","request_id":"init"}}'; exit 0;;
esac
[ "$PWD" = "$EXPECTED_CWD" ]
case " $* " in *" --session-id "*|*" --fork-session "*) exit 1;; esac
case " $* " in *" --resume $EXPECTED_ID "*) ;; *) exit 1;; esac
if [ -f conflict ]; then
 printf '{"sessionId":"%s","pid":%s,"entrypoint":"claude-desktop-3p","status":"waiting"}\n' "$EXPECTED_ID" "$PID" > "$STATUS_FILE"
fi
echo '{"type":"control_response","response":{"subtype":"success","request_id":"init"}}'
IFS= read -r msg
case "$msg" in *'"session_id":"'"$EXPECTED_ID"'"'*) ;; *) exit 1;; esac
echo sent >> count
printf '{"session_id":"%s","type":"assistant","message":{"content":"answer"}}\n' "$EXPECTED_ID"
printf '{"session_id":"%s","type":"result","subtype":"success"}\n' "$EXPECTED_ID"
`
	if err := os.WriteFile(command, []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	if claudeDesktopCLI(ctx, store) != "" {
		t.Fatal("unsigned binary accepted")
	}
	// Simulate a successful signature check only for the test executable.
	info, err := os.Stat(command)
	if err != nil {
		t.Fatal(err)
	}
	desktopSignatures.Store(store, desktopSignature{command, info})
	t.Cleanup(func() { desktopSignatures.Delete(store) })
	write(codeLog, `{"type":"user","sessionId":"`+id+`","cwd":"`+outputs+`","uuid":"initial","message":{"content":"code"}}`)
	p := start()
	page, err = p.Sessions(ctx, "")
	if err != nil || len(page.Sessions) != 2 {
		t.Fatal("missing distinct sessions", err)
	}
	if err = p.Send(ctx, sid, "blocked"); !errors.Is(err, provider.ErrSessionReadOnly) {
		t.Fatal("Cowork should stay read only", err)
	}
	sid = discoveredID("claude-code", id)
	if _, err = p.Transcript(ctx, sid, ""); err != nil {
		t.Fatal(err)
	}
	setStatus := func(state string) {
		write(status, `{"sessionId":"`+id+`","pid":`+pid+`,"entrypoint":"claude-desktop-3p","status":"`+state+`"}`)
	}
	for _, state := range []string{"busy", "waiting", "unknown"} {
		setStatus(state)
		if err = p.discover(ctx); err != nil {
			t.Fatal(err)
		}
		if p.sessions[sid].Session.WriteAccess != provider.WriteReadOnly {
			t.Fatal("directory access", state)
		}
		if err := p.Send(ctx, sid, "blocked"); !errors.Is(err, provider.ErrSessionReadOnly) {
			t.Fatal("busy session", err)
		}
	}
	setStatus("idle")
	if err = p.discover(ctx); err != nil || p.sessions[sid].Session.WriteAccess != provider.WriteAllowed {
		t.Fatal("idle session did not unlock", err)
	}
	if err := p.Send(ctx, sid, "second"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		tr, err := p.Transcript(ctx, sid, "")
		return err == nil && len(tr.Turns) == 2 && tr.Session.Status == "completed" && joinedAssistantText(tr.Turns[1].Items) == "answer"
	})
	write(filepath.Join(outputs, "conflict"), "")
	if err := p.Send(ctx, sid, "concurrent"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		tr, err := p.Transcript(ctx, sid, "")
		return err == nil && tr.Session.Status == "failed"
	})
	if b, err := os.ReadFile(filepath.Join(outputs, "count")); err != nil || string(b) != "sent\n" {
		t.Fatal("unexpected submission count")
	}
	if err := os.Remove(status); err != nil {
		t.Fatal(err)
	}
	if access, err := p.SessionWriteAccess(ctx, sid); err != nil || access != provider.WriteAllowed {
		t.Fatal("session did not unlock after Desktop exited", err)
	}
}
