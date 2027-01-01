package hubui

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/device"
	"github.com/monkeyWie/goswarm/internal/provider"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func containsAny(s string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

// parseHTTPErrorString extracts HTTP status and body from "HTTP <code>: <detail>"
// messages produced by device.HTTPError (including wrapped errors).
func parseHTTPErrorString(raw string) (int, string, bool) {
	idx := strings.Index(raw, "HTTP ")
	if idx < 0 {
		return 0, "", false
	}
	rest := raw[idx+len("HTTP "):]
	colon := strings.IndexByte(rest, ':')
	if colon <= 0 || colon > 3 {
		return 0, "", false
	}
	status, err := strconv.Atoi(rest[:colon])
	if err != nil || status < 100 || status > 599 {
		return 0, "", false
	}
	return status, strings.TrimSpace(rest[colon+1:]), true
}

func looksTechnicalError(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "<") {
		return true
	}
	lower := strings.ToLower(trimmed)
	if lower == "eof" || strings.HasSuffix(lower, ": eof") {
		return true
	}
	return containsAny(lower,
		`post "`, `get "`, `put "`, `delete "`, `patch "`, `head "`,
		"http://", "https://", "ws://", "wss://",
		"dial tcp", "dial udp", "read tcp", "write tcp", "lookup ", "no such host",
		"net/http:", "client.timeout", "awaiting headers", "context deadline", "context canceled",
		"i/o timeout", "use of closed network connection",
		"tls:", "x509:", "certificate",
		"http 4", "http 5", "status code ",
		"<!doctype", "<html", "<head", "</html",
		"invalid character ", "unexpected end of json", "json:", "cannot unmarshal",
		"rpc -", "rpc:", "sqlite", "sql:", "syscall", "errno", "panic:", "runtime error:",
		"typeerror:", "syntaxerror:", "aborterror", "failed to fetch", "load failed", "networkerror",
		"unexpected eof", "broken pipe", "connection reset", "connection refused",
		"network is unreachable", "network is down", "host is down", "no route to host",
		"bad gateway", "gateway timeout", "service unavailable", "internal server error",
		"too many requests", "method not allowed",
		"open /", "stat /", "mkdir /", "remove /", `open c:\`, `stat c:\`,
	)
}

func codeErrorText(l locales.Messages, code, action string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "":
		return ""
	case "INVALID_EMAIL":
		return l.LoginErrInvalidEmail()
	case "INVALID_CODE":
		return l.LoginErrInvalidCode()
	case "INVALID_CREDENTIALS":
		return l.LoginErrInvalidCredentials()
	case "RATE_LIMITED":
		return l.ErrRateLimited()
	case "EMAIL_UNAVAILABLE":
		return l.LoginErrEmailUnavailable()
	case "EMAIL_SEND_FAILED":
		return l.LoginErrSendFailed()
	case "PROVIDER_DISABLED":
		return l.LoginErrProviderDisabled()
	case "ALREADY_OWNED":
		return l.LoginErrDeviceOwned()
	case "INVALID_DEVICE", "DEVICE_REQUIRED":
		return l.LoginErrDeviceExpired()
	case "DEVICE_LIMIT":
		return l.HostingLimited()
	case "HOST_LIMIT":
		return l.LoginErrHostLimit()
	case "ACCOUNT_REQUIRED", "LOGIN_REQUIRED":
		return l.ErrAuthFailed()
	case "DEVICE_NOT_FOUND":
		return l.ConnErrDeviceNotFoundTitle()
	case "RELAY_DENIED":
		return l.ConnErrNoRelayPermTitle()
	case "NOT_FOUND":
		if action != "" {
			return l.LoginErrUnsupported()
		}
		return l.ErrFeatureUnsupported()
	case control.WriteOutcomeUnknown:
		return l.OperationTimeoutHint()
	case control.TurnChanged:
		return l.OperationTurnChanged()
	case control.SessionReadOnly:
		return l.LockedChat()
	}
	if provider.FailureMessage(code) != "" {
		return turnFailureText(l, code, "")
	}
	return ""
}

func accountFallbackText(l locales.Messages, action string) string {
	switch action {
	case "send":
		return l.LoginErrSendFailed()
	case "logout":
		return l.LoginErrSignOutFailed()
	default:
		return l.LoginErrFailed()
	}
}

func classifyErrorText(l locales.Messages, err error, code, raw, action string, isAccount bool) string {
	if err != nil {
		if code == "" {
			code = control.ErrorCode(err)
		}
		if raw == "" {
			raw = err.Error()
		}
	}
	raw = strings.TrimSpace(raw)
	if text := codeErrorText(l, code, action); text != "" {
		return text
	}
	if raw == "" {
		if isAccount {
			return accountFallbackText(l, action)
		}
		return l.ErrUnexpected()
	}
	lower := strings.ToLower(raw)
	if (err != nil && errors.Is(err, context.Canceled)) || strings.Contains(lower, "context canceled") {
		return l.ErrCanceled()
	}
	if (err != nil && errors.Is(err, context.DeadlineExceeded)) ||
		containsAny(lower, "deadline exceeded", "client.timeout", "awaiting headers", "i/o timeout", "timed out", "timeout", "没有进展", "no progress") {
		return l.ErrTimeout()
	}
	if containsAny(lower, "x509:", "tls:", "certificate") {
		return l.ErrSecureConnection()
	}

	var httpErr *device.HTTPError
	status, detail, isHTTP := 0, "", false
	if err != nil && errors.As(err, &httpErr) {
		status, detail, isHTTP = httpErr.StatusCode, strings.TrimSpace(httpErr.Detail), true
	} else if s, d, ok := parseHTTPErrorString(raw); ok {
		status, detail, isHTTP = s, d, true
	}
	if isHTTP {
		switch {
		case status == 429:
			return l.ErrRateLimited()
		case status >= 500:
			return l.ErrServerUnavailable()
		case status == 404:
			if isAccount {
				return l.LoginErrUnsupported()
			}
			return l.ErrFeatureUnsupported()
		case status == 401 || status == 403:
			if isAccount && action == "password" {
				return l.LoginErrInvalidCredentials()
			}
			if detail != "" && !looksTechnicalError(detail) {
				return truncateErrorText(detail)
			}
			return l.ErrAuthFailed()
		case status >= 400 && status < 500:
			if detail != "" && !looksTechnicalError(detail) {
				return truncateErrorText(detail)
			}
			return l.ErrInvalidRequest()
		}
	}

	if !isAccount && containsAny(lower, "device offline", "设备离线", "relay 已断开", "连接已断开", "disconnected", "connection lost", "websocket") {
		return l.ErrDeviceUnreachable()
	}
	if lower == "eof" || strings.HasSuffix(lower, ": eof") ||
		containsAny(lower,
			"no such host", "connection refused", "connection reset",
			"network is unreachable", "network is down", "host is down", "no route to host",
			"broken pipe", "dial tcp", "dial udp", "read tcp", "write tcp",
			"failed to fetch", "load failed", "networkerror", "unexpected eof",
			`post "http`, `get "http`, `put "http`, `delete "http`,
		) {
		if isAccount {
			return l.ErrServerUnreachable()
		}
		return l.ErrNetwork()
	}

	if (err != nil && errors.Is(err, os.ErrPermission)) || containsAny(lower, "permission denied", "access is denied", "operation not permitted") {
		return l.ErrPermissionDenied()
	}
	if (err != nil && errors.Is(err, os.ErrNotExist)) || containsAny(lower, "no such file or directory", "cannot find the file", "cannot find the path") {
		return l.ErrFileNotFound()
	}
	if containsAny(lower, "no space left on device", "disk full") {
		return l.ErrDiskFull()
	}

	if looksTechnicalError(raw) {
		if isAccount {
			return accountFallbackText(l, action)
		}
		return l.ErrUnexpected()
	}
	return truncateErrorText(raw)
}

func truncateErrorText(text string) string {
	if r := []rune(text); len(r) > 140 {
		return string(r[:140]) + "…"
	}
	return text
}

// userErrorText converts any internal/network/HTTP error into plain localized
// copy suitable for ordinary users.
func userErrorText(l locales.Messages, err error) string {
	return classifyErrorText(l, err, "", "", "", false)
}

// accountErrorText formats sign-in, verification, and account action errors
// without exposing raw URLs, Go error chains, or HTTP status prefixes.
func accountErrorText(l locales.Messages, action string, err error) string {
	return classifyErrorText(l, err, "", "", action, true)
}

func operationErrorText(l locales.Messages, raw string, failure *sessionOperationError) (title, description string) {
	return operationErrorWithCode(l, raw, "", failure)
}

func operationErrorWithCode(l locales.Messages, raw, code string, failure *sessionOperationError) (title, description string) {
	help := sessionAccessHelp(l, raw, failure)
	if help.Title != "" {
		return help.Title, help.Description
	}
	title = l.OperationIncomplete()
	if failure != nil && failure.Error() == raw {
		if fCode := control.ErrorCode(failure); fCode != "" {
			if provider.FailureMessage(fCode) != "" {
				return title, turnFailureText(l, fCode, failure.provider)
			}
			if code == "" {
				code = fCode
			}
		}
	}
	if text := codeErrorText(l, code, ""); text != "" {
		return title, text
	}
	lower := strings.ToLower(raw)
	if containsAny(lower, "deadline exceeded", "client.timeout", "没有进展", "no progress") || failure != nil && errors.Is(failure, context.DeadlineExceeded) {
		return title, l.OperationTimeoutHint()
	}
	if transportError(errors.New(raw)) {
		return title, l.OperationNetworkHint()
	}
	var err error
	if failure != nil && failure.Error() == raw {
		err = failure
	}
	return title, classifyErrorText(l, err, code, raw, "", false)
}

// Keep the failed operation's context: the user can switch sessions while RPC runs.
type sessionOperationError struct {
	cause                                                        error
	target, device, provider, agentName, session, source, method string
}

func (e *sessionOperationError) Error() string { return e.cause.Error() }
func (e *sessionOperationError) Unwrap() error { return e.cause }

type accessHelp struct {
	Title, Description string
	Steps              []string
}

func lockedHost(l locales.Messages, target, device string) string {
	if target == control.LocalTarget {
		return l.LockedHostLocal()
	}
	device = strings.TrimSpace(device)
	if device == "" || device == "Goswarm" {
		return l.LockedHostDefault()
	}
	return l.LockedHostNamed(device)
}

func sessionAccessHelp(l locales.Messages, raw string, failure *sessionOperationError) accessHelp {
	if failure == nil || failure.Error() != raw || failure.method != "send" && failure.method != "steer" || control.ErrorCode(failure) != provider.WriterConflict {
		return accessHelp{}
	}
	host := lockedHost(l, failure.target, failure.device)
	return accessHelp{
		Title:       l.LockedElsewhere(),
		Description: l.LockedElsewhereHint(failure.agentName, host),
		Steps:       []string{l.LockedStep1(failure.agentName, host), l.LockedStep2(), l.LockedStep3()},
	}
}

// Hiding a composer (e.g. under a dialog) must not promote its error to a
// workspace notification.
func (s *State) hasSessionError() bool {
	return s.error != "" && s.failure != nil && s.failure.Error() == s.error
}

func (s *State) errorAtComposer() bool {
	s.read()
	if !s.hasSessionError() || s.dialog.Get() != "" || s.hostAuthorization.Get() != "" {
		return false
	}
	f := s.failure
	return s.conversationVisible() && f.target == s.target && f.provider == str(s.selected, "providerId") && f.session == str(s.selected, "id")
}

func (s *State) errorOverlay(cx *core.Scope, composer bool) core.Node {
	if composer {
		style := core.Style{Position: core.Absolute, Left: core.Pt(18), Right: core.Pt(18), Bottom: core.Pct(100), Margin: core.Edges{Bottom: 8}, AlignItems: core.AlignCenter, ZIndex: 50}
		return core.View{TestID: "error-overlay", PointerEvents: core.PointerEventsBoxNone, Style: style, Children: []core.Node{s.errorCard(cx)}}
	}
	style := topFeedbackStyle()
	return core.Overlay{TestID: "error-overlay", Topmost: true, PointerEvents: core.PointerEventsBoxNone, Style: style, Children: []core.Node{s.errorCard(cx)}}
}

func (s *State) errorCard(cx *core.Scope) core.Node {
	message := core.NewMemo(cx, func() string { s.read(); return s.error })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		l := locales.For(cx)
		raw := message.Get()
		help := sessionAccessHelp(l, raw, s.failure)
		code := ""
		if s.errorCodeFor == raw {
			code = s.errorCode
		}
		title, description := operationErrorWithCode(l, raw, code, s.failure)
		expanded := core.NewSignal(cx, false)
		heading := label(cx, title, 13, false)
		heading.Style.FontWeight = core.FontWeightSemibold
		actions := []core.Node{}
		if f := s.failure; f != nil && f.Error() == raw && f.target == s.target && f.session == str(s.selected, "id") && f.provider == str(s.selected, "providerId") {
			if f.target != control.LocalTarget && !s.connected() {
				actions = append(actions, labelledIconButton(cx, "error-reconnect", l.ErrorReconnect(), lucide.Plug, func() { s.reconnectDevice(f.target) }))
			} else if f.method == "send" || f.method == "steer" {
				actions = append(actions, labelledIconButton(cx, "error-sync", l.ErrorResync(), lucide.RefreshCw, func() {
					if f.target == s.target && f.session == str(s.selected, "id") && f.provider == str(s.selected, "providerId") {
						s.clearError()
						if w := s.stream; w != nil && w.current() {
							w.refreshSnapshot()
						} else {
							s.startSessionWatch()
						}
						s.changed()
					}
				}))
			}
		}
		if help.Title != "" {
			actions = append(actions, button(cx, "session-access-help", l.ErrorViewSteps(), nil, "outline", func() { s.dialog.Set("session-access-help") }))
		}
		if description != raw {
			actions = append(actions, button(cx, "session-error-details", l.ErrorDetails(), nil, "ghost", func() { expanded.Set(!expanded.GetUntracked()) }))
		}
		return core.View{TestID: "error-banner", Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(520), Padding: core.All(14), Gap: 8, CornerRadius: 12, BorderWidth: 1, Shadows: []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 24, Color: core.RGBA(0x000000, .16)}}}, StyleFunc: func() core.Style {
			p := palette(cx)
			return core.Style{Background: p.background, BorderColor: core.RGBA(0xf59e0b, .45), Color: p.foreground}
		}, Children: []core.Node{
			row(glyph(cx, lucide.CircleAlert, 18), core.View{Style: fill, Children: []core.Node{heading}}, labelledIconButton(cx, "dismiss-error", l.DismissNotice(), lucide.X, func() { s.clearError(); s.changed() })),
			label(cx, description, 12, true),
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: actions},
			core.Show{When: expanded.Get, Then: func(cx *core.Scope) core.Node {
				t := label(cx, raw, 11, true)
				t.TestID = "session-error-raw"
				t.Selectable = core.SelectableOn
				return core.Scroll{Style: core.Style{MaxHeight: core.Pt(120)}, Children: []core.Node{t}}
			}},
		}}
	})
}
