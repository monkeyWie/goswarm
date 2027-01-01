package hubui

import (
	"strconv"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/connectivity"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *State) deviceDialog(cx *core.Scope, id string, d ui.Dialog, close func()) core.Node {
	msgs := locales.For(cx)
	name := func() string {
		if entry := s.accountComputer(id); entry != nil {
			return deviceName(entry)
		}
		return s.environmentName(id)
	}
	title := core.Text{ContentFunc: name, Role: core.RoleHeader, MaxLines: 2, Style: ui.TypeTitle}
	status := dynamicText(cx, func() string {
		s.read()
		switch {
		case hostingBlocked(s.accountComputer(id)):
			return choose(flag(s.accountComputer(id), "disabled"), msgs.HostingOff(), msgs.HostingLimited())
		case s.connectionReady(id):
			path := connectivity.PathLabel(str(s.networkDevice(id), "path"))
			if path != "" {
				return msgs.DeviceConnected() + " · " + path
			}
			return msgs.DeviceConnected()
		case s.deviceOffline(id):
			return msgs.DeviceOffline()
		case s.connectionRecovering(id):
			return msgs.AgentConnecting()
		default:
			return msgs.DeviceDisconnected()
		}
	}, 12, true)
	status.TestID = "device-summary-status"
	icon := core.View{Style: core.Style{Width: core.Pt(42), Height: core.Pt(42), FlexShrink: core.Shrink(0), CornerRadius: 12, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		StyleFunc: func() core.Style { return core.Style{Background: palette(cx).muted} }, Children: []core.Node{s.hostGlyph(cx, id, 22)}}
	header := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
		icon, core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: []core.Node{title, status}},
	}}
	if !ui.Touch(cx) {
		header.Children = append(header.Children, dialogCloseButton(cx, d.TestID+"-close", close))
	}

	row := func(v core.View) core.View {
		v.Style.JustifyContent = core.JustifyStart
		v.Style.Gap, v.Style.MinHeight = 12, core.Pt(44)
		return v
	}
	details := row(button(cx, "device-details", msgs.DeviceConnectionDetails(), lucide.Activity, "ghost", func() {
		s.connectionDetailTarget = id
		s.dialog.Set("connection-status")
	}).(core.View))
	details.Children = append(details.Children, spacer(), glyph(cx, lucide.ChevronRight, 15))
	key := "disconnect:" + id
	disconnecting := func() bool { return s.actionPending(key) }
	connected := core.NewMemo(cx, func() bool { s.read(); return s.connectionReady(id) })
	action := core.Show{When: connected.Get, Then: func(cx *core.Scope) core.Node {
		return row(busyButton(cx, "disconnect-device", msgs.DisconnectDevice(), lucide.Unplug, "ghost", disconnecting, func() {
			s.call(key, "client.disconnect", Object{"id": id}, func(any) { s.cancelTargetCatalogue(id); close() })
		}).(core.View))
	}, Else: func(cx *core.Scope) core.Node {
		v := row(button(cx, "reconnect-device", msgs.ConnectDevice(), lucide.Plug, "ghost", func() {
			s.manualConnectDevice(id)
			close()
		}).(core.View))
		v.Disabled = func() bool { s.read(); return s.connection(id).reconnecting || disconnecting() }
		return v
	}}
	remove := row(button(cx, "forget-device", msgs.RemoveDevice(), lucide.Trash, "ghost", func() { s.dialog.Set("forget") }).(core.View))
	remove.Disabled = disconnecting
	remove.StyleFunc = func() core.Style { return pressStyle(cx).Merge(core.Style{Color: ui.ColorsOf(cx).Now().Danger}) }
	line := core.View{Style: core.Style{Height: core.Pt(1), Margin: core.Symmetric(4, 12)}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).border} }}
	d.LabelFunc = name
	d.Style.Width = core.Pt(368)
	blocked := func() bool { return hostingBlocked(s.accountComputer(id)) }
	d.Children = []core.Node{core.Show{When: blocked, Then: func(cx *core.Scope) core.Node {
		return s.hostingExplanation(cx, func() bool { return flag(s.accountComputer(id), "disabled") })
	}, Else: func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 2}, Children: []core.Node{details, s.defaultHostButton(cx, id), action, row(s.deviceCacheButton(cx, id)), line, core.Show{When: func() bool { return s.accountComputer(id) == nil }, Then: func(cx *core.Scope) core.Node { return remove }}}}
	}},
		core.Show{When: func() bool { entry := s.accountComputer(id); return entry != nil && !hostingBlocked(entry) }, Then: func(cx *core.Scope) core.Node {
			return row(busyButton(cx, "stop-hosting", msgs.HostingStop(), lucide.Power, "ghost", func() bool { return s.actionPending("hosting:" + id) }, func() { s.setHosting(id, name(), false) }).(core.View))
		}}}
	return modalWithHeader(cx, d, header)
}

