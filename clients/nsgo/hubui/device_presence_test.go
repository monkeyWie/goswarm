package hubui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	qroute "github.com/monkeyWie/qent/route"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type directoryFixture struct {
	*pairingFixture
	reads  atomic.Int32
	online atomic.Bool
	broken atomic.Bool
}

func (f *directoryFixture) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	switch method {
	case "client.list":
		return []Object{{"id": "demo-device", "name": "工作电脑", "connectionId": "123456", "service": DefaultService, "connected": false}}, nil
	case "client.presence":
		f.reads.Add(1)
		if f.broken.Load() {
			return nil, errors.New("service unavailable")
		}
		return []Object{{"id": "demo-device", "online": f.online.Load(), "checkedAt": time.Now().Unix()}}, nil
	default:
		return f.pairingFixture.Call(ctx, method, p, target, r)
	}
}

func TestDeviceListShowsPresenceInConnectionDetails(t *testing.T) {
	f := &directoryFixture{pairingFixture: &pairingFixture{demoAPI: newDemoAPI(), steps: make(chan qroute.Progress, 2), finish: make(chan error, 1)}}
	f.online.Store(true)
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		return RootWithAPI(cx, f, true)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
	showSessionDirectory(t, app)
	app.Press("id:remote-devices")
	const wifi = "id:sidebar-connection-status-demo-device"
	app.WaitFor(wifi, time.Second)
	app.WaitUntil(time.Second, func() bool { return f.reads.Load() > 0 })
	app.Press(wifi)
	app.WaitFor("text:设备在线", 2*time.Second)
	app.Back()
	app.WaitFor(wifi, time.Second)
	if app.Exists("id:device-control-list >> text:在线") || app.Find(wifi).Props.Label != "未连接" {
		t.Fatal("online but disconnected device should only show the disconnected icon")
	}
	if f.calls.Load() != 0 || f.reads.Load() != 1 {
		t.Fatal("presence started a connection or duplicated its batch")
	}
	app.WaitFor("id:session-sidebar", time.Second)
	app.WaitFor(sessionSelector("demo-device", "codex-app", "demo-chat"), time.Second)
	if app.Exists("id:dialog-connecting") {
		t.Fatal("saved device navigation blocked on connection")
	}
	app.Press("id:device-demo-device")
	app.Press("id:reconnect-device")
	app.WaitFor("id:sidebar-connection-status-demo-device >> id:connection-retrying", time.Second)
	if app.Exists("id:device-demo-device >> text:连接中") || app.Find("id:sidebar-connection-status-demo-device").Props.Label != "连接中" {
		t.Fatal("connecting row must show the icon and expose its status to assistive technology")
	}
	app.Press("id:sidebar-connection-status-demo-device")
	app.WaitFor("text:请在被控电脑的 Goswarm 中允许此次连接", time.Second)
	f.finish <- errors.New("被控设备离线")
	app.WaitFor("text:被控电脑不在线", time.Second)
	app.Back()
	if !app.Exists("id:session-sidebar") || f.calls.Load() != 1 {
		t.Fatal("failed connection discarded cached page or retried")
	}
	app.Screenshot("device-list-server-presence")
}

func TestPresenceTextDoesNotConfuseOfflineWithDisconnected(t *testing.T) {
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := newState(cx, newDemoAPI())
		for _, test := range []struct {
			online  any
			checked int64
			want    string
		}{
			{true, time.Now().Unix(), "在线"},
			{false, time.Now().Unix(), "离线"},
			{nil, time.Now().Unix(), ""},
			{true, time.Now().Add(-2 * time.Minute).Unix(), ""},
		} {
			s.devicePresence = map[string]Object{"host": {"online": test.online, "checkedAt": test.checked}}
			if got := s.deviceListStatus(Object{"id": "host"}); got != test.want {
				t.Errorf("presence=%v: %q want %q", test.online, got, test.want)
			}
		}
		return core.View{}
	}, nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
	_ = app
}

