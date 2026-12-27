package host

import (
	"context"
	"sync"
	"time"

	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/monkeyWie/goswarm/internal/device"
)

// Keep the local dispatcher and outbound controller alive independently of the
// inbound listeners. A fresh snapshot gates even previously paired LAN peers.
func (m *Manager) serveAllowed(ctx context.Context, i device.Identity, policy connectivity.Policy, start func(context.Context, *sync.WaitGroup)) {
	var workers sync.WaitGroup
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
		start(life, &workers)
	}
	if policy.Deployment != "saas" {
		openRoutes()
		<-ctx.Done()
		return
	}
	ctx, cancelWatch := context.WithCancel(ctx)
	var watching bool
	var watch sync.WaitGroup
	defer watch.Wait()
	defer cancelWatch()
	ended := make(chan struct{}, 1)
	for ctx.Err() == nil {
		read, cancel := context.WithTimeout(ctx, 10*time.Second)
		snapshot, err := device.AccountAction(read, i.Service, i.Token, "status", device.AccountRequest{})
		cancel()
		delay := 30 * time.Second
		if err == nil {
			if snapshot["hostDisabled"] == true || snapshot["hostRestricted"] == true {
				closeRoutes()
			} else {
				openRoutes()
			}
			if snapshot["linked"] == true && !watching {
				watching = true
				watch.Go(func() {
					observer := device.WithAccountChange(ctx, func(event string) {
						if event == "changed" || event == "ready" {
							wakeDirectory(m.hostingWake)
						}
					})
					_, _ = device.AccountAction(observer, i.Service, i.Token, "watch", device.AccountRequest{})
					ended <- struct{}{}
				})
			}
			if watching || snapshot["linked"] != true {
				delay = 0
			}
		} else if !device.RegistrationRejected(err) && stop == nil {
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
		}
		var retry <-chan time.Time
		if delay > 0 {
			retry = time.After(delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-m.hostingWake:
		case <-ended:
			watching = false
			select {
			case <-ctx.Done():
				return
			case <-m.hostingWake:
			case <-time.After(3 * time.Second):
			}
		case <-retry:
		}
	}
}
