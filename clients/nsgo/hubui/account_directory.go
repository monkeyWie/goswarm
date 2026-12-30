package hubui

import (
	"reflect"
	"sort"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
)

// The account directory and the transport snapshot have independent lifetimes.
// An offline account host has a sidebar row before its first successful handshake.
func (s *State) applyAccountDirectory(origin string, directory []Object) {
	s.applyAccountDirectoryAt(origin, directory, s.accountEventSeq)
}

func (s *State) applyAccountDirectoryAt(origin string, directory []Object, startSeq uint64) {
	sort.Slice(directory, func(i, j int) bool { return str(directory[i], "id") < str(directory[j], "id") })
	presenceChanged := s.applyAccountPresence(directory, startSeq)
	if origin == s.accountOrigin && reflect.DeepEqual(s.accountDevices, directory) {
		if presenceChanged {
			s.autoReconnect()
		}
		return
	}
	s.accountOrigin, s.accountDevices = origin, directory
	s.mergeDevices()
	s.reconcileEnvironments()
	s.autoReconnect()
}

func (s *State) applyAccountPresence(directory []Object, startSeq uint64) bool {
	now := time.Now().Unix()
	changed := false
	for _, entry := range directory {
		id := str(entry, "id")
		if id == "" {
			continue
		}
		prev := s.devicePresence[id]
		if prev != nil && presenceSeq(prev) > startSeq {
			// A newer real-time online/offline push arrived while this snapshot
			// was in flight; never overwrite it with stale snapshot data.
			continue
		}
		prevOnline, prevKnown := prev["online"].(bool)
		online, ok := entry["online"].(bool)
		if !ok {
			if prev != nil && flag(prev, "push") {
				delete(s.devicePresence, id)
				changed = true
			}
			continue
		}
		if s.devicePresence == nil {
			s.devicePresence = map[string]Object{}
		}
		s.devicePresence[id] = Object{
			"id":        id,
			"host":      str(entry, "host"),
			"online":    online,
			"checkedAt": now,
			"push":      true,
			"seq":       startSeq,
		}
		if !prevKnown || prevOnline != online {
			changed = true
			if online && prevKnown && !prevOnline {
				delete(s.retrying, id)
			}
		}
		if !online && s.deviceOffline(id) {
			h := s.connection(id)
			if h.reconnecting && h.attempt != nil && h.attempt.active {
				s.cancelDeviceAttempt(id)
				h.waitingOnline = true
			}
		}
	}
	return changed
}

func (s *State) retiredDevice(id string) Object {
	for _, d := range s.retiredDevices {
		if str(d, "id") == id {
			return d
		}
	}
	return nil
}

func (s *State) mergeDevices() {
	saved := make(map[string]Object, len(s.savedDevices))
	for _, d := range s.savedDevices {
		saved[str(d, "id")] = d
	}
	// Re-registration can retain the host key. Only a verified route for
	// that key may supersede a disconnected pairing from the same service.
	type peer struct{ service, public string }
	confirmed := make(map[peer]bool)
	members := make(map[string]bool, len(s.accountDevices))
	var accountRows []Object
	for _, entry := range s.accountDevices {
		id := str(entry, "id")
		members[id] = true
		if hostingBlocked(entry) {
			continue
		}
		d := copyObject(saved[id])
		key := peer{str(entry, "service"), str(entry, "public")}
		if key.service != "" && key.public != "" && key.service == str(d, "service") &&
			key.public == str(d, "public") && flag(d, "hasConnected") {
			confirmed[key] = true
		}
		for k, v := range entry {
			d[k] = v
		}
		d["accountMember"] = true
		accountRows = append(accountRows, d)
	}
	var rows, retired []Object
	for _, d := range s.savedDevices {
		id, origin := str(d, "id"), str(d, "service")
		if members[id] {
			continue
		}
		if id != "" && id != control.LocalTarget && !flag(d, "local") && !flag(d, "connected") &&
			confirmed[peer{origin, str(d, "public")}] {
			retired = append(retired, d)
			continue
		}
		if flag(d, "accountLinked") {
			_, signedOut := s.cx.Storage().GetItem("account-signed-out:" + origin)
			if signedOut || origin != "" && origin == s.accountOrigin {
				continue
			}
		}
		rows = append(rows, d)
	}
	before := s.devices
	s.devices = append(rows, accountRows...)
	s.retiredDevices = retired
	visible := make(map[string]bool, len(s.devices))
	for _, d := range s.devices {
		visible[str(d, "id")] = true
		if swarmDisabled(d) {
			s.cx.Storage().RemoveItem(profileCacheKey(str(d, "id")))
		}
	}
	for _, d := range before {
		if id := str(d, "id"); !visible[id] {
			delete(s.devicePresence, id)
			s.forgetRoutes(id, "", "")
			s.forgetUsage(id, "")
			s.cx.Storage().RemoveItem(profileCacheKey(id))
			s.cancelDeviceAttempt(id)
			if s.target == id {
				s.selectDevice("")
			}
		}
	}
}
