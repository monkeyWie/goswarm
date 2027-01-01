package codex

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/monkeyWie/goswarm/internal/codexipc"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/appdb"
)

func (p *Provider) detachedSessions(ctx context.Context, ids []string) (map[string]bool, error) {
	if p.cfg.DataDir == "" {
		return nil, nil
	}
	return appdb.DetachedSessions(ctx, appdb.Path(p.cfg.DataDir), "codex-app", ids)
}

func (p *Provider) RemoveSession(ctx context.Context, id string, opts provider.RemovalOptions) error {
	if !safeThreadID(id) || p.cfg.DataDir == "" {
		return errors.New("无法确认 Codex 会话或本机目录")
	}
	detached, err := p.detachedSessions(ctx, []string{id})
	if err != nil {
		return err
	}
	if detached[id] {
		return errors.New("此会话已从 Goswarm 移除")
	}
	var out struct{ Thread thread }
	if err := p.call(ctx, "thread/read", map[string]any{"threadId": id}, &out); err != nil {
		return err
	}
	if out.Thread.ID != id {
		return errors.New("会话身份无法确认")
	}
	if provider.SessionBusy(out.Thread.session()) {
		return errors.New("会话正在执行或等待处理，请结束后再移除")
	}
	if !opts.DeleteOriginal {
		return appdb.DetachSession(ctx, appdb.Path(p.cfg.DataDir), "codex-app", id)
	}
	// Never take over another writer or delete private history files ourselves.
	if b := p.appBridge(); b != nil && !b.owns(id) {
		locked, err := codexipc.WriterLocked(filepath.Join(b.home, "thread-writer-locks", id+".lock"))
		if err != nil {
			return fmt.Errorf("无法确认会话写锁: %w", err)
		}
		if locked {
			return errors.New("请先在 Codex 中关闭此会话，再删除原会话")
		}
	}
	err = p.call(ctx, "thread/delete", map[string]any{"threadId": id}, nil)
	if errors.Is(err, provider.ErrUnavailable) {
		return err
	}
	if err == nil && p.prompts != nil {
		// Serialize erasure after already queued snapshots. Deleting the original
		// does not detach its ID or permit replay of the provider mutation.
		select {
		case p.prompts <- observedPrompts{session: id, remove: true}:
		case <-ctx.Done():
		}
	}
	return serverWriteError("thread/delete", err)
}
