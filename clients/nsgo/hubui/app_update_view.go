//go:build windows || linux || (darwin && !ios)

package hubui

import (
	"fmt"
	"math"
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (u *appUpdates) summary(cx *core.Scope) string {
	l := locales.For(cx)
	switch u.phase.Get() {
	case updateChecking:
		return l.UpdateChecking()
	case updateCurrent:
		return l.UpdateCurrent()
	case updateUnavailable:
		return l.UpdateUnavailable()
	case updateStore:
		return l.UpdateStore()
	case updateCheckFailed:
		return l.UpdateCheckFailed()
	case updateOffered:
		return l.UpdateAvailable(u.version())
	case updateDownloading:
		return l.UpdateDownloading()
	case updateDownloadFailed:
		return l.UpdateDownloadFailed()
	case updateReady:
		return l.UpdateReady()
	case updateInstalling:
		return l.UpdateInstalling()
	case updateInstallFailed:
		return l.UpdateInstallFailed()
	case updateStarted:
		if u.preview {
			return l.UpdatePreviewDone()
		}
		return l.UpdateInstallingDone()
	}
	return ""
}

func (u *appUpdates) version() string { return "v" + strings.TrimPrefix(u.release.Version, "v") }

func (s *State) updateSettings(cx *core.Scope) core.Node {
	u, l := &s.updates, locales.For(cx)
	check := core.Dynamic(func(cx *core.Scope) core.Node {
		phase := u.phase.Get()
		title := l.UpdateCheck()
		if phase >= updateOffered {
			title = l.UpdateNotes()
		}
		var hint core.Node
		if phase != updateIdle {
			status := label(cx, u.summary(cx), 12, true)
			status.Role = core.RoleStatus
			hint = status
		}
		v := settingsAction(cx, "settings-check-updates", title, lucide.RefreshCw, hint, func() {
			if u.phase.GetUntracked() >= updateOffered {
				s.openSettingsDialog("app-update")
			} else {
				s.cx.Run(func() { u.find(s.cx, false) })
			}
		})
		if phase == updateChecking {
			v.Disabled = func() bool { return true }
			v.Busy = v.Disabled
			v.Children[2] = loadingRing{label: l.UpdateChecking(), size: 16}
		}
		if phase == updateUnavailable {
			return core.Group{v, settingsAction(cx, "update-manual", l.SessionsDownloadPage(), lucide.ArrowUpRight, nil, func() { cx.OpenURL("https://goswarm.ai/download", nil) })}
		}
		return v
	})
	if updatePreviewBuild != "true" || canCheckUpdates(cx) {
		return check
	}
	return core.Group{check, core.Dynamic(func(cx *core.Scope) core.Node {
		u.phase.Get()
		title := choose(u.preview, l.UpdatePreviewEnd(), l.UpdatePreviewStart())
		return settingsAction(cx, "settings-update-preview", title, lucide.CirclePlay, label(cx, l.UpdatePreviewHint(), 12, true), func() {
			u.togglePreview()
			if u.preview {
				s.settingsSection, s.dialogReturn = "", ""
				s.closeDialog()
				s.sidebarHidden.Set(false)
				if s.width.GetUntracked() < compactBreakpoint {
					s.mobileSidebarOpen.Set(true)
				}
			}
		})
	})}
}

func (u *appUpdates) percent(cx *core.Scope) float32 {
	return min(100, 100*float32(u.loaded(cx))/float32(max(1, u.release.Size)))
}

func (u *appUpdates) ring(cx *core.Scope) core.Node {
	return base.Progress{TestID: "sidebar-update-progress", Label: locales.For(cx).UpdateDownloading(),
		Value: func() float32 { return u.percent(cx) }, TrackStyle: core.Style{Display: core.DisplayNone},
		Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), FlexShrink: core.NoShrink},
		Children: []core.Node{core.Canvas{Style: fill, Draw: func(d *core.Drawing, size core.Size) {
			x, y := float32(size.Width)/2, float32(size.Height)/2
			r := min(x, y) - 1
			if r <= 0 {
				return
			}
			ink := palette(cx).brand
			d.SetLineWidth(2).SetLineCap(core.CapRound)
			d.BeginPath().Arc(x, y, r, 0, 2*math.Pi, false).SetStrokeColor(ink.Faded(.2)).Stroke()
			if p := u.percent(cx); p > 0 {
				const start = -math.Pi / 2
				d.BeginPath().Arc(x, y, r, start, start+2*math.Pi*p/100, false).SetStrokeColor(ink).Stroke()
			}
		}}}}
}

