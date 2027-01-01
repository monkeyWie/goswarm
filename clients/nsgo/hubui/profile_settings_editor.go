package hubui

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/swarm"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Model discovery belongs to this editor. Changing devices never edits the
// active conversation's model or transfers a selection to another Agent.
type profileForm struct {
	s                           *State
	cx                          *core.Scope
	l                           locales.Messages
	draft                       *core.Signal[swarm.Profile]
	targets                     *core.Signal[[]control.ComposerTarget]
	models                      *core.Signal[[]provider.Model]
	targetBusy, modelBusy       *core.Signal[bool]
	targetProblem, modelProblem *core.Signal[string]
	nameProblem, problem        *core.Signal[string]
	stopTargets, stopModels     context.CancelFunc
	pending                     func() bool
}

func (f *profileForm) target() (control.ComposerTarget, bool) {
	p := f.draft.Get()
	for _, t := range f.targets.Get() {
		if t.Device == p.Device && t.Agent == p.Agent && t.Agent != "" && !t.Offline {
			return t, true
		}
	}
	return control.ComposerTarget{}, false
}

func (f *profileForm) loadTargets() {
	if f.stopTargets != nil {
		f.stopTargets()
	}
	ctx, cancel := context.WithCancel(f.s.ctx)
	f.stopTargets = cancel
	f.targetBusy.Set(true)
	f.targetProblem.Set("")
	go func() {
		rows, err := swarmTargets(ctx, f.s.api)
		f.cx.Post(func() {
			defer cancel()
			if ctx.Err() != nil {
				return
			}
			f.targetBusy.Set(false)
			if err != nil {
				f.targetProblem.Set(f.l.ReferenceUnavailable())
				return
			}
			f.targets.Set(rows)
			p := f.draft.GetUntracked()
			if p.Agent == "" {
				f.selectDevice(p.Device)
				return
			}
			if _, ok := f.target(); ok {
				f.loadModels(false)
			} else {
				f.targetProblem.Set(f.l.SendAgent())
			}
		})
	}()
}

func (f *profileForm) selectDevice(device string) {
	p := f.draft.GetUntracked()
	var agent string
	for _, t := range f.targets.GetUntracked() {
		if t.Device == device && t.Agent != "" && !t.Offline {
			if agent == "" {
				agent = t.Agent
			}
			if t.Agent == p.Agent {
				agent = t.Agent
				break
			}
		}
	}
	f.selectAgent(device, agent)
}

func (f *profileForm) selectAgent(device, agent string) {
	p := f.draft.GetUntracked()
	if p.Agent != agent || p.Device != device {
		p.Model, p.ModelName, p.Effort = "", "", ""
		p.Agent, p.Device, p.AgentName, p.DeviceName = agent, device, "", ""
		f.models.Set(nil)
	}
	f.problem.Set("")
	f.targetProblem.Set("")
	f.draft.Set(p)
	if agent == "" {
		if f.stopModels != nil {
			f.stopModels()
		}
		f.modelBusy.Set(false)
		f.modelProblem.Set("")
		f.targetProblem.Set(f.l.NoCreateAgent())
		return
	}
	f.loadModels(false)
}

func (f *profileForm) modelKey() composerDestination {
	p := f.draft.GetUntracked()
	return composerDestination{host: p.Device, agent: p.Agent}
}

func (f *profileForm) applyModels(models []Object, err error) {
	rows, err := profileResult[[]provider.Model](models, err)
	if err != nil {
		f.modelProblem.Set(f.l.PickerModelLoadFailed())
		return
	}
	f.models.Set(rows)
	f.modelProblem.Set("")
	if p := f.draft.GetUntracked(); p.Model != "" && !slices.ContainsFunc(rows, func(m provider.Model) bool { return m.ID == p.Model }) {
		f.modelProblem.Set(f.l.TurnModelMissing())
	}
}

func (f *profileForm) refreshModels() { f.loadModels(true) }

