package hubui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

// Snapshot the filtered catalogue on the UI thread. Do not dial offline
// devices or send a host the identities of sessions on another device.
type promptBatch struct {
	target, agent string
	ids           []string
	order         int
}

func (s *State) promptBatches(sessions []persistence.Session) []promptBatch {
	type source struct{ target, agent string }
	bySource := map[source]int{}
	ready := map[string]bool{}
	var batches []promptBatch
	for _, k := range sessions {
		online, checked := ready[k.Env]
		if !checked {
			online = k.Env == control.LocalTarget || s.connectionReady(k.Env)
			ready[k.Env] = online
		}
		if k.Provider == projectDraftProvider || !online {
			continue
		}
		if k.Env == control.LocalTarget && (k.Provider != "codex-app" || !s.api.CanHost()) {
			continue
		}
		src := source{k.Env, k.Provider}
		i, ok := bySource[src]
		if !ok || len(batches[i].ids) == control.PromptBatchSize {
			i = len(batches)
			bySource[src] = i
			batches = append(batches, promptBatch{target: k.Env, agent: k.Provider})
		}
		batches[i].ids = append(batches[i].ids, k.ID)
	}
	// Interleave batches so one large catalogue cannot occupy every worker.
	byDevice := make(map[string]int)
	for i := range batches {
		b := &batches[i]
		b.order = byDevice[b.target]
		byDevice[b.target]++
	}
	slices.SortStableFunc(batches, func(a, b promptBatch) int { return a.order - b.order })
	return batches
}

func (b promptBatch) read(ctx context.Context, api API, text string, detail bool, offset int) ([]persistence.PromptHit, error) {
	params := control.PromptSearchParams{Sessions: b.ids}
	session := ""
	if detail {
		session = b.ids[0]
		params = control.PromptSearchParams{Offset: offset}
	}
	v, err := rpc(ctx, api, b.target, b.agent, session, control.PromptSearch, Object{"text": text, "params": params, "fresh": true})
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var rows []control.PromptMatch
	if err = json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if len(rows) > control.PromptBatchSize {
		return nil, errors.New("oversized search response")
	}
	hits := make([]persistence.PromptHit, 0, len(rows))
	for _, r := range rows {
		if r.Row == "" || r.Matches < 1 || !slices.Contains(b.ids, r.Session) {
			return nil, errors.New("invalid search result")
		}
		hits = append(hits, persistence.PromptHit{Session: persistence.Session{Env: b.target, Provider: b.agent, ID: r.Session},
			Landmark: persistence.Landmark{ID: r.Row, Preview: r.Preview}, Matches: r.Matches, Host: true, Cursor: r.Cursor})
	}
	return hits, nil
}

// Local results can be shown before the slowest peer responds. A host's
// grouped result supersedes its cached copy without counting either twice.
func queryPromptSources(ctx context.Context, api API, dao persistence.PromptSearcher, q persistence.PromptQuery, batches []promptBatch, publish func([]persistence.PromptHit, bool, bool)) {
	type result struct {
		hits  []persistence.PromptHit
		err   error
		local bool
	}
	results := make(chan result, 8)
	deliver := func(r result) {
		select {
		case results <- r:
		case <-ctx.Done():
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { hits, err := dao.SearchPrompts(ctx, q); deliver(result{hits, err, true}) })
	if len(batches) > 0 {
		remote, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		jobs := make(chan promptBatch, len(batches))
		for _, b := range batches {
			jobs <- b
		}
		close(jobs)
		for range min(6, len(batches)) {
			wg.Go(func() {
				for b := range jobs {
					if remote.Err() != nil {
						return
					}
					hits, err := b.read(remote, api, q.Text, false, 0)
					deliver(result{hits, err, false})
				}
			})
		}
	}
	go func() { wg.Wait(); close(results) }()
	index := make(map[persistence.Session]int)
	// Select the same page even if devices finish in a different order.
	rank := make(map[persistence.Session]int, len(q.Sessions))
	for i, k := range q.Sessions {
		rank[k] = i
	}
	less := func(a, b persistence.PromptHit) int { return rank[a.Session] - rank[b.Session] }
	var merged []persistence.PromptHit
	failed := false
	for r := range results {
		if ctx.Err() != nil {
			return
		}
		if r.err != nil {
			if r.local {
				failed = true
			}
			continue
		}
		changed := false
		for _, h := range r.hits {
			if i, ok := index[h.Session]; ok {
				if h.Host && !merged[i].Host {
					merged[i] = h
					changed = true
				}
			} else {
				index[h.Session] = len(merged)
				merged = append(merged, h)
				changed = true
			}
		}
		if changed && len(batches) > 0 {
			slices.SortStableFunc(merged, less)
			merged = merged[:min(q.Limit, len(merged))]
			clear(index)
			for i, h := range merged {
				index[h.Session] = i
			}
			publish(slices.Clone(merged), true, false)
		}
	}
	if ctx.Err() == nil {
		publish(merged, false, failed)
	}
}

func promptDetails(ctx context.Context, api API, dao persistence.PromptSearcher, q persistence.PromptQuery, host bool) ([]persistence.PromptHit, error) {
	if !host {
		return dao.SearchPrompts(ctx, q)
	}
	k := q.Sessions[0]
	b := promptBatch{target: k.Env, agent: k.Provider, ids: []string{k.ID}}
	remote, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var hits []persistence.PromptHit
	for len(hits) < q.Limit {
		page, err := b.read(remote, api, q.Text, true, len(hits))
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if cached, e := dao.SearchPrompts(ctx, q); e == nil && len(cached) > 0 {
				return cached, nil
			}
			return nil, err
		}
		hits = append(hits, page...)
		if len(page) < control.PromptBatchSize || len(hits) >= page[0].Matches {
			break
		}
	}
	return hits, nil
}
