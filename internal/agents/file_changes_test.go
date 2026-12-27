package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	"github.com/monkeyWie/goswarm/internal/assets"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/codediff"
)

func TestACPEditReplayKeepsProposalUntilCompletion(t *testing.T) {
	turns := []provider.Turn{{ID: "turn", Status: "completed"}}
	for _, raw := range []string{`{"sessionUpdate":"tool_call","toolCallId":"id","title":"edit","kind":"edit","status":"in_progress","content":[{"type":"diff","path":"a","oldText":"one\n","newText":"two\n"}]}`, `{"sessionUpdate":"tool_call_update","toolCallId":"id","status":"completed"}`} {
		var u acp.SessionUpdate
		if err := json.Unmarshal([]byte(raw), &u); err != nil {
			t.Fatal(err)
		}
		turns = appendReplay(turns, u)
	}
	if len(turns[0].Items) != 1 {
		t.Fatal(turns)
	}
	edit := turns[0].Items[0]
	if edit.Status != "completed" || len(edit.FileChanges) != 1 || edit.FileChanges[0].Added != 1 || edit.FileChanges[0].Deleted != 1 {
		t.Fatal(edit)
	}
}
func TestPiHistoryUsesSuccessfulToolResults(t *testing.T) {
	var m []piStoredMessage
	err := json.Unmarshal([]byte(`[{"role":"user","content":"change it"},{"role":"assistant","content":[{"type":"toolCall","id":"call","name":"edit","arguments":{"path":"src/a.go"}}]},{"role":"toolResult","toolCallId":"call","toolName":"edit","details":{"patch":"--- src/a.go\n+++ src/a.go\n@@ -3 +3 @@\n-old\n+new\n"}},{"role":"toolResult","toolCallId":"other","toolName":"read","content":"private"},{"role":"user","content":"try edit"},{"role":"assistant","content":[{"type":"toolCall","id":"bad","name":"write","arguments":{"path":"a.go"}}]},{"role":"toolResult","toolCallId":"bad","toolName":"write","isError":true}]`), &m)
	if err != nil {
		t.Fatal(err)
	}
	turns := piHistory(m, nil)
	if len(turns) != 2 || len(turns[0].Items) != 2 || len(turns[1].Items) != 1 {
		t.Fatal(turns)
	}
	f := turns[0].Items[1].FileChanges
	if len(f) != 1 || f[0].Path != "src/a.go" || f[0].Added != 1 || f[0].Deleted != 1 {
		t.Fatal(f)
	}
}
func TestZCodeResultFileDiff(t *testing.T) {
	var e zcodeEventPayload
	if err := json.Unmarshal([]byte(`{"kind":"result","result":{"display":{"kind":"file_diff","filePath":"hello.go","structuredPatch":[{"oldStart":9,"oldLines":1,"newStart":9,"newLines":2,"lines":["-a","+b","+c"]}]}}}`), &e); err != nil {
		t.Fatal(err)
	}
	files := e.Result.Display.changes()
	if len(files) != 1 || files[0].Added != 2 || files[0].Deleted != 1 {
		t.Fatal(files)
	}
	e.Result.Display.Truncated = true
	if !e.Result.Display.changes()[0].Unavailable {
		t.Fatal("truncated diff presented as complete")
	}
}

