//go:build !js

package hubui

import (
	"testing"

	"github.com/monkeyWie/goswarm/internal/agents"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func TestBuiltInAgentsHaveIcons(t *testing.T) {
	check := func(id string) {
		t.Helper()
		if icon := agentIcon(id); icon == nil || icon == lucide.Bot() {
			t.Errorf("built-in Agent %q has no brand icon", id)
		}
	}
	check("codex-app")
	for id := range agents.Catalog(nil) {
		check(id)
	}
}

func TestCodexKnotUsesThemeForeground(t *testing.T) {
	for _, ink := range []core.Color{core.RGB(0x09090b), core.RGB(0xfafafa)} {
		var drawing core.Drawing
		drawing.SetFillColor(ink).DrawSVGIn(agentIcon("codex-app"), 0, 0, 12, 12)
		filled := false
		for _, op := range drawing.Ops {
			if drawing.OpGradient(&op) != nil || op.Kind == core.DrawFillColor && op.Color != ink {
				t.Fatal("Codex should use the single-color ChatGPT mark")
			}
			filled = filled || op.Kind == core.DrawFill
		}
		if !filled {
			t.Fatal("Codex mark has no filled path")
		}
	}
}

func TestNativeAgentArtworkRetainsBrandColors(t *testing.T) {
	for id, want := range map[string]uint32{
		"claude-code": 0xd97757, "deepseek-harness": 0x4d6bfe,
		"gemini": 0x08b962, "kiro": 0x9046ff, "muse-code": 0x0082fb, "antigravity": 0x3186ff,
	} {
		for _, ink := range []core.Color{core.RGB(0x09090b), core.RGB(0xfafafa)} {
			var drawing core.Drawing
			drawing.SetFillColor(ink).DrawSVGIn(agentIcon(id), 0, 0, 12, 12)
			found := false
			for _, op := range drawing.Ops {
				found = found || op.Color == core.RGB(want)
				if gradient := drawing.OpGradient(&op); gradient != nil {
					for _, stop := range gradient.Stops {
						found = found || stop.Color == core.RGB(want)
					}
				}
			}
			if !found {
				t.Errorf("%s lost brand color #%06x on theme ink %v", id, want, ink)
			}
		}
	}
}

func TestGoogleSignInBrandPalette(t *testing.T) {
	for _, ink := range []core.Color{core.RGB(0x1f2328), core.RGB(0xffffff)} {
		var drawing core.Drawing
		drawing.SetFillColor(ink).DrawSVGIn(brandLogos["google"], 0, 0, 20, 20)
		for _, shade := range []uint32{0x4285f4, 0x34a853, 0xfbbc05, 0xea4335} {
			seen := false
			for _, op := range drawing.Ops {
				seen = seen || op.Color == core.RGB(shade)
			}
			if !seen {
				t.Errorf("missing Google sign-in color #%06x", shade)
			}
		}
	}
}
