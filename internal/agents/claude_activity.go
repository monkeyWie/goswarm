//go:build unix || windows

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

// Desktop's Code tab shares the CLI transcript store. The per-process registry
// exposes activity but does not give us authority to answer Desktop dialogs.
func claudeBusySessions(ctx context.Context, dir string, desktopOnly bool) (map[string]bool, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, errClaudeHistory
	}
	defer root.Close()
	f, err := root.Open(".")
	if err != nil {
		return nil, errClaudeHistory
	}
	defer f.Close()
	entries, err := f.ReadDir(1025)
	if err != nil && err != io.EOF || len(entries) > 1024 {
		return nil, errClaudeHistory
	}
	busy := make(map[string]bool)
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !entry.Type().IsRegular() {
			continue
		}
		pid, err := strconv.ParseInt(name, 10, 32)
		if err != nil || pid < 1 || !claudeProcessAlive(int(pid)) {
			continue
		}
		file, err := root.Open(entry.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errClaudeHistory
		}
		var state struct {
			PID                           int
			SessionID, Entrypoint, Status string
		}
		err = json.NewDecoder(io.LimitReader(file, 1<<20)).Decode(&state)
		file.Close()
		if err != nil || state.PID != int(pid) || state.SessionID == "" {
			return nil, errClaudeHistory
		}
		if state.Status != "idle" && (!desktopOnly || strings.HasPrefix(state.Entrypoint, "claude-desktop")) {
			busy[state.SessionID] = true
		}
	}
	return busy, ctx.Err()
}