func (s *State) deviceCacheButton(cx *core.Scope, id string) core.View {
	return button(cx, "device-manage-cache", locales.ManageCache(cx), lucide.HardDrive, "ghost", func() {
		s.dialog.Set("clear-cache:" + id)
	}).(core.View)
}

// Device actions can also be reached from the workspace overview.
func (s *State) openDeviceAction(kind string) {
	if s.dialog.GetUntracked() == "devices" {
		s.dialogReturn = "devices"
	}
	s.dialog.Set(kind)
}

func (s *State) devicesDialog(cx *core.Scope, d ui.Dialog, close func()) core.Node {
	cx.Effect(func() {
		s.cx.Post(s.refreshPresenceOnDemand)
	})
	l := locales.For(cx)
	d.Label = l.RemoteAccess()
	var headerActions []core.Node
	login := core.Show{When: func() bool { s.read(); return !flag(s.accountStatus, "linked") }, Then: func(cx *core.Scope) core.Node {
		return devicePanelAction(cx, "devices-login", l.SignInForDevices(), lucide.UserRound, func() { s.openDeviceAction("account") })
	}}
	actions := []core.Node{devicePanelAction(cx, "connect-device", l.ConnectWithPairingCode(), lucide.Plus, func() { s.scanned = nil; s.openDeviceAction("connect") })}
	if isMobile(cx) {
		actions = append(actions, devicePanelAction(cx, "scan-qr", l.ScanToConnect(), lucide.ScanLine, func() { s.scanned = nil; s.openDeviceAction("scan") }))
	}
	actionRow := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2}, Children: append(actions, login)}
	var listHeader []core.Node
	phoneList := ui.Touch(cx) && !s.api.CanHost()
	if phoneList {
		headerActions = []core.Node{actionRow}
	} else {
		listHeader = []core.Node{row(label(cx, l.ControlList(), 13, true), spacer(), actionRow)}
	}
	header := dialogHeader(cx, "dialog-devices-close", d.Label, close, headerActions...)
	if s.api.CanHost() {
		title := label(cx, d.Label, 17, false)
		title.Role, title.Style.FontWeight = core.RoleHeader, core.FontWeightSemibold
		heading := s.hostingHeader(cx, title)
		if !ui.Touch(cx) {
			d.Bare = true
			d.Style.CornerRadius = 20
			x := dialogCloseButton(cx, "dialog-devices-close", close)
			x.Style.Width, x.Style.Height, x.Style.MinHeight = core.Pt(28), core.Pt(28), core.Pt(28)
			x.Style.Padding, x.Style.CornerRadius = core.All(6), 14
			x.StyleFunc = func() core.Style {
				c := palette(cx)
				return pressStyle(cx).Merge(core.Style{Background: c.muted, Color: c.mutedText, Hover: &core.Style{Background: c.border, Color: c.foreground}})
			}
			heading.Children = append(heading.Children, x)
			heading.StyleFunc = func() core.Style { return core.Style{Padding: core.Symmetric(15, devicePanelInset(cx))} }
		}
		header = core.View{TestID: "dialog-devices-close-header", Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{heading, sectionDivider(cx)}}
	}
	remotes := core.NewMemoFunc(cx, func() []Object {
		s.read()
		var devices []Object
		for _, d := range s.devices {
			if str(d, "id") != control.LocalTarget && !flag(d, "local") {
				devices = append(devices, d)
			}
		}
		for _, entry := range s.accountDevices {
			if hostingBlocked(entry) {
				devices = append(devices, entry)
			}
		}
		return s.preferredFirst(devices)
	}, nil)
	list := core.View{TestID: "device-control-list", Style: core.Style{MinWidth: core.Pt(0)}, Children: append(listHeader,
		core.Show{When: func() bool { return len(remotes.Get()) == 0 }, Then: devicePanelEmpty},
		core.Each(remotes.Get, func(d Object) string { return str(d, "id") }, func(cx *core.Scope, d func() Object, index func() int) core.Node {
			id := str(d(), "id")
			name := func() string { return deviceName(d()) }
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(50), Gap: sidebarActionGap}, Children: []core.Node{
				core.Show{When: func() bool { return index() > 0 }, Then: deviceRowDivider},
				core.View{TestID: "device-" + id, Role: core.RoleButton, LabelFunc: name, OnPress: func(core.PressEvent) { s.manageDevice(id) }, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 11, MinHeight: core.Pt(44), Margin: core.Edges{Left: -8}, Padding: core.Symmetric(8, 8), CornerRadius: 8}, StyleFunc: func() core.Style { return pressStyle(cx) }, Children: []core.Node{
					s.hostGlyph(cx, id, 16), singleLine(cx, name, 14, false), s.defaultHostBadge(cx, id), spacer(),
					core.Show{When: func() bool { return hostingBlocked(d()) }, Then: func(cx *core.Scope) core.Node {
						return row(glyph(cx, lucide.Lock, 13), dynamicText(cx, func() string {
							return choose(flag(d(), "disabled"), l.HostingOff(), l.HostingLimited())
						}, 11, true))
					}},
				}}, core.Show{When: func() bool { return !hostingBlocked(d()) }, Then: func(cx *core.Scope) core.Node {
					return s.connectionIndicator(cx, func() string { return id }, "sidebar-")
				}},
			}}
		}),
	)}
	if phoneList {
		list.StyleFunc = func() core.Style {
			s.read()
			if len(s.retiredDevices) > 0 {
				return core.Style{}
			}
			return core.Style{MinHeight: core.Pt(min(120, cx.Env().Window().Height*.18))}
		}
	}
	directory := core.View{Style: core.Style{Gap: 16, MinWidth: core.Pt(0)}, Children: []core.Node{list, s.retiredDeviceSection(cx)}}
	var body core.Node = directory
	if s.api.CanHost() {
		directory.StyleFunc = func() core.Style {
			return core.Style{Padding: deviceSectionPadding(cx)}
		}
		body = core.View{Children: []core.Node{
			s.devicePairingSection(cx),
			sectionDivider(cx),
			directory,
		}}
	}
	d.Children = []core.Node{body}
	if !ui.Touch(cx) {
		d.Children = []core.Node{core.Scroll{TestID: "device-panel-list", StyleFunc: func() core.Style {
			return core.Style{MaxHeight: core.Pt(max(44, min(620, cx.Env().Window().Height-128)))}
		}, Children: []core.Node{body}}}
	}
	return modalWithHeader(cx, d, header)
}

