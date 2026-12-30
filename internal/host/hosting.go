package host

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/monkeyWie/goswarm/internal/device"
)

var (
	hostReconcileInterval = 6 * time.Hour
	watchRetryInitial     = 3 * time.Second
	watchRetryMax         = 5 * time.Minute
)

// hostAccountWatch multiplexes the host's single /api/account/device-watch
// WebSocket to in-process desktop UI subscribers so desktop apps do not open
// two duplicate watch connections for the same device identity.
type hostAccountWatch struct {
	mu       sync.Mutex
	service  string
	token    string
	managed  bool
	ownerGen uint64
	watchGen uint64
	active   bool
	ready    bool
	subs     map[chan string]struct{}
}

func (w *hostAccountWatch) claimOwner(service, token string) uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	same := w.managed && w.service == service && w.token == token
	w.ownerGen++
	w.service = service
	w.token = token
	w.managed = true
	if !same {
		w.active = false
		w.ready = false
		for ch := range w.subs {
			close(ch)
		}
		clear(w.subs)
	}
	return w.ownerGen
}

func (w *hostAccountWatch) releaseOwner(ownerGen uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ownerGen != ownerGen {
		return
	}
	w.managed = false
	w.active = false
	w.ready = false
	w.service = ""
	w.token = ""
	for ch := range w.subs {
		close(ch)
	}
	clear(w.subs)
}

func (w *hostAccountWatch) start(service, token string) uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.watchGen++
	w.service = service
	w.token = token
	w.active = true
	w.ready = false
	return w.watchGen
}

func (w *hostAccountWatch) publish(watchGen uint64, event string) {
	w.mu.Lock()
	if !w.active || w.watchGen != watchGen {
		w.mu.Unlock()
		return
	}
	if event == "ready" {
		w.ready = true
	}
	for ch := range w.subs {
		select {
		case ch <- event:
		default:
			delete(w.subs, ch)
			close(ch)
		}
	}
	w.mu.Unlock()
}

func (w *hostAccountWatch) disconnected(watchGen uint64) {
	w.mu.Lock()
	if w.watchGen != watchGen {
		w.mu.Unlock()
		return
	}
	w.active = false
	w.ready = false
	for ch := range w.subs {
		close(ch)
	}
	clear(w.subs)
	w.mu.Unlock()
}

func (w *hostAccountWatch) subscribe(ctx context.Context, service, token string, notify func(string)) (bool, error) {
	w.mu.Lock()
	if (!w.managed && !w.active) || w.service != service || w.token != token {
		w.mu.Unlock()
		return false, nil
	}
	if w.subs == nil {
		w.subs = map[chan string]struct{}{}
	}
	ch := make(chan string, 64)
	w.subs[ch] = struct{}{}
	alreadyReady := w.active && w.ready
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.subs, ch)
		w.mu.Unlock()
	}()
	if alreadyReady {
		notify("ready")
	}
	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case event, ok := <-ch:
			if !ok {
				return true, io.EOF
			}
			notify(event)
		}
	}
}

