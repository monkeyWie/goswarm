package host

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/monkeyWie/goswarm/internal/connectivity"
	qroute "github.com/monkeyWie/qent/route"
)

// A single pending wake per read retains changes that arrive during a snapshot.
type hostDirectory struct {
	online                         atomic.Bool
	snapshot, revocations          chan struct{}
	signalChanged                  chan struct{}
	snapshotReset, revocationReset chan struct{}
}

func newHostDirectory() *hostDirectory {
	return &hostDirectory{
		snapshot:        make(chan struct{}, 1),
		revocations:     make(chan struct{}, 1),
		signalChanged:   make(chan struct{}, 1),
		snapshotReset:   make(chan struct{}, 1),
		revocationReset: make(chan struct{}, 1),
	}
}

func wakeDirectory(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (d *hostDirectory) refresh() {
	wakeDirectory(d.snapshot)
}

func (d *hostDirectory) signal(online bool) {
	prev := d.online.Swap(online)
	if prev != online {
		wakeDirectory(d.signalChanged)
	}
	if online {
		wakeDirectory(d.snapshotReset)
		wakeDirectory(d.revocationReset)
	}
	d.refresh()
}

func (d *hostDirectory) start(ctx context.Context, m *Manager, group *sync.WaitGroup) {
	retryCap := func() time.Duration {
		if d.online.Load() {
			return 2 * time.Minute
		}
		return 15 * time.Minute
	}
	group.Go(func() { syncOnChange(ctx, d.snapshot, d.snapshotReset, retryCap, m.syncDirectory) })
	group.Go(func() { syncOnChange(ctx, d.revocations, d.revocationReset, retryCap, m.syncRevocations) })
	wakeDirectory(d.revocations)
	d.refresh()
	// A reachable HTTP control can still reconcile access while WSS is unavailable.
	// Back off while offline so prolonged signal outages do not hammer the control API,
	// keeping a tighter cap while account peers remain authorized for revocation checks.
	group.Go(func() {
		const initial = 30 * time.Second
		const idleLimit = 15 * time.Minute
		const peerLimit = 5 * time.Minute
		delay := initial
		timer := time.NewTimer(delay)
		defer timer.Stop()
		resetTimer := func(next time.Duration) {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(next)
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-d.signalChanged:
				delay = initial
				resetTimer(delay)
			case <-timer.C:
				if d.online.Load() {
					delay = initial
				} else {
					d.refresh()
					limit := idleLimit
					m.mu.Lock()
					if len(m.accountKeys) > 0 {
						limit = peerLimit
					}
					m.mu.Unlock()
					delay = min(limit, delay*2)
				}
				timer.Reset(delay)
			}
		}
	})
}

func syncOnChange(ctx context.Context, wake, reset <-chan struct{}, maxDelay func() time.Duration, syncState func(context.Context) error) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		}
		for delay := time.Second; ctx.Err() == nil; {
			attempt, cancel := context.WithTimeout(ctx, qroute.StageTimeout)
			err := syncState(attempt)
			cancel()
			if err == nil {
				break
			}
			wait := connectivity.RetryJitter(delay)
			capDelay := 2 * time.Minute
			if maxDelay != nil {
				capDelay = maxDelay()
			}
			delay = min(capDelay, 2*delay)
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-reset:
				timer.Stop()
				delay = time.Second
			case <-timer.C:
			}
		}
	}
}
