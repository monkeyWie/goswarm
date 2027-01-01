package hubui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type destinationFixture struct{ *firstMessageFixture }

func (f *destinationFixture) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.call" {
		switch str(r, "method") {
		case "directory.workspace":
			return Object{"path": "/" + target + "/workspace"}, nil
		case "directory.list":
			path := strings.TrimSuffix(str(object(r["params"]), "path"), "/")
			if path == "" {
				path = "/" + target
			}
			return Object{"path": path, "folders": []Object{{"name": "goswarm", "path": path + "/goswarm"}}}, nil
		case "models":
			return []Object{{"id": "gpt-5.4", "name": "GPT-5.4", "default": true}}, nil
		}
	}
	return f.firstMessageFixture.Call(ctx, method, p, target, r)
}

func TestDestinationHomePhone(t *testing.T)    { testDestination(t, true) }
func TestDestinationDraftDesktop(t *testing.T) { testDestination(t, false) }

func testDestination(t *testing.T, home bool) {
	f := &destinationFixture{&firstMessageFixture{&projectCreationAPI{&staticWorkspaceAPI{newDemoAPI()}, make(chan questionSubmission, 2)}, make(chan Object, 12)}}
	var s *State
	width := choose(home, core.Points(320), 1040)
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.api = f
		s.width.Set(width)
		s.setAppearance(choose(home, "dark", "light"))
		s.devices = append(s.devices, Object{"id": "absent", "name": "MacBook Air"})
		s.devices[1]["name"] = "Studio MacBook Pro"
		s.preferredHost = ""
		if home {
			s.showHome()
		}
		return s.workspaceView(cx)
	}, nsgotest.Size(width, 760), nsgotest.Environment(core.Environment{OS: choose(home, core.OSAndroid, core.OSMacOS), Idiom: choose(home, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN"}))
	if !home {
		if app.Exists("id:draft-device") {
			t.Fatal("existing session has routing controls")
		}
		app.Post(func() {
			s.selectSession(s.newProjectDraft(projectLocation{Target: "local", Path: "/local/start", Provider: "codex-app", Owner: "codex-app", OwnerID: "old", Title: "Old project"}, "/local/start", "/extra"))
		})
	}
	app.WaitFor("id:draft-device", time.Second)
	editor := choose(home, "id:home-input", "id:chat-input")
	app.Type(editor, "检查这份文档")
	if !home {
		app.Post(func() { s.addUpload("example.txt", "text/plain", []byte("fixture")) })
		app.WaitFor("id:upload-example.txt", time.Second)
	}
	app.Press("id:draft-device")
	app.WaitFor("id:draft-choose-remote", time.Second)
	if !app.Find("id:draft-choose-absent").Props.Disabled {
		t.Fatal("offline target is selectable")
	}
	app.Settle()
	app.Advance(300 * time.Millisecond)
	app.Screenshot(choose(home, "device-phone", "device-desktop"))
	app.Press("id:draft-choose-remote")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Exists("id:draft-folder") && strings.Contains(app.Find("id:draft-folder").Props.Label, "/remote/workspace")
	})
	app.Press("id:draft-folder")
	app.WaitFor("id:"+sessionFilterID("folder", "/remote/workspace/goswarm"), 2*time.Second)
	app.Advance(300 * time.Millisecond)
	app.Screenshot(choose(home, "folder-phone", "folder-desktop"))
	app.Press("id:" + sessionFilterID("folder", "/remote/workspace/goswarm"))
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:folder-use").Props.Disabled })
	app.Press("id:folder-use")
	app.WaitUntil(time.Second, func() bool {
		return strings.Contains(app.Find("id:draft-folder").Props.Label, "/remote/workspace/goswarm")
	})
	app.Settle()
	if app.Find(editor).Text != "检查这份文档" {
		t.Fatal("editor cleared")
	}
	card := globalBounds(app.Find(choose(home, "id:home-composer", "id:composer-card")))
	a, b := globalBounds(app.Find("id:draft-device")), globalBounds(app.Find("id:draft-folder"))
	if a.Origin.Y <= card.Origin.Y+card.Size.Height || a.Origin.Y != b.Origin.Y ||
		a.Origin.X < card.Origin.X || a.Origin.X > card.Origin.X+16 ||
		a.Origin.X+a.Size.Width > b.Origin.X || b.Origin.X+b.Size.Width > card.Origin.X+card.Size.Width {
		t.Fatalf("expected device and directory together below the card: %+v %+v %+v", card, a, b)
	}
	app.Screenshot(choose(home, "destination-phone", "destination-desktop"))
	if !home && (!app.Exists("id:upload-example.txt") || len(f.requests) > 0) {
		t.Fatal("attachment lost or transferred early")
	}
	send := choose(home, "id:home-send", "id:send-message")
	app.WaitUntil(time.Second, func() bool { return !app.Find(send).Props.Disabled })
	app.Press(send)
	app.WaitUntil(time.Second, func() bool { return len(f.writes) > 0 })
	req := <-f.writes
	opts := object(req.request["options"])
	if req.target != "remote" || str(opts, "cwd") != "/remote/workspace/goswarm" || str(opts, "projectId") != "" {
		t.Fatal("wrong route", req.target, opts)
	}
	req.result <- nil
	app.WaitUntil(3*time.Second, func() bool {
		return !app.Exists("id:draft-device") && !app.Exists("id:draft-folder") && len(f.requests) > 0
	})
	for {
		app.WaitUntil(2*time.Second, func() bool { return len(f.requests) > 0 })
		w := <-f.requests
		if str(w, "target") != "remote" || str(w, "session") != "created" {
			t.Fatal("wrong session", w)
		}
		if str(w, "method") == "send" {
			break
		}
	}
}

