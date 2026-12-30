package agentcli

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed goswarm/SKILL.md
var skill string

func skillContent() ([]byte, error) {
	exe, err := os.Executable()
	if err != nil || strings.ContainsAny(exe, "\r\n`") {
		return nil, os.ErrInvalid
	}
	return []byte(strings.ReplaceAll(skill, "{{executable}}", exe)), nil
}

func managed(content []byte) []byte {
	return append(content, []byte(fmt.Sprintf("\n<!-- Goswarm managed %x -->\n", sha256.Sum256(content)))...)
}

// SyncSkills exposes a single rendered Skill through per-Agent directory links.
func SyncSkills(enable bool, claudeDirs ...string) error {
	_, err := syncSkills(enable, claudeDirs...)
	return err
}

func syncSkills(enable bool, claudeDirs ...string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", os.ErrInvalid
	}
	var content []byte
	if enable {
		content, err = skillContent()
		if err != nil {
			return "", err
		}
		content = managed(content)
	}
	return reconcileSkills(home, content, append([]string{os.Getenv("CLAUDE_CONFIG_DIR")}, claudeDirs...)...)
}

func reconcileSkills(home string, content []byte, claudeDirs ...string) (string, error) {
	enable := content != nil
	source := filepath.Join(home, ".goswarm", "skills", "goswarm")
	path := filepath.Join(source, "SKILL.md")
	if enable {
		if err := syncSource(home, content); err != nil {
			return "", err
		}
	}
	var result error
	bases := []string{filepath.Join(home, ".agents"), filepath.Join(home, ".claude")}
	seen := make(map[string]bool)
	for _, base := range append(bases, claudeDirs...) {
		if base == "" {
			continue
		}
		if !filepath.IsAbs(base) {
			if enable {
				result = errors.Join(result, os.ErrInvalid)
			}
			continue
		}
		base = filepath.Clean(base)
		if seen[base] || filepath.Join(base, "skills", "goswarm") == source {
			continue
		}
		seen[base] = true
		err := syncSkillLink(home, base, source, enable)
		result = errors.Join(result, err)
	}
	// Remove links first. Never leave a live entry pointing at a deleted source.
	if !enable && result == nil {
		result = syncSource(home, nil)
	}
	return path, result
}

// Each parent must be an ordinary directory. Never follow a redirect through
// a user's skills root when installing or removing an entry.
func skillDir(home string, create bool, parts ...string) (string, error) {
	dir := home
	for _, part := range parts {
		dir = filepath.Join(dir, part)
		if create {
			if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", err
			}
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", os.ErrPermission
		}
	}
	return dir, nil
}

func syncSkillLink(home, base, source string, enable bool) error {
	// Check every component below the home directory, including nested
	// Claude configurations. For external roots, also check the nearest
	// existing directory before creating missing configuration directories.
	parent := home
	rel, err := filepath.Rel(home, base)
	if err != nil || !filepath.IsLocal(rel) {
		parent = base
		for {
			info, err := os.Lstat(parent)
			if err == nil {
				if !info.IsDir() {
					return os.ErrPermission
				}
				break
			}
			if !errors.Is(err, os.ErrNotExist) || filepath.Dir(parent) == parent {
				return err
			}
			if !enable {
				return nil
			}
			parent = filepath.Dir(parent)
		}
		rel, err = filepath.Rel(parent, base)
		if err != nil {
			return err
		}
	}
	parts := strings.Split(rel, string(filepath.Separator))
	dir, err := skillDir(parent, enable, append(parts, "skills")...)
	if !enable && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	link := filepath.Join(dir, "goswarm")
	info, err := os.Lstat(link)
	if errors.Is(err, os.ErrNotExist) {
		if !enable {
			return nil
		}
		return linkSkillDir(source, link)
	}
	if err != nil {
		return err
	}
	// Go may report a Windows junction as ModeIrregular. Readlink
	// identifies both kinds without traversing the destination.
	if !info.IsDir() && !info.Mode().IsRegular() {
		target, err := os.Readlink(link)
		if err != nil {
			return err
		}
		if target == source {
			if enable {
				return nil
			}
			return os.Remove(link)
		}
	}
	if enable {
		return os.ErrExist
	}
	return nil
}

// Only replace or delete a file whose management stamp still matches its body.
func syncSource(home string, content []byte) error {
	dir, err := skillDir(home, content != nil, ".goswarm", "skills", "goswarm")
	if content == nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "SKILL.md")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if content == nil {
			return nil
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(content)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(path)
		}
		return err
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return os.ErrPermission
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if content != nil && bytes.Equal(content, old) {
		return nil
	}
	pos := bytes.LastIndex(old, []byte("\n<!-- Goswarm managed "))
	if pos < 0 || !bytes.Equal(old, managed(bytes.Clone(old[:pos]))) {
		if content == nil {
			return nil
		}
		return os.ErrExist
	}
	if content == nil {
		if err := os.Remove(path); err != nil {
			return err
		}
		_ = os.Remove(dir) // only if empty
		return nil
	}
	tmp, err := os.CreateTemp(dir, ".skill-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(content)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// InstalledSkill returns the canonical path that Codex indexes, including
// when its discovery directory links to the shared Goswarm directory.
func InstalledSkill() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dir, err := skillDir(home, false, ".goswarm", "skills", "goswarm")
	if err != nil {
		return ""
	}
	path := filepath.Join(dir, "SKILL.md")
	content, err := skillContent()
	if err != nil {
		return ""
	}
	want := managed(content)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
		return ""
	}
	if installed, err := os.ReadFile(path); err != nil || !bytes.Equal(installed, want) {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	return resolved
}
