package browserclient

import (
	qroute "github.com/monkeyWie/qent/route"
	"testing"
)

func TestBrowserP2PAndRelayWithExistingHost(t *testing.T) { browserInterop(t) }
func TestBrowserDirectWithoutRelay(t *testing.T)          { browserDirectInterop(t) }

func TestBrowserConnectDoesNotWaitForRelayOrAgentDiscovery(t *testing.T) { browserConnectLatency(t) }

func TestLocalWebRTCRequiresPrivateHostPair(t *testing.T) {
	for _, tc := range []struct {
		local, remote  string
		hostPair, want bool
	}{
		{"192.168.1.10:1234", "192.168.1.20:4567", true, true},
		{"192.168.1.10:1234", "192.168.1.20:4567", false, false},
		{"[fd11::1]:1234", "[fd11::2]:4567", true, true},
		{"192.168.1.10:1234", "10.2.0.3:4567", true, false},
		{"203.0.113.1:1234", "203.0.113.2:4567", true, false},
		{"hidden.local:1234", "10.2.0.3:4567", true, false},
	} {
		if got := localWebRTC(qroute.Mapping{HostPair: tc.hostPair, LocalAddress: tc.local, PeerAddress: tc.remote}); got != tc.want {
			t.Errorf("%+v: got %t", tc, got)
		}
	}
}
