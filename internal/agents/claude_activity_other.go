//go:build !unix && !windows

package agents

import "context"

func claudeBusySessions(ctx context.Context, _ string, _ bool) (map[string]bool, error) {
	return nil, ctx.Err()
}
