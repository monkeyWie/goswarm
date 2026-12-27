package hubui

import (
	"cmp"
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

type activitySource struct {
	history           string
	cancel            context.CancelFunc
	live              bool
	cached            bool
	links, operations []Object
}

// Keep a single watch per connected host while retaining cached activity across
// temporary disconnects. Only forgetting a device drops its cached cards.
func (s *State) observeAgentActivity() {
	if s.activitySources == nil {
		s.activitySources = make(map[string]*activitySource)
	}
	known := make(map[string]bool, len(s.devices))
	for _, d := range s.devices {
		if id := str(d, "id"); id != "" {
			known[id] = true
		}
	}
	disconnected := false
	for target, source := range s.activitySources {
		if !known[target] {
			if source.cancel != nil {
				source.cancel()
			}
			source.history = ""
			s.setActivitySource(source, nil, nil)
			delete(s.activitySources, target)
			continue
		}
		if !s.connectionReady(target) {
			if source.cancel != nil {
				source.cancel()
				source.cancel = nil
				source.history = ""
				source.live = false
				disconnected = true
			}
		}
	}
	if disconnected {
		s.refreshActivityLinks()
		s.updateDeviceCards()
		s.changed()
	}
	for _, d := range s.devices {
		id := str(d, "id")
		if id == "" || id == control.LocalTarget && !s.api.CanHost() {
			continue
		}
		source := s.activitySources[id]
		if source == nil {
			source = &activitySource{}
			s.activitySources[id] = source
		}
		if !source.cached && !source.live {
			s.loadCachedActivityLinks(id, source)
		}
		if !s.connectionReady(id) || source.cancel != nil {
			continue
		}
		ctx, cancel := context.WithCancel(s.ctx)
		source.cancel = cancel
		go s.watchAgentActivity(ctx, id, source)
	}
}

func (s *State) loadCachedActivityLinks(target string, source *activitySource) {
	source.cached = true
	dao, ok := s.api.(persistence.ReadDAO)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
		rows, err := dao.LoadList(ctx, persistence.Session{Env: target}, persistence.ActivityLinkList)
		cancel()
		if err != nil || len(rows) == 0 {
			return
		}
		links := activityRows(rows, target, "created")
		s.cx.Post(func() {
			if s.ctx.Err() == nil && s.activitySources[target] == source && !source.live {
				s.setActivitySource(source, links, source.operations)
			}
		})
	}()
}

func (s *State) saveCachedActivityLinks(target string, links []Object) {
	dao, ok := s.api.(persistence.ReadDAO)
	if !ok {
		return
	}
	snapshot := make([]persistence.Object, len(links))
	for i, l := range links {
		snapshot[i] = copyObject(l)
	}
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
		defer cancel()
		_ = dao.SaveList(ctx, persistence.Session{Env: target}, persistence.ActivityLinkList, snapshot)
	}()
}

func (s *State) watchAgentActivity(ctx context.Context, target string, source *activitySource) {
	revision := ""
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		var v any
		var err error
		if target == control.LocalTarget {
			v, err = s.api.Call(ctx, control.AgentActivityWatch, Object{"id": revision}, "", nil)
		} else {
			v, err = s.api.Call(ctx, "client.call", nil, target, Object{"method": control.AgentActivityWatch, "revision": revision})
		}
		batch := object(v)
		next := str(batch, "revision")
		if err == nil && flag(batch, "heartbeat") && next == revision && next != "" {
			backoff = 2 * time.Second
			continue
		}
		if err != nil || next == "" || next == revision || flag(batch, "heartbeat") {
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = 2 * time.Second
		links := activityRows(batch["links"], target, "created")
		operations := activityRows(batch["operations"], target, "order")
		revision = next
		s.cx.Post(func() {
			if ctx.Err() == nil && s.activitySources[target] == source && source.cancel != nil {
				firstLive := !source.live
				source.live = true
				if history := str(batch, "history"); history != source.history {
					// Keep the last progress visible until the completed page arrives.
					if target == s.target && source.history != "" {
						for _, op := range source.operations {
							if str(op, "parentAgent") == str(s.selected, "providerId") && str(op, "parentSession") == str(s.selected, "id") && !slices.ContainsFunc(operations, func(next Object) bool { return str(next, "id") == str(op, "id") }) {
								s.operationHistory = append(s.operationHistory, op)
							}
						}
						slices.SortFunc(s.operationHistory, func(a, b Object) int { return cmp.Compare(number(a, "order"), number(b, "order")) })
					}
					source.history = history
					s.changed()
				}
				if firstLive || !reflect.DeepEqual(source.links, links) {
					s.saveCachedActivityLinks(target, links)
				}
				s.setActivitySource(source, links, operations)
			}
		})
	}
}

// The transport, never a field supplied by a peer, identifies the parent.
func activityRows(v any, target, orderBy string) []Object {
	var rows []Object
	for _, raw := range objects(v) {
		row := copyObject(raw)
		row["parentTarget"] = target
		if target != control.LocalTarget {
			delete(row, "path")
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b Object) int {
		return cmp.Or(cmp.Compare(number(a, orderBy), number(b, orderBy)), strings.Compare(str(a, "id"), str(b, "id")))
	})
	return rows
}

func (s *State) refreshActivityLinks() {
	var merged []Object
	for _, id := range slices.Sorted(maps.Keys(s.activitySources)) {
		merged = append(merged, s.activitySources[id].links...)
	}
	s.setDelegationLinks(merged)
	s.catalogueVersion++
}

func (s *State) setActivitySource(source *activitySource, links, operations []Object) {
	linksChanged := !reflect.DeepEqual(source.links, links)
	operationsChanged := !reflect.DeepEqual(source.operations, operations)
	if !linksChanged && !operationsChanged {
		return
	}
	previous := s.activityTurns()
	source.links, source.operations = links, operations
	if linksChanged {
		s.refreshActivityLinks()
	}
	if operationsChanged {
		s.updateDeviceCards()
	}
	// Progress and status changes update existing controls in place. Only
	// membership changes require projecting the transcript rows again.
	if !maps.Equal(previous, s.activityTurns()) {
		s.rebuildMessages()
	}
	s.changed()
}