func TestDestinationDefault(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.preferredHost = ""
		s.showHome()
		s.devices = append(s.devices, Object{"id": "laptop", "name": "MacBook Air", "connected": true})
		s.workspaces["laptop"] = s.workspaces["remote"]
		return s.workspaceView(cx)
	}, nsgotest.Size(1030, 740), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	app.Post(func() { s.dialog.Set("devices") })
	app.WaitFor("id:device-laptop", time.Second)
	app.Press("id:device-laptop")
	app.WaitFor("id:default-device-laptop", time.Second)
	app.Press("id:default-device-laptop")
	app.Settle()
	app.Advance(300 * time.Millisecond)
	app.Screenshot("default-detail")
	app.Post(s.closeDialog)
	app.WaitFor("id:default-badge-laptop", time.Second)
	if globalBounds(app.Find("id:device-laptop")).Origin.Y >= globalBounds(app.Find("id:device-remote")).Origin.Y {
		t.Error("preferred device not first")
	}
	app.Advance(300 * time.Millisecond)
	app.Screenshot("default-devices")
	app.Post(s.closeDialog)
	app.WaitUntil(time.Second, func() bool { return strings.Contains(app.Find("id:draft-device").Props.Label, "MacBook Air") })
	app.Post(func() { s.devices[2]["connected"] = false; s.changed() })
	app.WaitUntil(time.Second, func() bool { return !strings.Contains(app.Find("id:draft-device").Props.Label, "MacBook Air") })
	app.Type("id:home-input", "保持当前设备")
	app.Post(func() { s.devices[2]["connected"] = true; s.changed() })
	app.Settle()
	if strings.Contains(app.Find("id:draft-device").Props.Label, "MacBook Air") || s.preferredHost != "laptop" {
		t.Fatal("reconnect retargeted draft or lost preference")
	}
}

func TestDestinationPickerDesktop(t *testing.T) { checkDestinationPicker(t, false) }
func TestDestinationPickerPhone(t *testing.T)   { checkDestinationPicker(t, true) }

