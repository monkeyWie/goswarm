package agents

import "github.com/monkeyWie/goswarm/internal/tokens"

// TokenSessionAliases lets the controller match an existing title without
// exporting a session path or starting a new directory discovery.
func (p *Provider) TokenSessionAliases() map[string]string {
	if !p.mu.TryLock() {
		return nil
	}
	pairs := make([][2]string, 0, len(p.sessions))
	for id, s := range p.sessions {
		if s.NativeID != "" {
			pairs = append(pairs, [2]string{s.NativeID, id})
		}
	}
	p.mu.Unlock()
	out := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		out[tokens.ID(pair[0])] = tokens.ID(pair[1])
	}
	return out
}
