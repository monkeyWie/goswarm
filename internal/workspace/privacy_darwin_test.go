//go:build darwin && !ios

package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestSessionAvoidsProtectedFolders(t *testing.T) {
	home := CanonicalPath(t.TempDir())
	t.Setenv("HOME", home)
	for _, folder := range []string{"Documents", "Desktop", "downloads"} {
		root := filepath.Join(home, folder)
		git := filepath.Join(root, ".git")
		if err := os.MkdirAll(git, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(git, "HEAD"), []byte("ref: refs/heads/private\n"), 0600); err != nil {
			t.Fatal(err)
		}
		sub := filepath.Join(root, "sub")
		info := &provider.GitInfo{Branch: "provided"}
		var r Resolver
		for _, s := range []provider.Session{
			{CWD: sub},
			{CWD: root, ProjectDir: sub},
			{CWD: home, Project: &provider.Project{Root: sub}},
		} {
			s.GitInfo = info
			if got := r.Session(s); got.ProjectDir != sub || got.GitInfo != info || r.paths != nil {
				t.Fatalf("unexpected enrichment in %s: %+v", folder, got)
			}
		}
		if GitCommonDir(root) != CanonicalPath(git) {
			t.Fatal("explicit Git lookup was suppressed")
		}
	}
	sibling := filepath.Join(home, "Documents-other")
	if err := os.MkdirAll(filepath.Join(sibling, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	var r Resolver
	if got := r.Session(provider.Session{CWD: filepath.Join(sibling, "sub")}); got.ProjectDir != CanonicalPath(sibling) {
		t.Fatal("skipped unprotected sibling", got)
	}
}