func (s *State) sidebarUpdate(cx *core.Scope) core.Node {
	u := &s.updates
	return core.Dynamic(func(cx *core.Scope) core.Node {
		phase := u.phase.Get()
		if phase < updateOffered {
			return nil
		}
		icon := lucide.CircleArrowUp
		switch phase {
		case updateReady, updateStarted:
			icon = lucide.CircleCheck
		case updateDownloadFailed, updateInstallFailed:
			icon = lucide.RefreshCw
		}
		v := sidebarIconButton(cx, "sidebar-update", u.summary(cx), icon, func() { s.dialog.Set("app-update") })
		v.Ref = &u.sidebar
		switch phase {
		case updateDownloading:
			v.Children = []core.Node{u.ring(cx)}
		case updateInstalling:
			v.Children = []core.Node{loadingRing{label: v.Label, size: 16}}
		default:
			v.StyleFunc = func() core.Style { return pressStyle(cx).Merge(core.Style{Color: palette(cx).brand}) }
		}
		return v
	})
}

func (u *appUpdates) notes(cx *core.Scope) core.Node {
	l := locales.For(cx)
	body := u.release.Notes.Markdown
	if u.preview {
		body = l.UpdatePreviewNotes()
	}
	if body == "" {
		return label(cx, l.UpdateNotesMissing(), 13, true)
	}
	return ui.TextView{Markdown: body, Selectable: true, OpenLinks: true}
}

