package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/codediff"
)

type claudeBlock struct {
	Type, Text, ID, Name string
	Input                json.RawMessage
	ToolID               string `json:"tool_use_id"`
	Failed               bool   `json:"is_error"`
}
type claudeMessage struct {
	Content json.RawMessage
	Model   string
}

func (m claudeMessage) blocks() []claudeBlock {
	var text string
	if json.Unmarshal(m.Content, &text) == nil {
		return []claudeBlock{{Type: "text", Text: text}}
	}
	var blocks []claudeBlock
	_ = json.Unmarshal(m.Content, &blocks)
	return blocks
}

type claudeEvent struct {
	Type, Subtype, Error string
	Session              string            `json:"session_id"`
	Parent               string            `json:"parent_tool_use_id"`
	Failed               bool              `json:"is_error"`
	Rate                 *claudeRateInfo   `json:"rate_limit_info"`
	APIError             string            `json:"api_error"`
	APIStatus            int               `json:"api_error_status"`
	Params               claudeErrorParams `json:"api_error_params"`
	Result               string
	RetryLimit           *struct {
		Window string `json:"rate_limit_type"`
		Reset  int64  `json:"resets_at"`
	} `json:"usage_limit"`
	Message claudeMessage
	Event   struct{ Delta struct{ Type, Text string } }
	ID      string `json:"request_id"`
	Request struct {
		Subtype string
		Tool    string `json:"tool_name"`
		Input   json.RawMessage
	}
	ToolResult json.RawMessage `json:"tool_use_result"`
}