type cachedPresenceAPI struct {
	*cachedWorkspaceAPI
	serverOnline   atomic.Bool
	presenceBroken atomic.Bool
}

func (f *cachedPresenceAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.presence" {
		if f.presenceBroken.Load() {
			return nil, errors.New("presence unavailable")
		}
		return []Object{{"id": "demo-device", "online": f.serverOnline.Load(), "checkedAt": time.Now().Unix()}}, nil
	}
	return f.cachedWorkspaceAPI.Call(ctx, method, p, target, r)
}

func TestOfflineDeviceOpensCacheAndConnectsOnceWhenPresenceReturns(t *testing.T) {
	f := &cachedPresenceAPI{cachedWorkspaceAPI: &cachedWorkspaceAPI{demoAPI: newDemoAPI(), connectResult: make(chan error, 1), liveRelease: make(chan struct{})}}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.width.Set(390)
		s.initialize()
		return s.workspaceView(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
	showSessionDirectory(t, app)
	app.Press("id:remote-devices")
	const wifi = "id:sidebar-connection-status-demo-device"
	app.WaitFor(wifi, time.Second)
	app.WaitUntil(time.Second, func() bool { return app.Find(wifi).Props.Label == "设备离线" })
	if app.Exists("id:device-control-list >> text:离线") {
		t.Fatal("offline device repeated its status next to the wireless icon")
	}
	app.Press(wifi)
	app.WaitFor("text:离线", time.Second)
	app.Back()
	app.WaitFor(wifi, time.Second)
	app.Back()
	app.WaitFor(sessionSelector("demo-device", "codex-app", "demo-chat"), time.Second)
	app.Press(sessionSelector("demo-device", "codex-app", "demo-chat"))
	app.WaitFor("text:本地保存的完整消息", time.Second)
	waitCompactConnection(app, "设备离线")
	if f.connects.Load() != 0 || app.Exists("id:connection-retrying") {
		t.Fatal("offline device initiated a connection instead of waiting")
	}
	app.Type("id:chat-input", "离线草稿")
	if app.Find("id:chat-input").Props.Disabled || !app.Find("id:send-message").Props.Disabled {
		t.Fatal("offline state prevented editing or allowed sending")
	}
	f.presenceBroken.Store(true)
	app.Post(func() { s.cx.Post(func() { s.directoryChecked = time.Time{}; s.refreshDevicePresence() }) })
	app.WaitUntil(time.Second, func() bool { return !s.directoryChecking })
	waitCompactConnection(app, "设备离线")
	f.presenceBroken.Store(false)
	f.serverOnline.Store(true)
	app.Post(func() { s.cx.Post(func() { s.directoryChecked = time.Time{}; s.refreshDevicePresence() }) })
	app.WaitUntil(time.Second, func() bool { return f.connects.Load() == 1 })
	app.WaitFor("id:connection-retrying", time.Second)
	f.connectResult <- errors.New("network reset")
	app.WaitUntil(time.Second, func() bool { return !s.connection("demo-device").reconnecting })
	app.Post(func() { s.cx.Post(func() { delete(s.retrying, "demo-device"); s.autoReconnect() }) })
	app.Settle()
	if f.connects.Load() != 1 {
		t.Fatal("failed first connection entered automatic retry loop")
	}
	app.Find("text:本地保存的完整消息")
	if app.Find("id:chat-input").Text != "离线草稿" {
		t.Fatal("presence transition lost the draft")
	}
}

func TestPresencePausesEstablishedRecoveryAndResumesOnOnline(t *testing.T) {
	f := &cachedPresenceAPI{cachedWorkspaceAPI: &cachedWorkspaceAPI{demoAPI: newDemoAPI(), connectResult: make(chan error, 1), liveRelease: make(chan struct{})}}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.devices = []Object{{"id": "demo-device", "autoReconnect": true}}
		s.connection("demo-device").established = true
		s.autoReconnect()
		return core.View{}
	}, nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
	app.WaitUntil(time.Second, func() bool { return f.connects.Load() == 1 })
	app.Post(func() {
		s.cx.Post(func() {
			s.applyDevicePresence([]Object{{"id": "demo-device", "online": false, "checkedAt": time.Now().Unix()}})
			s.autoReconnect()
		})
	})
	app.WaitUntil(time.Second, func() bool { return !s.connection("demo-device").reconnecting })
	if s.connectionTitle("demo-device") != "设备离线" || f.connects.Load() != 1 {
		t.Fatal("offline recovery did not pause")
	}
	app.Post(func() {
		s.cx.Post(func() {
			s.applyDevicePresence([]Object{{"id": "demo-device", "online": true, "checkedAt": time.Now().Unix()}})
		})
	})
	app.WaitUntil(time.Second, func() bool { return f.connects.Load() == 2 })
	f.connectResult <- nil
	app.WaitUntil(time.Second, func() bool { return s.connectionReady("demo-device") })
	if s.connectionTitle("demo-device") != "连接正常" || s.deviceListStatus(s.devices[0]) != "在线" {
		t.Fatal("successful reconnect did not update presence and readiness")
	}
}

