//go:build !unix && !windows

package codex

import (
	"os/exec"

	"github.com/monkeyWie/goswarm/internal/provider"
)

func startDetachedRuntime(*exec.Cmd) error { return provider.ErrUnavailable }