func devicePanelInset(cx *core.Scope) core.Points {
	if ui.Touch(cx) {
		return 0
	}
	if cx.Env().Window().Width < 640 {
		return 14
	}
	return 24
}

func deviceAccent(cx *core.Scope) core.Color {
	c := palette(cx)
	return ui.Mix(c.brand, c.foreground, choose(cx.Dark(), float32(.16), .44))
}

func deviceSectionPadding(cx *core.Scope) core.Edges {
	inset := devicePanelInset(cx)
	return core.Edges{Top: 12, Bottom: 22, Left: inset, Right: inset}
}

func deviceRowDivider(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(27), Right: core.Pt(0), Height: core.Pt(1)}, StyleFunc: func() core.Style { return core.Style{Background: palette(cx).border} }}
}

func (s *State) retiredDeviceSection(cx *core.Scope) core.Node {
	l := locales.For(cx)
	devices := func() []Object { s.read(); return s.retiredDevices }
	return core.Show{When: func() bool { return len(devices()) > 0 }, Then: func(cx *core.Scope) core.Node {
		open := core.NewSignal(cx, false)
		title := func() string { return l.RetiredDevices(strconv.Itoa(len(devices()))) }
		toggle := core.View{
			TestID: "retired-devices", Role: core.RoleButton, LabelFunc: title, Expanded: open.Get, ShowsExpanded: true,
			OnPress:   func(core.PressEvent) { open.Set(!open.GetUntracked()) },
			Style:     core.Style{Direction: core.Row, MinHeight: core.Pt(44), AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 8), CornerRadius: 8},
			StyleFunc: func() core.Style { return pressStyle(cx) },
			Children: []core.Node{singleLine(cx, title, 13, true), spacer(), core.Dynamic(func(cx *core.Scope) core.Node {
				return glyph(cx, choose(open.Get(), lucide.ChevronDown, lucide.ChevronRight), 15)
			})},
		}
		rows := core.Show{When: open.Get, Then: func(cx *core.Scope) core.Node {
			return core.Each(devices, func(d Object) string { return str(d, "id") }, s.retiredDeviceRow)
		}}
		return core.View{Children: []core.Node{sectionDivider(cx), toggle, rows}}
	}}
}

