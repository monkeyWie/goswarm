package agents

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/monkeyWie/goswarm/internal/provider"
)

// Each prompt owns one Claude Code process. Closing a controller, reading a
// transcript and changing a selection never send anything to a model.
type claudeRuntime struct {
	host                 *Provider
	localID, cwd, native string
	models               []provider.Model
	mu                   sync.Mutex
	cancel               context.CancelFunc
	closed, historyOnly  bool
}

type claudeSettings struct {
	Permission string `json:"permission,omitempty"`
	Effort     string `json:"effort,omitempty"`
	Modified   int64  `json:"modified,omitempty"`
	Started    bool   `json:"started,omitempty"`
}

type claudeInit struct {
	Account struct{ Email, Organization, SubscriptionType string }
	Models  []struct {
		Value, DisplayName    string
		SupportedEffortLevels []string
	}
}

var errClaudeConnection = errors.New("Claude Code 连接中断，请检查安装和登录状态")
var errClaudeTurn = errors.New("Claude Code 执行失败，请检查模型、登录和渠道配置")

func newClaude(ctx context.Context, p *Provider, id string) (*claudeRuntime, error) {
	r := &claudeRuntime{host: p, localID: id}
	if id != "" {
		p.mu.Lock()
		probe, _ := p.probe.(*claudeRuntime)
		p.mu.Unlock()
		if probe == nil {
			return nil, provider.ErrUnavailable
		}
		r.models = probe.Models()
		r.historyOnly = probe.historyOnly
		return r, nil
	}
	// Probe user settings only. Avoid discovering hooks or MCP servers from
	// whatever working directory the desktop launcher happened to inherit.
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	command, historyOnly, err := p.installation(ctx)
	if err != nil {
		return nil, err
	}
	if historyOnly {
		r.historyOnly = true
		return r, nil
	}
	proc, _, init, err := r.start(ctx, command, home, []string{"--no-session-persistence", "--setting-sources", "user"})
	if err != nil {
		return nil, err
	}
	defer proc.Close()
	for _, m := range init.Models {
		if m.Value == "" {
			continue
		}
		model := provider.Model{ID: m.Value, Name: m.DisplayName, Default: m.Value == "default", ImageInput: true}
		if len(m.SupportedEffortLevels) > 0 {
			c := &provider.ComposerControl{ID: "effort", Kind: "effort", Label: "Effort"}
			for _, level := range m.SupportedEffortLevels {
				c.Choices = append(c.Choices, provider.ComposerChoice{ID: level, Label: level})
			}
			provider.NormalizeEffortControl(c)
			model.Effort = c
		}
		r.models = append(r.models, model)
	}
	p.claudeAccount(init.Account.Email, init.Account.Organization, init.Account.SubscriptionType)
	return r, nil
}

func (r *claudeRuntime) start(ctx context.Context, command, cwd string, extra []string) (*process, *bufio.Scanner, claudeInit, error) {
	args := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--permission-prompt-tool", "stdio"}
	def := r.host.sessionDefinition(r.localID)
	def.Command = command
	if err := Validate(r.host.id, def); err != nil {
		return nil, nil, claudeInit{}, err
	}
	proc, err := spawn(ctx, def, append(args, extra...), cwd)
	if err != nil {
		return nil, nil, claudeInit{}, err
	}
	// A stalled CLI must not keep its session stuck during initialization.
	timer := time.AfterFunc(20*time.Second, proc.cancel)
	defer timer.Stop()
	scan := bufio.NewScanner(proc.out)
	scan.Buffer(nil, 32<<20)
	if json.NewEncoder(proc.in).Encode(map[string]any{"type": "control_request", "request_id": "init", "request": map[string]string{"subtype": "initialize"}}) == nil {
		for scan.Scan() {
			var msg struct {
				Type     string
				Response struct {
					Subtype  string
					ID       string `json:"request_id"`
					Response claudeInit
				}
			}
			if json.Unmarshal(scan.Bytes(), &msg) != nil {
				break
			}
			if msg.Type == "control_response" && msg.Response.ID == "init" {
				if msg.Response.Subtype != "success" {
					break
				}
				return proc, scan, msg.Response.Response, nil
			}
			if msg.Type == "result" || msg.Type == "control_request" {
				break
			}
		}
	}
	proc.Close()
	if ctx.Err() != nil {
		return nil, nil, claudeInit{}, ctx.Err()
	}
	return nil, nil, claudeInit{}, errClaudeConnection
}

