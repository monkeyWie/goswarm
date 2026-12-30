//go:build darwin && !ios

package agents

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func claudeDesktopStores() []string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	return []string{filepath.Join(dir, "Claude", "local-agent-mode-sessions"), filepath.Join(dir, "Claude-3p", "local-agent-mode-sessions")}
}

func claudeDesktopBinary(dir string) string {
	return filepath.Join(dir, "claude.app", "Contents", "MacOS", "claude")
}

func claudeExecutable(info os.FileInfo) bool { return info.Mode().Perm()&0111 != 0 }

func verifyClaudeDesktopCLI(ctx context.Context, path string) bool {
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	const requirement = `anchor apple generic and identifier "com.anthropic.claude-code" and certificate leaf[subject.OU] = "Q6L2SF6YDW"`
	err := exec.CommandContext(check, "/usr/bin/codesign", "--verify", "--strict", "-R="+requirement, path).Run()
	cancel()
	return err == nil
}