func (s *State) retiredDeviceRow(cx *core.Scope, get func() Object, _ func() int) core.Node {
	l := locales.For(cx)
	id := str(get(), "id")
	name := func() string { return deviceName(get()) }
	code := func() string { return l.RetiredCode(str(get(), "connectionId")) }
	clearRecord := devicePanelAction(cx, "clear-retired-"+id, l.ClearDeviceRecord(), lucide.Trash, func() {
		s.deviceMenuTarget = id
		s.openDeviceAction("forget-retired")
	})
	clearRecord.Label = ""
	clearRecord.LabelFunc = func() string { return l.ClearRetiredDevice(name()) + " · " + code() }
	clearRecord.Disabled = func() bool { return s.actionPending("confirm-forget:" + id) }
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(52), Gap: 8, Padding: core.Edges{Left: 8}}, Children: []core.Node{
		identityGlyph(cx, platformIconKey(str(get(), "platform")), 16),
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
			singleLine(cx, name, 13, false), singleLine(cx, code, 12, true),
		}}, clearRecord,
	}}
}

func devicePanelAction(cx *core.Scope, id, title string, icon func() *core.SVG, run func()) core.View {
	v := sidebarIconButton(cx, id, title, icon, run)
	if ui.Touch(cx) {
		v.Style.Width, v.Style.Height, v.Style.MinHeight = core.Pt(44), core.Pt(44), core.Pt(44)
	}
	return v
}

func devicePanelEmpty(cx *core.Scope) core.Node {
	hint := label(cx, locales.For(cx).DeviceListEmptyHint(), 13, true)
	hint.Style.TextAlign = core.TextAlignCenter
	return core.View{TestID: "device-list-empty", Style: core.Style{FlexGrow: 1, JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, Padding: core.Symmetric(18, 8)}, Children: []core.Node{hint}}
}

func (s *State) devicePairingSection(cx *core.Scope) core.Node {
	l := locales.For(cx)
	name := func() string { return s.localDeviceName(cx) }
	identity := core.View{
		TestID: "device-local", Role: core.RoleButton, LabelFunc: func() string { return name() + " · " + l.LocalManagement() },
		OnPress:   func(core.PressEvent) { s.manageDevice(control.LocalTarget) },
		Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 11, MinHeight: core.Pt(44), Margin: core.Edges{Left: -8}, Padding: core.Symmetric(0, 8), CornerRadius: 8},
		StyleFunc: func() core.Style { return pressStyle(cx) },
		Children:  []core.Node{s.hostGlyph(cx, control.LocalTarget, 16), singleLine(cx, name, 14, false), s.defaultHostBadge(cx, control.LocalTarget)},
	}
	agents := devicePanelAction(cx, "device-manage-agents", l.SettingsAgentManagement(), lucide.Bot, func() { s.openSettings("agents") })
	agents.Children = []core.Node{core.Icon{SVG: lucide.Bot(), Style: core.Style{Width: core.Pt(17), Height: core.Pt(17)}, StyleFunc: func() core.Style { return core.Style{Color: palette(cx).mutedText} }}}
	return core.View{TestID: "device-pairing-section", Style: core.Style{MinWidth: core.Pt(0)},
		StyleFunc: func() core.Style { return core.Style{Padding: deviceSectionPadding(cx)} },
		Children: []core.Node{
			core.View{Style: core.Style{MinHeight: core.Pt(36), JustifyContent: core.JustifyCenter}, Children: []core.Node{label(cx, l.LocalDevice(), 13, true)}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(50)}, Children: []core.Node{identity, spacer(), agents}},
			s.hostingControl(cx),
			core.Show{When: func() bool { return !s.localBlocked() }, Then: s.devicePairingCode},
		},
	}
}

