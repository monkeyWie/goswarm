package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/agents"
	"github.com/monkeyWie/goswarm/internal/clienthub"
	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/tokens"
)

func TestEmbeddedExternalTokens(t *testing.T) {
	c, err := config.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	c.ServiceURL = server.URL
	dir := t.TempDir()
	if err = os.Mkdir(filepath.Join(dir, "projects"), 0700); err != nil {
		t.Fatal(err)
	}
	def := config.Agent{Protocol: "claude", Command: "fixture-only", Env: map[string]string{"CLAUDE_CONFIG_DIR": dir}}
	c.Agents = map[string]config.Agent{"claude-code": def}
	now := time.Now()
	line := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"sessionId":"private-id","message":{"role":"assistant","id":"123","model":"demo","content":"private-prompt","usage":{"input_tokens":13,"output_tokens":7}}}`, now.Format(time.RFC3339Nano))
	if err = os.WriteFile(filepath.Join(dir, "projects", "private-name.jsonl"), []byte(line+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	agent := agents.New(t.Context(), "claude-code", def, c.DataDir, nil)
	defer agent.Close()
	host, err := startEmbedded(t.Context(), c, map[string]provider.Provider{"claude-code": agent})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	hub, err := clienthub.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	hub.SetLocal(host, "Fixture")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	q := tokens.Calendar(now)
	for {
		raw, _ := json.Marshal(q)
		value, err := hub.Call(ctx, control.LocalTarget, control.Request{Method: tokens.Method, Fresh: true, Params: raw})
		if err != nil {
			t.Fatal(err)
		}
		response, err := json.Marshal(value)
		if err != nil || bytes.Contains(response, []byte("private-")) {
			t.Fatal("invalid or private response")
		}
		var page tokens.Page
		if err = json.Unmarshal(response, &page); err != nil || page.Epoch == "" || page.Partial {
			t.Fatalf("bad page %v %v", page, err)
		}
		if !page.Scanning {
			if q.Epoch == "" {
				if len(page.Rows) != 1 || page.Rows[0].Total() != 20 {
					t.Fatal(page)
				}
				q.Epoch, q.After = page.Epoch, page.After
				continue
			}
			if len(page.Rows) != 0 || page.After != q.After {
				t.Fatal("repeated usage")
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
}
