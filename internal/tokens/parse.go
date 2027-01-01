//go:build !js

package tokens

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode"
)

type checkpoint struct {
	Pos, Modified          int64
	Anchor, Model, Session string
	Previous               Counts
}
type meter struct {
	Input        int64 `json:"input_tokens"`
	Output       int64 `json:"output_tokens"`
	Read         int64 `json:"cache_read_input_tokens"`
	Write        int64 `json:"cache_creation_input_tokens"`
	Cached       int64 `json:"cached_input_tokens"`
	Saved        int64 `json:"cache_write_input_tokens"`
	CachedTokens int64 `json:"cached_tokens"`
	CacheRead    int64 `json:"cache_read_tokens"`
}

func (m meter) inclusive() Counts {
	read := min(m.Input, max(m.Cached, m.Read, m.CachedTokens, m.CacheRead))
	write := min(m.Saved, m.Input-read)
	return Counts{m.Input - read - write, m.Output, read, write}
}
func modelName(s string) string {
	if len(s) > 128 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return ""
	}
	return strings.TrimSpace(s)
}

// Decode only accounting metadata. No prompts, responses or project paths
// are persisted or copied into the controller protocol.
func (cp *checkpoint) parse(kind string, line []byte) (event, bool) {
	var e event
	if kind == "codex" {
		if !bytes.Contains(line, []byte(`"token_count"`)) && !bytes.Contains(line, []byte(`"turn_context"`)) && !bytes.Contains(line, []byte(`"session_meta"`)) {
			return e, true
		}
		var r struct {
			Type, Timestamp string
			Payload         struct {
				ID, Model, Type string
				Info            *struct {
					Total *meter `json:"total_token_usage"`
					Last  *meter `json:"last_token_usage"`
				}
			}
		}
		if json.Unmarshal(line, &r) != nil {
			return e, false
		}
		p := r.Payload
		if r.Type == "session_meta" && p.ID != "" {
			cp.Session = ID(p.ID)
		}
		if r.Type == "turn_context" {
			cp.Model = modelName(p.Model)
		}
		if r.Type != "event_msg" || p.Type != "token_count" || p.Info == nil {
			return e, true
		}
		total, last := p.Info.Total, p.Info.Last
		if total != nil {
			n := total.inclusive()
			prev := cp.Previous
			if prev == n {
				return e, true
			}
			cp.Previous = n
			if last == nil {
				if n.Total() < prev.Total() {
					return e, true
				}
				e.Counts = Counts{n.Input - prev.Input, n.Output - prev.Output, n.Read - prev.Read, n.Write - prev.Write}
			}
		}
		if last != nil {
			e.Counts = last.inclusive()
		}
		tm, _ := time.Parse(time.RFC3339Nano, r.Timestamp)
		e.ts = tm.Unix()
		e.key = ID(kind, r.Timestamp, e.Counts, cp.Previous)
		e.session, e.model = cp.Session, cp.Model
		return e, e.ts > 0
	}
	if kind == "muse" {
		if !bytes.Contains(line, []byte("model_")) && !bytes.Contains(line, []byte("model.")) {
			return e, true
		}
		var r struct {
			At      int64  `json:"recorded_at"`
			Type    string `json:"payload_type"`
			Payload struct {
				Record struct {
					Model     string `json:"model_id"`
					Effective struct {
						Model string `json:"model_id"`
					}
				}
				Event struct {
					Kind, Model string
					Usage       meter
				}
			}
		}
		if json.Unmarshal(line, &r) != nil {
			return e, false
		}
		if m := r.Payload.Record.Model; m != "" {
			cp.Model = modelName(m)
		}
		if m := r.Payload.Record.Effective.Model; m != "" {
			cp.Model = modelName(m)
		}
		v := r.Payload.Event
		if r.Type != "runtime.session" || v.Kind != "model_completed" {
			return e, true
		}
		e.Counts = v.Usage.inclusive()
		e.ts = r.At / 1e6
		e.session, e.model = cp.Session, cp.Model
		if v.Model != "" {
			e.model = modelName(v.Model)
		}
		e.key = ID(kind, r.At, e.Counts)
		return e, e.ts > 0
	}
	if !bytes.Contains(line, []byte(`"usage"`)) || !bytes.Contains(line, []byte(`"assistant"`)) {
		return e, true
	}
	var r struct {
		Type, Timestamp, RequestID, SessionID, UUID, ID string
		Message                                         struct {
			Model, Role, ID string
			Usage           struct {
				meter
				Input, Output, CacheRead, CacheWrite int64
			}
		}
	}
	if json.Unmarshal(line, &r) != nil {
		return e, false
	}
	m := r.Message
	if m.Role != "assistant" {
		return e, true
	}
	u := m.Usage
	tm, _ := time.Parse(time.RFC3339Nano, r.Timestamp)
	e.ts = tm.Unix()
	e.session, e.model = cp.Session, modelName(m.Model)
	if r.SessionID != "" {
		e.session = ID(r.SessionID)
	}
	if kind == "claude" && r.Type == "assistant" {
		e.Counts = Counts{u.meter.Input, u.meter.Output, u.Read, u.Write}
		switch {
		case m.ID != "":
			e.key = ID(kind, m.ID, r.RequestID)
		case r.UUID != "":
			e.key = ID(kind, r.UUID)
		}
	} else if kind == "pi" && r.Type == "message" {
		e.Counts = Counts{u.Input, u.Output, u.CacheRead, u.CacheWrite}
		if r.ID != "" {
			e.key = ID(kind, r.Timestamp, r.ID)
		}
	}
	if e.key == "" {
		e.key = ID(kind, r.Timestamp, e.Counts, e.model)
	}
	return e, e.ts > 0
}
