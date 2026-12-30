package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/assets"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestDocumentImageOverPairedRelay(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	root := t.TempDir()
	store := assets.New(t.TempDir())
	const source = "./assets/demo%20chart.png"
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 24, 18))); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	md := write("notes/readme.md", []byte("![test][chart]\n\n[chart]: "+source+"\n\n[link](link.png)\n\n    ![](example.png)\n\n![](../parent.png)\n\n![](alias.png)\n\n![](invalid.png)"))
	for _, name := range []string{"notes/assets/demo chart.png", "notes/link.png", "notes/example.png", "notes/unlisted.png", "parent.png"} {
		write(name, photo.Bytes())
	}
	write("notes/invalid.png", []byte("not an image"))
	if err := os.Symlink("../parent.png", filepath.Join(root, "notes/alias.png")); err != nil {
		t.Log("symlink not available", err)
	}
	doc := store.ImportFile(ctx, assets.Scope("test", "s"), "fixture", md, root, false)
	d := &control.Dispatcher{Providers: map[string]provider.Provider{"test": &testProvider{log: provider.NewEventLog()}}, Assets: store}
	c, _ := startIsolatedHostClient(t, ctx, d)
	resolve := func(session, src string) (*provider.Attachment, error) {
		params, _ := json.Marshal(map[string]string{"document": doc.ID, "source": src})
		var a *provider.Attachment
		err := c.Call(ctx, control.Request{Provider: "test", Session: session, Method: "attachment.resolve", Params: params}, &a)
		return a, err
	}
	a, err := resolve("s", source)
	if err != nil || a == nil || a.Source != source || a.Kind != "image" || a.Width != 24 || a.Height != 18 || a.SHA256 != assets.Hash(photo.Bytes()) {
		t.Fatalf("image export: %+v %v", a, err)
	}
	params, _ := json.Marshal(assets.Params{ID: a.ID})
	var chunk assets.Chunk
	if err := c.Call(ctx, control.Request{Method: "attachment.read", Provider: "test", Session: "s", Params: params}, &chunk); err != nil || !chunk.EOF || chunk.Data != base64.StdEncoding.EncodeToString(photo.Bytes()) {
		t.Fatalf("image transfer failed: %v", err)
	}
	for _, src := range []string{"link.png", "example.png", "../parent.png", "alias.png", "invalid.png", "unlisted.png", "./assets/demo chart.png"} {
		if a, err := resolve("s", src); err != nil || a != nil {
			t.Fatalf("unexpected result for %s: %v %v", src, a, err)
		}
	}
	if a, err := resolve("other", source); err == nil || a != nil {
		t.Fatal("cross-session lookup accepted")
	}
	write("notes/readme.md", []byte("![changed](unlisted.png)"))
	if a, err := resolve("s", "unlisted.png"); err == nil || a != nil {
		t.Fatal("changed document granted file access")
	}
}