func (f *profileForm) loadModels(refresh bool) {
	if f.stopModels != nil {
		f.stopModels()
	}
	key := f.modelKey()
	if !refresh {
		if models, ok := f.s.draftModels.lookup(f.s.api, key); ok {
			f.modelBusy.Set(false)
			f.applyModels(models, nil)
			return
		}
	}
	ctx, cancel := context.WithCancel(f.s.ctx)
	f.stopModels = cancel
	f.modelBusy.Set(true)
	f.modelProblem.Set("")
	go func() {
		rows, err := f.s.draftModels.read(ctx, f.s.api, key, refresh)
		f.cx.Post(func() {
			defer cancel()
			if ctx.Err() != nil {
				return
			}
			f.modelBusy.Set(false)
			f.applyModels(rows, err)
		})
	}()
}

func (f *profileForm) selectModel(id string) {
	p := f.draft.GetUntracked()
	if p.Model != id {
		p.Model, p.ModelName, p.Effort = id, "", ""
		for _, m := range f.models.GetUntracked() {
			if m.ID == id {
				p.ModelName = m.DisplayName()
				break
			}
		}
		f.draft.Set(p)
		f.modelProblem.Set("")
		f.problem.Set("")
	}
}

func (f *profileForm) deviceOptions() []ui.Option[string] {
	opts := []ui.Option[string]{{Value: control.LocalTarget, Label: f.l.LocalDevice(), Leading: f.s.hostGlyph(f.cx, control.LocalTarget, 16)}}
	seen := map[string]bool{control.LocalTarget: true}
	for _, t := range f.targets.Get() {
		if t.Agent != "" && !seen[t.Device] {
			seen[t.Device] = true
			opts = append(opts, ui.Option[string]{Value: t.Device, Label: profileDeviceLabel(f.l, t.Device, t.Label), Leading: f.s.hostGlyph(f.cx, t.Device, 16), Disabled: func() bool { return t.Offline }})
		}
	}
	return opts
}

func (f *profileForm) agents() []Object {
	device := f.draft.Get().Device
	var agents []Object
	for _, t := range f.targets.Get() {
		if t.Device == device && t.Agent != "" && !t.Offline {
			agents = append(agents, Object{"id": t.Agent, "name": cmp.Or(t.Name, t.Agent)})
		}
	}
	return agents
}

func (f *profileForm) agentName() string {
	if t, ok := f.target(); ok {
		return cmp.Or(t.Name, t.Agent)
	}
	p := f.draft.Get()
	return cmp.Or(p.AgentName, p.Agent, f.l.ChooseProjectAgent())
}

type profileSelection struct {
	*core.Memo[*modelBrowse]
	form *profileForm
}

func (v profileSelection) Set(b *modelBrowse) {
	f := v.form
	f.selectModel(b.model)
	p := f.draft.GetUntracked()
	p.Effort = b.effort
	f.draft.Set(p)
	f.problem.Set("")
}

// Empty IDs keep a member on the Agent's defaults, including after a catalogue refresh.
func (f *profileForm) catalogue() []Object {
	models := f.models.Get()
	if len(models) == 0 && (f.modelBusy.Get() || f.modelProblem.Get() != "") {
		return nil
	}
	fallback := Object{"id": "", "name": f.l.AgentDefault()}
	rows := []Object{fallback}
	for _, m := range models {
		if m.ID == "" {
			continue
		}
		row := Object{"id": m.ID, "name": m.Name, "imageInput": m.ImageInput}
		if m.Effort != nil {
			choices := []Object{{"id": "", "label": f.l.EffortDefault()}}
			for _, c := range m.Effort.Choices {
				if c.ID != "" {
					choices = append(choices, Object{"id": c.ID, "label": c.Label, "effortLevel": string(c.EffortLevel)})
				}
			}
			row["effort"] = Object{"id": "effort", "choices": choices}
		}
		if m.Default {
			fallback["effort"] = row["effort"]
			fallback["imageInput"] = m.ImageInput
		}
		rows = append(rows, row)
	}
	return rows
}

