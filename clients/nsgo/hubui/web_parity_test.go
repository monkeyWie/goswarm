package hubui

import (
	_ "embed"
	"encoding/json"
	"reflect"
	"testing"
)

//go:embed testdata/chat-presentation.json
var presentationFixtures []byte

// One presentation implementation runs on native and Web backends.
func TestWebNativePresentationParity(t *testing.T) {
	var fixtures []struct {
		Name       string `json:"name"`
		Transcript Object `json:"transcript"`
		IDs, Roles []string
		Live       []bool
		Thinking   bool
	}
	if err := json.Unmarshal(presentationFixtures, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		t.Run(f.Name, func(t *testing.T) {
			rows := messages(f.Transcript)
			ids, roles, live := []string{}, []string{}, []bool{}
			for _, row := range rows {
				ids = append(ids, row.ID)
				roles = append(roles, row.Role)
				live = append(live, row.Live)
			}
			if !reflect.DeepEqual(ids, f.IDs) || !reflect.DeepEqual(roles, f.Roles) || !reflect.DeepEqual(live, f.Live) {
				t.Fatalf("unexpected rows: %+v", rows)
			}
			thinking := needsThinkingPlaceholder(activeTurn(f.Transcript))
			if thinking != f.Thinking {
				t.Fatalf("thinking=%v want %v", thinking, f.Thinking)
			}
		})
	}
}