func (s *State) updateDialog(cx *core.Scope) core.Node {
	u, l := &s.updates, locales.For(cx)
	var top, bottom core.Ref
	collapse := func(start bool) {
		// Starting a download replaces both the footer and the sidebar icon.
		// Capture their screen positions before changing the phase.
		from, end := downloadOrigin(&top), downloadOrigin(&bottom)
		dest := downloadOrigin(&u.sidebar)
		if start {
			s.cx.Run(func() { u.download(s.cx) })
			if u.phase.GetUntracked() == updateDownloadFailed {
				return
			}
		}
		if dest == nil {
			s.closeDialog()
			return
		}
		if from != nil && end != nil && u.phase.GetUntracked() == updateDownloading {
			from.Y = (from.Y + end.Y) / 2
			s.animateDownloadTo(u.version(), lucide.CircleArrowUp, from, dest)
		}
		// Expose the sidebar even when the offer opened from Settings.
		s.settingsSection, s.dialogReturn = "", ""
		s.dialog.Set("")
	}
	close := func() {
		if u.phase.GetUntracked() == updateDownloading {
			collapse(false)
		} else {
			s.closeDialog()
		}
	}
	page := u.release.Page
	if page == "" {
		page = "https://goswarm.ai/download"
	}
	open := func() { cx.OpenURL(page, nil) }
	title := label(cx, l.UpdateNotes(), 16, false)
	title.Role = core.RoleHeader
	title.Style.FontWeight = ui.Semibold
	version := singleLine(cx, u.version, 13, true)
	heading := row(title, version, spacer())
	header := heading.(core.View)
	header.Ref = &top
	header.Style.FlexShrink = core.NoShrink
	if u.preview {
		header.Tooltip = tooltipCard(cx, label(cx, l.UpdatePreviewHint(), 12, true))
	}
	if !ui.Touch(cx) {
		header.Style.Margin = core.Edges{Top: -8, Right: -8}
		header.Children = append(header.Children, dialogCloseButton(cx, "dialog-app-update-close", close))
	}
	notes := u.notes(cx)
	if !ui.Touch(cx) {
		notes = core.Scroll{TestID: "update-notes-scroll", Style: core.Style{MaxHeight: core.Pt(max(80, min(320, cx.Env().Window().Height-208))), FlexShrink: core.Shrink(1)}, Children: []core.Node{notes}}
	}
	status := core.Dynamic(func(cx *core.Scope) core.Node {
		switch u.phase.Get() {
		case updateDownloading:
			bytes := dynamicText(cx, func() string { return formatFileSize(u.loaded(cx)) + " / " + formatFileSize(u.release.Size) }, 12, true)
			bytes.Style.FontVariant = core.FontTabularNums
			return core.Group{bytes, ui.Progress{TestID: "update-progress", Label: l.UpdateDownloading(), Value: func() float32 { return u.percent(cx) }}}
		case updateDownloadFailed, updateInstallFailed:
			return label(cx, u.summary(cx), 13, false)
		}
		return nil
	})
	footer := core.Dynamic(func(cx *core.Scope) core.Node {
		phase := u.phase.Get()
		var leading core.Node = spacer()
		text, do := l.DialogClose(), close
		switch phase {
		case updateOffered, updateDownloadFailed:
			if u.release.Size == 0 {
				text, do = l.SessionsDownloadPage(), open
				break
			}
			if !isMobile(cx) {
				hint := func() string { return choose(u.restart.Get(), l.UpdateRestartHint(), l.UpdateOnQuit()) }
				leading = core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), AlignItems: core.AlignStart},
					Tooltip:  tooltipCard(cx, dynamicText(cx, hint, 12, false)),
					Children: []core.Node{ui.Checkbox{TestID: "update-auto-restart", Text: l.UpdateRestart(), HintFunc: hint, Checked: u.restart.Get, OnChange: u.restart.Set}}}
			}
			text = l.UpdateAction()
			if phase == updateDownloadFailed {
				text = l.NetworkRetry()
			}
			do = func() { collapse(true) }
		case updateDownloading:
			leading = singleLine(cx, func() string { return fmt.Sprintf("%d%%", int(u.percent(cx))) }, 13, true)
			text = l.UpdateBackground()
		case updateReady, updateInstallFailed:
			text, do = l.UpdateRestartNow(), func() { s.cx.Run(func() { u.install(s.cx) }) }
			if phase == updateReady {
				leading = label(cx, l.UpdateLater(), 13, true)
			}
			if isMobile(cx) {
				text = l.NetworkRetry()
			}
		case updateInstalling, updateStarted:
			leading = label(cx, u.summary(cx), 13, true)
			if phase == updateStarted && u.preview {
				text, do = l.UpdatePreviewEnd(), func() { close(); u.togglePreview() }
			}
		}
		confirm := button(cx, "update-confirm", text, nil, "primary", do).(core.View)
		if ui.Touch(cx) {
			confirm.Style.MinHeight = core.Pt(44)
		}
		if isMobile(cx) && phase == updateOffered {
			confirm.Hint = l.UpdateAndroid()
		}
		return core.View{Ref: &bottom, Style: core.Style{Width: core.Pct(100), Direction: core.Row, Gap: 8, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter}, Children: []core.Node{leading, confirm}}
	})
	return modalWithHeader(cx, ui.Dialog{TestID: "dialog-app-update", Label: l.UpdateNotes() + " " + u.version(), Open: func() bool { return true },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				close()
			}
		}, Style: core.Style{Width: core.Pt(420), Gap: 12},
		Children: []core.Node{notes, status, sectionDivider(cx)}, Footer: []core.Node{footer}}, header)
}