func (s *State) devicePairingCode(cx *core.Scope) core.Node {
	const size = 78
	l := locales.For(cx)
	retrying := core.NewMemo(cx, func() bool {
		return !s.hasConnectionCode() && str(object(s.host["network"]), "state") == "error"
	})
	digits := core.Show{When: retrying.Get, Then: func(cx *core.Scope) core.Node {
		msg := label(cx, l.ConnectionCodeRetrying(), 13, true)
		msg.TestID, msg.Role = "connection-code-retrying", core.RoleStatus
		return msg
	}, Else: func(cx *core.Scope) core.Node {
		code := core.Show{When: s.hasConnectionCode, Then: func(cx *core.Scope) core.Node {
			text := s.localDeviceCode(cx, "panel-device-code", 22)
			text.Style.LetterSpacing = .7
			return text
		}, Else: s.pairingCodeSkeleton}
		copyCode := s.copyButton(cx, "panel-copy-device-code", "", "ghost", func() string { return str(s.host, "connectionId") }, func() bool { return !s.hasConnectionCode() })
		line := row(code, copyCode).(core.View)
		line.Style.Gap = 0
		return line
	}}
	info := core.View{
		Style:    core.Style{MinWidth: core.Pt(0), FlexGrow: 1, FlexShrink: core.Shrink(1), Gap: 3},
		Children: []core.Node{label(cx, l.ConnectionCode(), 12, true), digits},
	}
	qr := core.View{TestID: "sidebar-show-qr", Role: core.RoleButton, Disabled: s.deviceQRUnavailable,
		LabelFunc: func() string {
			if s.deviceQRUnavailable() {
				return l.DeviceQRCode()
			}
			return l.EnlargeQR()
		},
		Busy:      func() bool { return s.deviceQRUnavailable() && !retrying.Get() },
		OnPress:   func(core.PressEvent) { s.openDeviceAction("qr") },
		Style:     core.Style{Width: core.Pt(size), Height: core.Pt(size), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, FlexShrink: core.NoShrink, CornerRadius: 10, Overflow: core.Hidden},
		StyleFunc: func() core.Style { return pressStyle(cx) },
		Children: []core.Node{core.Show{When: s.deviceQRUnavailable, Then: func(cx *core.Scope) core.Node {
			return s.pairingQRSkeleton(cx, size, retrying.Get)
		}, Else: func(cx *core.Scope) core.Node {
			return pairingQRImage(cx, s.pairingPayload(cx), size)
		}}},
	}
	content := row(info, qr).(core.View)
	content.TestID = "device-pairing-content"
	return core.View{Style: core.Style{Padding: core.Edges{Top: 16}, Margin: core.Edges{Top: 8}}, Children: []core.Node{deviceRowDivider(cx), content}}
}

// Follow the same three-plus-three grouping as an issued code, without
// exposing fake digits to selection, accessibility or the clipboard.
func (s *State) pairingCodeSkeleton(cx *core.Scope) core.Node {
	slots := core.View{TestID: "connection-code-skeleton", Style: core.Style{Direction: core.Row, Gap: 3}}
	for i := range 6 {
		st := core.Style{Width: core.Pt(11), Height: core.Pt(19), CornerRadius: 3}
		if i == 3 {
			st.Margin.Left = 6
		}
		slots.Children = append(slots.Children, core.View{Style: st, StyleFunc: func() core.Style {
			return core.Style{Background: palette(cx).foreground.Faded(.2)}
		}})
	}
	// The QR ring owns the shared clock for the lifetime of this placeholder.
	pulse := core.Interpolate(s.loadingMotion.rotation, core.Interpolation{Input: []float64{0, 180, 360}, Output: []float64{.58, 1, .58}})
	slots.StyleFunc = func() core.Style {
		if cx.Env().ReduceMotion() {
			return core.Style{}
		}
		return core.Style{Animated: &core.AnimatedStyle{Opacity: pulse}}
	}
	return slots
}

func (s *State) pairingQRSkeleton(cx *core.Scope, size core.Points, retrying func() bool) core.Node {
	// Use a symbolic outline so the placeholder cannot be mistaken for a valid code.
	mark := glyph(cx, lucide.QrCode, size-4).(core.Icon)
	mark.StyleFunc = func() core.Style { return core.Style{Color: palette(cx).foreground.Faded(.16)} }
	surface := func() core.Style { return core.Style{Background: palette(cx).muted} }
	return core.View{TestID: "pairing-qr-skeleton", Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, StyleFunc: surface, Children: []core.Node{
		mark, core.Show{When: func() bool { return !retrying() }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Position: core.Absolute, Padding: core.All(5), CornerRadius: 16}, StyleFunc: surface, Children: []core.Node{loadingRing{
				motion: s.loadingMotion, id: "connection-code-loading", label: locales.For(cx).ConnectionCodeLoading(), size: 18,
				tint: func() core.Color { return palette(cx).foreground },
			}}}
		}},
	}}
}