type foregroundPresenceFixture struct {
	*demoAPI
	calls   atomic.Int32
	release chan struct{}
}

func (f *foregroundPresenceFixture) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.presence" {
		if f.calls.Add(1) == 1 {
			// Model a queued response arriving after foreground starts a new read.
			<-f.release
			return []Object{{"id": "demo-device", "online": false, "checkedAt": time.Now().Unix()}}, nil
		}
		return []Object{{"id": "demo-device", "online": true, "checkedAt": time.Now().Unix()}}, nil
	}
	return f.demoAPI.Call(ctx, method, p, target, r)
}

func TestForegroundPresenceDiscardsLateBackgroundResult(t *testing.T) {
	f := &foregroundPresenceFixture{demoAPI: newDemoAPI(), release: make(chan struct{})}
	t.Cleanup(func() {
		select {
		case <-f.release:
		default:
			close(f.release)
		}
	})
	app, s := conversationFixture(t, f, 390, Object{}, false)
	app.Post(func() { s.cx.Post(func() { s.keepAlive = true; s.refreshDevicePresence() }) })
	app.WaitUntil(time.Second, func() bool { return f.calls.Load() == 1 })
	app.Post(func() { s.cx.Post(func() { s.setBackground(true); s.setBackground(false); s.refreshDevicePresence() }) })
	app.WaitUntil(time.Second, func() bool { return f.calls.Load() == 2 })
	close(f.release)
	// Let the old API call post its response after the fresh foreground read.
	time.Sleep(50 * time.Millisecond)
	app.Settle()
	check := make(chan bool, 1)
	app.Post(func() {
		s.cx.Post(func() {
			online, known := s.deviceOnline(s.devices[0])
			check <- known && online && !s.directoryChecking
		})
	})
	app.WaitUntil(time.Second, func() bool {
		select {
		case ok := <-check:
			if !ok {
				t.Fatal("foreground presence remained blocked by background request")
			}
			return true
		default:
			return false
		}
	})
}

func TestPairedDeviceMenuTouch(t *testing.T)   { checkPairedDeviceMenu(t, true) }
func TestPairedDeviceMenuDesktop(t *testing.T) { checkPairedDeviceMenu(t, false) }