func checkDestinationPicker(t *testing.T, phone bool) {
	t.Helper()
	f := &folderPickerAPI{projectCreationAPI: &projectCreationAPI{staticWorkspaceAPI: &staticWorkspaceAPI{newDemoAPI()}, writes: make(chan questionSubmission, 1)}}
	env := core.Environment{OS: choose(phone, core.OSAndroid, core.OSMacOS), Idiom: choose(phone, core.IdiomPhone, core.IdiomDesktop), Locale: "zh-CN"}
	width := choose(phone, core.Points(340), 1060)
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := workspaceLayoutFixture(cx)
		s.api = f
		s.width.Set(width)
		s.setAppearance(choose(phone, "light", "dark"))
		s.showHome()
		s.homeChoice = composerDestination{host: "remote", agent: "codex-app", path: "/fixture/home/work"}
		s.sessions[0]["cwd"] = "/Users/dev/Projects/goswarm"
		return s.workspaceView(cx)
	}, nsgotest.Size(width, 750), nsgotest.Environment(env))
	shot := func(mode string) {
		app.Advance(300 * time.Millisecond)
		app.Screenshot("destination-picker-" + mode + choose(phone, "-phone", "-desktop"))
	}
	app.WaitFor("id:draft-folder", time.Second)
	app.Press("id:draft-folder")
	app.WaitFor("id:folder-empty", time.Second)
	app.Find("text:没有子目录")
	if app.Find("id:folder-use").Props.Disabled {
		t.Fatal("an empty directory must be selectable")
	}
	app.Find("id:folder-list >> id:folder-parent >> text:..")
	shot("empty")
	app.Press("id:folder-parent")
	child := "id:" + sessionFilterID("folder", "/fixture/home/work")
	app.WaitFor(child, time.Second)
	if globalBounds(app.Find("id:folder-parent")).Origin.Y >= globalBounds(app.Find("id:"+sessionFilterID("folder", "/fixture/home/Documents"))).Origin.Y {
		t.Fatal("parent must precede the first subfolder")
	}
	shot("directories")
	app.Type("id:new-session-cwd", "unknown")
	app.WaitFor("text:没有匹配的目录", time.Second)
	if app.Exists("id:folder-parent") || !app.Find("id:folder-use").Props.Disabled {
		t.Fatal("a folder search cannot select its parent")
	}
	app.Press("id:new-session-cwd-clear")
	app.WaitFor(child, time.Second)
	app.Press("id:home-project")
	app.WaitFor("id:project-choices", time.Second)
	shot("projects")
	app.Type("id:project-search", "design")
	app.Press("id:home-directory")
	app.WaitFor(child, time.Second)
	if app.Find("id:new-session-cwd").Text != "/fixture/home/" || app.Exists("id:project-search") {
		t.Fatal("tab switch lost the directory or retained an inactive input")
	}
	app.Press("id:home-project")
	if app.Find("id:project-search").Text != "design" || app.Exists("id:folder-use") {
		t.Fatal("tab switch lost project search or retained the directory action")
	}
	app.Press("id:home-directory")
	app.Press(child)
	app.WaitFor("id:folder-empty", time.Second)
	app.Press("id:folder-new")
	app.Type("id:folder-name", "client")
	if phone && nsgotest.Target() == "" {
		env.KeyboardHeight = 320
		app.SetEnvironment(env)
		app.Advance(350 * time.Millisecond)
		b := globalBounds(app.Find("id:folder-create"))
		if b.Origin.Y+b.Size.Height > 750-env.KeyboardHeight || b.Origin.X+b.Size.Width > width {
			t.Fatal("new folder action unavailable above the keyboard", b)
		}
	}
	app.Press("id:folder-cancel")
	app.Press("id:folder-use")
	app.WaitForGone("id:dialog-create", time.Second)
	if len(f.writes) > 0 {
		t.Fatal("browsing created a session")
	}
}
