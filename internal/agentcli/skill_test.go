//go:build (darwin && !ios) || (linux && !android) || windows

package agentcli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSharedSkillLifecycle(t *testing.T) {
	home := t.TempDir()
	first, second := managed([]byte("first")), managed([]byte("second"))
	path, err := reconcileSkills(home, first)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(home, ".goswarm", "skills", "goswarm", "SKILL.md") {
		t.Fatal(path)
	}
	entries := []string{filepath.Join(home, ".agents", "skills", "goswarm"), filepath.Join(home, ".claude", "skills", "goswarm")}
	verify := func(content []byte) {
		t.Helper()
		source, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			dst, err := os.Readlink(entry)
			if err != nil || dst != filepath.Dir(path) {
				t.Fatalf("not linked: %s %s %v", entry, dst, err)
			}
			f := filepath.Join(entry, "SKILL.md")
			info, err := os.Stat(f)
			if err != nil || !os.SameFile(source, info) {
				t.Fatal("copies instead of shared file", err)
			}
			b, err := os.ReadFile(f)
			if err != nil || !bytes.Equal(b, content) {
				t.Fatal("content mismatch", err)
			}
		}
	}
	verify(first)
	old, _ := os.Stat(path)
	if _, err := reconcileSkills(home, first); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || !os.SameFile(old, info) {
		t.Fatal("rewrote unchanged file")
	}
	if _, err := reconcileSkills(home, second); err != nil {
		t.Fatal(err)
	}
	verify(second)
	if err := os.Remove(entries[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := reconcileSkills(home, second); err != nil {
		t.Fatal(err)
	}
	verify(second)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if _, err := reconcileSkills(home, first); err != nil {
		t.Fatal(err)
	}
	verify(first)
	for range 2 {
		if _, err := reconcileSkills(home, nil); err != nil {
			t.Fatal(err)
		}
		for _, f := range append(entries, path) {
			if _, err := os.Lstat(f); !os.IsNotExist(err) {
				t.Fatal("stale entry", f, err)
			}
		}
	}
}

func TestSharedSkillPreservesEdits(t *testing.T) {
	home := t.TempDir()
	path, err := reconcileSkills(home, managed([]byte("initial")))
	if err != nil {
		t.Fatal(err)
	}
	edited := append([]byte("my edits\n"), managed([]byte("initial"))...)
	if err := os.WriteFile(filepath.Join(home, ".claude", "skills", "goswarm", "SKILL.md"), edited, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := reconcileSkills(home, managed([]byte("update"))); !errors.Is(err, os.ErrExist) {
		t.Fatal("did not report edit", err)
	}
	if _, err := reconcileSkills(home, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, edited) {
		t.Fatal("lost manual changes")
	}
}

func TestSharedSkillAvoidsForeignLinks(t *testing.T) {
	for _, part := range []string{".agents/skills/goswarm", ".claude/skills", ".goswarm/skills/goswarm"} {
		t.Run(part, func(t *testing.T) {
			home := t.TempDir()
			other := t.TempDir()
			link := filepath.Join(home, part)
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}
			if err := linkSkillDir(other, link); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(link)
			if _, err := reconcileSkills(home, managed([]byte("test"))); err == nil {
				t.Fatal("foreign link should be reported")
			}
			_, _ = reconcileSkills(home, nil)
			if target, err := os.Readlink(link); err != nil || target != other {
				t.Fatal("changed another link", err)
			}
			if entries, err := os.ReadDir(other); err != nil || len(entries) != 0 {
				t.Fatal("wrote through a redirect")
			}
		})
	}
}

func TestClaudeSkillDirectories(t *testing.T) {
	home := t.TempDir()
	external := filepath.Join(t.TempDir(), "configs", "Claude Work")
	custom := filepath.Join(home, "profiles", "claude")
	roots := []string{custom, external, custom, filepath.Join(home, ".claude"), filepath.Join(home, ".goswarm")}
	source, err := reconcileSkills(home, managed([]byte("fixture")), roots...)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	links := []string{custom, external, filepath.Join(home, ".claude"), filepath.Join(home, ".agents")}
	for _, base := range links {
		info, err := os.Stat(filepath.Join(base, "skills", "goswarm", "SKILL.md"))
		if err != nil || !os.SameFile(original, info) {
			t.Fatal("skill not shared", base, err)
		}
	}
	if _, err := reconcileSkills(home, nil, roots...); err != nil {
		t.Fatal(err)
	}
	for _, base := range links {
		if _, err := os.Lstat(filepath.Join(base, "skills", "goswarm")); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("entry survived cleanup", base, err)
		}
	}
}

func TestClaudeSkillPreservesUnmanagedRoots(t *testing.T) {
	home := t.TempDir()
	other := t.TempDir()
	redirect := filepath.Join(home, "redirect")
	if err := linkSkillDir(other, redirect); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(redirect)
	custom := filepath.Join(home, "existing")
	own := filepath.Join(custom, "skills", "goswarm", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(own), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("personal"), 0600); err != nil {
		t.Fatal(err)
	}
	bases := []string{custom, filepath.Join(redirect, "profile"), "relative"}
	_, err := reconcileSkills(home, managed([]byte("fixture")), bases...)
	if !errors.Is(err, os.ErrInvalid) || !errors.Is(err, os.ErrExist) || !errors.Is(err, os.ErrPermission) {
		t.Fatal("missing configuration conflict", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "goswarm", "SKILL.md")); err != nil {
		t.Fatal("conflict blocked default install", err)
	}
	_, _ = reconcileSkills(home, nil, bases...)
	if data, err := os.ReadFile(own); err != nil || string(data) != "personal" {
		t.Fatal("overwrote user skill", err)
	}
	if entries, err := os.ReadDir(other); err != nil || len(entries) > 0 {
		t.Fatal("wrote through a redirect", err)
	}
}
