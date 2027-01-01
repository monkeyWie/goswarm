//go:build !js

package tokens

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"
)

type Source struct{ Agent, Kind, Path string }
type Index struct {
	db                *sql.DB
	sources           []Source
	wake              chan struct{}
	scanning, partial atomic.Bool
	last              atomic.Int64
}

func New(db *sql.DB, sources []Source) *Index {
	return &Index{db: db, sources: sources, wake: make(chan struct{}, 1)}
}

// One worker per host. Reads never wait for a directory walk or hold an Agent lock.
func (x *Index) Run(ctx context.Context) {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-x.wake:
		case <-tick.C:
		}
		if ctx.Err() != nil {
			return
		}
		x.scanning.Store(true)
		partial := false
		for _, src := range x.sources {
			if ctx.Err() != nil {
				return
			}
			if x.scan(ctx, src) != nil {
				partial = true
			}
		}
		// Keep a small overlap for date boundaries at either end of the world.
		// Bound each cleanup so a long absence does not stall other SQLite users.
		if _, err := x.db.ExecContext(ctx, "DELETE FROM token_events WHERE seq IN (SELECT seq FROM token_events WHERE ts < ? ORDER BY ts LIMIT 2048)", time.Now().AddDate(0, 0, -Days-2).Unix()); err != nil {
			partial = true
		}
		x.partial.Store(partial)
		x.last.Store(time.Now().Unix())
		x.scanning.Store(false)
	}
}
func (x *Index) Read(ctx context.Context, q Query) (Page, error) {
	var p Page
	if len(q.Starts) != Days+1 || q.After < 0 || q.First%86400 != 0 || q.First < 0 || q.First > 1<<33 {
		return p, errors.New("invalid token calendar")
	}
	for i, t := range q.Starts {
		delta := t - (q.First + int64(i)*86400)
		if delta < -14*3600 || delta > 14*3600 || i > 0 && (t-q.Starts[i-1] < 20*3600 || t-q.Starts[i-1] > 28*3600) {
			return p, errors.New("invalid day boundary")
		}
	}
	if time.Now().Unix()-x.last.Load() >= 30 && x.scanning.CompareAndSwap(false, true) {
		select {
		case x.wake <- struct{}{}:
		default:
		}
	}
	p.Scanning = x.scanning.Load()
	p.Partial = x.partial.Load()
	var high int64
	if err := x.db.QueryRowContext(ctx, "SELECT epoch,coalesce((SELECT max(seq) FROM token_events),0) FROM token_origin").Scan(&p.Epoch, &high); err != nil {
		return p, err
	}
	if p.Epoch == q.Epoch && q.After <= high {
		p.After = q.After
	}
	if p.After == high {
		return p, nil
	}
	starts, _ := json.Marshal(q.Starts)
	// Return whole changed buckets. A replay or late cost correction replaces
	// the bucket, even if another controller scanned the same logs first.
	rows, err := x.db.QueryContext(ctx, `WITH days AS MATERIALIZED (
 SELECT key AS d,value AS start,lead(value) OVER(ORDER BY key) AS stop FROM json_each(?)),
 changed AS MATERIALIZED (
 SELECT d,start,stop,agent,model,session,max(seq) AS revision
 FROM days CROSS JOIN token_events WHERE ts>=start AND ts<stop AND seq>? AND seq<=?
 GROUP BY d,agent,model,session ORDER BY revision LIMIT ?)
 SELECT d,c.agent,c.model,c.session,sum(input),sum(output),sum(cache_read),sum(cache_write),revision
 FROM changed c CROSS JOIN token_events e
 WHERE e.agent=c.agent AND e.model=c.model AND e.session=c.session AND e.ts>=start AND e.ts<stop AND e.seq<=?
 GROUP BY revision ORDER BY revision`, string(starts), p.After, high, PageSize+1, high)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(p.Rows) == PageSize {
			p.More = true
			break
		}
		var row Row
		if err := rows.Scan(&row.Day, &row.Agent, &row.Model, &row.Session, &row.Input, &row.Output, &row.Read, &row.Write, &p.After); err != nil {
			return p, err
		}
		row.Day = q.First + row.Day*86400
		p.Rows = append(p.Rows, row)
	}
	if !p.More {
		p.After = high
	}
	return p, rows.Err()
}

type event struct {
	key            string
	ts             int64
	model, session string
	Counts
}

func (x *Index) commit(ctx context.Context, source string, cp checkpoint, agent string, batch []event) error {
	tx, err := x.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(batch) > 0 {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO token_events(event,ts,agent,model,session,input,output,cache_read,cache_write)
 VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(event) DO UPDATE SET seq=excluded.seq,
 input=max(input,excluded.input), output=max(output,excluded.output),
 cache_read=max(cache_read,excluded.cache_read),cache_write=max(cache_write,excluded.cache_write)
 WHERE input<excluded.input OR output<excluded.output OR cache_read<excluded.cache_read OR cache_write<excluded.cache_write`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, e := range batch {
			if !e.Valid() || e.ts <= 0 || e.ts > time.Now().Unix()+86400 {
				continue
			}
			if _, err = stmt.ExecContext(ctx, e.key, e.ts, agent, e.model, e.session, e.Input, e.Output, e.Read, e.Write); err != nil {
				return err
			}
		}
	}
	raw, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO token_sources VALUES(?,?)", source, raw); err != nil {
		return err
	}
	return tx.Commit()
}
func (x *Index) load(ctx context.Context, source string) (checkpoint, error) {
	var cp checkpoint
	var data []byte
	err := x.db.QueryRowContext(ctx, "SELECT checkpoint FROM token_sources WHERE source=?", source).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return cp, nil
	}
	if err != nil {
		return cp, err
	}
	return cp, json.Unmarshal(data, &cp)
}