func claudeDiff(raw json.RawMessage, roots []string) []codediff.File {
	var result struct {
		FilePath        string
		StructuredPatch []struct {
			OldStart, OldLines, NewStart, NewLines int
			Lines                                  []string
		}
	}
	if json.Unmarshal(raw, &result) != nil || len(result.StructuredPatch) == 0 || !pathInWorkspace(result.FilePath, roots) {
		return nil
	}
	var patch strings.Builder
	for _, h := range result.StructuredPatch {
		fmt.Fprintf(&patch, "@@ -%d,%d +%d,%d @@\n", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
		for _, line := range h.Lines {
			patch.WriteString(line)
			patch.WriteByte('\n')
		}
	}
	f := codediff.Unified(result.FilePath, patch.String())
	if f.Empty() {
		return nil
	}
	return []codediff.File{f}
}

type claudeTools map[string]string

func (tools claudeTools) item(b claudeBlock, raw json.RawMessage, roots []string) (provider.Item, bool) {
	var files []codediff.File
	status := "inProgress"
	switch b.Type {
	case "tool_use":
		tools[b.ID] = b.Name
	case "tool_result":
		b.ID = b.ToolID
		b.Name = tools[b.ID]
		delete(tools, b.ID)
		status = "completed"
		if b.Failed {
			status = "failed"
		} else if b.Name == "Edit" || b.Name == "Write" {
			files = claudeDiff(raw, roots)
		}
	default:
		return provider.Item{}, false
	}
	if b.ID == "" || b.Name == "" {
		return provider.Item{}, false
	}
	kind := "tool"
	switch b.Name {
	case "Edit", "Write":
		kind = "edit"
	case "Bash":
		kind = "command"
	case "Read":
		kind = "read"
	case "Grep", "Glob":
		kind = "search"
	}
	return toolItem(b.ID, b.Name, status, kind, files), true
}

func (r *claudeRuntime) approve(ctx context.Context, proc *process, m claudeEvent) error {
	response := map[string]any{"request_id": m.ID, "subtype": "error", "error": "Unsupported request"}
	if m.Request.Subtype == "can_use_tool" && m.Request.Tool != "" {
		result := map[string]any{"behavior": "deny", "message": "Permission denied"}
		// Do not authorize an action on the basis of truncated arguments.
		if len(m.Request.Input) > 0 && len(m.Request.Input) <= 16<<10 {
			choice, err := r.host.permission(ctx, r.localID, m.Request.Tool+"\n"+string(m.Request.Input), []permissionOption{
				{ID: "yes", Name: "允许一次", Kind: "allow_once"}, {ID: "no", Name: "拒绝", Kind: "reject_once"},
			})
			if err != nil {
				return err
			}
			if choice == "yes" {
				result = map[string]any{"behavior": "allow", "updatedInput": m.Request.Input}
			}
		}
		response = map[string]any{"request_id": m.ID, "subtype": "success", "response": result}
	}
	if json.NewEncoder(proc.in).Encode(map[string]any{"type": "control_response", "response": response}) != nil {
		return errClaudeConnection
	}
	return nil
}

func (r *claudeRuntime) receive(ctx context.Context, proc *process, scan *bufio.Scanner, account provider.Usage) error {
	p := r.host
	tools := claudeTools{}
	roots := append([]string{r.cwd}, p.additionalDirectories(r.localID)...)
	var limit *claudeRateInfo
	var failure claudeRejection
	observe := func(info *claudeRateInfo) {
		if info == nil {
			return
		}
		// An update on a different meter doesn't clear a rejected window.
		if info.Status == "rejected" || limit == nil || info.RateLimitType == limit.RateLimitType {
			limit = info
		}
		p.observeClaudeUsage(account, info)
	}
	streamed := false
	approvals, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		select {
		case <-proc.done:
			stop()
		case <-approvals.Done():
		}
	}()
	for scan.Scan() {
		var m claudeEvent
		if json.Unmarshal(scan.Bytes(), &m) != nil {
			return errClaudeConnection
		}
		if m.Type == "control_request" {
			if err := r.approve(approvals, proc, m); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return errClaudeConnection
			}
			continue
		}
		if m.Parent != "" {
			continue
		}
		if m.Session != "" && m.Session != r.native {
			return errClaudeConnection
		}
		switch m.Type {
		case "system":
			// Claude owns its retries. A wait is evidence about the meter,
			// not a terminal result or permission to resend the prompt.
			if w := m.RetryLimit; m.Subtype == "api_retry" && w != nil {
				observe(&claudeRateInfo{RateLimitType: w.Window, claudeWindow: claudeWindow{Status: "rejected", ResetsAt: w.Reset}})
			}
		case "rate_limit_event":
			observe(m.Rate)
		case "stream_event":
			if d := m.Event.Delta; d.Type == "text_delta" && d.Text != "" {
				p.text(r.localID, d.Text)
				streamed = true
			}
		case "assistant", "user":
			if m.Type == "assistant" {
				failure = claudeRejection{}
				if m.Error != "" || m.APIError != "" || m.APIStatus >= 400 {
					failure = claudeRejection{Kind: m.Error, API: m.APIError, Status: m.APIStatus, Reason: m.Params.Reason}
					if (m.Error == "rate_limit" || m.APIStatus == 429) && m.APIError == "" {
						failure.LimitLine = isClaudeLimitLine(claudeText(m.Message.blocks(), false))
					}
					// The CLI may omit an unchanged rate_limit_event and carry the
					// only window on the synthetic assistant error instead.
					if m.APIError == "usage_limit_reached" || (m.APIError == "" && (m.Error == "rate_limit" || m.APIStatus == 429)) {
						observe(m.Params.Rate)
					}
					streamed = false
					continue
				}
			}
			for _, b := range m.Message.blocks() {
				if b.Type == "text" && m.Type == "assistant" && !streamed {
					p.text(r.localID, b.Text)
				}
				if item, ok := tools.item(b, m.ToolResult, roots); ok {
					p.updateTool(r.localID, item)
				}
			}
			if m.Type == "assistant" {
				streamed = false
			}
		case "result":
			if m.Session == r.native && !m.Failed && m.Subtype == "success" {
				return nil
			}
			if m.APIError != "" {
				failure.API = m.APIError
			}
			if m.APIStatus != 0 {
				failure.Status = m.APIStatus
			}
			if m.Params.Reason != "" {
				failure.Reason = m.Params.Reason
			}
			if m.Error != "" {
				failure.Kind = m.Error
			}
			if m.Failed {
				failure.LimitLine = failure.LimitLine || isClaudeLimitLine(m.Result)
			}
			observe(m.Params.Rate)
			if code := failure.code(limit); code != "" {
				return &turnFailure{code, provider.FailureMessage(code)}
			}
			return errClaudeTurn
		}
	}
	return errClaudeConnection
}
