package codex

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/events"
	"github.com/monkeyWie/goswarm/internal/rpc"
)

func TestHistoryShrinksOversizeReadsWithoutLosingWriter(t *testing.T) {
	p := New(config.Config{DataDir: t.TempDir()}, "", events.New())
	backendFixture(t, p, func(m rpc.Message) (any, *rpc.Error) {
		if m.Method != "thread/read" {
			t.Errorf("unexpected request on control connection: %s", m.Method)
		}
		return map[string]any{"status": "idle"}, nil
	})
	limits := make(chan int, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		for {
			_, b, err := ws.Read(r.Context())
			if err != nil {
				return
			}
			var m rpc.Message
			if json.Unmarshal(b, &m) != nil {
				return
			}
			if m.Method == "initialized" {
				continue
			}
			result := map[string]any{}
			if m.Method != "initialize" {
				var a struct {
					Cursor string
					Limit  int
				}
				if m.Method != "thread/turns/list" || json.Unmarshal(m.Params, &a) != nil || a.Cursor != "older" {
					t.Error("unexpected history request")
					return
				}
				limits <- a.Limit
				result["data"] = []any{map[string]any{"id": "one", "status": "completed", "body": strings.Repeat("a", 17<<20)}}
				result["nextCursor"] = "next"
			}
			if ws.Write(r.Context(), websocket.MessageText, rawJSON(map[string]any{"id": m.ID, "result": result})) != nil {
				return
			}
		}
	}))
	defer server.Close()
	owner := p.client
	reader := newHistoryReader(owner, func(ctx context.Context, large bool) (*rpc.Client, error) {
		return rpc.DialLocalHistory(ctx, &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		}}, large)
	})
	p.runtimes = map[*rpc.Client]privateExecutor{owner: {history: reader}}
	var page struct {
		Data       []struct{ ID, Status string }
		NextCursor string
	}
	args := map[string]any{"threadId": "s", "limit": 30, "cursor": "older", "itemsView": "full"}
	if err := p.readTurnPage(t.Context(), nil, args, &page); err != nil {
		t.Fatal(err)
	}
	var got []int
	for len(limits) > 0 {
		got = append(got, <-limits)
	}
	if !slices.Equal(got, []int{4, 2, 1, 1}) || args["limit"] != 30 || page.NextCursor != "next" || len(page.Data) != 1 || page.Data[0].Status != "completed" {
		t.Fatal(got, args, page)
	}
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if err := owner.Call(ctx, "thread/read", map[string]string{"threadId": "independent"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestWriterDuringPrivateReconnectIsNotAnExternalLock(t *testing.T) {
	p := New(config.Config{DataDir: t.TempDir()}, "", events.New())
	backendFixture(t, p, func(m rpc.Message) (any, *rpc.Error) { t.Errorf("unexpected request: %s", m.Method); return nil, nil })
	b := newAppIPC(p)
	defer b.cancel()
	p.created = map[string]*rpc.Client{"own": p.client}
	p.runtimes = map[*rpc.Client]privateExecutor{p.client: {slot: 2, endpoint: "local-socket"}}
	p.clearRuntime(p.client)
	if b.markOwnerUnreachable("own", time.Now(), nil) || !b.markOwnerUnreachable("other", time.Now(), nil) {
		t.Fatal("recovery must be limited to the previous writer")
	}
	p.mu.Lock()
	p.finishRecoveryLocked(2)
	p.mu.Unlock()
	if !b.markOwnerUnreachable("own", time.Now(), nil) {
		t.Fatal("confirmed external writer suppressed after recovery")
	}
}
