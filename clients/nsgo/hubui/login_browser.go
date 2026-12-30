package hubui

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
)

const loginCallbackPath = "/api/account/device-login/return"

func loginRandom() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func loginChallenge(verifier string) string {
	digest := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func loginResult(callback, redirect, state string, website bool) (string, error) {
	base, query, ok := strings.Cut(callback, "?")
	if !ok || redirect == "" || base != redirect || strings.Contains(callback, "#") {
		return "", core.AuthFailed
	}
	values, err := url.ParseQuery(query)
	if err != nil || len(values["state"]) != 1 || values.Get("state") != state {
		return "", core.AuthFailed
	}
	if values.Has("error") {
		if values.Get("error") == "access_denied" {
			return "", core.AuthCancelled
		}
		return "", core.AuthFailed
	}
	if website && !values.Has("code") {
		// The popup carries only state. The same-origin website cookie is checked by the service.
		return "", nil
	}
	code, err := base64.RawURLEncoding.DecodeString(values.Get("code"))
	if err != nil || len(code) != 32 || len(values["code"]) != 1 {
		return "", core.AuthFailed
	}
	return values.Get("code"), nil
}

// Prepare the callback (and, on Web, reserve a popup) before the API call.
// Preparation, opening and cancellation run on the UI thread.
type loginBrowser struct {
	redirect string
	open     func(string, func(string, error))
	close    func()
}

var prepareLoginBrowser = platformLoginBrowser

func schemeLoginBrowser(cx *core.Scope, _ string) *loginBrowser {
	const scheme = "ai.goswarm.app"
	b := &loginBrowser{redirect: scheme + ":" + loginCallbackPath, close: func() {}}
	b.open = func(raw string, done func(string, error)) {
		b.close = cx.AuthSession(func(redirect string) string {
			if redirect != b.redirect {
				return ""
			}
			return raw
		}, core.AuthSessionOptions{Scheme: scheme, Path: loginCallbackPath}, done)
	}
	return b
}

// Only allow the requested provider's authorization endpoint and the
// configured account service's callback. Never include a rejected URL in errors.
func validLoginURL(raw, provider, origin string) bool {
	var endpoint string
	switch provider {
	case "google":
		endpoint = "https://accounts.google.com/o/oauth2/v2/auth"
	case "github":
		endpoint = "https://github.com/login/oauth/authorize"
	default:
		return false
	}
	if len(raw) > 16384 || !strings.HasPrefix(raw, endpoint+"?") || strings.Contains(raw, "#") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	return err == nil && len(q["state"]) == 1 && q.Get("state") != "" && len(q["redirect_uri"]) == 1 &&
		q.Get("redirect_uri") == strings.TrimRight(origin, "/")+"/api/auth/callback/"+provider
}

// Keep the same action pending from the user's press through the authenticated
// exchange. Only the system sign-in session sees the browser callback.
func (s *State) socialSignIn(cx *core.Scope, provider string, failure *core.Signal[string], close func()) func() {
	var cancel func()
	mounted := true
	cx.Cleanup(func() {
		mounted = false
		if cancel != nil {
			cancel()
		}
	})
	return func() {
		if cancel != nil {
			cancel()
			return
		}
		if s.loginPending() {
			return
		}
		prefix, origin := s.accountEndpoint()
		generation, name := s.accountGeneration, s.clientName
		state, verifier := loginRandom(), loginRandom()
		failure.Set("")
		browser := prepareLoginBrowser(cx, state)
		if browser == nil {
			failure.Set(s.messages().BrowserLoginFailed())
			return
		}
		type result struct {
			code string
			err  error
		}
		done := make(chan result, 1)
		pending, stop := context.WithCancel(s.ctx)
		var ended bool
		var timeout func() bool
		release := func() {
			if ended {
				return
			}
			ended = true
			cancel = nil
			timeout()
			browser.close()
		}
		finish := func(callback string, err error) {
			if ended {
				return
			}
			if pending.Err() != nil || !mounted || generation != s.accountGeneration {
				err = core.AuthCancelled
			}
			var code string
			if err == nil {
				code, err = loginResult(callback, browser.redirect, state, isWeb())
			}
			release()
			done <- result{code, err}
		}
		cancel = func() { stop(); release() }
		timeout = cx.AfterFunc(10*time.Minute, func() { finish("", core.AuthTimeout) })
		s.runActionResult(s.ctx, "account-social-"+provider, false, func(ctx context.Context) (any, error) {
			start, err := s.api.Call(pending, prefix+"authorize", Object{
				"name": name, "service": origin, "provider": provider, "state": state,
				"redirectURI": browser.redirect, "challenge": loginChallenge(verifier), "challengeMethod": "S256",
			}, "", nil)
			if pending.Err() != nil {
				return nil, core.AuthCancelled
			}
			if err != nil {
				return nil, err
			}
			raw := str(object(start), "url")
			if !validLoginURL(raw, provider, origin) {
				return nil, core.AuthFailed
			}
			s.cx.Post(func() {
				if ended || pending.Err() != nil || !mounted || generation != s.accountGeneration {
					finish("", core.AuthCancelled)
					return
				}
				browser.open(raw, finish)
			})
			select {
			case <-pending.Done():
				return nil, core.AuthCancelled
			case response := <-done:
				if response.err != nil {
					return nil, response.err
				}
				return s.api.Call(ctx, prefix+"exchange", Object{"name": name, "service": origin, "provider": provider, "code": response.code, "verifier": verifier}, "", nil)
			}
		}, func(v any, err error) {
			stop()
			release()
			if generation != s.accountGeneration {
				return
			}
			if err == nil && flag(object(v), "ok") {
				s.didSignIn(origin, "")
				if mounted {
					close()
				}
				return
			}
			if !mounted || errors.Is(err, core.AuthCancelled) {
				return
			}
			l := s.messages()
			switch {
			case errors.Is(err, core.AuthTimeout):
				failure.Set(l.ErrTimeout())
			case errors.Is(err, core.AuthUnavailable):
				failure.Set(l.BrowserLoginFailed())
			case err == nil || errors.Is(err, core.AuthFailed):
				failure.Set(l.LoginErrFailed())
			default:
				failure.Set(accountErrorText(l, "exchange", err))
			}
		})
	}
}

// Only the selected provider replaces its brand mark with a spinner.
func (s *State) socialButtons(cx *core.Scope, failure *core.Signal[string], close func()) []core.Node {
	l := locales.For(cx)
	var items []core.Node
	for _, provider := range []string{"google", "github"} {
		if !socialEnabled(provider) {
			continue
		}
		title := l.WelcomeProvider(choose(provider == "google", "Google", "GitHub"))
		id := "account-social-" + provider
		busy := core.NewMemo(cx, func() bool { return s.actionPending(id) })
		b := welcomeButton(button(cx, id, title, func() *core.SVG { return brandLogos[provider] }, "outline", s.socialSignIn(cx, provider, failure, close)).(core.View))
		b.Busy = busy.Get
		b.Disabled = func() bool { return s.loginPending() && (!busy.Get() || !canCancelBrowserLogin) }
		icon := b.Children[0].(core.Icon)
		icon.StyleFunc = func() core.Style {
			return core.Style{Color: core.RGB(choose(cx.Dark(), uint32(0xffffff), uint32(0x1f2328)))}
		}
		b.Children[0] = core.Dynamic(func(cx *core.Scope) core.Node {
			if busy.Get() {
				return actionSpinner(cx, id+"-loading", title, false, 20)
			}
			return icon
		})
		items = append(items, b)
	}
	return items
}

func welcomeButton(b core.View) core.View {
	b.Style.MinHeight, b.Style.CornerRadius = core.Pt(52), 13
	items := b.Children
	if content, ok := items[0].(core.View); ok {
		items = content.Children
	}
	for i, item := range items {
		switch v := item.(type) {
		case core.Text:
			v.Style.FontSize, v.Style.LineHeight, v.Style.FontWeight = 16, 22, core.FontWeightMedium
			items[i] = v
		case core.Icon:
			v.Style.Width, v.Style.Height = core.Pt(20), core.Pt(20)
			items[i] = v
		}
	}
	return b
}
