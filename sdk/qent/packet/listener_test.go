//go:build !js

package packet

import (
	"context"
	"crypto/ed25519"
	"runtime"
	"testing"
)

func TestListenerImmediateRestart(t *testing.T) {
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	address := "127.0.0.1:0"
	for i := range 32 {
		l, err := Listen(t.Context(), address, key, func(_ context.Context, l *Link) { l.Close() })
		if err != nil {
			t.Fatalf("restart %d: %v", i, err)
		}
		address = l.Addr().String()
		l.Close()
	}
}
