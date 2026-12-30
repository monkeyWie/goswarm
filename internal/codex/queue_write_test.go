package codex

import (
	"context"
	"errors"
	"testing"

	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/events"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/rpc"
)

func TestCodexNativeQueue(t *testing.T) {
	for _, desktop := range []bool{true, false} {
		t.Run(map[bool]string{true: "desktop", false: "private"}[desktop], func(t *testing.T) {
			p := New(config.Config{}, "", events.New())
			added := make(chan string, 3)
			backendFixture(t, p, func(m rpc.Message) (any, *rpc.Error) {
				params := decodeObject(m.Params)
				if params["threadId"] != "selected" {
					t.Errorf("wrong thread for %s", m.Method)
				}
				switch m.Method {
				case "thread/turns/list":
					if desktop {
						t.Error("read stale rollout instead of owner")
					}
					return map[string]any{"data": []any{map[string]string{"id": "current", "status": "inProgress"}}}, nil
				case "thread/queue/add":
					input := object(array(params["input"])[0])
					if input["text"] != "follow up" || input["text_elements"] == nil {
						t.Error("invalid submission")
					}
					client := stringValue(params["clientUserMessageId"])
					added <- client
					return map[string]any{"queuedSubmission": map[string]string{"id": "server", "clientUserMessageId": client}}, nil
				case "thread/queue/delete":
					return map[string]bool{"deleted": params["queuedSubmissionId"] == "server"}, nil
				default:
					t.Errorf("unexpected method %s", m.Method)
					return nil, nil
				}
			})
			if desktop {
				f := attachIPCFixture(t, p, nil)
				f.b.mu.Lock()
				f.b.followed["selected"] = &followedThread{owner: "desktop", changed: make(chan struct{}), state: rawJSON(map[string]any{"turns": []any{map[string]string{"id": "current", "status": "inProgress"}}})}
				f.b.mu.Unlock()
			}
			ctx := context.Background()
			if err := p.Enqueue(ctx, "selected", "old", "follow up", nil); !errors.Is(err, provider.ErrTurnChanged) {
				t.Fatal(err)
			}
			for range 2 {
				if err := p.Enqueue(ctx, "selected", "current", "follow up", nil); err != nil {
					t.Fatal(err)
				}
			}
			if len(added) != 2 {
				t.Fatal("unexpected add count")
			}
			if a, b := <-added, <-added; a == "" || a == b {
				t.Fatal("duplicate client IDs")
			}
			if err := p.RemoveQueued(ctx, "selected", "server"); err != nil {
				t.Fatal(err)
			}
			if err := p.RemoveQueued(ctx, "selected", "gone"); !errors.Is(err, provider.ErrTurnChanged) {
				t.Fatal(err)
			}
		})
	}
}

func TestCodexResumeOnlyCurrentQueueHead(t *testing.T) {
	p := New(config.Config{}, "", events.New())
	starts := make(chan bool, 2)
	backendFixture(t, p, func(m rpc.Message) (any, *rpc.Error) {
		switch m.Method {
		case "thread/queue/list":
			return map[string]any{"data": []any{map[string]string{"id": "first"}, map[string]string{"id": "second"}}}, nil
		case "thread/read":
			return map[string]any{"thread": map[string]any{"id": "selected", "status": map[string]string{"type": "idle"}}}, nil
		case "thread/queue/start":
			starts <- stringValue(decodeObject(m.Params)["queuedSubmissionId"]) == "first"
			return map[string]any{"turn": map[string]string{"id": "next"}}, nil
		default:
			t.Errorf("unexpected %s", m.Method)
			return nil, nil
		}
	})
	p.created = map[string]*rpc.Client{"selected": p.client}
	if err := p.ResumeQueue(context.Background(), "selected", "second"); !errors.Is(err, provider.ErrTurnChanged) {
		t.Fatal(err)
	}
	if err := p.ResumeQueue(context.Background(), "selected", "first"); err != nil {
		t.Fatal(err)
	}
	if len(starts) != 1 || !<-starts {
		t.Fatal("wrong queue dispatch")
	}
}

func TestCodexEditQueuePreservesContext(t *testing.T) {
	p := New(config.Config{}, "", events.New())
	input := []any{map[string]any{"type": "text", "text": "before", "text_elements": []any{}}, map[string]any{"type": "localImage", "path": "/fixture/test.png"}, map[string]any{"type": "skill", "name": "review", "path": "/fixture/skill"}}
	entry := map[string]any{"id": "entry", "clientUserMessageId": "client", "input": input}
	writes := make(chan bool, 2)
	backendFixture(t, p, func(m rpc.Message) (any, *rpc.Error) {
		params := decodeObject(m.Params)
		switch m.Method {
		case "thread/queue/list":
			return map[string]any{"data": []any{entry}}, nil
		case "thread/queue/update":
			got := array(params["input"])
			writes <- params["threadId"] == "selected" && params["queuedSubmissionId"] == "entry" && len(got) == 3 && object(got[0])["text"] == "after" && object(got[1])["path"] == "/fixture/test.png" && object(got[2])["name"] == "review"
			return map[string]any{"queuedSubmission": map[string]any{"id": "entry", "clientUserMessageId": "client", "input": got}}, nil
		default:
			t.Errorf("unexpected method %s", m.Method)
			return nil, nil
		}
	})
	ctx := t.Context()
	q := p.readServerQueue(ctx, "selected")
	if len(q.queue.Messages) != 1 || q.queue.Messages[0].EditVersion == "" {
		t.Fatal("no editable message")
	}
	version := q.queue.Messages[0].EditVersion
	if err := p.EditQueued(ctx, "selected", "entry", "obsolete", "after"); !errors.Is(err, provider.ErrTurnChanged) {
		t.Fatal(err)
	}
	if err := p.EditQueued(ctx, "selected", "entry", version, "after"); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 1 || !<-writes {
		t.Fatal("queued update lost native context")
	}
}
