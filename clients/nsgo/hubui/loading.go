package hubui

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

const loadingRingPeriod = 1400 * time.Millisecond

// One platform animation drives every mounted ring in this workspace. New or
// recycled rows join its current angle instead of starting another revolution.
type loadingMotion struct {
	rotation *core.AnimatedValue
	users    *core.Signal[int]
}

func newLoadingMotion(cx *core.Scope) *loadingMotion {
	m := &loadingMotion{rotation: core.NewAnimatedValue(cx, 0), users: core.NewSignal(cx, 0)}
	period := core.NewMemo(cx, func() time.Duration {
		if m.users.Get() == 0 {
			return 0
		}
		if cx.Env().ReduceMotion() {
			return reducedRingPeriod
		}
		return loadingRingPeriod
	})
	cx.Effect(func() {
		// A change in the number of mounted rings must not reset the clock.
		if duration := period.Get(); duration > 0 {
			cx.StartAnimation(core.ValueKeyframes(m.rotation, core.KeyframeTiming{Duration: duration, Iterations: core.Forever}, core.Stops(0, 360)...), nil)
		} else {
			m.rotation.Set(0)
		}
	})
	return m
}

// join binds a mounted indicator to the workspace's reduced-motion-aware clock.
func (m *loadingMotion) join(cx *core.Scope) *core.AnimatedStyle {
	m.users.Update(func(n int) int { return n + 1 })
	cx.Cleanup(func() { m.users.Update(func(n int) int { return n - 1 }) })
	return &core.AnimatedStyle{Rotate: m.rotation}
}

var loadingMotionKey = core.NewKey[*loadingMotion]("hubui-loading-motion", nil)

type loadingRing struct {
	labelFunc func() string
	tint      func() core.Color
	motion    *loadingMotion
	id, label string
	size      core.Points
}

func (s *State) loadingRing(id, label string, size core.Points) core.Node {
	return loadingRing{motion: s.loadingMotion, id: id, label: label, size: size}
}

func (r loadingRing) Render(cx *core.Scope) core.Node {
	if r.motion == nil {
		r.motion = loadingMotionKey.Use(cx)
		if r.motion == nil {
			// Standalone surfaces can render before a workspace exists.
			r.motion = newLoadingMotion(cx)
		}
	}
	// Preserve NSGo's indeterminate progress semantics and ring geometry, with
	// neutral ink and the shared native rotation binding.
	return base.Progress{TestID: r.id, Label: r.label, LabelFunc: r.labelFunc, Indeterminate: func() bool { return true },
		TrackStyle: core.Style{Display: core.DisplayNone},
		Style:      core.Style{Width: core.Pt(r.size), Height: core.Pt(r.size), FlexShrink: core.Shrink(0), Animated: r.motion.join(cx)},
		Children: []core.Node{core.Canvas{Style: core.Style{FlexGrow: 1}, Draw: func(d *core.Drawing, size core.Size) {
			diameter := float32(min(size.Width, size.Height))
			if diameter <= 0 {
				return
			}
			c := palette(cx)
			track, ink := c.border, c.mutedText
			if r.tint != nil {
				ink = r.tint()
				track = ink.Faded(.22)
			}
			width := min(diameter/10, 3)
			radius := (diameter - width) / 2
			x, y := float32(size.Width)/2, float32(size.Height)/2
			d.SetLineWidth(width).SetLineCap(core.CapRound)
			d.BeginPath().Arc(x, y, radius, 0, 2*math.Pi, false).SetStrokeColor(track).Stroke()
			d.BeginPath().Arc(x, y, radius, -math.Pi/2, 0, false).SetStrokeColor(ink).Stroke()
		}}}}
}
