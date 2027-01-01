//go:build windows || linux || (darwin && !ios)

package hubui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"
)

func TestAppUpdatePreview(t *testing.T) {
	previous := updatePreviewBuild
	updatePreviewBuild = "true"
	t.Cleanup(func() { updatePreviewBuild = previous })
	for _, tc := range []struct {
		name, lang string
		dark       bool
		width      int
	}{
		{"light", "en-US", false, 1000}, {"dark", "zh-CN", true, 1000}, {"narrow", "zh-CN", false, 350},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s *State
			options := []nsgotest.Option{
				nsgotest.Size(core.Points(tc.width), 710),
				nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: tc.lang, Dark: tc.dark, Lifecycle: core.LifecycleActive}),
				nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterChannel}),
			}
			if nsgotest.Target() == "" {
				options = append(options, nsgotest.ManualFrames())
			}
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s = newState(cx, &localDemo{newDemoAPI()})
				s.loadLocale()
				s.loadAppearance()
				s.setAppearance(choose(tc.dark, "dark", "light"))
				s.ready = true
				s.openSettings("about")
				return s.workspaceView(cx)
			}, options...)
			app.WaitFor("id:settings-update-preview", time.Second)
			app.Screenshot("updates-about-" + tc.name)
			app.Press("id:settings-update-preview")
			app.WaitFor("id:sidebar-update", time.Second)
			want := choose(tc.lang == "zh-CN", "发现新版本 v2.0.0-preview", "v2.0.0-preview is available")
			if got := app.Find("id:sidebar-update").Props.Label; got != want {
				t.Fatalf("update hint %q, want %q", got, want)
			}
			app.Screenshot("updates-sidebar-" + tc.name)
			if tc.dark && nsgotest.Target() == "" {
				app.Hover("id:sidebar-update")
				app.Advance(time.Second)
				app.WaitFor("text:"+want, time.Second)
			}
			app.Press("id:sidebar-update")
			app.WaitFor("id:update-auto-restart", time.Second)
			if !app.Find("id:update-auto-restart").Props.Checked {
				t.Fatal("restart should be selected")
			}
			if tc.dark {
				app.Press("id:update-auto-restart")
			}
			if title := app.Find("id:update-confirm").Props.Label; title != choose(tc.lang == "zh-CN", "更新", "Update") {
				t.Fatalf("update action %q", title)
			}
			app.Screenshot("updates-dialog-" + tc.name)
			app.Press("id:update-confirm")
			app.WaitFor("id:sidebar-update-progress", time.Second)
			if nsgotest.Target() == "" {
				flights := s.downloads.flights.GetUntracked()
				b := globalBounds(app.Find("id:sidebar-update-progress"))
				center := core.Point{X: b.Origin.X + b.Size.Width/2, Y: b.Origin.Y + b.Size.Height/2}
				if len(flights) != 1 || flights[0].to != center || flights[0].from.Y >= center.Y {
					t.Fatalf("update animation did not land on sidebar ring %v, flights %v", center, flights)
				}
				app.Advance(240 * time.Millisecond)
				if f := app.Find("id:download-flight"); f.Animated.TranslateY <= 0 || f.Animated.Scale >= 1 {
					t.Fatal("version did not shrink toward the footer")
				}
			}
			app.Advance(3 * time.Second)
			if app.Exists("id:download-flight") {
				t.Fatal("update animation did not finish")
			}
			app.Screenshot("updates-ring-" + tc.name)
			app.Press("id:sidebar-update")
			app.WaitFor("id:update-progress", time.Second)
			if nsgotest.Target() != "" {
				app.Screenshot("updates-progress-" + tc.name)
				return
			}
			if v := app.Find("id:update-progress").Props.Value.Now; v <= 0 || v >= 100 {
				t.Fatalf("progress %v", v)
			}
			if tc.dark {
				app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: tc.lang, Dark: true, ReduceMotion: true})
			}
			app.Press("id:update-confirm")
			if app.Exists("id:download-flight") == tc.dark {
				t.Fatal("background action did not respect reduced motion")
			}
			for range 100 {
				app.Advance(121 * time.Millisecond)
			}
			app.WaitUntil(time.Second, func() bool { return !app.Exists("id:sidebar-update-progress") })
			app.Press("id:sidebar-update")
			app.WaitFor("id:update-confirm", time.Second)
			app.Press("id:update-confirm")
			if tc.dark {
				app.Press("id:update-confirm")
			}
			if app.Exists("id:sidebar-update") || len(app.Installs) != 0 || app.Restarts != 0 || len(app.UpdateChecks) != 0 {
				t.Fatal("preview did not stay isolated")
			}
		})
	}
}

