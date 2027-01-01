package hubui

import (
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPermissionIcons(t *testing.T) {
	for _, tc := range []struct {
		id, mode string
		full     bool
		icon     func() *core.SVG
	}{
		{"read-only", "", false, lucide.Eye},
		{"plan", "", false, lucide.ClipboardList},
		{"ask", "", false, lucide.Hand},
		{"vendor-edits", "accept-edits", false, lucide.Pencil},
		{"guardian-approvals", "auto", false, lucide.ShieldCheck},
		{"guarded", "", false, lucide.Shield},
		{"bypassPermissions", "", true, lucide.TriangleAlert},
	} {
		if got := permissionIcon(tc.id, map[string]string{tc.id: tc.mode}, tc.full)(); got != tc.icon() {
			t.Errorf("wrong icon for %q (%q)", tc.id, tc.mode)
		}
	}
}

func TestPermissionTriggerFollowsSelectionOnPhone(t *testing.T) {
	testPermissionTrigger(t, 320)
}

func TestPermissionTriggerFollowsSelectionOnDesktop(t *testing.T) {
	testPermissionTrigger(t, 850)
}

func testPermissionTrigger(t *testing.T, width core.Points) {
	t.Helper()
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		s := newState(cx, newDemoAPI())
		s.width.Set(width)
		s.setAppearance(choose(width < compactBreakpoint, "dark", "light"))
		s.homeModels.Set(&modelBrowse{permissionOptions: Object{
			"id": "permission", "kind": "permission", "selected": "ask", "selectedPermission": "ask",
			"choices": []Object{
				{"id": "ask", "permissionMode": "ask"},
				{"id": "guardian-approvals", "permissionMode": "auto"},
			},
		}})
		return core.View{Style: core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexGrow: 1}, Children: []core.Node{s.homePermissionPicker(cx)}}
	}, nsgotest.Size(width, 360), nsgotest.Environment(core.Environment{Locale: "zh-CN", Dark: width < compactBreakpoint}))
	const trigger, glyph = "id:composer-setting-permission", "id:permission-glyph"
	app.Settle()
	before := app.Find(glyph).Ops
	app.Screenshot(choose(width < compactBreakpoint, "permission-ask-phone", "permission-ask-desktop"))
	app.Press(trigger)
	app.WaitFor("role:dialog >> role:button 自动审核", time.Second)
	app.Press("role:dialog >> role:button 自动审核")
	app.WaitUntil(time.Second, func() bool { return app.Find(trigger).Props.Label == "自动审核" })
	app.Settle()
	// Only the headless renderer exposes drawing operations. On device,
	// capture both states for visual comparison.
	if nsgotest.Target() == "" && reflect.DeepEqual(before, app.Find(glyph).Ops) {
		t.Fatal("switching from ask to automatic review left the same glyph")
	}
	app.Screenshot(choose(width < compactBreakpoint, "permission-auto-phone", "permission-auto-desktop"))
}
