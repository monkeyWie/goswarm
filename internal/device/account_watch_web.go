//go:build js

package device

import (
	"github.com/coder/websocket"
)

func accountWatchOptions(auth string) *websocket.DialOptions {
	return &websocket.DialOptions{Subprotocols: []string{"goswarm.p2p.v1", auth}}
}
