package agentcli

import (
	"context"
	"sync"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
)

type discoveredDevice struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Platform    string   `json:"platform,omitempty"`
	Agents      []choice `json:"agents"`
	Unavailable bool     `json:"unavailable,omitempty"`
}

// Share one deadline across connected devices. Preserve directory order and
// distinguish an unavailable catalogue from a successful empty catalogue.
func (s *Server) discover(ctx context.Context) response {
	rows, err := s.hub.List()
	if err != nil {
		return response{Error: "Cannot list devices. Check Goswarm."}
	}
	devices := []discoveredDevice{}
	for _, row := range rows {
		id, _ := row["id"].(string)
		if id == "" || row["connected"] != true {
			continue
		}
		name, _ := row["name"].(string)
		platform, _ := row["platform"].(string)
		devices = append(devices, discoveredDevice{ID: id, Name: name, Platform: platform, Agents: []choice{}, Unavailable: true})
	}
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var pending sync.WaitGroup
	slots := make(chan struct{}, 4)
probeDevices:
	for i := range devices {
		select {
		case <-probe.Done():
			break probeDevices
		case slots <- struct{}{}:
			pending.Go(func() {
				defer func() { <-slots }()
				d := &devices[i]
				var agents []provider.Status
				if s.call(probe, d.ID, control.Request{Method: "providers"}, &agents) != nil {
					return
				}
				d.Unavailable = false
				for _, t := range control.ComposerAgents(d.ID, d.Name, agents) {
					d.Agents = append(d.Agents, choice{ID: t.Agent, Name: t.Name})
				}
			})
		}
	}
	pending.Wait()
	if ctx.Err() != nil {
		return response{Error: "Device discovery cancelled."}
	}
	return response{Result: devices}
}
