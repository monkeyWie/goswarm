package codex

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

// Codex owns the transcript. Keep only confirmed user items in an isolated
// search projection, never replacing the controller's paginated history.
type observedPrompts struct {
	remove          bool
	session         string
	turns, messages []persistence.Row
}

func (p *Provider) observePrompts(session, cursor string, turns []provider.Turn) {
	if p.prompts == nil || session == "" {
		return
	}
	batch := observedPrompts{session: session}
	for _, turn := range turns {
		if turn.ID == "" {
			continue
		}
		first := true
		for n, item := range turn.Items {
			if item.Role != "user" || item.ID == "" || item.TextOffset != nil || strings.TrimSpace(item.Text) == "" {
				continue
			}
			if first {
				first = false
				at := turn.RecencyAt
				if item.TimestampMS != nil {
					at = *item.TimestampMS
				}
				batch.turns = append(batch.turns, persistence.Row{Turn: turn.ID, Position: int(at), Value: persistence.Object{"id": turn.ID}})
			}
			batch.messages = append(batch.messages, persistence.Row{Turn: turn.ID, Item: item.ID, Position: n, Value: persistence.Object{"id": item.ID, "role": "user", "text": item.Text, "searchCursor": cursor}})
		}
	}
	if len(batch.messages) > 0 {
		// A controller opening this page will submit the same stable IDs again.
		select {
		case p.prompts <- batch:
		default:
			log.Print("Codex prompt index queue full")
		}
	}
}

func (p *Provider) RunPromptIndex(ctx context.Context, db *appdb.Handle) {
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-p.prompts:
			run, cancel := context.WithTimeout(ctx, 3*time.Second)
			err := b.commit(run, db)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Print("Codex prompt indexing failed")
			}
		}
	}
}

func (b observedPrompts) commit(ctx context.Context, db *appdb.Handle) error {
	k := persistence.Session{Env: "@observed", Provider: "codex-app", ID: b.session}
	if b.remove {
		_, err := db.ExecContext(ctx, "DELETE FROM history_heads WHERE env=? AND provider=? AND session=?", k.Env, k.Provider, k.ID)
		return err
	}
	patch := persistence.HistoryPatch{Revision: persistence.Revision(), Head: persistence.Object{}, Turns: b.turns, Messages: b.messages}
	err := db.QueryRowContext(ctx, "SELECT revision FROM history_heads WHERE env=? AND provider=? AND session=?", k.Env, k.Provider, k.ID).Scan(&patch.Base)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return db.ApplyHistory(ctx, k, patch)
}
