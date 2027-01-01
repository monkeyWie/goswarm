package hubui

import (
	"context"
	"regexp"
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const codeLength = 6

// Set by scripts/build.sh. An unconfigured build has no third-party buttons.
var socialLoginProviders string

func socialEnabled(provider string) bool {
	for _, enabled := range strings.Split(socialLoginProviders, ",") {
		if enabled == provider {
			return true
		}
	}
	return false
}

var loginEmailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func completeCode(value string) bool {
	return len(value) == codeLength && strings.Trim(value, "0123456789") == ""
}

func formField(cx *core.Scope, title string, input core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{label(cx, title, 13, false), input}}
}

func codeCells(id, title string, value func() string, change func(string), disabled func() bool, ref *base.OtpInputRef, complete func(string)) core.Node {
	input := ui.OtpInput{TestID: id, Label: title, Length: codeLength, Size: 48,
		Value: value, OnChange: change, OnComplete: complete, Ref: ref, Disabled: disabled,
		Style: core.Style{AlignSelf: core.AlignStretch}}
	return core.Func(func(cx *core.Scope) core.Node {
		useEditorTheme(cx)
		// Keep the themed cells and native editor, but share the form width evenly.
		field := input.Render(cx).(base.OtpInput)
		field.GroupStyle.Width = core.Pct(100)
		field.GroupStyle.Gap = 8
		field.CellStyle.Width = core.Pt(0)
		field.CellStyle.FlexGrow = 1
		field.CellStyle.FontSize = 18
		return field
	})
}

func (s *State) loginPending() bool {
	return s.actionPending("account-start") || s.actionPending("account-verify") || s.socialLoginPending()
}

func (s *State) socialLoginPending() bool {
	return s.actionPending("account-social-github") || s.actionPending("account-social-google")
}

func loginFailure(cx *core.Scope, failure *core.Signal[string]) core.Node {
	return core.Show{When: func() bool { return failure.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		detail := dynamicText(cx, failure.Get, 13, false)
		detail.Style.WhiteSpace = core.WhiteSpaceNormal
		detail.Style.LineHeight = 19
		detail.Style.MinWidth = core.Pt(0)
		detail.StyleFunc = func() core.Style { return core.Style{Color: ui.ColorsOf(cx).Now().Danger} }
		detail.Role = core.RoleStatus
		return detail
	}}
}

func (s *State) signInForm(cx *core.Scope, close func(), challenge *core.Signal[int]) core.Node {
	prefix, service := s.accountEndpoint()
	generation := s.accountGeneration
	msg := locales.For(cx)
	email, code := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	failure := core.NewSignal(cx, "")
	errorMessage := loginFailure(cx, failure)
	ref := new(base.OtpInputRef)
	open := true
	cx.Cleanup(func() { open = false })
	// Keep authentication failures on this form. Global errors also create
	// a workspace notification, which would repeat the message over the sheet.
	call := func(key, method string, params Object, done func(any)) {
		failure.Set("")
		s.runActionResult(s.ctx, key, false, func(ctx context.Context) (any, error) {
			return s.api.Call(ctx, prefix+method, params, "", nil)
		}, func(v any, err error) {
			if generation != s.accountGeneration {
				return
			}
			if err != nil {
				if open {
					failure.Set(accountErrorText(s.messages(), method, err))
				}
				return
			}
			done(v)
			s.poll()
		})
	}
	change := func(field *core.Signal[string]) func(string) {
		return func(value string) {
			failure.Set("")
			field.Set(value)
		}
	}
	pending := s.loginPending
	address := func() string { return strings.TrimSpace(email.Get()) }
	canSend := func() bool {
		return !pending() && len(address()) <= 254 && loginEmailPattern.MatchString(address()) && strings.TrimSpace(service) != ""
	}
	showCode := func() {
		if open {
			failure.Set("")
			challenge.Set(challenge.GetUntracked() + 1)
			cx.Post(func() {
				if open {
					ref.Focus()
				}
			})
		}
	}
	send := func() {
		if !canSend() {
			return
		}
		params := Object{"service": service, "name": s.clientName, "email": address()}
		call("account-start", "send", params, func(any) {
			if open {
				code.Set("")
				showCode()
			}
		})
	}
	finish := func(any) {
		s.didSignIn(service, address())
		close()
	}
	verify := func(value string) {
		if !canSend() || !completeCode(value) {
			return
		}
		call("account-verify", "verify", Object{"service": service, "name": s.clientName, "email": address(), "otp": value}, finish)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if challenge.Get() != 0 {
			edit := button(cx, "account-edit-email", msg.EditLoginEmail(), nil, "ghost", func() {
				code.Set("")
				failure.Set("")
				challenge.Set(0)
			}).(core.View)
			edit.Style.MinHeight = core.Pt(46)
			edit.Style.Margin.Right = -10
			edit.Disabled = pending
			recipient := singleLine(cx, address, 14, true)
			recipient.Style.FlexGrow = 1
			actions := core.Dynamic(func(cx *core.Scope) core.Node {
				if s.actionPending("account-verify") {
					return core.View{Role: core.RoleStatus, TestID: "account-verifying", Label: msg.VerifyingCode(), Style: core.Style{Height: core.Pt(46), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter}, Children: []core.Node{
						actionSpinner(cx, "account-verify-loading", msg.VerifyingCode(), false, 18),
					}}
				}
				resend := s.actionButton(cx, "account-start", msg.ResendLoginCode(), lucide.Send, "ghost", send).(core.View)
				resend.Style.MinHeight = core.Pt(46)
				resend.Disabled = func() bool { return !canSend() }
				resend.Style.FlexGrow = 1
				if !completeCode(code.Get()) || failure.Get() == "" {
					return resend
				}
				retry := s.actionButton(cx, "account-verify", msg.PreviewRetry(), lucide.RotateCw, "outline", func() { verify(code.Get()) }).(core.View)
				retry.Style.MinHeight = core.Pt(46)
				retry.Disabled = func() bool { return !canSend() }
				retry.Style.FlexGrow = 1
				return row(resend, retry)
			})
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				row(recipient, edit),
				codeCells("account-otp", msg.LoginEmailCode(), code.Get, change(code), pending, ref, verify),
				errorMessage, actions,
			}}
		}
		bindLoginInput(cx, email.GetUntracked)
		emailLabel := label(cx, msg.LoginEmail(), 13, true)
		emailLabel.Style.FlexGrow = 1
		existing := button(cx, "account-have-code", msg.HaveLoginCode(), nil, "ghost", showCode).(core.View)
		existing.Style.MinHeight = core.Pt(44)
		existing.Style.Margin.Right = -10
		existing.Disabled = func() bool { return !canSend() }
		start := s.actionButton(cx, "account-start", msg.SendLoginCode(), nil, "primary", send).(core.View)
		start.Disabled = func() bool { return !canSend() }
		children := []core.Node{
			core.View{Children: []core.Node{
				row(emailLabel, existing),
				loginEmailField(cx, email.Get, change(email), msg.LoginEmail(), pending, send),
			}},
			errorMessage,
			welcomeButton(start),
		}
		if providers := s.socialButtons(cx, failure, close); len(providers) > 0 {
			// Keep the address suggestions and send button above the phone keyboard.
			children = append(children, core.View{Children: providers, StyleFunc: func() core.Style {
				if ui.Touch(cx) && loginKeyboardHeight(cx) > 0 && !s.socialLoginPending() {
					return core.Style{Display: core.DisplayNone}
				}
				return core.Style{Gap: 12}
			}})
		}
		return core.View{Style: core.Style{Gap: 12}, Children: children}
	})
}
