package codex

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/rpc"
)

const fullTurnPageSize = 4

// A history proxy only reads existing threads. It never subscribes, resumes
// a writer or starts an executor. Keep its lifetime tied to this exact owner.
type historyReader struct {
	dial   func(context.Context, bool) (*rpc.Client, error)
	life   context.Context
	lease  chan struct{}
	client *rpc.Client // protected by lease
}

func newHistoryReader(owner *rpc.Client, dial func(context.Context, bool) (*rpc.Client, error)) *historyReader {
	life, cancel := context.WithCancel(context.Background())
	r := &historyReader{dial: dial, life: life, lease: make(chan struct{}, 1)}
	go func() {
		<-owner.Done()
		cancel()
		r.lease <- struct{}{}
		r.discard()
		<-r.lease
	}()
	return r
}

func (r *historyReader) discard() {
	if r.client != nil {
		_ = r.client.Close()
		r.client = nil
	}
}

// A single outstanding page per reader makes an oversized frame attributable
// to one request. Only that read can be repeated, at exactly the same cursor.
func (p *Provider) readTurnPage(ctx context.Context, owner *rpc.Client, params map[string]any, out any) error {
	p.mu.Lock()
	if owner == nil {
		owner = p.threadBackendLocked(stringValue(params["threadId"]))
	}
	reader := p.runtimes[owner].history
	p.mu.Unlock()
	if owner == nil || !owner.Alive() {
		return provider.ErrUnavailable
	}
	args := maps.Clone(params)
	limit, _ := params["limit"].(int)
	if limit < 1 || limit > fullTurnPageSize {
		limit = fullTurnPageSize
	}
	args["limit"] = limit
	if reader == nil { // A process-bound stdio executor has no socket to reattach to.
		return owner.Call(ctx, "thread/turns/list", args, out)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	stop := context.AfterFunc(reader.life, cancel)
	defer stop()
	select {
	case reader.lease <- struct{}{}:
		defer func() { <-reader.lease }()
	case <-owner.Done():
		return provider.ErrUnavailable
	case <-ctx.Done():
		return ctx.Err()
	}
	large := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !owner.Alive() {
			return provider.ErrUnavailable
		}
		if reader.client == nil || !reader.client.Alive() {
			c, err := reader.dial(ctx, large)
			if err != nil {
				return err
			}
			reader.client = c
		}
		err := reader.client.Call(ctx, "thread/turns/list", args, out)
		if large || ctx.Err() != nil || !reader.client.Alive() {
			reader.discard()
		}
		if !owner.Alive() {
			return provider.ErrUnavailable
		}
		if !errors.Is(err, rpc.ErrMessageTooBig) || large {
			return err
		}
		if limit == 1 {
			large = true
		} else {
			limit /= 2
			args["limit"] = limit
		}
	}
}
