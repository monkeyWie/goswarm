//go:build !js

package hubui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/assets"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type documentImageAPI struct {
	*demoAPI
	host *control.Dispatcher
}

func (f *documentImageAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method != "client.call" || target != "remote" {
		return f.demoAPI.Call(ctx, method, p, target, r)
	}
	var req control.Request
	data, _ := json.Marshal(r)
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, err
	}
	resp := f.host.HandleRemote(ctx, req)
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	var out any
	err := json.Unmarshal(resp.Result, &out)
	return out, err
}

func TestMarkdownDocumentImage(t *testing.T) {
	for _, target := range []string{"local", "remote"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "docs")
			if err := os.MkdirAll(filepath.Join(dir, "assets"), 0700); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(dir, "report.md")
			const source = "# Study\n\n![Chart](./assets/figure%201.png)\n\n## Recommendations\n"
			if err := os.WriteFile(name, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			store := assets.New(t.TempDir())
			api := &documentImageAPI{demoAPI: newDemoAPI(), host: &control.Dispatcher{Providers: map[string]provider.Provider{"agent": struct{ provider.Provider }{}}, Assets: store}}
			a := store.ImportFile(t.Context(), assets.Scope("agent", "session"), "report", name, root, false)
			data, _ := json.Marshal(a)
			var attachment Object
			if err := json.Unmarshal(data, &attachment); err != nil {
				t.Fatal(err)
			}
			width := core.Points(1080)
			env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "zh-CN"}
			if target == "remote" {
				width = 320
				env = core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en"}
			}
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s := newState(cx, api)
				s.applyColors()
				s.target, s.selected = target, Object{"id": "session", "providerId": "agent", "cwd": root}
				return core.View{Style: fill, Children: []core.Node{
					button(cx, "open", "Open", nil, "outline", func() { s.openTextPreview(attachment, "") }),
					core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) }),
				}}
			}, nsgotest.Size(width, 800), nsgotest.Environment(env), nsgotest.Measure())
			app.Press("id:open")
			app.WaitFor("id:document-image-retry", 3*time.Second)
			app.WaitFor("text:Chart", time.Second)
			pixels := gridPhotoPNG(t, 1000, 500)
			if err := os.WriteFile(filepath.Join(dir, "assets", "figure 1.png"), pixels, 0600); err != nil {
				t.Fatal(err)
			}
			app.Press("id:document-image-retry")
			app.WaitFor("id:document-image", 3*time.Second)
			check := func() {
				t.Helper()
				app.Settle()
				node := app.Find("id:document-image")
				img, pane := globalBounds(node), globalBounds(app.Find("id:text-preview-scroll"))
				if !bytes.Equal(node.Image.Source.Data, pixels) || img.Size.Width < 100 || math.Abs(float64(img.Size.Width-2*img.Size.Height)) > 2 || img.Origin.X+img.Size.Width > pane.Origin.X+pane.Size.Width+1 {
					t.Fatalf("invalid image or fit: %+v in %+v", img, pane)
				}
			}
			check()
			img := globalBounds(app.Find("id:document-image"))
			below := globalBounds(app.Find("text:Recommendations"))
			if gap := below.Origin.Y - img.Origin.Y - img.Size.Height; gap < 0 || gap > 40 {
				t.Fatalf("following paragraph has gap %g after image", gap)
			}
			app.Screenshot("markdown-image-" + target)
			pressTextPreviewMode(app, "split")
			check()
			if app.Find("id:text-preview-source").Text != source {
				t.Fatal("source changed")
			}
			pressTextPreviewMode(app, "source")
			if app.Exists("id:document-image") {
				t.Fatal("image in source view")
			}
		})
	}
}
