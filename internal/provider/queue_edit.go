package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// Only entries with an edit version support replacing the message in place.
type QueueEditor interface {
	EditQueued(ctx context.Context, session, message, version, text string) error
}

func QueueVersion(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

var ErrQueueReference = errors.New("请保留原消息中的文件和成员引用")

// EditPrompt retains the exact original expansion of each selection. Do not
// infer new references from pasted labels or move a binding to a duplicate.
func (spans PromptSpans) EditPrompt(original, text string) (string, PromptSpans, error) {
	if len(spans) == 0 {
		return text, nil, nil
	}
	if !spans.Valid(original) {
		return "", nil, ErrQueueReference
	}
	plain := spans.PlainText(original)
	var out strings.Builder
	next := make(PromptSpans, 0, len(spans))
	prev, newPos := 0, 0
	for _, span := range spans {
		label := span.Label
		if strings.Count(text, label) != strings.Count(plain, label) {
			return "", nil, ErrQueueReference
		}
		// An earlier occurrence in ordinary prose has no binding. Keep the
		// selected occurrence in the same position among identical labels.
		at := newPos
		for skip := strings.Count(original[prev:span.Start], label); ; skip-- {
			offset := strings.Index(text[at:], label)
			if offset < 0 {
				return "", nil, ErrQueueReference
			}
			at += offset
			if skip == 0 {
				break
			}
			at += len(label)
		}
		out.WriteString(text[newPos:at])
		value := original[span.Start:span.End]
		prev = span.End
		span.Start = out.Len()
		out.WriteString(value)
		span.End = out.Len()
		next = append(next, span)
		newPos = at + len(label)
	}
	out.WriteString(text[newPos:])
	return out.String(), next, nil
}
