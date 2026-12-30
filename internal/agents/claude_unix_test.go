//go:build unix

package agents

import (
	"github.com/monkeyWie/goswarm/internal/provider"
	"os"
	"path/filepath"
	"testing"
)

func TestClaudeDirectProcess(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	command := filepath.Join(dir, "claude")
	fixture := `#!/bin/sh
set -eu
IFS= read -r init
case "$init" in *initialize*) ;; *) exit 1;; esac
echo '{"type":"control_response","response":{"subtype":"success","request_id":"init","response":{"models":[{"value":"default","displayName":"Default","supportedEffortLevels":["high"]}]}}}'
case " $* " in *" --no-session-persistence "*) exit 0;; esac
while [ "$#" -gt 0 ]; do
 case "$1" in
  --session-id) printf '%s' "$2" > native;;
  --resume) [ "$(cat native)" = "$2" ];;
 esac
 shift
done
IFS= read -r msg
echo '{"type":"control_request","request_id":"tool","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"echo example"}}}'
IFS= read -r reply
case "$reply" in *allow*) ;; *) exit 1;; esac
echo '{"type":"stream_event","event":{"delta":{"type":"text_delta","text":"Hello"}}}'
echo '{"type":"assistant","message":{"content":[{"type":"text","text":"Hello"},{"type":"thinking","thinking":"private"}]}}'
printf '{"type":"result","session_id":"%s","subtype":"success"}\n' "$(cat native)"
`
	if err := os.WriteFile(command, []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	def := Catalog(nil)["claude-code"]
	def.Command = command
	def.Env = map[string]string{"CLAUDE_CONFIG_DIR": dir}
	start := func() *Provider {
		p := New(ctx, "claude-code", def, dir, nil)
		if err := p.Start(ctx); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := start()
	s, err := p.Create(ctx, provider.CreateOptions{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err = p.ConfigureComposer(ctx, s.ID, provider.ComposerChange{Control: "effort", Value: "high"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if i == 1 {
			if err = p.Close(); err != nil {
				t.Fatal(err)
			}
			p = start()
			if p.sessions[s.ID].claude.Effort != "high" || !p.sessions[s.ID].claude.Started {
				t.Fatal("lost native settings")
			}
		}
		if err = p.Send(ctx, s.ID, "test"); err != nil {
			t.Fatal(err)
		}
		eventually(t, func() bool { return len(p.Approvals()) == 1 })
		if i == 2 {
			if err = p.Interrupt(ctx, s.ID, ""); err != nil {
				t.Fatal(err)
			}
			eventually(t, func() bool {
				tr, _ := p.Transcript(ctx, s.ID, "")
				return tr.Session.Status == "interrupted" && len(p.Approvals()) == 0
			})
			break
		}
		if err = p.Decide(ctx, p.Approvals()[0].ID, provider.Decision{Decision: "yes"}); err != nil {
			t.Fatal(err)
		}
		eventually(t, func() bool {
			tr, _ := p.Transcript(ctx, s.ID, "")
			return tr.Session.Status == "completed" && len(tr.Turns) == i+1 && joinedAssistantText(tr.Turns[i].Items) == "Hello"
		})
	}
	if err = p.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeProjectModelsFollowLogin(t *testing.T) {
	dir := t.TempDir()
	def := Catalog(nil)["claude-code"]
	def.Command = filepath.Join(dir, "claude")
	def.Env = map[string]string{"CLAUDE_CONFIG_DIR": dir}
	fixture := `#!/bin/sh
set -eu
case " $* " in *" --no-session-persistence "*) ;; *) exit 1;; esac
IFS= read -r init
printf '{"type":"control_response","response":{"subtype":"success","request_id":"init","response":{"models":[{"value":"%s","displayName":"Fixture"}]}}}\n' "$(cat "$CLAUDE_CONFIG_DIR/current")"
`
	if err := os.WriteFile(def.Command, []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	login := func(model string) {
		if err := os.WriteFile(filepath.Join(dir, "current"), []byte(model), 0600); err != nil {
			t.Fatal(err)
		}
	}
	login("first")
	ctx := t.Context()
	p := New(ctx, "claude-code", def, dir, nil)
	defer p.Close()
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	source, err := p.Create(ctx, provider.CreateOptions{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	login("second")
	models, err := p.ProjectModels(ctx, dir)
	if err != nil || len(models) != 1 || models[0].ID != "second" {
		t.Fatal("wrong preview after login", err)
	}
	branch, err := p.Create(ctx, provider.CreateOptions{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{source.ID: "first", branch.ID: "second"} {
		models, err := p.SessionModels(ctx, id)
		if err != nil || len(models) != 1 || models[0].ID != want {
			t.Fatal("wrong session catalogue", err)
		}
	}
}
