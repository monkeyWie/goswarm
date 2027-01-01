//go:build !windows

package agents

import "os/exec"

func lookupExecutable(command string) (string, error) { return exec.LookPath(command) }
func installedACPExecutable(string) string            { return "" }
