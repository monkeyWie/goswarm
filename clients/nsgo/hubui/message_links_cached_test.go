//go:build !js

package hubui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/assets"
	"github.com/monkeyWie/goswarm/internal/codex"
	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/appdb"
	"github.com/monkeyWie/goswarm/pkg/persistence"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type linkHost struct {
	*demoAPI
	host *control.Dispatcher
}

func (f *linkHost) Call(ctx context.Context, method string, params Object, target string, request Object) (any, error) {
	if method != "client.call" {
		return f.demoAPI.Call(ctx, method, params, target, request)
	}
	if target != "remote" {
		return nil, errors.New("wrong execution device")
	}
	var r control.Request
	raw, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	reply := f.host.HandleRemote(ctx, r)
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	var result any
	err = json.Unmarshal(reply.Result, &result)
	return result, err
}

func TestPhoneScreenshotLinksFromReopenedOlderPage(t *testing.T) {
	const agent, session, turn, item = "codex-app", "chat", "earlier", "answer"
	root := t.TempDir()
	store := assets.New(t.TempDir())
	host := &control.Dispatcher{Providers: map[string]provider.Provider{agent: codex.New(config.Config{}, "", nil, store)}, Assets: store}
	api := &linkHost{demoAPI: newDemoAPI(), host: host}
	names := []string{"task-list.png", "task-detail.png"}
	labels := []string{"查看列表截图", "查看详情截图"}
	var body string
	var originals [][]byte
	ctx := context.Background()
	for i, name := range names {
		path := filepath.Join(root, name)
		src := filepath.ToSlash(path)
		data := gridPhotoPNG(t, 240+40*i, 150)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		ref := turn + "/" + item + "/link/" + src
		if a := store.SnapshotRasterFile(ctx, assets.Scope(agent, session), ref, path, root, false); a.State != "ready" {
			t.Fatal("fixture export failed", a.State)
		}
		originals = append(originals, data)
		body += fmt.Sprintf("- **[%s](<%s>)**\n", labels[i], src)
	}
	dbPath := appdb.Path(t.TempDir())
	db, err := appdb.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	route := persistence.Session{Env: "remote", Provider: agent, ID: session}
	turns := []Object{{"id": turn, "status": "completed", "items": []Object{{"id": item, "role": "assistant", "text": body}}}}
	for i := 0; i < 4; i++ {
		var items []Object
		for j := 0; j < 17; j++ {
			items = append(items, Object{"id": fmt.Sprint(j), "role": "assistant", "text": "later"})
		}
		turns = append(turns, Object{"id": fmt.Sprint(i), "status": "completed", "items": items})
	}
	err = db.ApplyHistory(ctx, route, persistence.Diff("", nil, Object{"turns": turns}))
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err = appdb.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tail, err := db.ReadPage(ctx, route, persistence.PageQuery{})
	if err != nil || tail.Before == nil {
		t.Fatal("expected the older reply to be outside the latest page", err)
	}
	older, err := db.ReadPage(ctx, route, persistence.PageQuery{Before: tail.Before})
	if err != nil {
		t.Fatal(err)
	}
	rows := messages(older.Transcript)
	if len(rows) == 0 || rows[0].Turn != turn || len(rows[0].Attachments) != 0 {
		t.Fatal("fixture did not reopen a cached link without attachment metadata")
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s = newState(cx, api)
		s.target, s.selected = route.Env, Object{"id": session, "providerId": agent}
		return core.View{Style: fill, Children: []core.Node{s.message(cx, func() Message { return rows[0] }), core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })}}
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}), nsgotest.Measure())
	for i, label := range labels {
		app.PressAt("text:"+label, core.Point{X: 12, Y: 9})
		app.WaitFor("id:preview-image", 3*time.Second)
		app.WaitUntil(3*time.Second, func() bool { return len(app.Find("id:preview-image").Image.Source.Data) > 0 })
		img := app.Find("id:preview-image")
		if img.Props.Label != names[i] || !bytes.Equal(img.Image.Source.Data, originals[i]) {
			t.Fatal("selected link did not display its archived original", label)
		}
		app.Press("id:preview-close")
	}
}

func TestPhoneDownloadFromCachedAgentLink(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses an isolated directory picker")
	}
	const agent, session, turn, item = "codex-app", "chat", "earlier", "answer"
	home, cwd, save := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	file := filepath.Join(home, "Downloads", "preview.apk")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	want := bytes.Repeat([]byte("test apk"), 10240)
	if err := os.WriteFile(file, want, 0600); err != nil {
		t.Fatal(err)
	}
	text := "[下载测试包](<" + filepath.ToSlash(file) + ">)"
	store := assets.New(t.TempDir())
	row := provider.Item{ID: item, Type: "agentMessage", Role: "assistant", Text: text}
	store.ExportMessageLinks(t.Context(), assets.Scope(agent, session), cwd, turn, &row, nil)
	host := &control.Dispatcher{Providers: map[string]provider.Provider{agent: codex.New(config.Config{}, "", nil, store)}, Assets: store}
	api := &linkHost{demoAPI: newDemoAPI(), host: host}
	var pick func(string, error)
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := newState(cx, api)
		s.target, s.selected = "remote", Object{"providerId": agent, "id": session}
		s.downloads.usePicker(func(_ *core.Scope, done func(string, error)) { pick = done })
		message := Message{ID: turn + "|" + item, Turn: turn, Role: "assistant", Text: text}
		return core.View{Style: fill, Children: []core.Node{s.message(cx, func() Message { return message }), s.downloadButton(cx)}}
	}, nsgotest.Size(360, 780), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	app.PressAt("text:下载测试包", core.Point{X: 10, Y: 12})
	app.WaitUntil(2*time.Second, func() bool { return pick != nil })
	app.Post(func() { pick(save, nil) })
	app.WaitUntil(3*time.Second, func() bool {
		data, err := os.ReadFile(filepath.Join(save, "preview.apk"))
		return err == nil && bytes.Equal(data, want)
	})
}

