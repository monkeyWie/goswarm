package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var ErrScriptLauncher = errors.New("script launcher requires a shell")

// LookNativePath skips script shims that would re-interpret arguments in a
// shell. A shim earlier in PATH must not hide an installed native CLI.
func LookNativePath(command string) (string, error) {
	path, err := exec.LookPath(command)
	if err != nil {
		return "", err
	}
	if nativeExtension(path) {
		return path, nil
	}
	if filepath.Ext(command) == "" {
		if exe, err := exec.LookPath(command + ".exe"); err == nil && nativeExtension(exe) {
			return exe, nil
		}
	}
	return "", ErrScriptLauncher
}

func nativeExtension(path string) bool {
	ext := filepath.Ext(path)
	return strings.EqualFold(ext, ".exe") || strings.EqualFold(ext, ".com")
}

func isExecutable(st os.FileInfo) bool { return nativeExtension(st.Name()) }

func standaloneCLI() string {
	if path, err := LookNativePath("codex"); err == nil {
		return path
	}
	dir := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
		return ""
	}
	path := filepath.Join(dir, "Programs", "OpenAI", "Codex", "bin", "codex.exe")
	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
		return path
	}
	return ""
}