func TestZCodeToolFileChangesFallbackAndNewFileDiff(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "repo")
	extra := filepath.Join(base, "repo-cloud")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	roots := []string{ws, extra}

	// 1. Write creating a brand-new file inside primary CWD synthesizes full add diff.
	newFile := filepath.Join(ws, "internal", "hello.go")
	body := "package internal\n\nfunc Hello() string { return \"hi\" }\n"
	files := zcodeToolFileChanges("Write", newFile, &body, zcodeDiff{}, "File created successfully at: "+newFile+" (file state is current in your context — no need to Read it back)", roots)
	if len(files) != 1 || files[0].Unavailable || files[0].Added != 3 || files[0].Deleted != 0 || !strings.Contains(files[0].Hunks, "+package internal\n") {
		t.Fatalf("expected full addition diff for new workspace file, got %+v", files)
	}

	// 2. Write creating a brand-new file inside an additional project root is included too.
	extraFile := filepath.Join(extra, "src", "quota.ts")
	extraBody := "export const limit = 3\n"
	files = zcodeToolFileChanges("Write", extraFile, &extraBody, zcodeDiff{}, "File created successfully at: "+extraFile, roots)
	if len(files) != 1 || files[0].Unavailable || files[0].Added != 1 || files[0].Deleted != 0 {
		t.Fatalf("expected addition diff for additional project root, got %+v", files)
	}

	// 3. Write creating a file outside working directories (/tmp, ~/.zcode/...) is filtered out.
	tmpFile := filepath.Join(base, "outside", "goswarm-eval-brief.md")
	files = zcodeToolFileChanges("Write", tmpFile, &body, zcodeDiff{}, "File created successfully at: "+tmpFile, roots)
	if len(files) != 0 {
		t.Fatalf("expected outside-workspace fallback Write to be filtered out, got %+v", files)
	}
	files = zcodeToolFileChanges("Write", "~/notes.md", &body, zcodeDiff{}, "File created successfully at: ~/notes.md", roots)
	if len(files) != 0 {
		t.Fatalf("expected home-relative fallback Write to be filtered out, got %+v", files)
	}

	// 4. Write updating an existing file without display must not claim whole file added;
	// keep Unavailable inside workspace and filter out outside workspace.
	existing := filepath.Join(ws, "existing.go")
	files = zcodeToolFileChanges("Write", existing, &body, zcodeDiff{}, "The file "+existing+" has been updated successfully.", roots)
	if len(files) != 1 || !files[0].Unavailable || files[0].Path != existing {
		t.Fatalf("expected Unavailable fallback for workspace update without display, got %+v", files)
	}
	files = zcodeToolFileChanges("Write", tmpFile, &body, zcodeDiff{}, "The file "+tmpFile+" has been updated successfully.", roots)
	if len(files) != 0 {
		t.Fatalf("expected outside-workspace update without display to be filtered out, got %+v", files)
	}

	// 5. Write creating a new file whose content was modified by the user before acceptance
	// must fall back to Unavailable rather than diffing stale input.content.
	files = zcodeToolFileChanges("Write", newFile, &body, zcodeDiff{}, "File created successfully at: "+newFile+" The user modified your proposed content before accepting it.", roots)
	if len(files) != 1 || !files[0].Unavailable {
		t.Fatalf("expected Unavailable when user modified proposed Write content, got %+v", files)
	}

	// 6. Structured file_diff display returned by ZCode is always followed, even outside workspace.
	display := zcodeDiff{
		Kind:     "file_diff",
		FilePath: tmpFile,
		StructuredPatch: []struct {
			OldStart, OldLines, NewStart, NewLines int
			Lines                                  []string
		}{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []string{"-old", "+new"}}},
	}
	files = zcodeToolFileChanges("Edit", tmpFile, nil, display, "", roots)
	if len(files) != 1 || files[0].Unavailable || files[0].Path != tmpFile || files[0].Added != 1 || files[0].Deleted != 1 {
		t.Fatalf("expected explicit file_diff outside workspace to be preserved, got %+v", files)
	}

	// 7. Symlinked workspace root matches canonical path even before the new file exists on disk.
	link := filepath.Join(base, "repo-link")
	if err := os.Symlink(ws, link); err == nil {
		target := filepath.Join(ws, "uncreated-dir", "fresh.go")
		files = zcodeToolFileChanges("Write", target, &extraBody, zcodeDiff{}, "File created successfully at: "+target, []string{link})
		if len(files) != 1 || files[0].Unavailable || files[0].Added != 1 {
			t.Fatalf("expected symlinked workspace root to match new file, got %+v", files)
		}
	}
}

