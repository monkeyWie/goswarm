package hubui

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/monkeyWie/goswarm/internal/tokens"
	"github.com/nsgo-dev/nsgo/core"
)

func tokenStoreKey(target string) string { return "token-stats/" + url.PathEscape(target) }

type tokenSnapshot struct {
	Epoch           string
	After           int64
	First           int64
	Calendar        string
	Rows            []tokens.Row
	Partial, Denied bool
	failed          bool
}

func (s *State) tokenSnapshot(id string) tokenSnapshot {
	var snap tokenSnapshot
	if raw, ok := s.cx.Storage().GetItem(tokenStoreKey(id)); ok && json.Unmarshal([]byte(raw), &snap) == nil {
		return snap
	}
	return tokenSnapshot{}
}

func readTokens(ctx context.Context, api API, target string, q tokens.Query, old tokenSnapshot) (tokenSnapshot, error) {
	calendar := tokens.ID(q.Starts)
	if old.First == q.First && old.Calendar == calendar {
		q.Epoch, q.After = old.Epoch, old.After
	}
	var rows map[tokens.Key]tokens.Row
	for page := 0; page < 256; page++ {
		call, cancel := context.WithTimeout(ctx, 20*time.Second)
		val, err := rpc(call, api, target, "", "", tokens.Method, Object{"fresh": true, "params": q})
		cancel()
		if err != nil {
			return old, err
		}
		raw, err := json.Marshal(val)
		var part tokens.Page
		if err != nil || json.Unmarshal(raw, &part) != nil {
			return old, errors.New("invalid token report")
		}
		if part.Denied {
			return tokenSnapshot{Denied: true}, nil
		}
		if page == 0 && part.Epoch != "" && part.Epoch == q.Epoch && part.After == q.After && len(part.Rows) == 0 && !part.More {
			old.Partial = part.Partial
			return old, nil
		}
		if part.Epoch == "" || len(part.Epoch) > 64 || len(part.Rows) > tokens.PageSize || part.After < 0 || part.More && part.After <= q.After || page > 0 && q.Epoch != part.Epoch {
			return old, errors.New("invalid token cursor")
		}
		if rows == nil {
			rows = map[tokens.Key]tokens.Row{}
			if part.Epoch == q.Epoch && part.After >= q.After {
				for _, r := range old.Rows {
					rows[r.Key] = r
				}
			}
		}
		for _, r := range part.Rows {
			if r.Day < q.First || r.Day >= q.First+tokens.Days*86400 || r.Day%86400 != 0 || !r.Valid() || len(r.Session) != 32 || r.Local != "" && len(r.Local) != 32 || len(r.Agent) > 64 || len(r.Model) > 128 {
				return old, errors.New("invalid token bucket")
			}
			rows[r.Key] = r
		}
		q.Epoch, q.After = part.Epoch, part.After
		if part.More {
			continue
		}
		result := tokenSnapshot{Epoch: q.Epoch, After: q.After, First: q.First, Calendar: calendar, Partial: part.Partial}
		for _, r := range rows {
			result.Rows = append(result.Rows, r)
		}
		return result, nil
	}
	return old, errors.New("token page budget exhausted")
}

type tokenSource struct {
	id, name          string
	online, supported bool
}

func (s *State) tokenSources() []tokenSource {
	var sources []tokenSource
	for _, d := range s.devices {
		id := str(d, "id")
		if id == "" {
			continue
		}
		name := deviceName(d)
		if id == "local" {
			name = s.localDeviceName(s.cx)
		}
		sources = append(sources, tokenSource{id: id, name: name, online: s.connectionReady(id), supported: flag(d, "tokenUsage")})
	}
	return sources
}

type tokenData struct {
	sources []tokenSource
	reports map[string]tokenSnapshot
	pending map[string]bool
	today   int64
}