func (f *profileForm) picker(cx *core.Scope) core.Node {
	models := core.NewMemoFunc(cx, f.catalogue, nil)
	view := core.NewMemo(cx, func() *modelBrowse {
		p := f.draft.Get()
		return &modelBrowse{agent: p.Agent, model: p.Model, effort: p.Effort, models: models.Get(), loading: f.modelBusy.Get(), err: f.modelProblem.Get()}
	})
	open := core.NewSignal(cx, false)
	catalogue := core.NewMemo(cx, func() uint64 { f.s.read(); return f.s.modelCatalogueRevision })
	cx.Effect(func() {
		_ = catalogue.Get()
		if open.GetUntracked() && !f.modelBusy.GetUntracked() && !f.targetBusy.GetUntracked() {
			if rows, ok := f.s.draftModels.lookup(f.s.api, f.modelKey()); ok {
				f.applyModels(rows, nil)
			}
		}
	})
	return f.s.renderModelPicker(cx, "", func() bool { return false }, open, profileSelection{view, f}, func(agent string) { f.selectAgent(f.draft.GetUntracked().Device, agent) }, func() {}, f.refreshModels, f)
}

func (f *profileForm) fields(cx *core.Scope) core.Node {
	l := f.l
	text := func(id, title string, role bool) core.Node {
		value := func() string { p := f.draft.Get(); return choose(role, p.Role, p.Name) }
		change := func(v string) {
			p := f.draft.GetUntracked()
			if role {
				p.Role = v
			} else {
				p.Name = v
				f.nameProblem.Set("")
			}
			f.draft.Set(p)
			f.problem.Set("")
		}
		if role {
			return formField(cx, title, editorInput{TestID: id, Label: title, Value: value, OnChange: change, Multiline: true, Disabled: f.pending,
				Style: core.Style{Height: core.Pt(86), Padding: core.All(10), FontSize: 14, CornerRadius: 8, BorderWidth: 1},
				StyleFunc: func() core.Style {
					p := palette(cx)
					return textInputStyle(cx).Merge(core.Style{BorderColor: p.border, Focus: &core.Style{BorderColor: p.focus}})
				}})
		}
		return formField(cx, title, formInput{TestID: id, Label: title, Value: value, OnChange: change, Disabled: f.pending, Style: projectInputStyle(cx)})
	}
	style := core.Style{Width: core.Pct(100), MinWidth: core.Pt(0), Height: core.Pt(40), CornerRadius: 8}
	pair := func(first, second core.Node) core.Node {
		child := func(node core.Node) core.Node {
			return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(184), MinWidth: core.Pt(0)}, Children: []core.Node{node}}
		}
		return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: []core.Node{child(first), child(second)}}
	}
	targetDisabled := func() bool { return f.pending() || f.targetBusy.Get() }
	device := ui.Select[string]{TestID: "profile-device", Label: l.ProjectDevice(), Style: style, OptionsFunc: f.deviceOptions, Disabled: targetDisabled, Value: func() string { return f.draft.Get().Device }, OnChange: f.selectDevice,
		PlaceholderFunc: func() string { p := f.draft.Get(); return profileDeviceLabel(l, p.Device, p.DeviceName) }}
	status := func(key string, busy func() bool, problem func() string, retry func()) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			if busy() {
				return row(f.s.loadingRing(key+"-loading", l.ReferenceLoading(), 14), label(cx, l.ReferenceLoading(), 12, true))
			}
			if problem() == "" {
				return nil
			}
			msg := label(cx, problem(), 13, true)
			msg.Style.FlexShrink = core.Shrink(1)
			if retry == nil {
				return msg
			}
			return row(msg, button(cx, key+"-retry", l.NetworkRetry(), lucide.RefreshCw, "ghost", retry))
		})
	}
	return core.View{Style: core.Style{Gap: 14, Padding: core.All(3)}, Children: []core.Node{
		text("profile-name", l.SwarmName(), false),
		profileError(cx, f.nameProblem.Get),
		pair(formField(cx, l.ProjectDevice(), device), formField(cx, l.SwarmModel(), f.picker(cx))),
		status("profile-targets", f.targetBusy.Get, f.targetProblem.Get, f.loadTargets),
		status("profile-models", f.modelBusy.Get, f.modelProblem.Get, nil),
		text("profile-role", l.SwarmRole(), true),
		profileError(cx, f.problem.Get),
	}}
}

