//go:build !js

package tokens

import (
	"encoding/json"
	"fmt"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) (*Index, string) {
	dir := t.TempDir()
	db, err := appdb.Open(appdb.Path(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db.DB, nil), dir
}
func TestAccounting(t *testing.T) {
	x, dir := fixture(t)
	ctx := t.Context()
	when := "2026-07-01T23:10:00.000Z"
	stamp, _ := time.Parse(time.RFC3339, when)
	q := Calendar(stamp.In(time.FixedZone("test", 8*3600)))
	src := Source{"codex-app", "codex", dir}
	path := filepath.Join(dir, "run.jsonl")
	count := func(n int) string {
		return fmt.Sprintf(`{"type":"event_msg","timestamp":"%s","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":%d,"cached_input_tokens":3,"output_tokens":4,"reasoning_output_tokens":2}}}}`, when, n)
	}
	body := `{"type":"session_meta","payload":{"id":"secret"}}` + "\n" + `{"type":"turn_context","payload":{"model":"test"}}` + "\n" + count(12) + "\n" + count(12) + "\n" + count(20)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(n int64) {
		t.Helper()
		if err := x.scan(ctx, src); err != nil {
			t.Fatal(err)
		}
		p, err := x.Read(ctx, q)
		if err != nil || len(p.Rows) != 1 || p.Rows[0].Counts != (Counts{n - 3, 4, 3, 0}) || p.Rows[0].Model != "test" || p.Rows[0].Day != q.First+(Days-1)*86400 {
			t.Fatalf("%+v %v", p, err)
		}
		raw, _ := json.Marshal(p)
		if strings.Contains(string(raw), "secret") {
			t.Fatal("leaked ID")
		}
		q.After, q.Epoch = p.After, p.Epoch
	}
	check(12)
	if err := os.WriteFile(path, []byte(body+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check(20)
	if err := os.Rename(path, path+".jsonl"); err != nil {
		t.Fatal(err)
	}
	if err := x.scan(ctx, src); err != nil {
		t.Fatal(err)
	}
	p, err := x.Read(ctx, q)
	if err != nil || len(p.Rows) != 0 {
		t.Fatal("repeated history", p, err)
	}
	if err := os.WriteFile(path, []byte(count(12)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	q.After = 0
	check(20)
}
func TestSources(t *testing.T) {
	for _, tc := range []struct {
		kind, record string
		want         Counts
	}{
		{"claude", `{"timestamp":"2026-12-01T10:10:00Z","type":"assistant","requestId":"r","message":{"id":"m","model":"test","role":"assistant","usage":{"input_tokens":2,"cache_read_input_tokens":3,"cache_creation_input_tokens":5,"output_tokens":4}}}`, Counts{2, 4, 3, 5}},
		{"pi", `{"timestamp":"2026-12-01T10:10:00Z","type":"message","id":"a","message":{"role":"assistant","model":"pi","usage":{"input":2,"cacheRead":3,"cacheWrite":5,"output":4}}}`, Counts{2, 4, 3, 5}},
		{"muse", `{"recorded_at":1796100000000000,"payload_type":"runtime.session","payload":{"event":{"kind":"model_completed","model":"a","usage":{"input_tokens":6,"cached_tokens":2,"output_tokens":5,"reasoning_tokens":2}}}}`, Counts{4, 5, 2, 0}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			var cp checkpoint
			e, ok := cp.parse(tc.kind, []byte(tc.record))
			if !ok || e.Counts != tc.want || e.key == "" || e.model == "" {
				t.Fatalf("%+v", e)
			}
		})
	}
}
func TestPagesAndCorrection(t *testing.T) {
	x, _ := fixture(t)
	ctx := t.Context()
	now := time.Now()
	q := Calendar(now)
	batch := make([]event, PageSize+1)
	for i := range batch {
		id := ID(i)
		batch[i] = event{id, now.Unix(), "model", id, Counts{Input: 1}}
	}
	if err := x.commit(ctx, "src", checkpoint{}, "claude-code", batch); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{PageSize, 1, 0} {
		p, err := x.Read(ctx, q)
		if err != nil || len(p.Rows) != n || p.More != (n == PageSize) {
			t.Fatal(n, len(p.Rows), err)
		}
		q.After, q.Epoch = p.After, p.Epoch
	}
	batch[0].Output = 13
	if err := x.commit(ctx, "src", checkpoint{}, "claude-code", batch); err != nil {
		t.Fatal(err)
	}
	p, err := x.Read(ctx, q)
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Total() != 14 {
		t.Fatal(p, err)
	}
}
func TestOpenCode(t *testing.T) {
	x, dir := fixture(t)
	db, err := appdb.Open(filepath.Join(dir, "opencode.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	if _, err = db.Exec(`CREATE TABLE message(id TEXT,session_id TEXT,time_created INTEGER,data TEXT);
 INSERT INTO message VALUES('a','session',?, '{"role":"assistant","modelID":"model","tokens":{"input":5,"output":3,"reasoning":1,"cache":{"read":9,"write":2}}}')`, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := x.scan(t.Context(), Source{"opencode", "opencode", dir}); err != nil {
			t.Fatal(err)
		}
	}
	p, err := x.Read(t.Context(), Calendar(now))
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Total() != 20 {
		t.Fatal(p, err)
	}
}
