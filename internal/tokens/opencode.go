//go:build !js

package tokens

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

// Ask SQLite for numeric fields only. Never copy message payloads to Goswarm.
func (x *Index) openCode(parent context.Context, path, agent string) error {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	uri := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	var live, legacy bool
	if err = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='session_message'), EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='message')").Scan(&live, &legacy); err != nil {
		return err
	}
	if !live && !legacy {
		return incomplete
	}
	for _, table := range []string{"session_message", "message"} {
		if table == "session_message" && !live || table == "message" && !legacy {
			continue
		}
		filter := "json_extract(data,'$.role')='assistant'"
		if table == "session_message" {
			filter = "type IN ('assistant','compaction')"
		} else if live {
			filter += " AND NOT EXISTS (SELECT 1 FROM session_message s WHERE s.session_id=message.session_id)"
		}
		key := ID(agent, path, table)
		cp, err := x.load(ctx, key)
		if err != nil {
			return err
		}
		var updated bool
		if err = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name='time_updated')", table).Scan(&updated); err != nil {
			return err
		}
		watermark := "time_created"
		if updated {
			watermark = "max(time_created,coalesce(time_updated,0))"
		}
		start := time.Now().AddDate(0, 0, -Days-2).UnixMilli()
		if updated {
			start = max(start, cp.Pos-60000)
		}
		rows, err := db.QueryContext(ctx, `SELECT session_id,time_created,`+watermark+`,
 coalesce(json_extract(data,'$.modelID'),json_extract(data,'$.model.id'),''),
 coalesce(json_extract(data,'$.tokens.input'),0),
 coalesce(json_extract(data,'$.tokens.output'),0)+coalesce(json_extract(data,'$.tokens.reasoning'),0),
 coalesce(json_extract(data,'$.tokens.cache.read'),0),coalesce(json_extract(data,'$.tokens.cache.write'),0)
 FROM `+table+` WHERE `+watermark+`>=? AND json_valid(data) AND `+filter+` AND json_extract(data,'$.tokens') IS NOT NULL ORDER BY 3`, start)
		if err != nil {
			return err
		}
		defer rows.Close()
		var batch []event
		for rows.Next() {
			var e event
			var session string
			var ts, at int64
			if err = rows.Scan(&session, &ts, &at, &e.model, &e.Input, &e.Output, &e.Read, &e.Write); err != nil {
				return err
			}
			e.ts = ts / 1000
			e.session = ID(session)
			e.model = modelName(e.model)
			e.key = ID(agent, session, ts, e.model)
			cp.Pos = max(cp.Pos, at)
			batch = append(batch, e)
			if len(batch) == 128 {
				if err = x.commit(ctx, key, cp, agent, batch); err != nil {
					return err
				}
				batch = batch[:0]
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if len(batch) > 0 {
			if err = x.commit(ctx, key, cp, agent, batch); err != nil {
				return err
			}
		}
	}
	return nil
}
