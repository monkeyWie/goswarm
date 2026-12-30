package hubui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFeatureTourDesktop(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = prepareWorkspace(cx, &localDemo{newDemoAPI()}, true)
		s.offerFeatureTour()
		return s.workspaceView(cx)
	}, nsgotest.Size(1060, 720), nsgotest.Measure(), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}), nsgotest.Storage(map[string]string{"locale": "zh-Hans", "appearance": "light"}))
	app.WaitFor("id:tour-heading", time.Second)
	step := func(title, name string, delay time.Duration) {
		t.Helper()
		app.Advance(delay)
		if got := app.Find("id:tour-heading").Text; got != title {
			t.Fatalf("step %s: got %q", name, got)
		}
		app.Screenshot("tour-" + name)
	}
	step("在一个窗口管理多台电脑上的 Agent", "agents", 1300*time.Millisecond)
	app.Press("id:tour-next")
	step("让不同电脑上的 Agent 分工协作", "swarm", 5900*time.Millisecond)
	app.Press("id:tour-back")
	if app.Exists("id:tour-back") {
		t.Fatal("back on first page")
	}
	app.Press("id:tour-dot-3")
	app.HoverOut()
	step("离开电脑，任务照常推进", "remote", 2200*time.Millisecond)
	app.Key("right")
	step("让两台电脑一起工作", "link", 6*time.Second)
	app.Key("left")
	app.WaitFor("text:离开电脑，任务照常推进", time.Second)
	app.Press("id:tour-dot-5")
	app.HoverOut()
	step("额度用完了，预约重置后发送", "draft", 900*time.Millisecond)
	app.Advance(1600 * time.Millisecond)
	app.Screenshot("tour-quota")
	app.Advance(2150 * time.Millisecond)
	app.Screenshot("tour-queued")
	app.Advance(1800 * time.Millisecond)
	app.Screenshot("tour-sent")
	app.Press("id:tour-next")
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:tour-heading") })
	app.Post(s.offerFeatureTour)
	app.Settle()
	if app.Exists("id:tour-heading") {
		t.Fatal("completed tour was offered again")
	}

	app.Post(func() { s.setAppearance("dark"); s.openSettings("about") })
	app.WaitFor("id:settings-tour", time.Second)
	for _, id := range []string{"tour-skip", "tour-close", "escape"} {
		app.Press("id:settings-tour")
		app.WaitFor("id:tour-heading", time.Second)
		if id == "tour-skip" {
			app.Advance(1300 * time.Millisecond)
			app.Screenshot("tour-dark")
		}
		if id == "escape" {
			app.Key("escape")
		} else {
			app.Press("id:" + id)
		}
		app.WaitUntil(time.Second, func() bool { return !app.Exists("id:tour-heading") })
		if !app.Exists("id:settings-tour") {
			t.Fatal("dismissal did not return to About")
		}
	}
}

func TestFeatureTourNarrow(t *testing.T) {
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := prepareWorkspace(cx, newDemoAPI(), false)
		s.offerFeatureTour()
		return s.workspaceView(cx)
	}, nsgotest.Size(470, 460), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en-US", ReduceMotion: true}), nsgotest.Storage(map[string]string{"locale": "en", "appearance": "dark"}))
	app.WaitFor("id:tour-heading", time.Second)
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		app.Press("id:tour-dot-" + id)
		app.Screenshot("tour-narrow-" + id)
	}
	app.Press("id:tour-skip")
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:tour-heading") })
	if _, ok := app.Storage().GetItem(tourDismissedKey); !ok {
		t.Fatal("skip was not saved")
	}
}
