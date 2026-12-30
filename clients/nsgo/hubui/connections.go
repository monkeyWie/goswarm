package hubui

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Transport readiness is independent of provider read failures. A read
// error alone cannot declare a healthy socket disconnected.
type connectionHealth struct {
	attempt        *connectAttempt
	issues         map[string]string
	retryFailures  int
	refreshAccount bool
	reconnecting   bool
	waitingOnline  bool
	established    bool
	startupResumed bool
	lastTransport  string
	wasConnected   bool
	lastCheck      time.Time
}

func (s *State) connection(id string) *connectionHealth {
	if s.connections == nil {
		s.connections = map[string]*connectionHealth{}
	}
	if s.connections[id] == nil {
		s.connections[id] = &connectionHealth{issues: map[string]string{}}
	}
	return s.connections[id]
}
func hostOfflineError(err error) bool {
	if err == nil {
		return false
	}
	raw := strings.ToLower(err.Error())
	for _, text := range []string{"被控设备离线", "host device is offline", "host_offline", "host offline", "device offline"} {
		if strings.Contains(raw, text) {
			return true
		}
	}
	return false
}

func transportError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	raw := strings.ToLower(err.Error())
	for _, text := range []string{"deadline exceeded", "timeout", "timed out", "device offline", "disconnected", "connection lost", "connection reset", "connection refused", "network is unreachable", "network is down", "broken pipe", "websocket", "设备离线", "relay 已断开", "连接已断开", "没有进展", "no progress", "stalled"} {
		if strings.Contains(raw, text) {
			return true
		}
	}
	return false
}
func (s *State) setConnectionIssue(id, source string, err error) {
	h := s.connection(id)
	if err == nil {
		delete(h.issues, source)
	} else if !errors.Is(err, context.Canceled) {
		h.issues[source] = err.Error()
		if (source == "watch" || source == "transcript") && transportError(err) {
			s.checkDeviceConnection(id)
		}
	}
}

// Hints wake the existing route monitor. Only its verified result can change
// the connection indicator or trigger automatic reconnect.
func (s *State) checkDeviceConnection(id string) {
	if id == "" || id == control.LocalTarget || s.ctx.Err() != nil {
		return
	}
	h := s.connection(id)
	if h.reconnecting || time.Since(h.lastCheck) < 5*time.Second {
		return
	}
	h.lastCheck = time.Now()
	if !s.connectionReady(id) {
		s.autoReconnect()
		return
	}
	go func() {
		_, _ = s.api.Call(s.ctx, "client.checkConnection", nil, id, nil)
	}()
}

func (s *State) checkConnectedDevices() {
	for _, d := range s.devices {
		if flag(d, "connected") {
			s.checkDeviceConnection(str(d, "id"))
		}
	}
}