func (r *claudeRuntime) Capabilities() provider.Capabilities {
	if r.historyOnly {
		return provider.Capabilities{History: true}
	}
	return provider.Capabilities{SessionDelete: true, Usage: true, ComposerSettings: true, MaxAttachmentBytes: 20 << 20, Streaming: true, History: true, Create: true, Send: true, QueueInput: true, Interrupt: true, Approvals: true, ImageInput: true, FileInput: true}
}
func (r *claudeRuntime) Models() []provider.Model {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]provider.Model(nil), r.models...)
}
func (r *claudeRuntime) Alive() bool { r.mu.Lock(); defer r.mu.Unlock(); return !r.closed }
func (r *claudeRuntime) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.cancel != nil {
		r.cancel()
	}
	return nil
}
func (r *claudeRuntime) Cancel(context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
	return nil
}
func (r *claudeRuntime) Steer(context.Context, string) error { return provider.ErrUnavailable }

func (r *claudeRuntime) Open(ctx context.Context, cwd, native string) (string, error) {
	r.cwd = cwd
	if native == "" {
		if r.historyOnly {
			return "", provider.ErrSessionReadOnly
		}
		native = uuid.NewString()
	}
	if !strings.HasPrefix(native, claudeDesktopPrefix) && uuid.Validate(native) != nil {
		return "", errClaudeHistory
	}
	r.native = native
	p := r.host
	p.mu.Lock()
	s := p.sessions[r.localID]
	imported := s.Imported
	p.mu.Unlock()
	if imported {
		if err := r.loadHistory(ctx); err != nil {
			return "", err
		}
	}
	return native, nil
}

func (r *claudeRuntime) controls(ctx context.Context, model string) ([]provider.ComposerControl, error) {
	if r.historyOnly || strings.HasPrefix(r.native, claudeDesktopPrefix) {
		return nil, nil
	}
	var saved claudeSettings
	r.host.mu.Lock()
	if s := r.host.sessions[r.localID]; s != nil {
		saved = s.claude
		if model == "" {
			model = s.Session.Model
		}
	}
	r.host.mu.Unlock()
	if saved.Permission == "" {
		saved.Permission = "manual"
	}
	if model == "" {
		model = "default"
	}
	mode := provider.ComposerControl{ID: "permission", Kind: "permission", Label: "Permissions", Selected: saved.Permission, Choices: []provider.ComposerChoice{
		{ID: "manual", Label: "Ask", PermissionMode: provider.PermissionAsk},
		{ID: "acceptEdits", Label: "Accept edits", PermissionMode: provider.PermissionAcceptEdits},
		{ID: "auto", Label: "Auto", PermissionMode: provider.PermissionAutoReview},
		{ID: "plan", Label: "Plan", PermissionMode: provider.PermissionPlan},
		{ID: "bypassPermissions", Label: "Bypass permissions", FullAccess: true, PermissionMode: provider.PermissionFull},
	}}
	provider.NormalizePermissionControl(&mode)
	choices := provider.ComposerControl{ID: "model", Kind: "model", Label: "Model", Selected: model}
	var effort *provider.ComposerControl
	for _, m := range r.Models() {
		choices.Choices = append(choices.Choices, provider.ComposerChoice{ID: m.ID, Label: m.Name})
		if m.ID == model {
			effort = m.Effort
		}
	}
	out := []provider.ComposerControl{choices, mode}
	if effort != nil {
		c := *effort
		c.Choices = append([]provider.ComposerChoice(nil), effort.Choices...)
		c.Selected = saved.Effort
		provider.NormalizeEffortControl(&c)
		out = append(out, c)
	}
	return out, ctx.Err()
}
func (r *claudeRuntime) configure(ctx context.Context, change provider.ComposerChange) error {
	controls, err := r.controls(ctx, change.Model)
	if err != nil {
		return err
	}
	v, err := provider.ResolveComposerChange(controls, change)
	if err != nil {
		return err
	}
	p := r.host
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.sessions[r.localID]
	switch v.Control {
	case "model":
		if s.Session.Model != v.Value {
			s.claude.Effort = ""
		}
		s.Session.Model = v.Value
	case "permission":
		s.claude.Permission = v.Value
	case "effort":
		s.claude.Effort = v.Value
	}
	return nil
}

