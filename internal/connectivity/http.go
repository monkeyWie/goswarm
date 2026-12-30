package connectivity

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"runtime"
	"time"

	qroute "github.com/monkeyWie/qent/route"
)

// ServiceRequestTimeout bounds an ordinary service API call, including
// connection setup and reading the response. Callers may cancel sooner.
const ServiceRequestTimeout = 60 * time.Second

// ServiceHTTPClient shares connections across account, registration and
// directory API requests. Only recoverable lookup pools rotate independently.
var ServiceHTTPClient = NewServiceHTTPClient()

// NewServiceHTTPClient creates an independent pool with the service transport policy.
func NewServiceHTTPClient() *http.Client {
	return newConnectionHTTPClient(false)
}

// RFC 6455 upgrades require HTTP/1.1. Keep their pool separate from ordinary
// HTTP/2 requests, including when a custom TLS dialer completes ALPN itself.
var ConnectionWebSocketClient = newConnectionHTTPClient(true)

func newConnectionHTTPClient(websocket bool) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	timeout := ServiceRequestTimeout
	if websocket {
		timeout = qroute.StageTimeout
		transport.Protocols = new(http.Protocols)
		transport.Protocols.SetHTTP1(true)
		transport.ForceAttemptHTTP2 = false
		// Clone can inherit h2 ALPN from an initialized DefaultTransport.
		// A custom TLS dialer bypasses net/http's per-request ALPN filtering.
		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = &tls.Config{}
		}
		transport.TLSClientConfig.NextProtos = []string{"http/1.1"}
	}
	if runtime.GOOS == "js" {
		// WebAssembly must use the browser Fetch transport, not a TCP dialer.
		transport.DialContext = nil
	} else {
		transport.DialContext = (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext
		transport.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			// net/http may detach a pooled dial from the request's deadline.
			setup, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return dialTLSWithFallback(setup, network, address, transport.TLSClientConfig)
		}
	}
	transport.TLSHandshakeTimeout = timeout
	return &http.Client{Timeout: timeout, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