func TestAppUpdateCheckDownloadAndInstall(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses the headless updater")
	}
	for _, restart := range []bool{true, false} {
		t.Run(choose(restart, "restart", "on-quit"), func(t *testing.T) {
			app := startRenderedView(t, func(cx *core.Scope) core.Node {
				s := newState(cx, &localDemo{newDemoAPI()})
				s.loadLocale()
				s.loadAppearance()
				s.ready = true
				s.openSettings("about")
				return s.workspaceView(cx)
			}, nsgotest.Size(1024, 740), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "en-US"}))
			app.Update = func(background bool) core.UpdateCheck {
				if background {
					t.Error("expected manual check")
				}
				if len(app.UpdateChecks) == 1 {
					return core.UpdateCheck{Err: errors.New("offline")}
				}
				return core.UpdateCheck{Version: "1.2.3", Releases: []core.UpdateRelease{{Version: "1.2.3", Notes: []core.UpdateNotes{{Text: "Improved scrolling"}}}}, Download: "https://example.org/installer.exe", Size: 1000}
			}
			resume := make(chan struct{})
			app.DownloadUpdate = func(ctx context.Context, _ core.UpdateCheck, progress func(int64, int64)) error {
				progress(400, 1000)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-resume:
					return nil
				}
			}
			app.Press("id:settings-check-updates")
			app.WaitFor("text:Couldn’t check for updates. Try again.", time.Second)
			app.Press("id:settings-check-updates")
			app.WaitFor("id:sidebar-update", time.Second)
			app.Press("id:settings-check-updates")
			app.WaitFor("id:update-auto-restart", time.Second)
			if !restart {
				app.Press("id:update-auto-restart")
			}
			app.Press("id:update-confirm")
			if app.Exists("id:settings-close") {
				t.Fatal("settings obscured the update animation")
			}
			app.WaitUntil(2*time.Second, func() bool { return app.Find("id:sidebar-update-progress").Props.Value.Now == 40 })
			app.Press("id:sidebar-update")
			app.WaitFor("id:update-progress", time.Second)
			app.Press("id:update-confirm")
			close(resume)
			app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:sidebar-update-progress") })
			if !restart {
				if len(app.Installs) != 0 || app.Restarts != 0 {
					t.Fatal("installed before quit")
				}
				app.RequestQuit(false)
			}
			app.WaitUntil(2*time.Second, func() bool { return len(app.Installs) == 1 })
			if (app.Restarts == 1) != restart || len(app.UpdateChecks) != 2 {
				t.Fatalf("restarts %d, checks %v", app.Restarts, app.UpdateChecks)
			}
		})
	}
}

func TestAppUpdateBackgroundOffer(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses the headless updater")
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, &localDemo{newDemoAPI()})
		s.loadLocale()
		s.loadAppearance()
		s.ready = true
		return s.workspaceView(cx)
	}, nsgotest.Size(1024, 740), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Locale: "en-US"}))
	app.Update = func(background bool) core.UpdateCheck {
		if !background {
			t.Error("expected a background check")
		}
		return core.UpdateCheck{Version: "1.1", Releases: []core.UpdateRelease{{Version: "1.1", Page: "https://example.org/update"}}}
	}
	app.Post(func() { s.updates.observe(s.cx) })
	app.WaitFor("id:sidebar-update", time.Second)
	if app.Exists("id:dialog-app-update") || len(app.Alerts()) != 0 || len(app.UpdateChecks) != 1 {
		t.Fatal("automatic check duplicated or showed a dialog")
	}
	app.Press("id:sidebar-update")
	app.WaitFor("id:update-confirm", time.Second)
	if app.Exists("id:update-auto-restart") {
		t.Fatal("a manual update cannot schedule a restart")
	}
	app.Press("id:update-confirm")
	if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://example.org/update" {
		t.Fatal("did not open the release page")
	}
}

func TestAppUpdateLongMarkdown(t *testing.T) {
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := newState(cx, &localDemo{newDemoAPI()})
		s.loadLocale()
		s.loadAppearance()
		s.setAppearance("dark")
		s.ready = true
		body := "## 新功能\n\n- 支持 **后台下载** 和 `Markdown`\n- 通过 [GitHub](https://github.com/monkeyWie/goswarm) 查看更新\n\n## 体验改进\n\n" +
			strings.Repeat("- 窗口缩小时，仍能查看下载进度并选择退出时更新。\n", 90) + "\n**更新说明结束**"
		s.updates.release = updater.Update{Release: updater.Release{Version: "2.0.0", Notes: updater.Notes{Markdown: body}}, Size: 20_000_000}
		s.updates.phase.Set(updateOffered)
		s.dialog.Set("app-update")
		return s.workspaceView(cx)
	}, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	const id = "id:update-notes-scroll"
	app.WaitFor(id, 2*time.Second)
	if app.Exists("id:update-page") {
		t.Fatal("release notes should not need a separate link")
	}
	view := app.Find(id)
	if view.Bounds().Size.Height > 320 || view.Bounds().Size.Height < 100 || view.Content.Height <= view.Bounds().Size.Height {
		t.Fatalf("notes viewport %v, content %v", view.Bounds(), view.Content)
	}
	before := globalBounds(app.Find("id:update-confirm"))
	app.Screenshot("updates-long")
	app.Scroll(id, view.Content.Height)
	app.WaitUntil(2*time.Second, func() bool { return app.Find(id).Offset.Y > 0 })
	app.Screenshot("updates-long-scrolled")
	if after := globalBounds(app.Find("id:update-confirm")); before != after || !app.Exists("id:update-auto-restart") {
		t.Fatalf("actions moved %v -> %v", before, after)
	}
}

func TestAppUpdateHiddenSidebar(t *testing.T) {
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := newState(cx, &localDemo{newDemoAPI()})
		s.loadLocale()
		s.loadAppearance()
		s.ready = true
		s.sidebarHidden.Set(true)
		s.updates.togglePreview()
		s.dialog.Set("app-update")
		return s.workspaceView(cx)
	}, nsgotest.ManualFrames(), nsgotest.Size(1024, 720), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Press("id:update-confirm")
	if app.Exists("id:download-flight") || app.Exists("id:dialog-app-update") {
		t.Fatal("expected immediate dismissal without a visible destination")
	}
	app.Press("id:toggle-sidebar")
	app.WaitFor("id:sidebar-update-progress", time.Second)
}
