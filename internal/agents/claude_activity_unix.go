//go:build unix

package agents

import (
	"errors"
	"syscall"
)

func claudeProcessAlive(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
