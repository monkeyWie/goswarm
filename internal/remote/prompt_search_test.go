package remote

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

func TestPromptSearchAcrossEncryptedConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db, err := appdb.Open(appdb.Path(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := &concurrencyProvider{testProvider: &testProvider{log: provider.NewEventLog()}, id: "agent"}
	d := &control.Dispatcher{Providers: map[string]provider.Provider{"agent": p}, Prompts: db}
	client, _ := startIsolatedHostClient(t, ctx, d)
	k := persistence.Session{Env: "@managed", Provider: "agent", ID: "one"}
	patch := persistence.HistoryPatch{Revision: persistence.Revision(), Head: persistence.Object{},
		Turns:    []persistence.Row{{Turn: "a", Value: persistence.Object{"id": "a"}}},
		Messages: []persistence.Row{{Turn: "a", Item: "first", Value: persistence.Object{"id": "first", "role": "user", "text": "手机测试"}}}}
	req := control.Request{Method: control.PromptSearch, Provider: "agent", Text: "手机", Params: json.RawMessage(`{"sessions":["one"]}`)}
	var hits []control.PromptMatch
	if err = client.Call(ctx, req, &hits); err != nil || len(hits) != 0 {
		t.Fatal(hits, err)
	}
	if err = db.ApplyHistory(ctx, k, patch); err != nil {
		t.Fatal(err)
	}
	if err = client.Call(ctx, req, &hits); err != nil || len(hits) != 1 || hits[0].Row != "a|first" || hits[0].Preview != "手机测试" {
		t.Fatal(hits, err)
	}
}