// Keep the local dispatcher and outbound controller alive independently of the
// inbound listeners. A fresh snapshot gates even previously paired LAN peers.
func (m *Manager) serveAllowed(ctx context.Context, i device.Identity, policy connectivity.Policy, start func(context.Context, *sync.WaitGroup, <-chan struct{})) {
	var workers sync.WaitGroup
	var refreshRoutes chan struct{}
	var stop context.CancelFunc
	closeRoutes := func() {
		if stop == nil {
			return
		}
		stop()
		workers.Wait()
		stop = nil
		m.mu.Lock()
		m.accountRevision++
		m.accountKeys = nil
		m.directory = nil
		clear(m.pending)
		clear(m.intents)
		m.mu.Unlock()
	}
	defer closeRoutes()
	openRoutes := func() {
		if stop != nil {
			return
		}
		var life context.Context
		life, stop = context.WithCancel(ctx)
		refreshRoutes = make(chan struct{}, 1)
		start(life, &workers, refreshRoutes)
	}
	if policy.Deployment != "saas" {
		openRoutes()
		<-ctx.Done()
		return
	}
	ownerGen := m.accountWatch.claimOwner(i.Service, i.Token)
	defer m.accountWatch.releaseOwner(ownerGen)

	ctx, cancelAll := context.WithCancel(ctx)
	var activeWatchGen uint64
	var stopWatch context.CancelFunc
	var watchReachedReady *atomic.Bool
	var watchStarted time.Time
	watchDelay := watchRetryInitial
	snapshotFailures := 0
	var previousRelay bool
	var watch sync.WaitGroup
	defer watch.Wait()
	defer cancelAll()
	ended := make(chan uint64, 4)
	watchWake := make(chan struct{}, 1)
	for ctx.Err() == nil {
		read, cancel := context.WithTimeout(ctx, 10*time.Second)
		snapshot, err := device.AccountAction(read, i.Service, i.Token, "status", device.AccountRequest{})
		cancel()
		var delay time.Duration
		if err == nil {
			snapshotFailures = 0
			limits, _ := snapshot["limits"].(map[string]any)
			allowed := limits["allowRelay"] == true
			if snapshot["hostDisabled"] == true || snapshot["hostRestricted"] == true {
				closeRoutes()
			} else if stop == nil {
				openRoutes()
			} else if allowed || previousRelay {
				// Re-read role-bound enrollments after a policy reconciliation.
				// Two paid products can have different assignments even when
				// both allow relay. Keep the listener and direct peers alive.
				wakeDirectory(refreshRoutes)
			}
			previousRelay = allowed
			if snapshot["linked"] == true {
				if activeWatchGen == 0 {
					gen := m.accountWatch.start(i.Service, i.Token)
					activeWatchGen = gen
					readyFlag := &atomic.Bool{}
					watchReachedReady = readyFlag
					watchStarted = time.Now()
					watchCtx, cancelThis := context.WithCancel(ctx)
					stopWatch = cancelThis
					watch.Go(func() {
						observer := device.WithAccountChange(watchCtx, func(event string) {
							if event == "ready" {
								readyFlag.Store(true)
							}
							m.accountWatch.publish(gen, event)
							// Always reconcile on ready as well as changed so a
							// remote disable arriving between startup snapshot
							// and watch registration cannot go unobserved.
							if event == "changed" || event == "ready" {
								wakeDirectory(watchWake)
							}
						})
						_, _ = device.AccountAction(observer, i.Service, i.Token, "watch", device.AccountRequest{})
						cancelThis()
						m.accountWatch.disconnected(gen)
						select {
						case ended <- gen:
						case <-ctx.Done():
						}
					})
				}
				// Independent low-frequency reconciliation guarantees hosting
				// revocation converges even if a push event is lost.
				delay = hostReconcileInterval
			} else {
				if stopWatch != nil {
					stopWatch()
					stopWatch = nil
					activeWatchGen = 0
					watchReachedReady = nil
				}
				delay = 0
			}
		} else if !device.RegistrationRejected(err) && stop == nil {
			snapshotFailures++
			delay = connectivity.RetryJitter(min(5*time.Minute, 30*time.Second<<min(snapshotFailures-1, 4)))
			// A reset service may have changed deployment. Only a definitive
			// credential rejection from its account-free directory can renew it.
			probe, finish := context.WithTimeout(ctx, 5*time.Second)
			var reply struct{}
			check := device.Post(probe, i.Service, i.Token, "/p2p/v1/host/directory", map[string]string{"name": i.Name}, &reply)
			finish()
			if device.RegistrationRejected(check) {
				m.requestRenewal(i)
				return
			}
		} else if device.RegistrationRejected(err) {
			m.requestRenewal(i)
			return
		} else {
			snapshotFailures++
			delay = connectivity.RetryJitter(min(5*time.Minute, 30*time.Second<<min(snapshotFailures-1, 4)))
		}
		var retry <-chan time.Time
		var retryTimer *time.Timer
		if delay > 0 {
			retryTimer = time.NewTimer(delay)
			retry = retryTimer.C
		}
		select {
		case <-ctx.Done():
			if retryTimer != nil {
				retryTimer.Stop()
			}
			return
		case <-m.hostingWake:
			if retryTimer != nil {
				retryTimer.Stop()
			}
		case <-watchWake:
			if retryTimer != nil {
				retryTimer.Stop()
			}
		case gen := <-ended:
			if retryTimer != nil {
				retryTimer.Stop()
			}
			if gen != activeWatchGen {
				continue
			}
			activeWatchGen = 0
			stopWatch = nil
			// Drain any unconsumed ready/changed wake from the ended watch so
			// it cannot bypass reconnect backoff; explicit m.hostingWake still can.
			select {
			case <-watchWake:
			default:
			}
			if watchReachedReady != nil && watchReachedReady.Load() && time.Since(watchStarted) >= watchRetryInitial {
				watchDelay = watchRetryInitial
			}
			watchReachedReady = nil
			wait := connectivity.RetryJitter(watchDelay)
			watchDelay = min(watchRetryMax, watchDelay*2)
			backoff := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				backoff.Stop()
				return
			case <-m.hostingWake:
				backoff.Stop()
			case <-backoff.C:
			}
		case <-retry:
		}
	}
}