func checkPairedDeviceMenu(t *testing.T, phone bool) {
	t.Helper()
	var s *State
	width := choose(phone, core.Points(390), core.Points(1000))
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true}
	if phone {
		env = core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}
	}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.applyColors()
		s.devices = []Object{{"id": "fixture-host", "name": "Studio MacBook Pro", "platform": "darwin", "connected": true, "path": "Relay · QUIC"}}
		return s.workspaceView(cx)
	}, nsgotest.Size(width, 844), nsgotest.Environment(env))
	showSessionDirectory(t, app)
	app.Press("id:remote-devices")
	const wifi = "id:sidebar-connection-status-fixture-host"
	app.WaitFor(wifi, time.Second)
	app.Post(func() {
		h := s.connection("fixture-host")
		h.reconnecting, h.attempt = true, &connectAttempt{active: true}
		s.changed()
	})
	app.WaitFor(wifi+" >> id:connection-retrying", time.Second)
	waves := app.Find("id:connection-retrying")
	frame := globalBounds(waves)
	for _, layer := range waves.Children {
		if globalBounds(layer) != frame {
			t.Fatal("wireless wave does not fill the animated icon")
		}
	}
	app.Post(func() {
		h := s.connection("fixture-host")
		h.reconnecting, h.attempt = false, nil
		s.changed()
	})
	app.WaitUntil(time.Second, func() bool { return !app.Exists(wifi + " >> id:connection-retrying") })
	if connected := globalBounds(app.Find(wifi).Children[0]); connected != frame {
		t.Fatalf("wireless icon moved or resized on connection: %+v -> %+v", frame, connected)
	}
	app.Press("id:device-fixture-host")
	app.WaitFor("id:disconnect-device", time.Second)
	if app.Exists("id:reconnect-device") || !strings.Contains(app.Find("id:device-summary-status").Text, "Relay · UDP") {
		t.Fatal("connected device did not present its active path and disconnect action")
	}
	app.Screenshot(choose(phone, "device-actions-touch", "device-actions-desktop"))
	app.Post(func() { s.devices[0]["connected"] = false; s.changed() })
	app.WaitFor("id:reconnect-device", time.Second)
	if app.Exists("id:disconnect-device") || strings.Contains(app.Find("id:device-summary-status").Text, "UDP") {
		t.Fatal("disconnected device retained the old action or route")
	}
	app.Press("id:device-details")
	app.WaitFor("id:dialog-connection-status", time.Second)
	if phone {
		app.Back()
	} else {
		app.Press("id:dialog-connection-status-close")
	}
	app.Press("id:device-fixture-host")
	app.Press("id:forget-device")
	app.WaitFor("id:confirm-forget", time.Second)
	app.Press("id:dialog-cancel")
	if len(s.devices) != 1 {
		t.Fatal("cancelling removal forgot the device")
	}
}

type cacheScopeAPI struct {
	*demoAPI
	cleared chan string
	bytes   int64
	files   int
}

func (f *cacheScopeAPI) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	if method == "client.assetCache.stats" {
		return Object{"totalBytes": f.bytes, "totalFiles": f.files}, nil
	}
	if method == "client.assetCache.clear" {
		if target == "" {
			f.bytes, f.files = 0, 0
		}
		f.cleared <- target
		return nil, nil
	}
	return f.demoAPI.Call(ctx, method, p, target, r)
}

func TestManageCacheScopes(t *testing.T) {
	var s *State
	api := &cacheScopeAPI{demoAPI: newDemoAPI(), cleared: make(chan string, 3), bytes: 12_500_000, files: 4}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.api = api
		s.devices = []Object{{"id": "offline-mac", "name": "Studio", "connected": false}}
		return s.workspaceView(cx)
	}, nsgotest.Size(1000, 760), nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
	app.Press("id:remote-devices")
	for _, device := range []string{"offline-mac", "local"} {
		app.Press("id:device-" + device)
		app.Press("id:device-manage-cache")
		if device == "offline-mac" {
			app.Find("text:清除「Studio」的缓存？")
			app.Press("id:dialog-cancel")
			if len(api.cleared) != 0 {
				t.Fatal("cancel cleared the cache")
			}
			app.Press("id:device-manage-cache")
		}
		app.Press("id:confirm-clear-cache")
		app.WaitFor("id:device-manage-cache", time.Second)
		if len(api.cleared) != 1 || <-api.cleared != device {
			t.Fatalf("cache clear did not target %s", device)
		}
		app.Back()
		app.WaitFor("id:dialog-devices", time.Second)
	}
	app.Back()
	app.Post(func() { s.cx.Post(func() { s.openSettings("general") }) })
	app.WaitFor("id:settings-clear-cache", time.Second)
	app.WaitFor("text:12.5 MB", time.Second)
	app.Press("id:settings-clear-cache")
	app.Find("text:清除所有设备的缓存？")
	app.Press("id:confirm-clear-cache")
	// The settings row remains mounted underneath the asynchronous confirmation.
	app.WaitForGone("id:confirm-clear-cache", time.Second)
	app.WaitFor("id:settings-clear-cache", time.Second)
	app.WaitFor("text:暂无缓存", time.Second)
	if !app.Find("id:settings-clear-cache").Props.Disabled {
		t.Fatal("Clear still enabled for empty cache")
	}
	if len(api.cleared) != 1 || <-api.cleared != "" {
		t.Fatal("global cache management did not clear all partitions")
	}
}

