package appdb

import (
	"context"

	"github.com/monkeyWie/goswarm/pkg/messagecontent"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

func (h *Handle) Navigation(ctx context.Context, k persistence.Session) ([]persistence.Landmark, error) {
	// Find the next instruction before sampling. A skipped anchor must still
	// stop the answer lookup, even for two instructions in the same turn.
	// Only the sampled anchors (at most 24) need message content. Recover
	// complete question blocks before shortening the indexed preview.
	rows, err := h.QueryContext(ctx, `WITH scope AS (
 SELECT CASE WHEN ?='local' AND EXISTS(SELECT 1 FROM history_heads WHERE env='@managed' AND provider=? AND session=?) THEN '@managed' ELSE ? END AS env
), ranked AS (
 SELECT a.*, t.position AS tp,
        lead(a.position,1,9223372036854775807) OVER (PARTITION BY a.turn ORDER BY a.position) AS next_item,
        row_number() OVER (ORDER BY t.position,a.position)-1 AS n, count(*) OVER () AS total
 FROM message_anchors a JOIN turns t USING(env,provider,session,turn) JOIN scope USING(env)
 WHERE a.provider=? AND a.session=?
), sampled AS (
 SELECT * FROM ranked
 WHERE total<=24 OR n=total-1 OR (n*23+total-2)/(total-1) != ((n+1)*23+total-2)/(total-1)
)
SELECT a.row_id, a.tp, a.position,
 CASE WHEN instr(a.preview,'<send_user_message_question_reply>')>0 THEN coalesce(json_extract(CAST(u.value AS TEXT),'$.text'),a.preview) ELSE a.preview END,
 CASE WHEN trim(a.preview)='' THEN coalesce(json_array_length(CAST(u.value AS TEXT),'$.attachments'),0)>0 ELSE 0 END,
 coalesce((
   SELECT substr(json_extract(CAST(m.value AS TEXT),'$.text'),1,2048)
   FROM messages m
   WHERE m.env=a.env AND m.provider=a.provider AND m.session=a.session AND m.turn=a.turn
     AND m.position>a.position AND m.position<a.next_item
     AND json_extract(CAST(m.value AS TEXT),'$.role')='assistant'
     AND coalesce(json_extract(CAST(m.value AS TEXT),'$.phase'),'')!='commentary'
     AND trim(json_extract(CAST(m.value AS TEXT),'$.text'),char(9,10,13,32))!=''
   ORDER BY m.position LIMIT 1
 ),'')
FROM sampled a JOIN messages u USING(env,provider,session,turn,item)
ORDER BY a.n`, k.Env, k.Provider, k.ID, k.Env, k.Provider, k.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []persistence.Landmark
	for rows.Next() {
		var a persistence.Landmark
		var prompt, reply string
		if err := rows.Scan(&a.ID, &a.Position.Turn, &a.Position.Item, &prompt, &a.HasAttachments, &reply); err != nil {
			return nil, err
		}
		a.Preview = persistence.Snippet(messagecontent.PlainText(messagecontent.Parse(prompt)))
		a.Response = persistence.Snippet(messagecontent.AssistantPreview(messagecontent.AssistantText(reply, false)))
		out = append(out, a)
	}
	return out, rows.Err()
}
