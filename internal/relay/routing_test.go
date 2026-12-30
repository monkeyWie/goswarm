package relay

import (
	"slices"
	"testing"

	"github.com/monkeyWie/qent/packet"
)

func TestHostNetworkAffinityAndStableAssignment(t *testing.T) {
	s := New("")
	host := ID()
	for i, addr := range []string{"10.1.1.1:80", "10.1.2.1:80", "10.1.3.1:80", "10.1.4.1:80"} {
		s.ExternalRelays = append(s.ExternalRelays, RelayNode{Endpoint: packet.Endpoint{Pin: string(rune('a' + i)), Address: addr}})
	}
	pin := s.preferredRelay(host, "10.1.4.200:4242")
	if pin != "d" || s.preferredRelay(host, "192.0.2.4:5500") != "" {
		t.Fatal("wrong local prefix match")
	}
	s.rooms[host] = &relayRoom{preferred: pin}
	a := s.Enroll(ID(), host, host, "host", "", nil)
	slices.Reverse(s.ExternalRelays)
	b := s.Enroll(ID(), host, ID(), "client", "", nil)
	if len(a) != 3 || len(b) != 3 || a[0].Pin != "d" {
		t.Fatal("unexpected candidates")
	}
	for i, n := range a {
		if b[i].Pin != n.Pin {
			t.Fatal("different rendezvous order")
		}
	}
}

func TestBrowserUsesAssignedWSSAlternate(t *testing.T) {
	native := &Enrollment{Host: "h", Device: "d", Role: "client", Endpoint: packet.Endpoint{Pin: "a", Address: "127.0.0.1:26332"}}
	web := &Enrollment{Host: "h", Device: "d", Role: "client", Endpoint: packet.Endpoint{Pin: "b", WSS: "wss://example.test/p2p/v1/node"}}
	wrong := *web
	wrong.Pin, wrong.Role = "c", "host"
	plan := Routes{Node: native, Alternates: []*Enrollment{&wrong, web}}
	if !slices.Equal(plan.ClientNodes("h", "d", true), []*Enrollment{web}) || !slices.Equal(plan.ClientNodes("h", "d", false), []*Enrollment{native, web}) {
		t.Fatal("assigned relay candidates do not match supported transports")
	}
	if len(plan.ClientNodes("h", "other", true)) != 0 || len(plan.ClientNodes("other", "d", false)) != 0 {
		t.Fatal("wrong host or device accepted")
	}
}
