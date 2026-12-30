package hubui

import (
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *State) pairingDialog(cx *core.Scope, d ui.Dialog, close func()) core.Node {
	l := locales.For(cx)
	_, origin := s.accountEndpoint()
	service := core.NewSignal(cx, origin)
	code, password := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	relay, scanning := core.NewSignal(cx, false), core.NewSignal(cx, false)
	// A scanned public key and server belong to that code alone. Returning
	// from a cancelled scan keeps the in-progress manual form.
	var public string
	fill := func(data Object) {
		if data != nil {
			id := str(data, "connectionId")
			if id == "" {
				id = str(data, "code")
			}
			code.Set(strings.NewReplacer(" ", "", "-", "").Replace(id))
			password.Set("")
			service.Set(str(data, "service"))
			public = str(data, "public")
			relay.Set(flag(data, "relayOnly"))
		}
		scanning.Set(false)
	}
	fill(s.scanned)
	s.scanned = nil
	editCode := func(v string) {
		if public != "" && v != code.GetUntracked() {
			public = ""
			service.Set(origin)
			password.Set("")
		}
		code.Set(v)
	}
	d.Label = l.ManualPairing()
	d.Style.Width = core.Pt(408)
	d.Style.CornerRadius = 20
	d.Style.Padding = core.All(24)
	d.Style.Gap = 16
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if scanning.Get() {
			return scanView(cx, func() { scanning.Set(false) }, fill)
		}
		var tools []core.Node
		if isMobile(cx) && !isWeb() {
			tools = append(tools, devicePanelAction(cx, "pair-scan", l.ScanToConnect(), lucide.ScanLine, func() { scanning.Set(true) }))
		}
		if ui.Touch(cx) {
			tools = append(tools, dialogCloseButton(cx, "dialog-connect-close", close))
		}
		header := dialogHeader(cx, "dialog-connect-close", d.Label, close, tools...).(core.View)
		header.Style.Gap = 4
		form := d
		if s.api.CanHost() {
			form.Children = append(form.Children, loginField(formInput{TestID: "connection-service", Label: l.ServiceAddressHTTP(), Placeholder: l.ServiceAddressHTTP(), Value: service.Get, OnChange: service.Set, NoAutoCorrect: true}))
		}
		form.Children = append(form.Children,
			formField(cx, l.ConnectionCode(), codeCells("connection-code", l.ConnectionCode(), code.Get, editCode, nil, nil, nil)),
			formField(cx, l.AccessPasswordOptional(), loginField(formInput{
				TestID: "connection-password", Label: l.AccessPasswordOptional(), Placeholder: l.PairingPasswordHint(), Masked: true, Value: password.Get, OnChange: password.Set,
			})),
			ui.Checkbox{TestID: "relay-only", Text: l.NetworkRelayOnly(), Checked: relay.Get, OnChange: confirmRouteMode(cx, relay.Get, relay.Set)},
		)
		submit := button(cx, "connect-submit", l.ConnectDevice(), nil, "primary", func() {
			if !completeCode(code.Get()) {
				return
			}
			p := Object{"service": strings.TrimRight(strings.TrimSpace(service.Get()), "/"), "code": code.Get(), "password": password.Get(), "relayOnly": relay.Get(), "name": s.clientName}
			if public != "" {
				p["public"] = public
			}
			s.connect(p)
		}).(core.View)
		submit.Disabled = func() bool { return !completeCode(code.Get()) }
		submit.Style.Width, submit.Style.MinHeight = core.Pct(100), core.Pt(48)
		form.Footer = []core.Node{submit}
		return modalWithHeader(cx, form, header)
	})
}