// Every connection indicator and command gate uses this same predicate. A stale
// presence snapshot cannot enable commands while a replacement is being verified.
func (s *State) connectionReady(id string) bool {
	h := s.connection(id)
	if h.reconnecting || h.attempt != nil && !h.attempt.complete {
		return false
	}
	if id == "" && !s.api.CanHost() {
		return h.issues["presence"] == ""
	}
	if id == "" && s.api.CanHost() {
		network := object(s.host["network"])
		return str(network, "state") == "" || str(network, "state") == "connected"
	}
	for _, d := range s.devices {
		if str(d, "id") == id {
			return flag(d, "connected")
		}
	}
	return false
}
func (s *State) connectionProblem(id string) bool { return !s.connectionReady(id) }
func (s *State) transcriptConnecting() bool {
	h := s.connection(s.target)
	if !h.reconnecting {
		return false
	}
	// A manual reconnect immediately gives loading feedback. Automatic reconnect
	// shows loading only on the initial attempt, not during background retries
	// after a failure, so an offline screen doesn't flicker.
	if h.attempt != nil && !flag(h.attempt.params, "automatic") {
		return true
	}
	return h.retryFailures == 0
}
func (s *State) connectionRecovering(id string) bool {
	if id == "" && s.api.CanHost() {
		state := str(object(s.host["network"]), "state")
		return state == "connecting" || state == "error"
	}
	h := s.connection(id)
	if s.deviceOffline(id) {
		return false
	}
	if h.reconnecting && h.attempt != nil && h.attempt.active {
		return true
	}
	for _, d := range s.devices {
		if str(d, "id") == id {
			return (h.established || h.startupResumed) && !flag(d, "connected") && flag(d, "autoReconnect")
		}
	}
	return false
}
func (s *State) connectionTitle(id string) string {
	l := s.messages()
	if s.connectionReady(id) {
		return l.ConnStatusConnected()
	}
	if s.deviceOffline(id) {
		return l.ConnStatusOffline()
	}
	if s.connectionRecovering(id) {
		return l.ConnStatusConnecting()
	}
	return l.ConnStatusDisconnected()
}
func (s *State) connectionIndicator(cx *core.Scope, target func() string, namespace ...string) core.Node {
	prefix := ""
	if len(namespace) > 0 {
		prefix = namespace[0]
	}
	status := core.NewMemo(cx, func() [2]string { s.read(); id := target(); return [2]string{id, s.connectionTitle(id)} })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		value := status.Get()
		id := value[0]
		icon := lucide.Wifi
		if s.connectionProblem(id) && !s.connectionRecovering(id) {
			icon = lucide.WifiOff
		}
		node := button(cx, prefix+"connection-status-"+id, "", icon, "ghost", func() {
			s.showConnectionDetails(cx, id)
		}).(core.View)
		if s.connectionRecovering(id) {
			node.Children = []core.Node{reconnectingGlyph(cx)}
		}
		node.Label = value[1]
		node.Style.Padding = core.All(8)
		if prefix == "sidebar-" {
			size := core.Pt(choose(ui.Touch(cx), core.Points(44), 40))
			node.Style.Width, node.Style.Height, node.Style.MinHeight = size, size, size
			node.Style.Padding = core.All(0)
		} else if prefix == "" && (isMobile(cx) || s.narrowLayout()) {
			node.Style.Width, node.Style.Height, node.Style.MinHeight = core.Pt(44), core.Pt(44), core.Pt(44)
		}
		baseStyle := node.StyleFunc
		node.StyleFunc = func() core.Style {
			st := baseStyle()
			if s.deviceOffline(id) {
				st.Color = palette(cx).mutedText
			}
			return st
		}
		return node
	})
}

func (s *State) showConnectionDetails(cx *core.Scope, id string) {
	cx.DismissKeyboard()
	s.connectionDetailTarget = id
	s.openDeviceAction("connection-status")
}

// Connection waves travel outwards; the icon never rotates like Refresh.
var connectionWaves = []*core.SVG{
	core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M8.5 16.429a5 5 0 0 1 7 0"/></svg>`)),
	core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 12.859a10 10 0 0 1 14 0"/></svg>`)),
	core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M2 8.82a15 15 0 0 1 20 0"/></svg>`)),
}

