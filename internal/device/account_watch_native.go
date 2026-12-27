//go:build !js

package device

import (
	"github.com/coder/websocket"
	"github.com/monkeyWie/goswarm/internal/connectivity"
)

func accountWatchOptions(auth string) *websocket.DialOptions {
	return &websocket.DialOptions{HTTPClient: connectivity.ConnectionWebSocketClient, Subprotocols: []string{"goswarm.p2p.v1", auth}}
}