func TestZCodeLiveToolWriteStream(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()

	p := &Provider{
		id:       "zcode",
		sessions: map[string]*session{},
		log:      provider.NewEventLog(),
		assets:   assets.New(t.TempDir()),
	}
	p.sessions["s1"] = &session{
		Transcript: provider.Transcript{
			Session: provider.Session{ID: "s1", ProviderID: "zcode", CWD: ws},
			Turns:   []provider.Turn{{ID: "t1", Status: "inProgress"}},
		},
		sending: true,
		turn:    "t1",
	}
	r := &zcodeRuntime{host: p, localID: "s1", cwd: ws}

	// Case A: Write creates a new file inside workspace -> full diff on result.
	inFile := filepath.Join(ws, "created.go")
	inInput, _ := json.Marshal(map[string]any{"file_path": inFile, "content": "line1\nline2\n"})
	r.tool(zcodeEventPayload{Kind: "scheduled", ToolCallID: "c1", ToolName: "Write", Input: inInput})
	r.tool(zcodeEventPayload{Kind: "started", ToolCallID: "c1"})
	okTrue := true
	r.tool(zcodeEventPayload{
		Kind:       "result",
		ToolCallID: "c1",
		Result:     zcodeToolResult{Success: &okTrue, Content: json.RawMessage(fmt.Sprintf("%q", "File created successfully at: "+inFile))},
	})

	// Case B: Write creates a temp file outside workspace -> filtered out.
	outFile := filepath.Join(outside, "goswarm-eval-brief.md")
	outInput, _ := json.Marshal(map[string]any{"file_path": outFile, "content": "brief\n"})
	r.tool(zcodeEventPayload{Kind: "scheduled", ToolCallID: "c2", ToolName: "Write", Input: outInput})
	r.tool(zcodeEventPayload{
		Kind:       "result",
		ToolCallID: "c2",
		Result:     zcodeToolResult{Success: &okTrue, Content: json.RawMessage(fmt.Sprintf("%q", "File created successfully at: "+outFile))},
	})

	// Case C: Failed Write (result.success=false) inside workspace -> failed status, no diff.
	okFalse := false
	failFile := filepath.Join(ws, "failed.go")
	failInput, _ := json.Marshal(map[string]any{"file_path": failFile, "content": "nope\n"})
	r.tool(zcodeEventPayload{Kind: "scheduled", ToolCallID: "c3", ToolName: "Write", Input: failInput})
	r.tool(zcodeEventPayload{
		Kind:       "result",
		ToolCallID: "c3",
		Result:     zcodeToolResult{Success: &okFalse, Content: json.RawMessage(`["structured error"]`)},
	})

	items := p.sessions["s1"].Turns[0].Items
	if len(items) != 3 {
		t.Fatalf("expected 3 tool items, got %+v", items)
	}
	if items[0].Status != "completed" || len(items[0].FileChanges) != 1 || items[0].FileChanges[0].Unavailable || items[0].FileChanges[0].Added != 2 || items[0].FileChanges[0].Deleted != 0 {
		t.Fatalf("expected workspace Write to emit +2 -0 diff, got %+v", items[0])
	}
	if items[1].Status != "completed" || len(items[1].FileChanges) != 0 {
		t.Fatalf("expected outside-workspace Write to have no FileChanges, got %+v", items[1])
	}
	if items[2].Status != "failed" || len(items[2].FileChanges) != 0 {
		t.Fatalf("expected failed Write to have status=failed and no FileChanges, got %+v", items[2])
	}
}

func TestPiFallbackFiltersOutsideWorkspace(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	inFile := filepath.Join(ws, "new.go")
	outFile := filepath.Join(outside, "brief.md")
	patch := "--- " + outFile + "\n+++ " + outFile + "\n@@ -1,1 +1,1 @@\n-a\n+b\n"

	// Explicit patch outside workspace is followed.
	detailsPatch, _ := json.Marshal(map[string]string{"patch": patch})
	if files := piFileResult(outFile, detailsPatch, []string{ws}); len(files) != 1 || files[0].Unavailable || files[0].Added != 1 || files[0].Deleted != 1 {
		t.Fatalf("expected explicit Pi patch outside workspace to be kept, got %+v", files)
	}
	// Missing patch inside workspace keeps Unavailable entry.
	if files := piFileResult(inFile, nil, []string{ws}); len(files) != 1 || !files[0].Unavailable || files[0].Path != inFile {
		t.Fatalf("expected Pi fallback inside workspace to stay Unavailable, got %+v", files)
	}
	// Missing patch outside workspace is filtered out.
	if files := piFileResult(outFile, nil, []string{ws}); len(files) != 0 {
		t.Fatalf("expected Pi fallback outside workspace to be filtered out, got %+v", files)
	}
}

