package hubui

import (
	"context"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
)

// A picker owns these choices until it closes. Discovery must never overwrite
// the source session's model, even if several Agents are browsed in succession.
type modelBrowse struct {
	permissionOptions            Object
	permission                   string
	source, agent, model, effort string
	workspace                    string
	models                       []Object
	modelChosen                  bool
	loading, refreshing          bool
	err                          string
}

func (b *modelBrowse) effortControl() Object {
	for _, m := range b.models {
		if str(m, "id") == b.model {
			return object(m["effort"])
		}
	}
	return nil
}

// catalogueView shows a discovered list while keeping a selection it still
// offers. A failed discovery leaves the previous list untouched.
func catalogueView(b *modelBrowse, value any, err error) *modelBrowse {
	next := *b
	next.setCatalogue(value, err)
	next.modelChosen = false
	for _, m := range next.models {
		if str(m, "id") == b.model {
			next.model = b.model
			next.modelChosen = b.modelChosen
			for _, choice := range objects(next.effortControl()["choices"]) {
				if str(choice, "id") == b.effort {
					next.effort = b.effort
				}
			}
			break
		}
	}
	return &next
}

// Discovery is bounded by the API. This context only ends when the view goes.
func (s *State) browseModels(cx *core.Scope, view *core.Signal[*modelBrowse], agent string) context.CancelFunc {
	if agent == s.sessionAgent(s.selected) {
		view.Set(nil)
		return func() {}
	}
	previous := view.GetUntracked()
	// Choosing the Agent that is already being browsed asks for a fresh list.
	refresh := previous != nil && previous.source == s.key() && previous.agent == agent
	target, path := s.target, s.messageCWD()
	if !refresh {
		// A cached list is usable at once; a stale one refreshes on its own.
		if models, ok := s.draftModels.lookup(s.api, composerDestination{target, agent, path}); ok {
			view.Set(catalogueView(&modelBrowse{source: s.key(), agent: agent}, models, nil))
			return func() {}
		}
	}
	pending := &modelBrowse{source: s.key(), agent: agent, loading: true}
	if refresh {
		pending.models, pending.model, pending.effort = previous.models, previous.model, previous.effort
		pending.modelChosen = previous.modelChosen
	}
	view.Set(pending)
	ctx, cancel := context.WithCancel(s.ctx)
	go func() {
		v, err := s.draftModels.read(ctx, s.api, composerDestination{target, agent, path}, refresh)
		cx.Post(func() {
			defer cancel()
			current := view.GetUntracked()
			if ctx.Err() != nil || current == nil || current.source != pending.source || current.agent != agent || s.key() != pending.source {
				return
			}
			view.Set(catalogueView(current, v, err))
		})
	}()
	return cancel
}

func (s *State) refreshSessionModels() {
	if s.selected == nil || !s.connected() || s.actionPending("refresh-models:"+s.key()) {
		return
	}
	s.modelRequest++
	request, key, target, agent, id := s.modelRequest, s.key(), s.target, str(s.selected, "providerId"), str(s.selected, "id")
	s.runActionResult(s.ctx, "refresh-models:"+key, false, func(ctx context.Context) (any, error) {
		return rpc(ctx, s.api, target, agent, id, "models", Object{"fresh": true})
	}, func(v any, err error) {
		if request != s.modelRequest || s.key() != key {
			return
		}
		// Automatic reads report failures inside the picker and leave unrelated
		// conversation errors alone.
		s.sessionModelsFailed = err != nil
		if err == nil {
			s.setConnectionIssue(target, "models", nil)
			s.applySessionModels(objects(v))
			s.composerControlsRevision++
		}
	})
}

func (b *modelBrowse) setCatalogue(value any, err error) {
	b.loading, b.refreshing = false, false
	if err != nil {
		b.err = userErrorText(locales.Current(), err)
		return
	}
	b.model, b.effort, b.err = "", "", ""
	b.models = objects(value)
	for _, m := range b.models {
		if flag(m, "default") {
			b.model = str(m, "id")
			break
		}
	}
}

func (s *State) setDraftBrowseChoice(d *projectDraft, pick *modelBrowse) {
	d.Model, d.Effort = pick.model, pick.effort
	if d.History != nil && !pick.modelChosen && pick.effort == "" {
		d.Model = ""
	}
	s.model, s.models = pick.model, pick.models
	s.updateProjectEffort(d)
	s.saveProjectDrafts()
	s.changed()
}
