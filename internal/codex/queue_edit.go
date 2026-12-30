package codex

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/monkeyWie/goswarm/internal/assets"
	"github.com/monkeyWie/goswarm/internal/provider"
)

type queueInputEdit struct {
	input          []map[string]any
	index          int
	text, version  string
	spans          provider.PromptSpans
	hasAttachments bool
}

// Only replace a single identifiable prompt. Native App envelopes, multiple
// text parts and unknown text elements cannot safely round-trip as plain text.
func editableQueueInput(input []map[string]any) (*queueInputEdit, bool) {
	e := &queueInputEdit{input: input, index: -1}
	for i, item := range input {
		if item["type"] != "text" {
			continue
		}
		value := stringValue(item["text"])
		if strings.HasPrefix(value, "\n"+assets.UploadHeader) {
			continue
		}
		if e.index >= 0 {
			return nil, false
		}
		e.index, e.text = i, value
		var elements []struct {
			Range       struct{ Start, End int } `json:"byteRange"`
			Placeholder string
		}
		if item["text_elements"] != nil && json.Unmarshal(rawJSON(item["text_elements"]), &elements) != nil {
			return nil, false
		}
		for _, el := range elements {
			e.spans = append(e.spans, provider.PromptSpan{Start: el.Range.Start, End: el.Range.End, Label: el.Placeholder})
		}
		if !e.spans.Valid(value) {
			return nil, false
		}
	}
	return e, len(input) > 0
}

func (p *Provider) EditQueued(ctx context.Context, id, message, version, text string) error {
	c, err := p.queueClient(id)
	if err != nil {
		return err
	}
	q := p.readQueueForEdit(ctx, id, message)
	e := q.edit
	if q.queue.State != "ready" || e == nil || e.version != version {
		return provider.ErrTurnChanged
	}
	edited, spans, err := e.spans.EditPrompt(e.text, text)
	if err != nil {
		return err
	}
	if strings.HasPrefix(edited, "\n"+assets.UploadHeader) {
		return provider.ErrTurnChanged
	}
	input := e.input
	if strings.TrimSpace(edited) == "" {
		if e.index >= 0 {
			input = append(input[:e.index], input[e.index+1:]...)
		}
		if !e.hasAttachments {
			return errors.New("消息不能为空")
		}
	} else {
		item := map[string]any{"type": "text", "text": edited}
		if e.index < 0 {
			input = append([]map[string]any{item}, input...)
		} else {
			item = input[e.index]
			item["text"] = edited
		}
		elements := make([]any, 0, len(spans))
		for _, s := range spans {
			elements = append(elements, map[string]any{"byteRange": map[string]int{"start": s.Start, "end": s.End}, "placeholder": s.Label})
		}
		item["text_elements"] = elements
	}
	if len(input) > 200 || len(rawJSON(input)) > maxQueueBytes {
		return errors.New("待发送的消息过大")
	}
	params := map[string]any{"threadId": id, "queuedSubmissionId": message, "input": input}
	var out struct {
		QueuedSubmission struct{ ID, ClientUserMessageID string }
	}
	defer p.queueSnapshot(id, true)
	if err = p.threadWrite(ctx, c, "thread/queue/update", params, &out); err != nil {
		return err
	}
	if out.QueuedSubmission.ID != message || out.QueuedSubmission.ClientUserMessageID != q.clientIDs[message] {
		return &serverWriteOutcome{errors.New("invalid Codex queue update acknowledgement")}
	}
	return nil
}
