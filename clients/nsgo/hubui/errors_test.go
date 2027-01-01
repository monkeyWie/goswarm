package hubui

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/device"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const writerConflict = "无法接续原会话（不会另建会话）: thread fixture already has an active writer (RPC -32600)"

func TestSessionErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		name, raw, provider, source, method string
		guided                              bool
	}{
		{"app", writerConflict, "codex-app", "app", "send", true},
		{"VS Code", writerConflict, "codex-app", "vscode", "send", true},
		{"CLI", writerConflict, "codex-app", "cli", "send", true},
		{"other provider", writerConflict, "claude-code", "custom", "send", false},
		{"generic invalid request", "invalid request (RPC -32600)", "codex-app", "app", "send", false},
		{"network error", "device offline", "codex-app", "app", "send", false},
		{"interrupt", writerConflict, "codex-app", "app", "interrupt", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &sessionOperationError{cause: errors.New(tc.raw), target: "remote", device: "工作电脑", provider: tc.provider, agentName: "Codex", source: tc.source, method: tc.method}
			if tc.provider == "codex-app" && tc.raw == writerConflict {
				f.cause = &provider.Failure{Code: provider.WriterConflict, Cause: f.cause}
			}
			h := sessionAccessHelp(locales.Current(), tc.raw, f)
			if (h.Title != "") != tc.guided {
				t.Fatalf("unexpected guidance: %#v", h)
			}
			if tc.guided && (len(h.Steps) != 3 || !strings.Contains(h.Steps[0], "工作电脑") || !strings.Contains(h.Description, "Codex") || !strings.Contains(h.Description, "工作电脑")) {
				t.Fatalf("wrong device or source guidance: %#v", h)
			}
		})
	}
}

func TestSessionAccessHelpUsesOperationNames(t *testing.T) {
	f := &sessionOperationError{
		cause:  &provider.Failure{Code: provider.WriterConflict, Cause: errors.New(writerConflict)},
		target: control.LocalTarget, device: "Studio", agentName: "Example Agent", method: "steer",
	}
	h := sessionAccessHelp(locales.In("zh-Hans"), writerConflict, f)
	if h.Title != "已在另一个应用中打开" || h.Description != "请先在本机的 Example Agent 中关闭此会话，才能在这里继续。" {
		t.Fatalf("incorrect local guidance: %#v", h)
	}
	f.target = "remote"
	h = sessionAccessHelp(locales.In("en"), writerConflict, f)
	if h.Description != "Close this chat in Example Agent on “Studio” to continue here." {
		t.Fatalf("incorrect remote guidance: %#v", h)
	}
}

type writerConflictAPI struct {
	*demoAPI
	sends, activations atomic.Int32
}

func (*writerConflictAPI) CanHost() bool { return false }
func (f *writerConflictAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "host.enable" {
		f.activations.Add(1)
	}
	if method == "client.call" && str(r, "method") == "send" {
		f.sends.Add(1)
		return nil, &provider.Failure{Code: provider.WriterConflict, Cause: errors.New(writerConflict)}
	}
	return f.demoAPI.Call(ctx, method, p, target, r)
}

func TestSessionWriterConflictGuidance(t *testing.T) {
	testSessionWriterConflictGuidance(t, 1320, 880)
}

func TestSessionWriterConflictOnPhone(t *testing.T) {
	testSessionWriterConflictGuidance(t, 390, 844)
}

func globalBounds(v *nsgotest.View) core.Bounds {
	b := v.Frame
	for p := v.Parent; p != nil; p = p.Parent {
		b.Origin.X += p.Frame.Origin.X - p.Offset.X
		b.Origin.Y += p.Frame.Origin.Y - p.Offset.Y
	}
	return b
}

