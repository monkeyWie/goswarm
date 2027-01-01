//go:build !js

package control

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

func TestHostPromptSearchScopedRead(t *testing.T) {
	path := appdb.Path(t.TempDir())
	db, err := appdb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	d := Dispatcher{Providers: map[string]provider.Provider{"test": &snapshotProvider{state: "offline"}}, Prompts: db}
	if !ReadOnly(PromptSearch) || !CancellableRead(PromptSearch) || ConditionalRead(PromptSearch) {
		t.Fatal("unexpected query policy")
	}
	k := persistence.Session{Env: "@managed", Provider: "test", ID: "same"}
	record := func(key persistence.Session, text, base string) string {
		patch := persistence.HistoryPatch{Base: base, Revision: persistence.Revision(), Head: persistence.Object{},
			Turns: []persistence.Row{{Turn: "turn", Position: 4, Value: persistence.Object{"id": "turn"}}},
			Messages: []persistence.Row{
				{Turn: "turn", Item: "first", Value: persistence.Object{"id": "first", "text": "设备配置", "role": "user"}},
				{Turn: "turn", Item: "last", Position: 2, Value: persistence.Object{"id": "last", "text": text, "role": "user"}},
				{Turn: "turn", Item: "answer", Position: 3, Value: persistence.Object{"id": "answer", "text": "私密回复", "role": "assistant"}},
			}}
		if err := db.ApplyHistory(ctx, key, patch); err != nil {
			t.Fatal(err)
		}
		if key.Env != "@managed" {
			if err := db.IndexPrompts(ctx, key, []string{"turn|last"}); err != nil {
				t.Fatal(err)
			}
		}
		return patch.Revision
	}
	rev := record(k, "设备名称", "")
	for _, env := range []string{"other-device", "local"} {
		copy := k
		copy.Env = env
		record(copy, "私密缓存", "")
	}
	other := k
	other.ID = "excluded"
	record(other, "私密项目", "")
	r := Request{Method: PromptSearch, Provider: "test", Params: json.RawMessage(`{"sessions":["same"]}`)}
	query := func(text string, n int) []PromptMatch {
		t.Helper()
		r.Text = text
		resp := d.HandleRemote(ctx, r)
		var hits []PromptMatch
		if resp.Error != "" || json.Unmarshal(resp.Result, &hits) != nil || len(hits) != n {
			t.Fatalf("unexpected hits: %+v %s", resp, string(resp.Result))
		}
		return hits
	}
	rows := query("设备", 1)
	if rows[0].Matches != 2 || rows[0].Row != "turn|last" || rows[0].Cursor != "4/18" {
		t.Fatal(rows)
	}
	query("私密", 0)
	r.Session = "same"
	r.Params = json.RawMessage(`{}`)
	rows = query("设备", 2)
	if rows[1].Row != "turn|first" {
		t.Fatal(rows)
	}
	r.Params = json.RawMessage(`{"offset":1}`)
	query("设备", 1)
	r.Params = json.RawMessage(`{}`)
	record(k, "改写", rev)
	query("名称", 0)
	query("改写", 1)
	if err := appdb.DetachSession(ctx, path, k.Provider, k.ID); err != nil {
		t.Fatal(err)
	}
	query("改写", 0)
	for _, text := range []string{" ", strings.Repeat("a", MaxPromptQueryBytes+1)} {
		r.Text = text
		if got := d.HandleRemote(ctx, r); got.Error == "" {
			t.Fatal("unbounded query accepted")
		}
	}
	r.Text = "设备"
	r.Session = "excluded"
	d.ProviderEnabled = func(string) bool { return false }
	if got := d.HandleRemote(ctx, r); got.Error == "" || len(got.Result) != 0 {
		t.Fatal("disabled Agent leaked matches")
	}
}
