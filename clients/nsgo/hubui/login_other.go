//go:build !android && !darwin && !js

package hubui

import (
	"net"
	"net/http"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const canCancelBrowserLogin = true

// Reserve the ephemeral callback port before requesting the provider URL.
// A portable desktop build does not need a registered scheme handler.
func platformLoginBrowser(cx *core.Scope, state string) *loginBrowser {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil
	}
	host := ln.Addr().String()
	server := &http.Server{ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8192}
	b := &loginBrowser{redirect: "http://" + host + loginCallbackPath}
	b.close = func() { _ = server.Close(); _ = ln.Close() }
	b.open = func(raw string, done func(string, error)) {
		server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.Host != host || r.URL.EscapedPath() != loginCallbackPath || r.URL.Query().Get("state") != state {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><title>Goswarm</title><script>history.replaceState(null,"",location.pathname);window.close()</script>`))
			_ = http.NewResponseController(w).Flush()
			callback := b.redirect + "?" + r.URL.RawQuery
			cx.Post(func() { done(callback, nil) })
		})
		go func() {
			if err := server.Serve(ln); err != http.ErrServerClosed {
				cx.Post(func() { done("", core.AuthUnavailable) })
			}
		}()
		cx.OpenURL(raw, func(ok bool) {
			if !ok {
				done("", core.AuthUnavailable)
			}
		})
	}
	return b
}