type pushPresenceFixture struct {
	*accountDirectoryFixture
	listDevices       []Object
	snapshotGate      chan struct{}
	snapshotStarted   chan struct{}
	snapshotOnline    any
	reconnectDisabled bool
	connectErr        error
	snapshots         atomic.Int32
	presence          atomic.Int32
	connects          atomic.Int32
	connectDone       chan string
	presenceDone      chan []string
}

func (f *pushPresenceFixture) Call(ctx context.Context, method string, p Object, target string, r Object) (any, error) {
	switch method {
	case "host.account.status":
		f.snapshots.Add(1)
		if f.snapshotStarted != nil {
			select {
			case f.snapshotStarted <- struct{}{}:
			default:
			}
		}
		if f.snapshotGate != nil {
			select {
			case <-f.snapshotGate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		entry := Object{
			"id":           "offline-host",
			"host":         "11111111111111111111111111111111",
			"name":         "Offline Mac",
			"connectionId": "111111",
			"service":      DefaultService,
		}
		if f.snapshotOnline != nil {
			entry["online"] = f.snapshotOnline
		}
		if f.reconnectDisabled {
			entry["reconnectDisabled"] = true
		}
		return Object{"linked": true, "service": DefaultService, "devices": []Object{entry}}, nil
	case "host.account.watch":
		<-ctx.Done()
		return nil, ctx.Err()
	case "client.presence":
		f.presence.Add(1)
		var ids []string
		if raw, ok := p["ids"].([]string); ok {
			ids = append(ids, raw...)
		}
		if f.presenceDone != nil {
			select {
			case f.presenceDone <- ids:
			default:
			}
		}
		out := make([]Object, 0, len(ids))
		for _, id := range ids {
			out = append(out, Object{"id": id, "online": true, "checkedAt": time.Now().Unix()})
		}
		return out, nil
	case "client.accountConnect":
		f.connects.Add(1)
		code := str(p, "code")
		if f.connectDone != nil {
			select {
			case f.connectDone <- code:
			default:
			}
		}
		if f.connectErr != nil {
			return nil, f.connectErr
		}
		return nil, errors.New("被控设备离线，请在电脑上打开 Goswarm，并确认两端使用相同的服务地址")
	case "client.list":
		if f.listDevices != nil {
			return f.listDevices, nil
		}
		return []Object{{"id": "local", "local": true, "connected": true}}, nil
	}
	return f.accountDirectoryFixture.Call(ctx, method, p, target, r)
}

func TestAccountPushPresenceSkipsPollingAndSuppressesOfflineResolve(t *testing.T) {
	f := &pushPresenceFixture{
		accountDirectoryFixture: &accountDirectoryFixture{environmentFixture: &environmentFixture{demoAPI: newDemoAPI()}},
		connectDone:             make(chan string, 4),
		presenceDone:            make(chan []string, 4),
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.ready = true
		s.deviceListReady = true
		return core.View{}
	})
	app.Post(func() {
		s.accountWatchReady = true
		s.accountChecked = time.Now()
		s.applyAccountDirectory(DefaultService, []Object{
			{"id": "offline-host", "host": "11111111111111111111111111111111", "name": "Offline Mac", "connectionId": "111111", "service": DefaultService, "online": false},
		})
		s.autoReconnect()
	})
	app.Settle()
	if f.connects.Load() != 0 {
		t.Fatalf("offline never-connected account host dialed resolve: connects=%d", f.connects.Load())
	}
	// Healthy account watch skips /p2p/v1/devices/status for push-tracked account hosts.
	app.Post(func() {
		s.directoryChecked = time.Time{}
		s.refreshDevicePresence()
	})
	app.Settle()
	if f.presence.Load() != 0 {
		t.Fatalf("push-tracked account host polled client.presence: calls=%d", f.presence.Load())
	}
	// Pushing online wakes exactly one accountConnect; an authoritative offline
	// resolve reply marks the host offline again so autoReconnect stops looping.
	app.Post(func() {
		s.accountHostOnline(DefaultService, "11111111111111111111111111111111")
	})
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case code := <-f.connectDone:
			if code != "111111" {
				t.Errorf("unexpected connect code %q", code)
			}
			return true
		default:
			return false
		}
	})
	app.WaitUntil(time.Second, func() bool { return !s.connection("offline-host").reconnecting })
	app.Post(func() {
		if !s.deviceOffline("offline-host") {
			t.Errorf("authoritative offline resolve error did not mark account host offline")
		}
		delete(s.retrying, "offline-host")
		s.autoReconnect()
	})
	app.Settle()
	if f.connects.Load() != 1 {
		t.Fatalf("offline resolve disagreement re-entered autoReconnect: connects=%d", f.connects.Load())
	}
	// Explicit manual connect bypasses cached/pushed offline status for recovery.
	app.Post(func() {
		s.manualConnectDevice("offline-host")
	})
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case <-f.connectDone:
			return true
		default:
			return false
		}
	})
	app.WaitUntil(time.Second, func() bool { return !s.connection("offline-host").reconnecting })
	app.Post(func() {
		s.accountHostOffline(DefaultService, "11111111111111111111111111111111")
		if !s.deviceOffline("offline-host") {
			t.Errorf("offline push did not mark host offline")
		}
	})
	app.Settle()
}

