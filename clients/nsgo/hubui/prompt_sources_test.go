//go:build !js

package hubui

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

type promptTestAgent struct{ provider.Provider }

func (*promptTestAgent) Status(context.Context) provider.Status {
	return provider.Status{ID: "fixture", State: "ready", Installed: true, Running: true}
}
func (*promptTestAgent) Transcript(_ context.Context, session, cursor string) (provider.Transcript, error) {
	if cursor != "6/16" {
		return provider.Transcript{}, errors.New("wrong search cursor")
	}
	return provider.Transcript{Session: provider.Session{ID: session}, Turns: []provider.Turn{{ID: "b", Items: []provider.Item{{ID: "m", Role: "user", Text: "手机新增"}}}}}, nil
}

type promptTestAPI struct {
	API
	host *control.Dispatcher
}

func (a *promptTestAPI) Call(ctx context.Context, method string, _ Object, target string, r Object) (any, error) {
	if method != "client.call" || target != "mac" {
		return nil, errors.New("wrong search scope")
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	var req control.Request
	if err = json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	res := a.host.HandleRemote(ctx, req)
	if res.Error != "" {
		return nil, errors.New(res.Error)
	}
	var out any
	err = json.Unmarshal(res.Result, &out)
	return out, err
}

func TestCrossDevicePromptSearch(t *testing.T) {
	open := func() *appdb.Handle {
		db, err := appdb.Open(appdb.Path(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	host, client := open(), open()
	ctx := t.Context()
	api := &promptTestAPI{host: &control.Dispatcher{Providers: map[string]provider.Provider{"fixture": &promptTestAgent{}}, Prompts: host}}
	key := persistence.Session{Env: "mac", Provider: "fixture", ID: "session"}
	managed := key
	managed.Env = "@managed"
	patch := persistence.HistoryPatch{Revision: persistence.Revision(), Head: Object{}}
	for n, id := range []string{"a", "b"} {
		patch.Turns = append(patch.Turns, persistence.Row{Turn: id, Position: 5 + n, Value: Object{"id": id}})
		patch.Messages = append(patch.Messages, persistence.Row{Turn: id, Item: "m", Value: Object{"role": "user", "id": "m", "text": []string{"手机历史", "手机新增"}[n]}})
	}
	if err := host.ApplyHistory(ctx, managed, patch); err != nil {
		t.Fatal(err)
	}
	s := State{devices: []Object{{"id": "mac", "connected": true}, {"id": "offline"}}}
	q := persistence.PromptQuery{Sessions: []persistence.Session{key, {Env: "offline", Provider: "fixture", ID: "other"}}, Text: "手机", Limit: 51, Group: true}
	query := func() []persistence.PromptHit {
		var rows []persistence.PromptHit
		queryPromptSources(ctx, api, client, q, s.promptBatches(q.Sessions), func(h []persistence.PromptHit, pending, failed bool) {
			if failed {
				t.Fatal("search failed")
			}
			if !pending {
				rows = h
			}
		})
		return rows
	}
	hits := query()
	if len(hits) != 1 || hits[0].Session != key || hits[0].Matches != 2 || !hits[0].Host {
		t.Fatal(hits)
	}
	details, err := promptDetails(ctx, api, client, persistence.PromptQuery{Sessions: []persistence.Session{key}, Text: q.Text, Limit: 2}, true)
	if err != nil || len(details) != 2 || details[0].Landmark.ID != "b|m" {
		t.Fatal(details, err)
	}
	page, err := readPromptWindow(ctx, api, key, hits[0].Cursor, hits[0].Landmark.ID)
	if err != nil || len(messages(page.Transcript)) != 1 {
		t.Fatal(page, err)
	}
	if local, err := client.ReadPage(ctx, key, persistence.PageQuery{}); err != nil || local.Transcript != nil {
		t.Fatal("remote jump overwrote local history", err)
	}
	value := Object{"turns": []Object{{"id": "a", "items": []Object{{"id": "m", "role": "user", "text": "手机历史"}}}}}
	if err = client.ApplyHistory(ctx, key, persistence.Diff("", nil, value)); err != nil {
		t.Fatal(err)
	}
	if err = client.IndexPrompts(ctx, key, []string{"a|m"}); err != nil {
		t.Fatal(err)
	}
	if hits = query(); len(hits) != 1 || hits[0].Matches != 2 || !hits[0].Host {
		t.Fatal("duplicate or missing match", hits)
	}
	s.devices[0]["connected"] = false
	if hits = query(); len(hits) != 1 || hits[0].Matches != 1 || hits[0].Host {
		t.Fatal("offline cache", hits)
	}
}

type hangingSearchAPI struct{ API }

func (*hangingSearchAPI) Call(ctx context.Context, method string, _ Object, target string, r Object) (any, error) {
	if target == "slow" {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []control.PromptMatch{{Session: "test", Row: "a|m", Preview: "hello", Matches: 1}}, nil
}
func TestPromptFanoutCancellation(t *testing.T) {
	db, err := appdb.Open(appdb.Path(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	found := false
	queryPromptSources(ctx, &hangingSearchAPI{}, db, persistence.PromptQuery{Text: "hello", Limit: 20}, []promptBatch{{target: "slow", agent: "provider", ids: []string{"test"}}, {target: "fast", agent: "provider", ids: []string{"test"}}}, func(hits []persistence.PromptHit, loading, failed bool) {
		if !loading || failed || len(hits) != 1 || hits[0].Env != "fast" {
			t.Fatal(hits)
		}
		found = true
		cancel()
	})
	if !found {
		t.Fatal("slow device blocked fast one")
	}
}