func (s *State) profileEditor(cx *core.Scope, p swarm.Profile, title string, done func(*swarm.Profile)) core.Node {
	l := locales.For(cx)
	if p.Device == "" {
		p.Device = control.LocalTarget
	}
	key := "profile-write:" + p.ID
	f := &profileForm{s: s, cx: cx, l: l, draft: core.NewSignal(cx, p), targets: core.NewSignalFunc[[]control.ComposerTarget](cx, nil, nil), models: core.NewSignalFunc[[]provider.Model](cx, nil, nil),
		targetBusy: core.NewSignal(cx, false), modelBusy: core.NewSignal(cx, false), problem: core.NewSignal(cx, ""), nameProblem: core.NewSignal(cx, ""), targetProblem: core.NewSignal(cx, ""), modelProblem: core.NewSignal(cx, ""),
		pending: func() bool { return s.actionPending(key) }}
	mounted := true
	cx.Cleanup(func() {
		mounted = false
		if f.stopTargets != nil {
			f.stopTargets()
		}
		if f.stopModels != nil {
			f.stopModels()
		}
	})
	f.loadTargets()
	close := func() {
		if mounted {
			done(nil)
		}
	}
	save := busyButton(cx, "profile-save", l.SettingsAgentSave(), nil, "primary", f.pending, func() {
		p := f.draft.GetUntracked()
		p.Name, p.Role = strings.TrimSpace(p.Name), strings.TrimSpace(p.Role)
		t, ok := f.target()
		if utf8.RuneCountInString(p.Name) > 80 {
			f.nameProblem.Set(l.SwarmNameLimit())
			return
		}
		if len(p.Role) > 16<<10 {
			f.problem.Set(l.SwarmRoleLimit())
			return
		}
		if p.Name == "" {
			f.nameProblem.Set(l.SwarmInvalid())
			return
		}
		if !ok {
			f.problem.Set(l.SwarmInvalid())
			return
		}
		if p.Model != "" && f.modelProblem.GetUntracked() != "" {
			return
		}
		p.DeviceName, p.AgentName, p.Offline = t.Label, t.Name, false
		f.problem.Set("")
		s.runActionResult(s.ctx, key, false, func(ctx context.Context) (any, error) { return saveSwarmProfile(ctx, s.api, p) }, func(value any, err error) {
			if err != nil {
				msg := s.profileWriteError(l, err)
				if !mounted {
					s.showNotice(msg)
				} else if strings.Contains(err.Error(), swarm.ErrConflict.Error()) {
					f.nameProblem.Set(msg)
				} else {
					f.problem.Set(msg)
				}
				return
			}
			if page := s.profileSettingsState; page != nil {
				page.reload()
			}
			if mounted {
				result := value.(swarm.Profile)
				done(&result)
			}
		})
	}).(core.View)
	save.Disabled = func() bool {
		return f.pending() || f.targetBusy.Get() || f.draft.Get().Model != "" && (f.modelBusy.Get() || f.modelProblem.Get() != "")
	}
	form := f.fields(cx)
	if !ui.Touch(cx) {
		form = core.Scroll{TestID: "profile-editor-scroll", Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{form}}
	}
	return modalDialog(cx, ui.Dialog{TestID: "dialog-profile-editor", Title: title, Open: func() bool { return true }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			close()
		}
	},
		Style: core.Style{Width: core.Pt(526)}, Children: []core.Node{form}, Footer: []core.Node{button(cx, "profile-cancel", l.CancelRemoval(), nil, "outline", close), save}}, close)
}
