package hubui

import (
	"math"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Scenes have no controller, API or session handles. Their coordinates are
// local to the illustration and all times are fractions of its loop.
type tourScene struct {
	cx    *core.Scope
	c     tones
	l     locales.Messages
	phase core.AnimatedNode
}

func (s tourScene) tween(times, values []float64) core.AnimatedNode {
	return core.Interpolate(s.phase, core.Interpolation{Input: times, Output: values, Extrapolate: core.ExtrapolateClamp})
}

func (s tourScene) between(start, end float64) core.AnimatedNode {
	return s.tween([]float64{start, start + .035, end - .035, end}, []float64{0, 1, 1, 0})
}

func (s tourScene) reveal(at float64) *core.AnimatedStyle {
	return &core.AnimatedStyle{Opacity: s.between(at, 1), TranslateY: s.tween([]float64{at, at + .025, at + .06}, []float64{7, 2, 0})}
}

func tourBox(x, y, w, h core.Points) core.Style {
	return core.Style{Position: core.Absolute, Left: core.Pt(x), Top: core.Pt(y), Width: core.Pt(w), Height: core.Pt(h), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
}

func tourLayer(st core.Style, children ...core.Node) core.View {
	return core.View{Style: st, Children: children}
}

func (s tourScene) paper(x, y, w, h core.Points) core.Style {
	st := tourBox(x, y, w, h)
	st.Background, st.BorderColor, st.BorderWidth, st.CornerRadius = s.c.elevated, ui.Mix(s.c.border, s.c.foreground, .06), 1, 14
	st.Shadows = []core.BoxShadow{ui.Shadow(0, 8, 22, 0, ui.Black(choose[float32](s.cx.Dark(), .24, .08))), ui.Shadow(0, 1, 3, 0, ui.Black(.06))}
	return st
}

func (s tourScene) text(value string, size core.Points, bold bool) core.Text {
	t := core.Text{Content: value, MaxLines: 1, AdjustsFontSizeToFit: true, MinimumFontScale: .6,
		Style: core.Style{FontSize: size, LineHeight: size * 1.4, Color: s.c.foreground, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}
	if bold {
		t.Style.FontWeight = core.FontWeightSemibold
	}
	return t
}

func (s tourScene) code(value string) core.Text {
	t := s.text(value, 12, false)
	t.Style.FontFamily = codeFont(s.cx)
	t.Style.Color = s.c.readingText
	return t
}

func (s tourScene) check() core.Node {
	return core.Icon{SVG: lucide.CircleCheck(), Style: core.Style{Width: core.Pt(17), Height: core.Pt(17), Color: ui.Mix(core.RGB(lightColors.brand), s.c.foreground, choose[float32](s.cx.Dark(), .12, .29))}}
}

func (s tourScene) window(x, y, w, h core.Points, title string, body ...core.Node) core.Node {
	st := s.paper(x, y, w, h)
	st.Overflow = core.Hidden
	bar := tourBox(0, 0, w-2, 34)
	bar.Background = s.c.sidebar
	bar.Borders.Bottom, bar.BorderColor = 1, s.c.border
	dots := tourBox(12, 0, 30, 34)
	dots.Direction, dots.Gap = core.Row, 4
	var controls []core.Node
	for range 3 {
		controls = append(controls, tourLayer(core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: s.c.mutedText.Faded(.42)}))
	}
	header := tourLayer(bar, tourLayer(dots, controls...), s.text(title, 12, true))
	return tourLayer(st, append([]core.Node{header}, body...)...)
}

// A clipped strip reveals progress without laying out the scene per frame.
func (s tourScene) progress(x, y, w core.Points, start, end float64) core.Node {
	track := tourBox(x, y, w, 4)
	track.Background, track.Overflow, track.CornerRadius = s.c.border, core.Hidden, 2
	bar := tourBox(0, 0, w, 4)
	bar.Background, bar.CornerRadius = s.c.brand, 2
	bar.Animated = &core.AnimatedStyle{TranslateX: s.tween([]float64{start, end, .965, 1}, []float64{-float64(w), 0, 0, float64(w)})}
	return tourLayer(track, tourLayer(bar))
}

// Both scenes use the same agents, assignments and computers.
type tourAgent struct {
	id, name, platform, device, task, prompt, result, file string
}

func (s tourScene) team() []tourAgent {
	return []tourAgent{
		{"codex-app", "Codex", "apple", "MacBook Pro", s.l.TourDevelop(), s.l.TourPrompt(), s.l.TourLoginDone(), "Login.tsx"},
		{"claude-code", "Claude Code", "windows", "Windows", s.l.TourDesign(), s.l.TourDesignPrompt(), s.l.TourDesignDone(), "Login.css"},
		{"antigravity", "Antigravity", "apple", "Mac mini", s.l.TourTests(), s.l.TourTestPrompt(), s.l.TourTestDone(), "Login.test.ts"},
	}
}

func (s tourScene) deviceLabel(e tourAgent) core.Node {
	name := s.text(e.device, 11, false)
	name.Style.Color = s.c.readingText
	return tourLayer(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, identityGlyph(s.cx, e.platform, 11), name)
}

func (s tourScene) agents() []core.Node {
	rail := tourBox(0, 34, 145, 174)
	rail.Background, rail.Borders.Right, rail.BorderColor = s.c.sidebar, 1, s.c.border
	pill := tourBox(8, 8, 128, 48)
	pill.Background, pill.CornerRadius = ui.Mix(s.c.sidebar, s.c.foreground, .115), 9
	pill.Animated = &core.AnimatedStyle{TranslateY: s.tween([]float64{.285, .326, .62, .66, .95, 1}, []float64{0, 54, 54, 108, 108, 0})}
	sidebar := tourLayer(rail, tourLayer(pill))
	body := []core.Node{}
	for i, e := range s.team() {
		st := tourBox(9, 8+54*core.Points(i), 126, 48)
		st.Direction, st.JustifyContent, st.Padding.Left, st.Gap = core.Row, core.JustifyStart, 9, 8
		sidebar.Children = append(sidebar.Children, tourLayer(st, agentGlyph(s.cx, e.id, 19), tourLayer(core.Style{Gap: 1, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}, s.text(e.name, 12, true), s.deviceLabel(e))))

		start := float64(i) / 3
		panel := tourBox(145, 34, 280, 174)
		panel.Animated = &core.AnimatedStyle{Opacity: s.between(start-.012, start+.327), TranslateY: s.tween([]float64{start, start + .045}, []float64{6, 0})}
		prompt := tourBox(15, 17, 250, 30)
		prompt.AlignItems = core.AlignEnd
		bubble := core.Style{Background: s.c.muted, Padding: core.Symmetric(7, 12), CornerRadius: 12, MaxWidth: core.Pct(100)}
		response := tourBox(17, 65, 247, 26)
		response.Direction, response.Gap, response.JustifyContent = core.Row, 8, core.JustifyStart
		response.Animated = s.reveal(start + .05)
		file := tourBox(45, 103, 212, 44)
		file.Direction, file.Gap, file.Padding, file.CornerRadius = core.Row, 8, core.Symmetric(6, 10), 9
		file.BorderWidth, file.BorderColor = 1, s.c.border
		file.Animated = s.reveal(start + .104)
		body = append(body, tourLayer(panel,
			tourLayer(prompt, tourLayer(bubble, s.text(e.prompt, 13, false))),
			tourLayer(response, agentGlyph(s.cx, e.id, 20), s.text(e.result, 13, true)),
			tourLayer(file, glyph(s.cx, lucide.FileCode, 16), s.code(e.file), spacer(), s.check()),
		))
	}
	return []core.Node{s.window(46, 24, 428, 210, "Goswarm", append(body, sidebar)...)}
}

func (s tourScene) remote() []core.Node {
	command := tourBox(16, 55, 222, 38)
	command.Direction, command.Gap, command.Background, command.CornerRadius = core.Row, 9, s.c.muted, 8
	desktop := []core.Node{tourLayer(command, glyph(s.cx, lucide.Terminal, 16), s.code("npm test")), s.progress(20, 149, 214, .51, .77)}
	for _, step := range []struct {
		start, end float64
		text       string
		icon       core.Node
	}{
		{-.04, .22, s.l.TourPreparing(), agentGlyph(s.cx, "codex-app", 17)},
		{.20, .52, s.l.TourWaiting(), glyph(s.cx, lucide.ShieldQuestionMark, 17)},
		{.50, .78, s.l.TourTesting(), agentGlyph(s.cx, "codex-app", 17)},
		{.76, 1, s.l.TourTestDone(), s.check()},
	} {
		status := tourBox(12, 104, 230, 32)
		status.Animated = &core.AnimatedStyle{Opacity: s.between(step.start, step.end)}
		desktop = append(desktop, tourLayer(status, row(step.icon, s.text(step.text, 13, true))))
	}
	phone := s.paper(338, 10, 146, 238)
	phone.CornerRadius, phone.BorderWidth, phone.BorderColor = 24, 3, s.c.readingText
	notch := tourBox(51, 8, 38, 6)
	notch.Background, notch.CornerRadius = s.c.readingText, 4
	home := tourBox(47, 219, 46, 3)
	home.Background, home.CornerRadius = s.c.mutedText, 2
	question := tourBox(8, 82, 124, 120)
	question.Animated = s.reveal(.21)
	approve := tourBox(8, 70, 108, 33)
	approve.Background, approve.CornerRadius = s.c.foreground, 9
	approve.Animated = &core.AnimatedStyle{Scale: s.tween([]float64{.425, .46, .5}, []float64{1, .9, 1}), Opacity: s.between(0, .51)}
	cta := s.text(s.l.ApprovalAllowOnce(), 12, true)
	cta.Style.Color = s.c.background
	done := tourBox(8, 70, 108, 33)
	done.Background, done.CornerRadius, done.Animated = s.c.brand.Faded(.17), 9, s.reveal(.495)
	tap := tourBox(72, 78, 24, 24)
	tap.CornerRadius, tap.Background, tap.BorderWidth, tap.BorderColor = 12, s.c.background.Faded(.52), 2, s.c.brand
	tap.Animated = &core.AnimatedStyle{Scale: s.tween([]float64{.39, .46, .53}, []float64{1, .7, 1.8}), Opacity: s.between(.37, .53)}
	return []core.Node{
		s.window(24, 36, 256, 184, "Codex", desktop...),
		s.connector(278, 128, 339, 128, .13, .24),
		s.connector(339, 128, 278, 128, .48, .59),
		tourLayer(phone, tourLayer(notch), tourLayer(home), tourLayer(tourBox(0, 28, 140, 48), compactBrandMark(s.cx, 26), s.text("Goswarm", 12, true)),
			tourLayer(question, tourLayer(tourBox(0, 6, 124, 22), s.text(s.l.TourApproval(), 13, true)),
				tourLayer(tourBox(0, 30, 124, 24), s.code("npm test")), tourLayer(approve, cta), tourLayer(done, row(s.check(), s.text(s.l.TourApproved(), 12, true))), tourLayer(tap))),
	}
}

// Send a pulse along a curve, keeping the same path for the track and head.
func (s tourScene) connector(x, y, toX, toY float32, start, end float64) core.Node {
	length := math.Hypot(float64(toX-x), float64(toY-y))
	offset := s.tween([]float64{start, end}, []float64{410, 400 - length - 12})
	return core.Canvas{Style: tourBox(0, 0, 520, 256), Draw: func(d *core.Drawing, _ core.Size) {
		mid := (y + toY) / 2
		d.BeginPath().MoveTo(x, y).CubicTo(x, mid, toX, mid, toX, toY)
		d.SetLineWidth(1.5).SetStrokeColor(s.c.mutedText.Faded(.35)).Stroke()
		d.SetLineCap(core.CapRound).SetLineDash(1, 399).SetLineDashOffset(0).Bind(core.ArgW, offset)
		d.SetLineWidth(7).SetStrokeColor(s.c.brand).Stroke()
	}}
}

func (s tourScene) swarm() []core.Node {
	prompt := s.paper(139, 9, 242, 46)
	prompt.Direction, prompt.Gap = core.Row, 10
	result := s.paper(161, 207, 198, 40)
	result.Direction, result.Gap, result.Animated = core.Row, 8, s.reveal(.79)
	nodes := []core.Node{}
	var cards []core.Node
	team := s.team()
	for i, member := range []tourAgent{team[1], team[0], team[2]} {
		x := float32(96 + i*164)
		start := .14 + float64(i)*.085
		end := start + .34
		nodes = append(nodes, s.connector(260, 54, x, 86, start-.12, start+.03), s.connector(x, 174, 260, 210, end, end+.15))
		card := s.paper(core.Points(x)-76, 84, 152, 92)
		card.Animated = &core.AnimatedStyle{Opacity: s.tween([]float64{start - .04, start, .965, 1}, []float64{.58, 1, 1, .58})}
		status := tourBox(122, 11, 18, 18)
		status.Animated = s.reveal(end)
		line := tourBox(11, 9, 108, 22)
		line.Direction, line.Gap, line.JustifyContent = core.Row, 7, core.JustifyStart
		device := tourBox(12, 32, 126, 18)
		device.AlignItems = core.AlignStart
		role := tourBox(12, 52, 126, 18)
		role.AlignItems = core.AlignStart
		cards = append(cards, tourLayer(card, tourLayer(line, agentGlyph(s.cx, member.id, 17), s.text(member.name, 12, true)),
			tourLayer(status, s.check()), tourLayer(device, s.deviceLabel(member)), tourLayer(role, s.text(member.task, 12, false)), s.progress(12, 76, 126, start, end)))
	}
	nodes = append(nodes, cards...)
	return append(nodes, tourLayer(prompt, compactBrandMark(s.cx, 20), s.text(s.l.TourPrompt(), 14, true)), tourLayer(result, s.check(), s.text(s.l.TourLoginDone(), 13, true)))
}

func (s tourScene) link() []core.Node {
	device := func(x core.Points, name string, icon func() *core.SVG, desc, complete, file string, start, end float64) core.Node {
		card := s.paper(x, 32, 168, 166)
		header := tourBox(0, 14, 166, 28)
		header.Direction, header.Gap = core.Row, 8
		task := tourBox(8, 88, 150, 26)
		task.Direction, task.Gap = core.Row, 6
		check := tourBox(135, 21, 16, 16)
		check.Animated = s.reveal(end)
		label := tourBox(10, 53, 146, 24)
		label.Animated = &core.AnimatedStyle{Opacity: s.between(-.04, end)}
		built := tourBox(10, 53, 146, 24)
		built.Animated = s.reveal(end - .02)
		return tourLayer(card, tourLayer(header, glyph(s.cx, icon, 19), s.text(name, 14, true)), tourLayer(check, s.check()),
			tourLayer(label, s.text(desc, 13, false)), tourLayer(built, s.text(complete, 13, false)),
			tourLayer(task, glyph(s.cx, lucide.FileArchive, 15), s.code(file)), s.progress(18, 132, 130, start, end))
	}
	transfer := func(from, to float64, y core.Points, icon func() *core.SVG, start, end float64) core.Node {
		tile := s.paper(0, y-16, 32, 32)
		tile.CornerRadius = 9
		tile.Animated = &core.AnimatedStyle{Opacity: s.between(start, end), TranslateX: s.tween([]float64{start, end}, []float64{from - 16, to - 16})}
		return tourLayer(tile, glyph(s.cx, icon, 17))
	}
	result := s.paper(168, 211, 184, 38)
	result.Direction, result.Gap, result.Animated = core.Row, 7, s.reveal(.825)
	return []core.Node{
		tourLayer(tourBox(182, 103, 156, 1.5).Merge(core.Style{Background: s.c.mutedText.Faded(.32)})),
		tourLayer(tourBox(182, 155, 156, 1.5).Merge(core.Style{Background: s.c.mutedText.Faded(.32)})),
		tourLayer(tourBox(308, 86, 38, 36), glyph(s.cx, lucide.ChevronRight, 16)), tourLayer(tourBox(174, 138, 38, 36), glyph(s.cx, lucide.ChevronLeft, 16)),
		transfer(184, 336, 103, lucide.FileArchive, .08, .35), transfer(336, 184, 155, lucide.Package, .63, .84),
		device(20, "Mac", lucide.Laptop, s.l.TourTransfer(), s.l.TourSent(), "login.zip", .06, .35),
		device(332, "Windows", lucide.Monitor, s.l.TourBuild(), s.l.TourBuilt(), "login.exe", .35, .63),
		tourLayer(result, s.check(), s.text(s.l.TourReceived(), 13, true)),
	}
}

// Keep the conversation and composer mounted through the whole reservation.
// Only the message's placement changes: draft, queued row, then sent bubble.
func (s tourScene) quota() []core.Node {
	const reset = "14:00"
	message := s.l.TourContinue()
	before := func(at float64) *core.AnimatedStyle {
		return &core.AnimatedStyle{Opacity: s.between(-.04, at)}
	}
	clock := tourBox(384, 0, 65, 34)
	now, later := clock, clock
	now.Animated, later.Animated = before(.75), s.reveal(.74)
	user := func(value string) core.Node {
		return tourLayer(core.Style{Padding: core.Symmetric(7, 12), Background: s.c.muted, CornerRadius: 13}, s.text(value, 13, false))
	}
	prompt := tourBox(16, 44, 424, 34)
	prompt.AlignItems = core.AlignEnd
	reply := tourBox(20, 85, 416, 25)
	reply.Direction, reply.JustifyContent, reply.Gap = core.Row, core.JustifyStart, 8
	limit := tourBox(18, 126, 420, 34)
	limit.Animated = before(.48)
	hint := s.text(s.l.TourLimit(), 12, false)
	hint.Style.Color = s.c.mutedText

	// Mirror the clock send button and the editable row above the input.
	composer := tourBox(14, 178, 428, 52)
	composer.Background, composer.CornerRadius, composer.BorderWidth, composer.BorderColor = s.c.elevated, 14, 1, ui.Mix(s.c.border, s.c.foreground, .1)
	draft := tourBox(40, 0, 378, 50)
	draft.Direction, draft.Animated = core.Row, before(.49)
	send := core.Style{Width: core.Pt(32), Height: core.Pt(32), CornerRadius: 16, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Background: s.c.foreground}
	send.Animated = &core.AnimatedStyle{Scale: s.tween([]float64{.13, .175, .205}, []float64{1, .82, 1})}
	empty := draft
	empty.Animated = s.reveal(.48)
	placeholder := s.text(s.l.MessageInputPlaceholder(), 13, false)
	placeholder.Style.Color = s.c.mutedText
	idle := send
	idle.Animated, idle.Background = nil, s.c.muted
	input := tourLayer(composer,
		tourLayer(tourBox(6, 0, 32, 50), glyph(s.cx, lucide.Plus, 17)),
		tourLayer(draft, s.text(message, 13, false), spacer(), tourLayer(send, core.Icon{SVG: lucide.ClockArrowUp(), Style: core.Style{Width: core.Pt(19), Height: core.Pt(19), Color: s.c.background}})),
		tourLayer(empty, placeholder, spacer(), tourLayer(idle, glyph(s.cx, lucide.ArrowUp, 17))))
	queued := tourBox(15, 125, 426, 43)
	queued.Direction, queued.Padding, queued.Gap = core.Row, core.Symmetric(0, 12), 8
	queued.Background, queued.CornerRadius = s.c.muted, 10
	queued.Animated = &core.AnimatedStyle{Opacity: s.between(.49, .755), TranslateY: s.tween([]float64{.49, .54, .72, .755}, []float64{16, 0, 0, -5})}
	sent := tourBox(16, 122, 424, 40)
	sent.Direction, sent.JustifyContent, sent.Gap = core.Row, core.JustifyEnd, 8
	sent.Animated = s.reveal(.755)
	receipt := s.text(s.l.TourSentAt(), 12, false)
	receipt.Style.Color = s.c.mutedText
	return []core.Node{s.window(31, 6, 458, 244, "Codex",
		tourLayer(now, s.code("13:59")), tourLayer(later, s.code(reset)),
		tourLayer(prompt, user(s.l.TourPrompt())),
		tourLayer(reply, agentGlyph(s.cx, "codex-app", 19), s.text(s.l.TourLoginDone(), 13, false)),
		tourLayer(limit, row(glyph(s.cx, lucide.CircleAlert, 14), hint)),
		input,
		tourLayer(queued, glyph(s.cx, lucide.Clock, 15), s.text(s.l.QuotaWaiting(reset), 12, true), s.text(message, 13, false), spacer(), glyph(s.cx, lucide.Pencil, 14), glyph(s.cx, lucide.X, 15)),
		tourLayer(sent, s.check(), receipt, user(message)),
		s.quotaConfirmation(reset))}
}

func (s tourScene) quotaConfirmation(reset string) core.Node {
	overlay := tourBox(0, 0, 456, 242)
	overlay.Background = ui.Black(.23)
	overlay.Animated = &core.AnimatedStyle{Opacity: s.between(.185, .505)}
	dialog := s.paper(59, 51, 338, 140)
	dialog.Animated = &core.AnimatedStyle{Scale: s.tween([]float64{.185, .225, .47, .505}, []float64{.95, 1, 1, .97})}
	title := tourBox(16, 13, 304, 24)
	title.AlignItems = core.AlignStart
	body := tourBox(16, 40, 304, 42)
	body.AlignItems = core.AlignStart
	explanation := s.text(s.l.QuotaSendTime(reset), 13, false)
	explanation.MaxLines = 2
	explanation.Style.Color = s.c.readingText
	confirm := tourBox(236, 92, 84, 32)
	confirm.Background, confirm.CornerRadius = s.c.foreground, 9
	confirm.Animated = &core.AnimatedStyle{Scale: s.tween([]float64{.416, .452, .485}, []float64{1, .9, 1})}
	ok := s.text(s.l.QuotaConfirm(), 13, true)
	ok.Style.Color = s.c.background
	return tourLayer(overlay, tourLayer(dialog,
		tourLayer(title, row(glyph(s.cx, lucide.Clock, 16), s.text(s.l.QuotaSendTitle(), 15, true))),
		tourLayer(body, explanation),
		tourLayer(tourBox(154, 92, 76, 32), s.text(s.l.QuotaDismiss(), 13, false)), tourLayer(confirm, ok)))
}
