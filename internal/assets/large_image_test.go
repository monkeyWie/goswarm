package assets

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestLargeLinkedPNG(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		thumbnail     bool
	}{
		{"screenshot", 5360, 6736, true},
		{"download-only", 8000, 6001, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "screenshot.png")
			var src bytes.Buffer
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			if err := enc.Encode(&src, image.NewGray(image.Rect(0, 0, tc.width, tc.height))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, src.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			store := New(t.TempDir())
			scope := Scope("agent", "thread")
			item := provider.Item{ID: "reply", Type: "agentMessage", Role: "assistant", Text: "![screenshot](<" + filepath.ToSlash(path) + ">)"}
			cwd := t.TempDir()
			store.ExportMessageLinks(t.Context(), scope, cwd, "turn", &item, nil)
			if len(item.Attachments) != 1 {
				t.Fatal("missing screenshot export")
			}
			a := item.Attachments[0]
			if a.Kind != "image" || a.State != "ready" || a.Thumbnail != tc.thumbnail || a.Width != tc.width || a.Height != tc.height || a.SHA256 != Hash(src.Bytes()) {
				t.Fatalf("unexpected metadata: %+v", a)
			}
			indexed := store.ImportFile(t.Context(), scope, "workspace", path, filepath.Dir(path), false)
			if indexed.State != "ready" || indexed.Width != tc.width || indexed.Height != tc.height || indexed.Thumbnail != tc.thumbnail {
				t.Fatalf("inconsistent workspace export: %+v", indexed)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			store = New(store.Root)
			item.Attachments = []provider.Attachment{{ID: a.ID, Source: a.Source, Kind: "image", State: "unavailable"}}
			store.ExportMessageLinks(t.Context(), scope, cwd, "turn", &item, nil)
			if len(item.Attachments) != 1 || item.Attachments[0] != a || !bytes.Equal(readBytes(t, store, scope, a.ID, false), src.Bytes()) {
				t.Fatal("could not recover the original after removing the source")
			}
			if !tc.thumbnail {
				return
			}
			thumb := readBytes(t, store, scope, a.ID, true)
			img, format, err := image.Decode(bytes.NewReader(thumb))
			if err != nil || format != "jpeg" || img.Bounds().Dx() > 640 || img.Bounds().Dy() > 480 {
				t.Fatal("expected a bounded JPEG", err)
			}
		})
	}
}

func TestCancelWaitingThumbnail(t *testing.T) {
	s := New(t.TempDir())
	scope := Scope("agent", "one")
	path := filepath.Join(t.TempDir(), "photo.png")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 32, 16))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	a := s.ImportFile(t.Context(), scope, "file", path, filepath.Dir(path), false)
	s.thumbSlot <- struct{}{}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := s.Handle(ctx, scope, "attachment.read", Params{ID: a.ID, Thumbnail: true}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("waiting for a decoder ignored cancellation", err)
	}
	if !bytes.Equal(readBytes(t, s, scope, a.ID, false), b.Bytes()) {
		t.Fatal("blocked thumbnail affected the original")
	}
	<-s.thumbSlot
}
