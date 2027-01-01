package codex

import (
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"testing"
)

func TestObservedPromptIndex(t *testing.T) {
	ctx := t.Context()
	path := appdb.Path(t.TempDir())
	db, err := appdb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := &Provider{prompts: make(chan observedPrompts, 2)}
	turns := []provider.Turn{{ID: "t", Items: []provider.Item{{ID: "u", Role: "user", Text: "手机发来"}, {ID: "a", Role: "assistant", Text: "手机回复"}}}}
	p.observePrompts("s", "page", turns)
	b := <-p.prompts
	for range 2 {
		if err = b.commit(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := db.SearchHostPrompts(ctx, "codex-app", []string{"s"}, "手机", false, 100, 0)
	if err != nil || len(rows) != 1 || rows[0].Cursor != "page" || rows[0].Landmark.ID != "t|u" {
		t.Fatal(err, rows)
	}
	if err = appdb.DetachSession(ctx, path, "codex-app", "s"); err != nil {
		t.Fatal(err)
	}
	if err = b.commit(ctx, db); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM messages WHERE env='@observed'").Scan(&n); err != nil || n != 0 {
		t.Fatal(err, n)
	}
}