func claudeContent(text string, attachments []provider.Attachment, paths []string) ([]any, error) {
	blocks := []any{}
	if text != "" {
		blocks = append(blocks, map[string]string{"type": "text", "text": text})
	}
	for i, a := range attachments {
		if i >= len(paths) {
			return nil, errors.New("附件路径不存在")
		}
		b, err := os.ReadFile(paths[i])
		if err != nil || len(b) > 20<<20 {
			return nil, errors.New("附件读取失败或超过 20 MiB")
		}
		kind := "image"
		if a.Kind != "image" {
			if a.MIME != "application/pdf" {
				if !utf8.Valid(b) {
					return nil, errors.New("Claude Code 仅支持图片、文本和 PDF 附件")
				}
				blocks = append(blocks, map[string]string{"type": "text", "text": fmt.Sprintf("%s\n%s", a.Name, b)})
				continue
			}
			kind = "document"
		}
		blocks = append(blocks, map[string]any{"type": kind, "source": map[string]string{"type": "base64", "media_type": a.MIME, "data": base64.StdEncoding.EncodeToString(b)}})
	}
	return blocks, nil
}

func (r *claudeRuntime) Prompt(parent context.Context, text string, attachments []provider.Attachment, paths []string, model string) error {
	if r.historyOnly || strings.HasPrefix(r.native, claudeDesktopPrefix) {
		return provider.ErrSessionReadOnly
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return provider.ErrUnavailable
	}
	r.cancel = cancel
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.cancel = nil; r.mu.Unlock() }()
	content, err := claudeContent(text, attachments, paths)
	if err != nil {
		return err
	}
	p := r.host
	p.mu.Lock()
	s := p.sessions[r.localID]
	saved := s.claude
	p.mu.Unlock()
	command, _, err := p.installation(ctx)
	if err != nil {
		return err
	}
	if command == "" {
		return provider.ErrSessionReadOnly
	}
	args := []string{"--session-id", r.native}
	if saved.Started {
		args = []string{"--resume", r.native}
	}
	if model != "" && model != "default" {
		args = append(args, "--model", model)
	}
	if saved.Effort != "" {
		args = append(args, "--effort", saved.Effort)
	}
	mode := saved.Permission
	if mode == "" {
		mode = "manual"
	}
	args = append(args, "--permission-mode", mode)
	for _, dir := range p.additionalDirectories(r.localID) {
		args = append(args, "--add-dir", dir)
	}
	proc, scan, init, err := r.start(ctx, command, r.cwd, args)
	if err != nil {
		return err
	}
	defer proc.Close()
	account := p.claudeAccount(init.Account.Email, init.Account.Organization, init.Account.SubscriptionType)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// A broken pipe leaves delivery uncertain. Never re-submit as a new session.
	p.mu.Lock()
	s.claude.Started = true
	p.mu.Unlock()
	if err := p.persist(r.localID); err != nil {
		return err
	}
	// Desktop can start a turn or request confirmation while the CLI starts.
	access, err := r.SessionWriteAccess(ctx, r.native)
	if err != nil {
		return err
	}
	if access != provider.WriteAllowed {
		return provider.ErrSessionReadOnly
	}
	msg := map[string]any{"type": "user", "session_id": r.native, "parent_tool_use_id": nil, "message": map[string]any{"role": "user", "content": content}}
	if json.NewEncoder(proc.in).Encode(msg) != nil {
		return errClaudeConnection
	}
	err = r.receive(ctx, proc, scan, account)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (p *Provider) claudeAccount(email, org, plan string) provider.Usage {
	var account provider.Usage
	if email != "" {
		account = provider.UsageIdentity("claude", "", email, org)
		account.Plan = strings.TrimPrefix(plan, "Claude ")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.usage.AccountKey != account.AccountKey || p.usage.Plan != account.Plan {
		p.usage = account
		p.usageCache.Invalidate()
	}
	return account
}
