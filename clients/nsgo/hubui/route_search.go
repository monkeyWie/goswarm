package hubui

import (
	"math"
	"time"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The drawing illustrates discovery. Only the caption reflects actual dials.
func routeSearch(cx *core.Scope) core.Node {
	var phase *core.AnimatedValue
	if !ui.ReduceMotion(cx) {
		phase = core.NewAnimatedValue(cx, 0)
		cx.StartAnimation(core.ValueKeyframes(phase, core.KeyframeTiming{
			Duration: 5400 * time.Millisecond, Easing: core.BezierEasing(core.Linear), Iterations: core.Forever,
		}, core.Stops(0, 1)...), nil)
	}
	var paths [3]searchPath
	for i := range paths {
		paths[i] = makeSearchPath(phase, i)
	}
	tracks := core.Canvas{TestID: "route-search", Style: core.Style{Width: core.Pt(156), Height: core.Pt(60)}, Draw: func(d *core.Drawing, _ core.Size) {
		c := palette(cx)
		d.SetLineCap(core.CapRound)
		for i := range paths {
			paths[i].draw(d, c.mutedText, c.brand)
		}
	}}
	return core.View{TestID: "connection-loading", Role: core.RoleStatus, Label: locales.For(cx).NetworkChecking(),
		Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
			controllerGlyph(cx), tracks, glyph(cx, lucide.Monitor, 26),
		}}
}

type searchPoint struct {
	x, y   float32
	motion core.AnimatedNode
}

type searchPath struct {
	controls        [7]searchPoint
	joins           [6]searchPoint
	head, near, far core.AnimatedNode
}

func makeSearchPath(phase *core.AnimatedValue, index int) searchPath {
	var path searchPath
	// Superimpose waves at different speeds. Sample once, leaving all motion
	// to the platform clock. Integer cycles keep the seam continuous.
	const steps = 60
	var times [steps + 1]float64
	for j := range times {
		times[j] = float64(j) / steps
	}
	lane := float64(index - 1)
	for i, x := range [...]float32{16, 34, 53, 78, 99, 119, 141} {
		u := float64(x-4) / 148
		var heights [steps + 1]float64
		for j, t := range times {
			a := 2 * math.Pi * t
			heights[j] = 30 + 6*lane + 12*math.Sin(8*u-2*a+2.3*lane) +
				7*math.Sin(14*u+3*a-1.2*lane) + 4*math.Cos(21*u-5*a+lane)
		}
		point := searchPoint{x: x, y: float32(heights[0])}
		if phase != nil {
			point.motion = core.Interpolate(phase, core.Interpolation{Input: times[:], Output: heights[:]})
		}
		path.controls[i] = point
		if i == 0 {
			continue
		}
		// Joining at the midpoint keeps both tangents aligned as the path bends.
		prev := path.controls[i-1]
		join := searchPoint{x: (point.x + prev.x) / 2, y: (point.y + prev.y) / 2}
		if phase != nil {
			join.motion = core.Mul(core.Add(prev.motion, point.motion), core.Constant(.5))
		}
		path.joins[i-1] = join
	}
	if phase != nil {
		// Stagger two passes per path. Keep the dash phase positive on Apple
		// renderers by starting one whole dash period ahead.
		lap := core.Mod(core.Add(core.Mul(phase, core.Constant(2)), core.Constant(1.14-float64(index)/3)), core.Constant(1))
		path.head = core.Interpolate(lap, core.Interpolation{
			Input: []float64{0, .10, .24, .34, .44, 1}, Output: []float64{300, 264, 182, 132, 68, 68},
		})
		path.near = core.Add(path.head, core.Constant(15))
		path.far = core.Add(path.head, core.Constant(28))
	}
	return path
}

func (p *searchPath) draw(d *core.Drawing, line, accent core.Color) {
	d.Save().BeginPath().MoveTo(4, 30)
	for i, control := range p.controls {
		end := searchPoint{x: 152, y: 30}
		if i < len(p.joins) {
			end = p.joins[i]
		}
		d.QuadTo(control.x, control.y, end.x, end.y).Bind(core.ArgY1, control.motion).Bind(core.ArgY, end.motion)
	}
	d.SetStrokeColor(line.Faded(.42)).SetLineWidth(1.4).Stroke()
	if p.head != nil {
		// Stroke the same path again so the pulse and its tail always follow
		// the moving curve, even as its length changes.
		d.SetLineDashOffset(0).Bind(core.ArgW, p.far)
		d.SetStrokeColor(accent.Faded(.14)).SetLineWidth(2).SetLineDash(28, 272).Stroke()
		d.SetLineDashOffset(0).Bind(core.ArgW, p.near)
		d.SetStrokeColor(accent.Faded(.38)).SetLineWidth(2.3).SetLineDash(15, 285).Stroke()
		d.SetLineDashOffset(0).Bind(core.ArgW, p.head)
		d.SetStrokeColor(accent).SetLineWidth(6).SetLineDash(.1, 299.9).Stroke()
	}
	d.Restore()
}
