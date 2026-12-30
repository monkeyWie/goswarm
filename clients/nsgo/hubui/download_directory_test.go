package hubui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDownloadDefaultAndSaveAs(t *testing.T) {
	if isWeb() || nsgotest.Target() != "" {
		t.Skip("isolated native folders and persisted directory grants")
	}
	system, custom, once := t.TempDir(), t.TempDir(), t.TempDir()
	f := &downloadFixture{demoAPI: newDemoAPI(), data: []byte("verified file")}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.target, s.selected = "owner", Object{"providerId": "codex-app", "id": "original"}
		return core.View{Style: fill, Children: []core.Node{s.downloadFolderSetting(cx), s.fileTile(cx, f.attachment), s.downloadButton(cx)}}
	}, nsgotest.Size(750, 600), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.UserDirs(map[core.StandardDir]string{core.DownloadsDir: system}))
	var selected string
	app.PickDirectories = func(r nsgotest.DirectoryPick) []core.Directory {
		if !r.Write {
			t.Fatal("picker did not request write access")
		}
		if selected == "" {
			return nil
		}
		return []core.Directory{{Path: selected}}
	}
	expectFile := func(folder, name string) {
		t.Helper()
		app.WaitUntil(2*time.Second, func() bool {
			data, err := os.ReadFile(filepath.Join(folder, name))
			return err == nil && string(data) == string(f.data) && s.downloads.count.GetUntracked() == 0
		})
	}
	download := func() { app.Hover("id:attachment-apk"); app.Press("id:download-apk") }
	saveAs := func() { app.RightClick("id:attachment-apk"); app.Press("id:attachment-save-as") }
	download()
	expectFile(system, "Goswarm.apk")
	if len(app.DirectoryPicks) != 0 {
		t.Fatal("system Downloads folder prompted for a choice")
	}
	selected = custom
	app.Press("id:settings-download-folder")
	if app.Find("id:download-folder-value").Text != custom || !app.DirectoryPicks[0].Persist {
		t.Fatal("settings did not request a persistent destination")
	}
	download()
	expectFile(custom, "Goswarm.apk")
	selected = ""
	app.Press("id:settings-download-folder")
	saveAs()
	if len(s.downloads.tasks.GetUntracked()) != 2 || app.Find("id:download-folder-value").Text != custom {
		t.Fatal("cancelled picker changed tasks or default")
	}
	selected = once
	saveAs()
	expectFile(once, "Goswarm.apk")
	saveAs()
	expectFile(once, "Goswarm (1).apk")
	if len(app.DirectoryPicks) != 5 || app.DirectoryPicks[3].Persist || app.DirectoryPicks[4].Persist {
		t.Fatal("Save as should always request a one-time destination")
	}
	// Recreate the manager as on launch and reopen the persisted write grant.
	app.Post(func() { s.downloads = newDownloadManager(s.cx) })
	app.Settle()
	if !s.downloads.restore || s.downloads.folder.GetUntracked().Path != custom {
		t.Fatal("Save as changed the stored folder or lost its grant")
	}
	download()
	expectFile(custom, "Goswarm (1).apk")
	if len(app.DirectoryPicks) != 5 || s.downloads.restore {
		t.Fatal("a restored grant prompted again")
	}
	// On the next launch the previous folder is no longer authorized.
	app.OpenDirectory = func(string) (core.Directory, error) { return core.Directory{}, os.ErrPermission }
	app.Post(func() { s.downloads = newDownloadManager(s.cx) })
	app.Settle()
	selected = system
	download()
	expectFile(system, "Goswarm (1).apk")
	download()
	expectFile(system, "Goswarm (2).apk")
	if len(app.DirectoryPicks) != 6 || !app.DirectoryPicks[5].Persist || s.downloads.folder.GetUntracked().Path != system {
		t.Fatal("lost bookmark should prompt once and remember the new folder")
	}
}

func TestRemoteFileLinkSaveAs(t *testing.T) {
	if isWeb() || nsgotest.Target() != "" && nsgotest.Target() != "macos" {
		t.Skip("uses a desktop picker fixture")
	}
	dir := t.TempDir()
	f := &userLinkFixture{downloadFixture: &downloadFixture{demoAPI: newDemoAPI(), data: []byte("# Scoped remote document\n")}}
	m := Message{ID: "turn|prompt", Turn: "turn", Role: "user", Text: "[report](<docs/report.md>) needs review"}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s := newState(cx, f)
		s.target, s.selected = "remote", Object{"id": "fixture", "providerId": "codex-app"}
		return core.View{Style: fill, Children: []core.Node{s.message(cx, func() Message { return m })}}
	}, nsgotest.Size(680, 500), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	app.PickDirectories = func(r nsgotest.DirectoryPick) []core.Directory {
		if r.Persist || !r.Write || f.reads.Load() != 0 {
			t.Fatal("expected a one-time destination before reading")
		}
		return []core.Directory{{Path: dir}}
	}
	app.RightClick("text:report")
	app.WaitFor("id:message-save-as", time.Second)
	if f.resolves.Load() != 0 || app.Exists("id:message-reveal-file") {
		t.Fatal("opening the menu accessed a file or offered a local action")
	}
	app.Press("id:message-save-as")
	app.WaitUntil(2*time.Second, func() bool {
		data, err := os.ReadFile(filepath.Join(dir, "report.md"))
		return err == nil && string(data) == string(f.data)
	})
	if f.resolves.Load() != 1 {
		t.Fatal("expected one scoped attachment lookup")
	}
}