func TestAccountSnapshotDoesNotOverwriteNewerPushAndRespectsTTL(t *testing.T) {
	f := &pushPresenceFixture{
		accountDirectoryFixture: &accountDirectoryFixture{environmentFixture: &environmentFixture{demoAPI: newDemoAPI()}},
		snapshotGate:            make(chan struct{}),
		snapshotStarted:         make(chan struct{}, 1),
		snapshotOnline:          false,
		reconnectDisabled:       true,
		connectErr:              errors.New("dial timeout"),
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.ready = true
		s.deviceListReady = true
		return core.View{}
	})
	app.Post(func() {
		s.accountWatchReady = true
		s.accountChecked = time.Now()
		s.directoryChecked = time.Now()
		s.applyAccountDirectory(DefaultService, []Object{
			{"id": "offline-host", "host": "11111111111111111111111111111111", "name": "Offline Mac", "connectionId": "111111", "service": DefaultService, "online": false, "reconnectDisabled": true},
		})
		s.refreshAccountStatus()
	})
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case <-f.snapshotStarted:
			return true
		default:
			return false
		}
	})
	// Newer online push arrives while the earlier snapshot (online=false) is in flight.
	app.Post(func() {
		s.accountHostOnline(DefaultService, "11111111111111111111111111111111")
	})
	app.Settle()
	close(f.snapshotGate)
	app.WaitUntil(time.Second, func() bool { return !s.accountStatusLoading })
	app.Post(func() {
		var dev Object
		for _, d := range s.devices {
			if str(d, "id") == "offline-host" {
				dev = d
			}
		}
		if online, known := s.deviceOnline(dev); !known || !online {
			t.Errorf("stale snapshot overwrote newer online push: online=%t known=%t", online, known)
		}
		// A later snapshot omitting online clears stale push state to unknown.
		s.applyAccountDirectory(DefaultService, []Object{
			{"id": "offline-host", "host": "11111111111111111111111111111111", "name": "Offline Mac", "connectionId": "111111", "service": DefaultService, "reconnectDisabled": true},
		})
		if online, known := s.deviceOnline(dev); known {
			t.Errorf("omitted online left stale push presence: online=%t known=%t", online, known)
		}
		// Expired push presence (>6h5m) is not trusted indefinitely.
		s.devicePresence["offline-host"] = Object{
			"id":        "offline-host",
			"host":      "11111111111111111111111111111111",
			"online":    false,
			"checkedAt": time.Now().Add(-7 * time.Hour).Unix(),
			"push":      true,
		}
		if s.presenceFor(dev) != nil {
			t.Errorf("expired push presence remained valid past TTL")
		}
	})
	app.Settle()
}