func TestACPTurnNetDiffLargeFileAndOffload(t *testing.T) {
	store := assets.New(t.TempDir())
	scope := assets.Scope("antigravity", "s1")

	// Build a >150 KiB document (previously rejected by 192 KiB old+new cap).
	var base strings.Builder
	for i := range 2400 {
		fmt.Fprintf(&base, "line-%04d: %s\n", i, strings.Repeat("abcdefgh", 7))
	}
	v0 := base.String()
	v1 := strings.Replace(v0, "line-1200:", "line-1200-step1:", 1)
	v2 := strings.Replace(v1, "line-1200-step1:", "line-1200-final:", 1)
	v2 += strings.Repeat("appended-line-exceeding-inline-threshold\n", 150)

	var tracker acpTurnDiffTracker
	// Edit 1 on big.md (in_progress -> completed)
	tracker.observe("call-1", "inProgress", []acpRawDiff{{path: "docs/big.md", oldText: v0, newText: v1}})
	if tracker.observe("call-1", "completed", nil) != true {
		t.Fatal("expected completion to report change")
	}
	// Edit 2 on big.md (updates the same line + appends 150 lines)
	if !tracker.observe("call-2", "completed", []acpRawDiff{{path: "docs/big.md", oldText: v1, newText: v2}}) {
		t.Fatal("expected second edit to report change")
	}
	// Edit 3 & 4 on temp.go: edit then revert back to original -> net change is empty!
	tracker.observe("call-3", "completed", []acpRawDiff{{path: "temp.go", oldText: "a\n", newText: "b\n"}})
	tracker.observe("call-4", "completed", []acpRawDiff{{path: "temp.go", oldText: "b\n", newText: "a\n"}})
	// Failed edit on nope.go must be ignored.
	tracker.observe("call-5", "inProgress", []acpRawDiff{{path: "nope.go", oldText: "x\n", newText: "y\n"}})
	tracker.observe("call-5", "failed", nil)

	files := tracker.compute(func(in []codediff.File) []codediff.File {
		return store.OffloadDiffs(scope, in)
	})
	if len(files) != 1 || files[0].Path != "docs/big.md" {
		t.Fatalf("expected only net-changed docs/big.md, got %+v", files)
	}
	f := files[0]
	if f.Unavailable || f.Added != 151 || f.Deleted != 1 || f.Hunks != "" || f.AssetID == "" {
		t.Fatalf("expected offloaded net diff with +151 -1, got %+v", f)
	}
	chunk, err := store.Handle(t.Context(), scope, "attachment.read", assets.Params{ID: f.AssetID})
	if err != nil || chunk.(assets.Chunk).Size != f.AssetSize {
		t.Fatalf("stored diff unreadable: %v", err)
	}
}

func TestACPReplayNetDiffFinalization(t *testing.T) {
	turns := []provider.Turn{{ID: "turn-1", Status: "completed"}}
	trackers := map[int]*acpTurnDiffTracker{}
	updates := []string{
		`{"sessionUpdate":"tool_call","toolCallId":"e1","title":"edit","kind":"edit","status":"in_progress","content":[{"type":"diff","path":"a.go","oldText":"one\n","newText":"two\n"}]}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"e1","status":"completed"}`,
		`{"sessionUpdate":"tool_call","toolCallId":"e2","title":"edit","kind":"edit","status":"completed","content":[{"type":"diff","path":"a.go","oldText":"two\n","newText":"three\nfour\n"}]}`,
	}
	for _, raw := range updates {
		var u acp.SessionUpdate
		if err := json.Unmarshal([]byte(raw), &u); err != nil {
			t.Fatal(err)
		}
		turns = appendReplayWithDiffs(turns, u, trackers)
	}
	finalizeReplayDiffs(turns, trackers, nil)
	var found *provider.Item
	for i := range turns[0].Items {
		if turns[0].Items[i].Type == "turnDiff" {
			found = &turns[0].Items[i]
		}
	}
	if found == nil || len(found.FileChanges) != 1 || found.FileChanges[0].Added != 2 || found.FileChanges[0].Deleted != 1 {
		t.Fatalf("expected net replay turnDiff +2 -1, got %+v", turns[0].Items)
	}
}
