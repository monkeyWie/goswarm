package control

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/pkg/persistence"
)

const (
	PromptSearch        = "prompts.search"
	PromptBatchSize     = 128
	MaxPromptQueryBytes = 4096
)

type HostPromptSearcher interface {
	SearchHostPrompts(context.Context, string, []string, string, bool, int, int) ([]persistence.PromptHit, error)
}

// A batch returns one excerpt per matching session. A detail request supplies
// one session in Request.Session instead, and pages through individual hits.
type PromptSearchParams struct {
	Sessions []string `json:"sessions,omitempty"`
	Offset   int      `json:"offset,omitempty"`
}

type PromptMatch struct {
	Session string `json:"session"`
	Row     string `json:"row"`
	Preview string `json:"preview"`
	Matches int    `json:"matches"`
	Cursor  string `json:"cursor,omitempty"`
}

func (d *Dispatcher) searchPrompts(ctx context.Context, r Request) ([]PromptMatch, error) {
	var params PromptSearchParams
	invalid := errors.New("invalid prompt search")
	if d.Prompts == nil || len(r.Text) > MaxPromptQueryBytes || strings.TrimSpace(r.Text) == "" || len(r.Params) > 128<<10 || json.Unmarshal(r.Params, &params) != nil {
		return nil, invalid
	}
	grouped := r.Session == ""
	if !grouped {
		if len(params.Sessions) != 0 || params.Offset < 0 {
			return nil, invalid
		}
		params.Sessions = []string{r.Session}
	} else if params.Offset != 0 {
		return nil, invalid
	}
	if len(params.Sessions) == 0 || len(params.Sessions) > PromptBatchSize {
		return nil, invalid
	}
	for _, id := range params.Sessions {
		if id == "" || len(id) > 512 || strings.ContainsRune(id, 0) {
			return nil, invalid
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	hits, err := d.Prompts.SearchHostPrompts(ctx, r.Provider, params.Sessions, r.Text, grouped, PromptBatchSize, params.Offset)
	if err != nil {
		return nil, err
	}
	out := make([]PromptMatch, 0, len(hits))
	for _, h := range hits {
		out = append(out, PromptMatch{Session: h.Session.ID, Row: h.Landmark.ID, Preview: h.Preview, Matches: h.Matches, Cursor: h.Cursor})
	}
	return out, nil
}
