//go:build (darwin && !ios) || windows

package agents

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"golang.org/x/mod/semver"
)

// The CLI is updated independently of Desktop. Only run Anthropic's
// signed Claude Code executable from the owning Desktop installation.
func claudeDesktopCLI(ctx context.Context, store string) string {
	base := filepath.Join(filepath.Dir(store), "claude-code")
	versions, _ := os.ReadDir(base)
	slices.SortFunc(versions, func(a, b os.DirEntry) int {
		return semver.Compare("v"+b.Name(), "v"+a.Name())
	})
	for _, version := range versions {
		if !version.IsDir() || !semver.IsValid("v"+version.Name()) {
			continue
		}
		if ctx.Err() != nil {
			return ""
		}
		dir := filepath.Join(base, version.Name())
		builds, _ := os.ReadDir(dir)
		for _, build := range builds {
			if !build.IsDir() {
				continue
			}
			path := claudeDesktopBinary(filepath.Join(dir, build.Name()))
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || !claudeExecutable(info) {
				continue
			}
			if cached, ok := desktopSignatures.Load(store); ok {
				sig := cached.(desktopSignature)
				if sig.path == path && os.SameFile(info, sig.info) && info.ModTime().Equal(sig.info.ModTime()) && info.Size() == sig.info.Size() {
					return path
				}
			}
			if !verifyClaudeDesktopCLI(ctx, path) {
				return ""
			}
			desktopSignatures.Store(store, desktopSignature{path, info})
			return path
		}
	}
	return ""
}

type desktopSignature struct {
	path string
	info os.FileInfo
}

var desktopSignatures sync.Map