func reconnectingGlyph(cx *core.Scope) core.Node {
	frame := buttonIconStyle()
	layer := frame
	layer.Position = core.Absolute
	layers := []core.Node{core.Icon{SVG: lucide.WifiZero(), Style: layer}}
	for i, svg := range connectionWaves {
		opacity := core.NewAnimatedValue(cx, 1)
		if !ui.ReduceMotion(cx) {
			cx.StartAnimation(core.ValueKeyframes(opacity, core.KeyframeTiming{Duration: 1400 * time.Millisecond, Delay: time.Duration(i) * 180 * time.Millisecond, Iterations: core.Forever}, core.StopAt(0, .25), core.StopAt(.3, 1), core.StopAt(.65, .25), core.StopAt(1, .25)), nil)
		}
		layers = append(layers, core.Icon{SVG: svg, Style: layer, StyleFunc: func() core.Style {
			return core.Style{Color: palette(cx).foreground, Animated: &core.AnimatedStyle{Opacity: opacity}}
		}})
	}
	return core.View{TestID: "connection-retrying", Style: frame, Children: layers}
}
func (s *State) connectionDetails(id string) string {
	h := s.connection(id)
	// Multiple automatic reads may fail with the same transport error.
	// Display that error once in the details panel.
	unique := map[string]bool{}
	if id == "" && s.api.CanHost() {
		network := object(s.host["network"])
		if str(network, "state") != "connected" && str(network, "detail") != "" {
			unique[str(network, "detail")] = true
		}
	}
	for _, value := range h.issues {
		unique[value] = true
	}
	if id != "" {
		if value := s.connection("").issues["presence"]; value != "" {
			unique[value] = true
		}
	}
	lines := []string{}
	for value := range unique {
		lines = append(lines, value)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n\n")
}

// Resume transfers once on each connection or path change.
func (s *State) observeTransports() {
	for _, d := range s.devices {
		id := str(d, "id")
		h := s.connection(id)
		connected, path := flag(d, "connected"), str(d, "path")
		if connected == h.wasConnected && path == h.lastTransport {
			continue
		}
		h.wasConnected, h.lastTransport = connected, path
		if connected {
			s.resumeTransfers(id, "")
		}
	}
}

// A verified handshake starts a fresh state epoch. Late local-state/catalogue
// results from the previous transport must not overwrite the successful result.
func (s *State) acceptConnection(id string, devices []Object) {
	s.presenceGeneration++
	s.presencePolling = false
	s.cancelTargetCatalogue(id)
	catalogue := s.catalogue(id)
	catalogue.loaded, catalogue.writeAccess = false, nil
	// Concurrent handshakes can deliver their full snapshots out of order.
	// Only this peer is authoritative until the next presence poll.
	if s.deviceListReady {
		for _, d := range devices {
			if str(d, "id") != id {
				continue
			}
			found := false
			for i, previous := range s.savedDevices {
				if str(previous, "id") == id {
					s.savedDevices[i] = d
					found = true
					break
				}
			}
			if !found {
				s.savedDevices = append(s.savedDevices, d)
			}
			break
		}
	} else {
		s.savedDevices = devices
	}
	s.mergeDevices()
	s.observeTransports()
	h := s.connection(id)
	h.established = true
	h.retryFailures = 0
	h.refreshAccount = false
	delete(s.retrying, id)
	h.waitingOnline = false
	h.issues = map[string]string{}
	delete(s.connection("").issues, "presence")
	if id == s.target && s.stream != nil && s.stream.target == id {
		s.stopSessionWatch()
	}
	s.resumeTransfers(id, "")
	s.reconcileEnvironments()
}

func (s *State) reconnectDevice(id string) { s.reconnect(id, false) }

func (s *State) reconnect(id string, automatic bool) {
	pair := !automatic && s.connection(id).attempt != nil && s.connection(id).attempt.savedPairing
	s.connectDevice(id, automatic, pair)
}

// Stop the task and its UI state together. Late progress/completion callbacks
// are fenced by the attempt identity and cannot finish a replacement attempt.
func (s *State) cancelDeviceAttempt(id string) {
	h := s.connection(id)
	if a := h.attempt; a != nil && a.active {
		a.stop()
	}
	h.reconnecting = false
}

func (s *State) connectDevice(id string, automatic, pair bool) {
	if entry := s.accountComputer(id); hostingBlocked(entry) {
		if !automatic {
			s.showNotice(choose(flag(entry, "disabled"), s.messages().HostingOff(), s.messages().HostingLimited()))
		}
		return
	}
	h := s.connection(id)
	if s.ctx.Err() != nil {
		return
	}
	if h.attempt != nil && h.attempt.active {
		if automatic {
			return
		}
		s.cancelDeviceAttempt(id)
	}
	// A stale reconnecting flag must never swallow an explicit user retry.
	h.reconnecting = true
	h.waitingOnline = false
	if !automatic {
		h.established = false
		h.startupResumed = false
	}
	ctx, cancel := context.WithCancel(s.ctx)
	params := Object{}
	var cachedAccount bool
	for _, device := range s.devices {
		if str(device, "id") == id {
			if online, known := s.presenceFor(device)["online"].(bool); automatic && !pair && known && !online {
				ctx = connectivity.IndependentOnly(ctx)
			}
			cachedAccount = flag(device, "accountLinked")
			params = Object{"code": str(device, "connectionId"), "service": str(device, "service"), "public": device["public"], "name": s.clientName, "relayOnly": device["relayOnly"], "accountMember": device["accountMember"], "automatic": automatic}
		}
	}
	// A saved account grant can outlive its server-side binding. Only the
	// current account directory can authorize a fresh lookup. Offline paths
	// and manual pairings continue to use their own cached credentials.
	refresh := h.refreshAccount && cachedAccount && flag(params, "accountMember") &&
		str(params, "service") == s.accountOrigin && !connectivity.SkipService(ctx)
	ctx, mode := connectivity.WithRouteMode(ctx, s.preferredRelayOnly(id))
	a := &connectAttempt{mode: mode, params: params, target: id, savedPairing: pair, cancel: cancel, active: true, started: time.Now()}
	h.attempt = a
	ctx = s.observeConnection(ctx, a, func() bool { return h.attempt == a })
	s.changed()
	go func() {
		method, request := "client.reconnect", Object{"id": id}
		if pair || refresh {
			method, request = "client.connect", params
			if flag(params, "accountMember") {
				method = "client.accountConnect"
			}
		}
		v, err := s.api.Call(ctx, method, request, "", nil)
		finished := time.Now()
		cancel()
		s.cx.Post(func() {
			if s.ctx.Err() != nil || h.attempt != a || !a.active {
				return
			}
			a.finish(finished, err)
			h.reconnecting = false
			if err != nil {
				if !h.established {
					h.startupResumed = false
				}
				// Keep independent reconnects available if the directory itself
				// is down. An unsuccessful refresh cannot replace the stored grant.
				if cachedAccount && !connectivity.SkipService(ctx) {
					h.refreshAccount = method == "client.reconnect"
				}
				h.retryFailures++
				s.retrying[id] = time.Now().Add(connectivity.RetryJitter(min(5*time.Minute, time.Second<<min(h.retryFailures, 9))))
				if flag(params, "accountMember") && hostOfflineError(err) {
					s.markAccountHostOffline(id)
				}
			}
			s.setConnectionIssue(id, "reconnect", err)
			if err == nil {
				if pair && !automatic {
					s.devicePairingVersion++
				}
				s.acceptConnection(id, objects(v))
				s.reconcileRouteMode(id, a, s.networkDevice(id))
				if id == s.target && (s.stream == nil || !s.stream.current()) {
					s.startSessionWatch()
				}
			}
			s.changed()
			s.poll()
		})
	}()
}

func (s *State) observeLifecycle() {
	cx := s.cx
	observed := s.backgrounded
	cx.Effect(func() {
		background := cx.Env().Lifecycle() == core.LifecycleBackground
		if background != observed {
			observed = background
			// Do not subscribe the lifecycle effect to page revisions.
			cx.Post(func() { s.setBackground(background) })
		}
	})
}
func (s *State) setBackground(background bool) {
	if s.ctx.Err() != nil || background == s.backgrounded {
		return
	}
	s.backgrounded = background
	s.changed()
	if background {
		s.clearRootBack()
		// Visibility does not own synchronization on any platform. Retain
		// subscriptions, reads, retries and cache writes while the OS lets us run.
		return
	}
	if !s.keepAlive {
		// A denied/failed service start may be tried again while Android
		// permits starting an FGS, rather than looping in the background.
		s.nativeBackgroundState = ""
		s.changed()
	}
	// The OS may have frozen execution or dropped a transport. Fence stale
	// directory responses and reconcile once without replacing a healthy watch.
	wasChecking := s.directoryChecking
	if s.directoryCancel != nil {
		s.directoryCancel()
		s.directoryCancel = nil
	}
	s.directoryGeneration++
	s.directoryChecking = false
	s.cancelCatalogue()
	s.presenceGeneration++
	s.presencePolling = false
	s.polling = false
	// Never replay commands or discard a draft when returning to the app.
	for id := range s.retrying {
		delete(s.retrying, id)
	}
	s.refreshTimezone()
	if s.ready && (isWeb() || !s.accountWatchReady || time.Since(s.accountChecked) >= 5*time.Minute) {
		s.refreshAccountStatus()
	}
	if wasChecking || time.Since(s.directoryChecked) >= 2*time.Minute {
		s.directoryChecked = time.Time{}
	}
	s.checkConnectedDevices()
	if s.stream == nil || !s.stream.current() {
		s.startSessionWatch()
	} else if !s.stream.snapshotInFlight || s.stream.baseline {
		// A valid replay cursor alone cannot establish freshness after sleep or
		// a missed upstream notification. Reconcile once, retaining the healthy
		// watch and drafts. An initial read already in flight needs no duplicate.
		s.stream.nextSnapshot = time.Time{}
		s.stream.refreshSnapshot()
	}
	s.poll()
}
