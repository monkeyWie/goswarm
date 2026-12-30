package provider

import (
	"errors"
	"strings"
	"testing"
)

func TestEditPromptKeepsSelectedOccurrences(t *testing.T) {
	const label = "@文档.md"
	const file1 = `@"/one/文档.md"`
	const file2 = `@"/two/文档.md"`
	prefix := "手写 " + label + "\n先读 "
	original := prefix + file1 + " 再读 " + file2
	spans := PromptSpans{
		{Start: len(prefix), End: len(prefix) + len(file1), Label: label, Kind: "file"},
		{Start: len(original) - len(file2), End: len(original), Label: label, Kind: "file"},
	}
	text := "手写 " + label + "\n一起查看 " + label + " 和 " + label + "。"
	got, moved, err := spans.EditPrompt(original, text)
	want := "手写 " + label + "\n一起查看 " + file1 + " 和 " + file2 + "。"
	if err != nil || got != want || !moved.Valid(got) || moved.PlainText(got) != text || !spans.Valid(original) {
		t.Fatalf("reference mapping changed: %q %+v %v", got, moved, err)
	}
	for _, bad := range []string{strings.TrimSuffix(text, label+"。"), text + label, strings.ReplaceAll(text, label, "@other")} {
		if _, _, err := spans.EditPrompt(original, bad); !errors.Is(err, ErrQueueReference) {
			t.Fatalf("accepted missing or ambiguous label: %v", err)
		}
	}
}