func (s *State) tokenCalendar(t time.Time) tokens.Query {
	now := s.localTime(t)
	q := tokens.Calendar(now)
	// Browser dates carry a fixed offset for one instant only. Resolve the
	// offset at each boundary so both sides of DST agree with the calendar.
	if now.Location().String() == "Browser" {
		for i, start := range q.Starts {
			_, offset := s.localTime(time.Unix(start, 0)).Zone()
			q.Starts[i] = q.First + int64(i)*86400 - int64(offset)
		}
	}
	return q
}

// The preview reads the shared reports without constructing the detail
// breakdown or reloading the persisted rows on each device update.
func (v *tokenData) todayTotal() (total int64, known, busy bool) {
	seen := map[string]bool{}
	for _, src := range v.sources {
		r := v.reports[src.id]
		if src.online && !src.supported || r.Denied {
			continue
		}
		busy = busy || v.pending[src.id]
		if r.Epoch == "" || seen[r.Epoch] || r.First+(tokens.Days-1)*86400 != v.today {
			continue
		}
		seen[r.Epoch] = true
		for _, item := range r.Rows {
			if item.Day == v.today {
				total += item.Total()
			}
		}
	}
	return total, len(seen) > 0, busy
}

// Only the transition from closed to visible starts a read. Details keep
// the preview's snapshot and any requests that are still in flight.
func (s *State) watchTokens(cx *core.Scope, visible func() bool) func() *tokenData {
	active := core.NewMemo(cx, visible)
	data := core.NewSignalFunc(cx, &tokenData{}, nil)
	cx.Effect(func() {
		if active.Get() {
			cx.Untrack(func() { s.startTokenSync(cx.Child(), data.Set) })
		} else {
			data.Set(&tokenData{})
		}
	})
	return data.Get
}

func (s *State) startTokenSync(cx *core.Scope, publish func(*tokenData)) {
	ctx, stop := context.WithCancel(s.ctx)
	cx.Cleanup(stop)
	q := s.tokenCalendar(cx.WallTime())
	v := &tokenData{
		sources: s.tokenSources(),
		reports: map[string]tokenSnapshot{},
		pending: map[string]bool{},
		today:   q.First + (tokens.Days-1)*86400,
	}
	semaphore := make(chan struct{}, 4)
	for _, t := range v.sources {
		prev := s.tokenSnapshot(t.id)
		v.reports[t.id] = prev
		if !t.online || !t.supported {
			continue
		}
		v.pending[t.id] = true
		go func() {
			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				return
			}
			snap, err := readTokens(ctx, s.api, t.id, q, prev)
			<-semaphore
			if ctx.Err() != nil {
				return
			}
			snap.failed = err != nil
			changed := prev.After != snap.After || prev.Epoch != snap.Epoch || snap.Calendar != prev.Calendar || prev.Partial != snap.Partial
			var raw []byte
			if err == nil && changed && !snap.Denied {
				raw, _ = json.Marshal(snap)
			}
			cx.Post(func() {
				if ctx.Err() != nil || !v.pending[t.id] {
					return
				}
				delete(v.pending, t.id)
				v.reports[t.id] = snap
				if snap.Denied {
					s.cx.Storage().RemoveItem(tokenStoreKey(t.id))
				} else if len(raw) > 0 {
					_ = s.cx.Storage().SetItem(tokenStoreKey(t.id), string(raw))
				}
				publish(v)
			})
		}()
	}
	publish(v)

	// Forget removed devices immediately, without reading other hosts again.
	cx.Effect(func() {
		s.read()
		n := len(v.sources)
		v.sources = slices.DeleteFunc(v.sources, func(t tokenSource) bool {
			if s.networkDevice(t.id) != nil {
				return false
			}
			delete(v.pending, t.id)
			delete(v.reports, t.id)
			s.cx.Storage().RemoveItem(tokenStoreKey(t.id))
			return true
		})
		if len(v.sources) != n {
			publish(v)
		}
	})
}