func TestInlineImageFromArchivedExportWithoutMetadata(t *testing.T) {
	const agent, session = "codex-app", "chat"
	home, cwd := t.TempDir(), t.TempDir()
	pictures := filepath.Join(home, "Pictures", "Goswarm")
	if err := os.MkdirAll(pictures, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(pictures, "compact-title-light.png")
	data := gridPhotoPNG(t, 360, 96)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	body := "**默认状态**\n\n![顶部概要](<" + filepath.ToSlash(file) + ">)"
	store := assets.New(t.TempDir())
	item := provider.Item{ID: "answer", Type: "agentMessage", Role: "assistant", Text: body}
	store.ExportMessageLinks(t.Context(), assets.Scope(agent, session), cwd, "turn", &item, nil)
	if len(item.Attachments) != 1 || item.Attachments[0].State != "ready" {
		t.Fatal("expected an archived image")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	api := &linkHost{demoAPI: newDemoAPI(), host: &control.Dispatcher{Providers: map[string]provider.Provider{agent: codex.New(config.Config{}, "", nil, store)}, Assets: store}}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := newState(cx, api)
		s.target, s.selected = "remote", Object{"id": session, "providerId": agent}
		m := Message{ID: "turn|answer", Role: "assistant", Turn: "turn", Text: body}
		return core.View{Style: fill, Children: []core.Node{s.message(cx, func() Message { return m }), core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })}}
	}, nsgotest.Size(320, 700), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	selector := "id:attachment-" + item.Attachments[0].ID
	app.WaitFor(selector, 3*time.Second)
	app.Press(selector)
	app.WaitFor("id:preview-image", time.Second)
	app.WaitUntil(3*time.Second, func() bool { return bytes.Equal(app.Find("id:preview-image").Image.Source.Data, data) })
}

func TestReopenUnavailableImageLinks(t *testing.T) {
	const agent, session = "codex-app", "chat"
	dir := t.TempDir()
	store := assets.New(t.TempDir())
	body := ""
	originals := make([][]byte, 2)
	for i, name := range []string{"inline.png", "linked.png"} {
		file := filepath.Join(dir, name)
		originals[i] = gridPhotoPNG(t, 200+i*40, 160)
		if err := os.WriteFile(file, originals[i], 0600); err != nil {
			t.Fatal(err)
		}
		body += choose(i == 0, "!", "") + "[" + name + "](<" + filepath.ToSlash(file) + ">)\n\n"
	}
	item := provider.Item{ID: "answer", Type: "agentMessage", Role: "assistant", Text: body}
	store.ExportMessageLinks(t.Context(), assets.Scope(agent, session), t.TempDir(), "turn", &item, nil)
	m := Message{ID: "turn|answer", Role: "assistant", Turn: "turn", Text: body}
	for _, a := range item.Attachments {
		m.Attachments = append(m.Attachments, Object{"id": a.ID, "source": a.Source, "name": a.Name, "kind": "image", "inline": a.Inline, "state": "unavailable"})
	}
	if len(m.Attachments) != 2 {
		t.Fatal("fixture requires both an embedded image and a regular link")
	}
	api := &linkHost{demoAPI: newDemoAPI(), host: &control.Dispatcher{Providers: map[string]provider.Provider{agent: codex.New(config.Config{}, "", nil, store)}, Assets: store}}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := newState(cx, api)
		s.target, s.selected = "remote", Object{"id": session, "providerId": agent}
		return core.View{Style: fill, Children: []core.Node{s.message(cx, func() Message { return m }), core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })}}
	}, nsgotest.Size(360, 740), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	for _, a := range item.Attachments {
		app.WaitFor("id:attachment-"+a.ID, 3*time.Second)
	}
	for i, a := range item.Attachments {
		selector := "id:attachment-" + a.ID
		if app.Exists("id:image-" + a.ID) {
			selector = "id:image-" + a.ID
		}
		app.PressAt(selector, core.Point{X: 22, Y: 22})
		app.WaitFor("id:preview-image", 3*time.Second)
		app.Find(fmt.Sprintf("text:%d / 2", i+1))
		app.WaitUntil(3*time.Second, func() bool { return bytes.Equal(app.Find("id:preview-image").Image.Source.Data, originals[i]) })
		app.Press("id:preview-close")
	}
	if app.Exists("id:retry-linked-image") {
		t.Fatal("a stale failed attachment still appears in the message")
	}
}

func TestOverBudgetImageShowsDownload(t *testing.T) {
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := newState(cx, newDemoAPI())
		m := Message{ID: "turn|answer", Role: "assistant", Turn: "turn", Text: "![Screenshot](screenshot.png)", Attachments: []Object{
			{"id": "large", "state": "ready", "name": "screenshot.png", "kind": "image", "size": 2048, "width": 8000, "height": 6001, "inline": true, "source": "screenshot.png"},
		}}
		return core.View{Style: fill, Children: []core.Node{s.message(cx, func() Message { return m })}}
	}, nsgotest.Size(740, 420), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.WaitFor("id:attachment-name-large", time.Second)
	if app.Exists("id:attachment-files-turn|answer") || app.Exists("id:retry-linked-image") {
		t.Fatal("expected one in-place file card")
	}
	app.Find("id:download-large")
}