func TestManualDevicePresenceBackoffForegroundCooldownAndStaleOnlineTTL(t *testing.T) {
	f := &pushPresenceFixture{
		accountDirectoryFixture: &accountDirectoryFixture{environmentFixture: &environmentFixture{demoAPI: newDemoAPI()}},
		listDevices: []Object{
			{"id": "local", "local": true, "connected": true},
			{"id": "manual-online", "name": "Manual", "connected": false},
		},
		presenceDone: make(chan []string, 4),
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.ready = true
		s.deviceListReady = true
		s.devices = append([]Object(nil), f.listDevices...)
		return core.View{}
	})
	// Foreground return with healthy watch and recent snapshot skips redundant snapshot.
	app.Post(func() {
		s.accountWatchReady = true
		s.accountChecked = time.Now()
		s.directoryChecked = time.Now()
		s.setBackground(true)
		s.setBackground(false)
	})
	app.Settle()
	if f.snapshots.Load() != 0 {
		t.Fatalf("foreground with healthy watch triggered extra snapshot: %d", f.snapshots.Load())
	}
	// Manual online device backs off directoryDelay across consecutive reads.
	app.Post(func() {
		s.directoryDelay = 0
		s.directoryChecked = time.Time{}
		s.refreshDevicePresence()
	})
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case <-f.presenceDone:
			return true
		default:
			return false
		}
	})
	app.WaitUntil(time.Second, func() bool { return !s.directoryChecking })
	app.Post(func() {
		if s.directoryDelay < 2*time.Minute {
			t.Errorf("online manual device reset delay to %v, want >= 2m", s.directoryDelay)
		}
		s.directoryChecked = time.Time{}
		s.refreshDevicePresence()
	})
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case <-f.presenceDone:
			return true
		default:
			return false
		}
	})
	app.WaitUntil(time.Second, func() bool { return !s.directoryChecking })
	app.Post(func() {
		if s.directoryDelay < 4*time.Minute {
			t.Errorf("online manual device did not continue backing off: got %v", s.directoryDelay)
		}
		// Polled online display expires after 3m even when polling backoff is 30m,
		// while polled offline stays valid through the backoff interval.
		manual := Object{"id": "manual-online"}
		s.directoryDelay = 30 * time.Minute
		s.devicePresence["manual-online"] = Object{"id": "manual-online", "online": true, "checkedAt": time.Now().Add(-5 * time.Minute).Unix()}
		if s.presenceFor(manual) != nil {
			t.Errorf("polled online status stayed displayed stale for 5m under 30m backoff")
		}
		s.devicePresence["manual-online"] = Object{"id": "manual-online", "online": false, "checkedAt": time.Now().Add(-5 * time.Minute).Unix()}
		if s.presenceFor(manual) == nil {
			t.Errorf("polled offline status expired prematurely under 30m backoff")
		}
	})
	app.Settle()
}
