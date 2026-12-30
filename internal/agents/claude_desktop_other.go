//go:build (!darwin && !windows) || ios

package agents

import "context"

func claudeDesktopStores() []string { return nil }

func claudeDesktopCLI(context.Context, string) string { return "" }
