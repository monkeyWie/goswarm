package hubui

import (
	"github.com/monkeyWie/goswarm/internal/brandicons"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// Use the same recognizable brand silhouettes as the website.
var brandLogos = func() map[string]*core.SVG {
	logos := map[string]*core.SVG{}
	for key, path := range brandicons.Paths() {
		logos[key] = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="` + path + `"/></svg>`))
	}
	logos["google"] = core.MustParseSVG(brandicons.GoogleSVG())
	logos["chromium"] = logos["chrome"]
	return logos
}()

func swarmIcon() *core.SVG { return brandLogos["swarm"] }

var tierLogos = func() map[int64]*core.SVG {
	logos := map[int64]*core.SVG{}
	for level, path := range brandicons.TierPaths() {
		if level == 0 {
			continue
		}
		logos[level] = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="` + path + `"/></svg>`))
	}
	return logos
}()

func planMark(level int64) func() *core.SVG {
	svg := tierLogos[level]
	if svg == nil {
		return nil
	}
	return func() *core.SVG { return svg }
}

func (s *State) upgradeMark() func() *core.SVG { return planMark(100) }

// Free and Pro have immutable IDs and levels. Only paid tiers have artwork.
func markLevel(id string, level int64) int64 {
	switch id {
	case "free":
		return 0
	case "pro":
		return 100
	}
	if level <= 0 {
		return -1
	}
	return level
}

func (s *State) currentMarkLevel() int64 {
	return markLevel(str(s.accountStatus, "plan"), number(s.accountStatus, "planLevel"))
}

func (s *State) currentMark() func() *core.SVG {
	return planMark(s.currentMarkLevel())
}

func compactBrandMark(cx *core.Scope, size core.Points) core.Node {
	return core.Icon{SVG: brandLogos["goswarm"],
		Style:     core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.Shrink(0)},
		StyleFunc: func() core.Style { return core.Style{Color: palette(cx).readingText} }}
}

var agentLogos = func() map[string]*core.SVG {
	logos := map[string]*core.SVG{}
	for id, svg := range brandicons.AgentSVGs() {
		logos[id] = core.MustParseSVG(svg)
	}
	return logos
}()

func agentIcon(providerID string) *core.SVG {
	if svg := agentLogos[providerID]; svg != nil {
		return svg
	}
	return lucide.Bot()
}

func agentGlyph(cx *core.Scope, providerID string, size core.Points) core.Node {
	return glyph(cx, func() *core.SVG { return agentIcon(providerID) }, size)
}
