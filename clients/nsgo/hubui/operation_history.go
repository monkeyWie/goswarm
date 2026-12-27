package hubui

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/pkg/persistence"
	"github.com/nsgo-dev/nsgo/core"
)

type operationSession struct {
	target, agent, session string
}

type operationQuery struct {
	target, agent, session, revision string
}

func (s *State) observeOperationHistory(cx *core.Scope) {
	query := core.NewMemo(cx, func() operationQuery {
		s.read()
		agent, session := str(s.selected, "providerId"), str(s.selected, "id")
		if s.target == "" || agent == "" || session == "" {
			return operationQuery{}
		}
		revision := ""
		if source := s.activitySources[s.target]; source != nil {
			revision = source.history
		}
		return operationQuery{s.target, agent, session, revision}
	})
	var previous operationSession
	var liveLoaded bool
	var cacheGen uint64
	var cancelLive context.CancelFunc
	var cancelCache context.CancelFunc
	cx.Cleanup(func() {
		cacheGen++
		if cancelLive != nil {
			cancelLive()
		}
		if cancelCache != nil {
			cancelCache()
		}
	})
	cx.Effect(func() {
		q := query.Get()
		if cancelLive != nil {
			cancelLive()
			cancelLive = nil
		}
		current := operationSession{q.target, q.agent, q.session}
		if previous != current {
			if cancelCache != nil {
				cancelCache()
				cancelCache = nil
			}
			cacheGen++
			gen := cacheGen
			liveLoaded = false
			previous = current
			cx.Untrack(func() { s.applyOperationHistory(nil) })
			if current.session != "" {
				if dao, ok := s.api.(persistence.ReadDAO); ok {
					cacheCtx, stopCache := context.WithTimeout(s.ctx, 5*time.Second)
					cancelCache = stopCache
					go func(sel operationSession, gen uint64) {
						rows, err := dao.LoadList(cacheCtx, persistence.Session{Env: sel.target, Provider: sel.agent, ID: sel.session}, persistence.OperationList)
						stopCache()
						if err != nil || len(rows) == 0 {
							return
						}
						cached := activityRows(rows, sel.target, "order")
						cx.Post(func() {
							cur := query.GetUntracked()
							if s.ctx.Err() == nil && cacheGen == gen && !liveLoaded && (operationSession{cur.target, cur.agent, cur.session}) == sel {
								s.applyOperationHistory(cached)
							}
						})
					}(current, gen)
				}
			}
		}
		if q.session == "" || q.revision == "" {
			return
		}
		ctx, stop := context.WithCancel(s.ctx)
		cancelLive = stop
		go func() {
			for delay := time.Second; ctx.Err() == nil; delay = min(delay*2, 30*time.Second) {
				rows, ok := readOperationHistory(ctx, s.api, q)
				if ok {
					cx.Post(func() {
						if ctx.Err() == nil && query.GetUntracked() == q {
							liveLoaded = true
							s.applyOperationHistory(rows)
							s.saveCachedOperationHistory(q, rows)
						}
					})
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
			}
		}()
	})
}

func (s *State) saveCachedOperationHistory(q operationQuery, rows []Object) {
	dao, ok := s.api.(persistence.ReadDAO)
	if !ok {
		return
	}
	snapshot := make([]persistence.Object, len(rows))
	for i, row := range rows {
		snapshot[i] = copyObject(row)
	}
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
		defer cancel()
		_ = dao.SaveList(ctx, persistence.Session{Env: q.target, Provider: q.agent, ID: q.session}, persistence.OperationList, snapshot)
	}()
}

func readOperationHistory(ctx context.Context, api API, q operationQuery) ([]Object, bool) {
	var rows []Object
	for cursor := ""; ctx.Err() == nil; {
		read, cancel := context.WithTimeout(ctx, 10*time.Second)
		v, err := rpc(read, api, q.target, q.agent, q.session, control.OperationHistory, Object{"fresh": true, "cursor": cursor})
		cancel()
		page := object(v)
		if err != nil || page["operations"] == nil {
			return nil, false
		}
		for _, op := range objects(page["operations"]) {
			if str(op, "parentAgent") == q.agent && str(op, "parentSession") == q.session {
				rows = append(rows, op)
			}
		}
		next := str(page, "next")
		if next == "" {
			return activityRows(rows, q.target, "order"), true
		}
		n, err := strconv.ParseInt(next, 10, 64)
		prev, _ := strconv.ParseInt(cursor, 10, 64)
		if err != nil || n <= 0 || cursor != "" && n >= prev {
			return nil, false
		}
		cursor = next
	}
	return nil, false
}

func (s *State) applyOperationHistory(rows []Object) {
	if len(rows) == 0 && len(s.operationHistory) == 0 {
		return
	}
	before := s.activityTurns()
	s.operationHistory = rows
	s.updateDeviceCards()
	if !maps.Equal(before, s.activityTurns()) {
		s.rebuildMessages()
	}
	s.changed()
}

// Finished rows and the last progress event may overlap during a refresh.
func (s *State) sessionOperations(target string, source *activitySource) []Object {
	if target != s.target || len(s.operationHistory) == 0 {
		return source.operations
	}
	rows := slices.Clone(s.operationHistory)
	for _, op := range source.operations {
		i, found := slices.BinarySearchFunc(rows, number(op, "order"), func(a Object, n int64) int { return cmp.Compare(number(a, "order"), n) })
		if !found {
			rows = slices.Insert(rows, i, op)
		}
	}
	return rows
}