func testSessionWriterConflictGuidance(t *testing.T, width, height core.Points) {
	t.Helper()
	f := &writerConflictAPI{demoAPI: newDemoAPI()}
	app := startRenderedView(t, func(cx *core.Scope) core.Node { return RootWithAPI(cx, f, true) }, nsgotest.Size(width, height), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN"}))
	openDemoChat(t, app)
	app.Type("id:chat-input", "保留这段未发送的内容")
	conversation := app.Find("id:conversation").Frame
	list := app.Find("id:chat-message-list").Frame
	composer := globalBounds(app.Find("id:composer-card"))
	app.Submit("id:chat-input")
	app.WaitFor("text:发送失败", 3*time.Second)
	if app.Exists("id:error-banner") {
		t.Fatal("message failure opened unsolicited guidance")
	}
	if app.Find("id:conversation").Frame != conversation || app.Find("id:chat-message-list").Frame != list || globalBounds(app.Find("id:composer-card")) != composer {
		t.Fatal("delivery failure moved the conversation")
	}
	if f.sends.Load() != 1 || f.activations.Load() != 0 {
		t.Fatal("failure retried or activated an Agent")
	}
}

func TestUserAndAccountErrorFormatting(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		l := locales.In(lang)
		t.Run(lang, func(t *testing.T) {
			cases := []struct {
				name      string
				account   bool
				action    string
				err       error
				want      string
				forbidden []string
			}{
				{
					name:      "login client timeout with raw URL",
					account:   true,
					action:    "send",
					err:       errors.New(`Post "https://goswarm.ai/api/account/device-email/send": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`),
					want:      l.ErrTimeout(),
					forbidden: []string{"Post", "https://", "goswarm.ai", "deadline exceeded", "Client.Timeout"},
				},
				{
					name:      "login dns failure",
					account:   true,
					action:    "send",
					err:       errors.New(`Post "https://goswarm.ai/api/account/device-email/send": dial tcp: lookup goswarm.ai: no such host`),
					want:      l.ErrServerUnreachable(),
					forbidden: []string{"dial tcp", "no such host", "https://"},
				},
				{
					name:      "login tls certificate failure",
					account:   true,
					action:    "send",
					err:       errors.New(`Post "https://goswarm.ai/api/account/device-email/send": tls: failed to verify certificate: x509: certificate has expired`),
					want:      l.ErrSecureConnection(),
					forbidden: []string{"x509", "tls:", "https://"},
				},
				{
					name:      "late follow-up localized",
					err:       &control.ResponseError{Code: control.TurnChanged, Message: "no active turn to steer (RPC -32600)"},
					want:      l.OperationTurnChanged(),
					forbidden: []string{"RPC", "steer"},
				},
				{
					name:      "structured invalid code localized",
					account:   true,
					action:    "verify",
					err:       &control.ResponseError{Code: "INVALID_CODE", Message: "HTTP 400: 验证码错误或已失效"},
					want:      l.LoginErrInvalidCode(),
					forbidden: []string{"HTTP 400"},
				},
				{
					name:      "structured rate limit localized",
					account:   true,
					action:    "send",
					err:       &device.HTTPError{StatusCode: 429, Code: "RATE_LIMITED", Detail: "操作过于频繁，请稍后再试"},
					want:      l.ErrRateLimited(),
					forbidden: []string{"HTTP 429"},
				},
				{
					name:      "structured invalid credentials",
					account:   true,
					action:    "password",
					err:       &control.ResponseError{Code: "INVALID_CREDENTIALS", Message: "HTTP 401: 邮箱或密码错误"},
					want:      l.LoginErrInvalidCredentials(),
					forbidden: []string{"HTTP 401"},
				},
				{
					name:      "http 502 html gateway page",
					account:   true,
					action:    "send",
					err:       errors.New(`HTTP 502: <html><head><title>502 Bad Gateway</title></head><body>502</body></html>`),
					want:      l.ErrServerUnavailable(),
					forbidden: []string{"HTTP 502", "<html>", "Bad Gateway"},
				},
				{
					name:      "http 404 unsupported account server",
					account:   true,
					action:    "send",
					err:       errors.New(`HTTP 404: 接口不存在`),
					want:      l.LoginErrUnsupported(),
					forbidden: []string{"HTTP 404"},
				},
				{
					name:      "http 400 strips status prefix for clean detail",
					account:   true,
					action:    "send",
					err:       errors.New("HTTP 400: 邮箱格式不正确"),
					want:      "邮箱格式不正确",
					forbidden: []string{"HTTP 400"},
				},
				{
					name:      "json syntax error sanitized",
					account:   true,
					action:    "verify",
					err:       errors.New(`invalid character '<' looking for beginning of value`),
					want:      l.LoginErrFailed(),
					forbidden: []string{"invalid character"},
				},
				{
					name:      "os permission denied sanitized",
					account:   false,
					err:       &os.PathError{Op: "open", Path: "/Users/test/secret.txt", Err: os.ErrPermission},
					want:      l.ErrPermissionDenied(),
					forbidden: []string{"/Users/test"},
				},
				{
					name:      "os not exist sanitized",
					account:   false,
					err:       errors.New("open /tmp/missing.json: no such file or directory"),
					want:      l.ErrFileNotFound(),
					forbidden: []string{"/tmp/missing.json"},
				},
				{
					name:      "30s read stall zh sanitized",
					account:   false,
					err:       errors.New("设备读取连续 30 秒没有进展，已取消本次读取，请重试"),
					want:      l.ErrTimeout(),
					forbidden: []string{"30 秒", "没有进展"},
				},
				{
					name:      "30s read stall en sanitized",
					account:   false,
					err:       errors.New("Device read made no progress for 30 seconds and was cancelled. Try again."),
					want:      l.ErrTimeout(),
					forbidden: []string{"30 seconds", "no progress"},
				},
				{
					name:    "clean user message preserved",
					account: true,
					action:  "send",
					err:     errors.New("Send failed"),
					want:    "Send failed",
				},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					var got string
					if tc.account {
						got = accountErrorText(l, tc.action, tc.err)
					} else {
						got = userErrorText(l, tc.err)
					}
					if got != tc.want {
						t.Fatalf("got %q, want %q", got, tc.want)
					}
					for _, bad := range tc.forbidden {
						if strings.Contains(got, bad) {
							t.Fatalf("message %q leaked raw token %q", got, bad)
						}
					}
				})
			}

			// Global operation banner also hides raw HTTP/Go errors and read-stall text.
			_, desc := operationErrorWithCode(l, `Post "https://goswarm.ai/api/account/device-logout": dial tcp: no such host`, "", nil)
			if strings.Contains(desc, "https://") || strings.Contains(desc, "dial tcp") {
				t.Fatalf("operation banner leaked raw error: %q", desc)
			}
			_, stallDesc := operationErrorWithCode(l, "设备读取连续 30 秒没有进展，已取消本次读取，请重试", "", nil)
			if stallDesc != l.OperationTimeoutHint() || strings.Contains(stallDesc, "30 秒") {
				t.Fatalf("operation banner leaked read stall error: %q", stallDesc)
			}
		})
	}
}
