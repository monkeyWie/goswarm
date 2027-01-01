//go:build !windows

package system

import (
	"os"
	"os/exec"
)

func isExecutable(st os.FileInfo) bool { return st.Mode()&0111 != 0 }

func standaloneCLI() string {
	p, _ := exec.LookPath("codex")
	return p
}
