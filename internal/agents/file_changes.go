package agents

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/monkeyWie/goswarm/pkg/codediff"
)

func writeInput(input json.RawMessage) (string, *string) {
	var args struct {
		Path         string
		FilePath     string  `json:"file_path"`
		NotebookPath string  `json:"notebook_path"`
		Content      *string `json:"content"`
	}
	if json.Unmarshal(input, &args) != nil {
		return "", nil
	}
	for _, path := range []string{args.FilePath, args.Path, args.NotebookPath} {
		if codediff.ValidPath(path) {
			return path, args.Content
		}
	}
	return "", nil
}

func editPath(input json.RawMessage) string {
	path, _ := writeInput(input)
	return path
}

func pathInWorkspace(path string, roots []string) bool {
	if !codediff.ValidPath(path) {
		return false
	}
	slash := filepath.ToSlash(path)
	if slash == "~" || strings.HasPrefix(slash, "~/") {
		return false
	}
	if !filepath.IsAbs(path) {
		clean := filepath.Clean(path)
		if clean != "." && clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return true
		}
		if len(roots) == 0 || roots[0] == "" {
			return false
		}
		path = filepath.Join(roots[0], clean)
	}
	cleanPath := filepath.Clean(path)
	var canonPath string
	for _, root := range roots {
		if root == "" {
			continue
		}
		cleanRoot := filepath.Clean(root)
		if isWithinDir(cleanRoot, cleanPath) {
			return true
		}
		if canonPath == "" {
			canonPath = canonicalExistingPath(cleanPath)
		}
		if isWithinDir(canonicalExistingPath(cleanRoot), canonPath) {
			return true
		}
	}
	return false
}

func isWithinDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func canonicalExistingPath(path string) string {
	clean := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}
	var tail []string
	cur := clean
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...))
		}
	}
}

func piEditPath(name string, input json.RawMessage) string {
	if name == "edit" || name == "write" {
		return editPath(input)
	}
	return ""
}

func piFileResult(path string, details json.RawMessage, roots []string) []codediff.File {
	if path == "" {
		return nil
	}
	var data struct{ Patch string }
	_ = json.Unmarshal(details, &data)
	if strings.TrimSpace(data.Patch) != "" {
		return []codediff.File{codediff.Unified(path, data.Patch)}
	}
	if !pathInWorkspace(path, roots) {
		return nil
	}
	return []codediff.File{{Path: path, Unavailable: true}}
}

type zcodeDiff struct {
	Kind, FilePath  string
	Truncated       bool
	StructuredPatch []struct {
		OldStart, OldLines, NewStart, NewLines int
		Lines                                  []string
	}
}

func (d zcodeDiff) changes() []codediff.File {
	if d.Kind != "file_diff" || !codediff.ValidPath(d.FilePath) {
		return nil
	}
	var patch strings.Builder
	for _, h := range d.StructuredPatch {
		if d.Truncated {
			break
		}
		fmt.Fprintf(&patch, "@@ -%d,%d +%d,%d @@\n", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
		for _, line := range h.Lines {
			if patch.Len()+len(line) > codediff.MaxPatchBytes {
				return []codediff.File{{Path: d.FilePath, Unavailable: true}}
			}
			patch.WriteString(line)
			patch.WriteByte('\n')
		}
	}
	return []codediff.File{codediff.Unified(d.FilePath, patch.String())}
}

func isZCodeFileCreatedOutput(output string) bool {
	return strings.HasPrefix(output, "File created successfully at:") &&
		!strings.Contains(output, "The user modified your proposed content")
}

// zcodeToolFileChanges trusts structured file_diff displays returned by ZCode.
// When ZCode omits display (notably when Write creates a new file), fallback
// handling is restricted to files inside the session's working directories.
func zcodeToolFileChanges(toolName, path string, content *string, display zcodeDiff, output string, roots []string) []codediff.File {
	if files := display.changes(); len(files) > 0 {
		return files
	}
	if zcodeToolKind(toolName) != "edit" || path == "" || !pathInWorkspace(path, roots) {
		return nil
	}
	if toolName == "Write" && content != nil && isZCodeFileCreatedOutput(output) {
		return []codediff.File{codediff.Compare(path, "", *content)}
	}
	return []codediff.File{{Path: path, Unavailable: true}}
}

type acpRawDiff struct {
	path, oldText, newText string
}

type acpFileSnapshot struct {
	firstOld string
	latest   string
	computed codediff.File
	dirty    bool
}

// acpTurnDiffTracker accumulates completed ACP file edits for one turn and
// computes net changes from each path's first before-text to its latest
// after-text, avoiding repeated hunks or double-counted lines on multi-edit turns.
type acpTurnDiffTracker struct {
	pending map[string][]acpRawDiff
	files   map[string]*acpFileSnapshot
	order   []string
}

func (t *acpTurnDiffTracker) observe(toolID, status string, diffs []acpRawDiff) bool {
	if toolID == "" {
		return false
	}
	if diffs != nil {
		if t.pending == nil {
			t.pending = map[string][]acpRawDiff{}
		}
		t.pending[toolID] = diffs
	}
	if status == "failed" || status == "cancelled" {
		delete(t.pending, toolID)
		return false
	}
	if status != "completed" {
		return false
	}
	applied := t.pending[toolID]
	delete(t.pending, toolID)
	if len(applied) == 0 {
		return false
	}
	if t.files == nil {
		t.files = map[string]*acpFileSnapshot{}
	}
	changed := false
	for _, d := range applied {
		if !codediff.ValidPath(d.path) {
			continue
		}
		if snap := t.files[d.path]; snap != nil {
			snap.latest = d.newText
			snap.dirty = true
		} else {
			t.files[d.path] = &acpFileSnapshot{firstOld: d.oldText, latest: d.newText, dirty: true}
			t.order = append(t.order, d.path)
		}
		changed = true
	}
	return changed
}

func (t *acpTurnDiffTracker) compute(offload func([]codediff.File) []codediff.File) []codediff.File {
	if len(t.order) == 0 {
		return nil
	}
	var out []codediff.File
	for _, path := range t.order {
		snap := t.files[path]
		if snap == nil {
			continue
		}
		if snap.dirty {
			snap.computed = codediff.Compare(path, snap.firstOld, snap.latest)
			snap.dirty = false
		}
		if !snap.computed.Empty() {
			out = append(out, snap.computed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	if offload != nil {
		return offload(out)
	}
	return codediff.Bounded(out)
}
