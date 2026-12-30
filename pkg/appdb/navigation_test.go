package appdb

import (
	"fmt"
	"strings"
	"testing"

	"github.com/monkeyWie/goswarm/pkg/persistence"
)

func TestNavigationQuestionAndMatchingResponse(t *testing.T) {
	db, err := Open(Path(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	k := persistence.Session{Env: "local", Provider: "fixture", ID: "chat"}
	question := "<send_user_message_question_reply>\n[{\"questionItemId\":\"" + strings.Repeat("private-id", 80) + "\",\"question\":\"继续吗？\",\"answer\":[\"继续\",\"保留草稿\"]}]\n</send_user_message_question_reply>"
	type item = persistence.Object
	patch := persistence.Diff("", nil, item{"turns": []item{
		{"id": "t", "status": "completed", "items": []item{
			{"id": "u", "role": "user", "text": question},
			{"id": "a", "role": "assistant", "phase": "commentary", "text": "Checking"},
			{"id": "b", "role": "reasoning", "text": "Hidden"},
			{"id": "c", "role": "tool", "text": "Command"},
			{"id": "d", "role": "assistant", "text": " \n\t"},
			{"id": "e", "role": "assistant", "text": "<proposed_plan>\n继续处理。\n</proposed_plan>"},
			{"id": "f", "role": "assistant", "text": "Second reply"},
			{"id": "g", "role": "user", "text": "Unanswered"},
			{"id": "h", "role": "user", "text": "Next"},
			{"id": "i", "role": "assistant", "text": "Only for next"},
			{"id": "j", "role": "user", "attachments": []item{{"kind": "image"}}},
		}},
		{"id": "later", "items": []item{{"id": "k", "role": "assistant", "text": "Unrelated"}}},
	}})
	if err := db.ApplyHistory(t.Context(), k, patch); err != nil {
		t.Fatal(err)
	}
	got, err := db.Navigation(t.Context(), k)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].ID != "t|u" || got[0].Preview != "问题：继续吗？\n回答：继续\n保留草稿" || got[0].Response != "继续处理。" || got[1].Response != "" || got[2].Response != "Only for next" || got[3].Response != "" || !got[3].HasAttachments {
		t.Fatalf("bad navigation previews: %+v", got)
	}
}

func TestNavigationUnsampledInstructionStillEndsReplyRange(t *testing.T) {
	db, err := Open(Path(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	k := persistence.Session{Env: "remote", Provider: "fixture", ID: "chat"}
	var items []persistence.Object
	for i := range 50 {
		items = append(items, persistence.Object{"id": fmt.Sprint(i), "role": "user", "text": fmt.Sprint(i)})
		if i == 1 || i == 49 {
			items = append(items, persistence.Object{"id": fmt.Sprintf("a%d", i), "role": "assistant", "text": strings.Repeat("ok", 1000)})
		}
	}
	patch := persistence.Diff("", nil, persistence.Object{"turns": []persistence.Object{{"id": "t", "items": items}}})
	if err := db.ApplyHistory(t.Context(), k, patch); err != nil {
		t.Fatal(err)
	}
	got, err := db.Navigation(t.Context(), k)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 24 || got[0].ID != "t|0" || got[0].Response != "" || got[23].ID != "t|49" || len(got[23].Response) != 512 {
		t.Fatalf("bad sample: %+v", got)
	}
}
