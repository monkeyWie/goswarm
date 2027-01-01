package hubui

import (
	"context"
	"errors"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

// A search result can predate the controller's first cached page. Request a
// detached reading window only on selection. Its provider cursor is not a
// continuation of the local tail and must never advance the local checkpoint.
func readPromptWindow(ctx context.Context, api API, route persistence.Session, cursor, want string) (persistence.HistoryPage, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	seen := map[string]bool{}
	for range 12 {
		if seen[cursor] {
			break
		}
		seen[cursor] = true
		v, err := rpc(ctx, api, route.Env, route.Provider, route.ID, "transcript", Object{"cursor": cursor, "historyItems": persistence.PageSize, "fresh": true})
		if err != nil {
			return persistence.HistoryPage{}, err
		}
		view := object(v)
		if id := str(object(view["session"]), "id"); id != "" && id != route.ID {
			break
		}
		for _, m := range messages(view) {
			if want == "" || m.ID == want {
				view["_promptWindow"] = true
				view["_localOlder"] = false
				return persistence.HistoryPage{Transcript: view}, nil
			}
		}
		cursor = str(view, "nextCursor")
		if cursor == "" {
			break
		}
	}
	return persistence.HistoryPage{}, errors.New(locales.Current().HistoryPositionChanged())
}

// Keep pages fetched from a remote search separate from local database
// ordinals. Moving back towards the tail restores the more recent window.
func (s *State) olderPromptWindow(owner context.Context, current func() bool) {
	route := promptSession(s.selected)
	key, generation := s.key(), s.sessionGeneration
	cursor := str(s.reading, "nextCursor")
	if cursor == "" {
		return
	}
	s.runScopedAction(owner, "history:"+key, false, func(ctx context.Context) (any, error) {
		return readPromptWindow(ctx, s.api, route, cursor, "")
	}, func(value any) {
		page := value.(persistence.HistoryPage)
		s.readingPages = append([]persistence.HistoryPage{page}, s.readingPages[:min(len(s.readingPages), historyWindowPages-1)]...)
		s.reading = pageView(s.readingPages)
		s.rebuildMessages()
		s.changed()
	}, func() bool { return s.key() == key && generation == s.sessionGeneration && current() })
}