func TestDesktopDocumentSaveAs(t *testing.T) {
	if isWeb() || nsgotest.Target() != "" && nsgotest.Target() != "macos" {
		t.Skip("uses a desktop picker fixture")
	}
	for _, compact := range []bool{true, false} {
		t.Run(choose(compact, "compact", "wide"), func(t *testing.T) {
			dir := t.TempDir()
			f := &userLinkFixture{downloadFixture: &downloadFixture{demoAPI: newDemoAPI(), data: []byte("# Document preview\n")}}
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				cx.SetTheme(core.DefaultTheme())
				s := newState(cx, f)
				s.target, s.selected = "remote", Object{"id": "fixture", "providerId": "codex-app"}
				return core.View{Style: fill, Children: []core.Node{
					s.fileTile(cx, f.document),
					core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) }),
				}}
			}, nsgotest.Size(choose(compact, core.Points(480), 980), 640), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
			app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: dir}} }
			app.Press("id:text-linked")
			app.WaitFor("text:Document preview", 2*time.Second)
			if compact {
				app.Press("id:text-preview-more")
			} else {
				app.RightClick("id:text-preview-download")
			}
			app.WaitFor("id:download-save-as", time.Second)
			app.Press("id:download-save-as")
			app.WaitUntil(2*time.Second, func() bool {
				data, err := os.ReadFile(filepath.Join(dir, "report.md"))
				return err == nil && string(data) == string(f.data)
			})
		})
	}
}

func TestDownloadFolderFirstUseAndRecovery(t *testing.T) {
	if isWeb() || nsgotest.Target() != "" {
		t.Skip("uses local fixture storage")
	}
	dir, next := t.TempDir(), t.TempDir()
	f := &downloadFixture{demoAPI: newDemoAPI(), data: []byte("file")}
	var s *State
	var pick func(string, error)
	picks := 0
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.target, s.selected = "owner", Object{"providerId": "pi", "id": "other"}
		s.downloads.usePicker(func(_ *core.Scope, done func(string, error)) { picks++; pick = done })
		return core.View{Style: fill, Children: []core.Node{s.downloadFolderSetting(cx), s.fileTile(cx, f.attachment), s.downloadButton(cx), core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })}}
	}, nsgotest.Size(320, 740), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	app.Press("id:attachment-apk")
	if app.Exists("id:attachment-save-as") {
		t.Fatal("phone offered Save as")
	}
	app.Press("id:attachment-download-action")
	app.Post(func() { s.download(f.attachment(), nil) })
	app.Settle()
	if picks != 1 || f.reads.Load() != 0 {
		t.Fatal("overlapping permission prompts or premature read")
	}
	app.Post(func() { pick(dir, nil) })
	app.WaitUntil(time.Second, func() bool {
		return len(s.downloads.tasks.GetUntracked()) == 2 && s.downloads.count.GetUntracked() == 0
	})
	if _, err := os.Stat(filepath.Join(dir, "Goswarm (1).apk")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	app.Post(func() { s.download(f.attachment(), nil) })
	app.WaitUntil(time.Second, func() bool { return s.downloads.tasks.GetUntracked()[0].status.GetUntracked().phase == "error" })
	if picks != 1 || s.downloads.folder.GetUntracked().Path != "" {
		t.Fatal("stale folder reused or background picker opened")
	}
	app.Press("id:downloads")
	app.Press("id:choose-download-directory")
	app.Post(func() { pick(next, nil) })
	app.WaitUntil(time.Second, func() bool { return s.downloads.tasks.GetUntracked()[0].status.GetUntracked().phase == "complete" })
	if picks != 2 || s.downloads.folder.GetUntracked().Path != next {
		t.Fatal("confirmation did not repair the default")
	}
}

func TestDownloadFolderSettingsLayout(t *testing.T) {
	for _, narrow := range []bool{false, true} {
		t.Run(choose(narrow, "narrow", "desktop"), func(t *testing.T) {
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				cx.SetTheme(core.DefaultTheme())
				s := newState(cx, newDemoAPI())
				s.applyColors()
				s.downloads.folder.Set(downloadFolder{Path: "/Users/fixture/Downloads/" + strings.Repeat("项目资料与截图/", 6) + "Goswarm"})
				return core.View{Style: fill.Merge(core.Style{Padding: core.All(18)}), StyleFunc: func() core.Style { return core.Style{Background: palette(cx).background} }, Children: []core.Node{s.appearanceSettings(cx)}}
			}, nsgotest.Size(choose(narrow, core.Points(320), 680), 980), nsgotest.Environment(core.Environment{OS: choose(narrow, core.OSAndroid, core.OSMacOS), Idiom: choose(narrow, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN", Dark: narrow}))
			if app.Exists("id:settings-download-folder") == isWeb() {
				t.Fatal("incorrect platform visibility")
			}
			if !isWeb() {
				row := globalBounds(app.Find("id:settings-download-folder"))
				if row.Origin.X < 0 || row.Origin.X+row.Size.Width > choose(narrow, core.Points(320), 680) {
					t.Fatal("settings overflow", row)
				}
				app.Screenshot("download-folder-" + choose(narrow, "narrow", "desktop"))
			}
		})
	}
}
