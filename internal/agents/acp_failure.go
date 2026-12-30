package agents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/monkeyWie/goswarm/internal/provider"
)

// Only interpret the RPC rejection itself. Assistant responses, tool output
// and transport diagnostics are not account or billing evidence.
func (r *acpRuntime) mapRequestError(err error) error {
	var rejection *acp.RequestError
	if !errors.As(err, &rejection) || rejection == nil {
		return err
	}
	if rejection.Code == -32800 {
		return context.Canceled
	}
	data, _ := rejection.Data.(map[string]any)
	var code string
	switch {
	case r.host.standardAgyCLI() || r.host.id == "gemini":
		code = googleFailureCode(data, rejection.Message)
	}
	if code == "" {
		switch rejection.Code {
		case -32000:
			code = provider.Unauthorized
		case -32002:
			if session, _ := data["sessionId"].(string); session != "" {
				return errors.New("找不到原会话，请刷新会话列表")
			}
			return errors.New("找不到请求的 Agent 资源")
		case -32003:
			// ACP quota pools include prepaid credits. A bare rejection
			// is insufficient evidence of a window that will reset.
			when, _ := data["resetsAt"].(string)
			if reset, parseErr := time.Parse(time.RFC3339, when); parseErr == nil && reset.After(time.Now()) {
				code = provider.UsageLimitExceeded
			} else {
				code = provider.BillingIssue
			}
		case -32004:
			code = provider.ServerOverloaded
		case 429:
			code = provider.RateLimitExceeded
		default:
			// RequestError.Error renders the complete data object, which
			// may include credentials and upstream request contents.
			return fmt.Errorf("Agent 请求失败（ACP %d），请在原应用中检查", rejection.Code)
		}
	}
	return &turnFailure{code, provider.FailureMessage(code)}
}

// Google Cloud Code distinguishes rate, account quota and model capacity
// in ErrorInfo.reason. RESOURCE_EXHAUSTED by itself can mean any of them.
func googleFailureCode(data map[string]any, message string) string {
	reason, _ := data["reason"].(string)
	if reason == "" {
		// Google API errors may carry a google.rpc.Status directly or
		// in the REST error envelope. Ignore unrelated detail types.
		if nested, ok := data["error"].(map[string]any); ok {
			data = nested
		}
		details, _ := data["details"].([]any)
		for _, value := range details {
			info, _ := value.(map[string]any)
			if info["@type"] == "type.googleapis.com/google.rpc.ErrorInfo" {
				reason, _ = info["reason"].(string)
				break
			}
		}
	}
	switch reason {
	case "QUOTA_EXHAUSTED", "GEMINI_ENTERPRISE_USER_QUOTA_EXHAUSTED":
		return provider.UsageLimitExceeded
	case "RATE_LIMIT_EXCEEDED":
		return provider.RateLimitExceeded
	case "INSUFFICIENT_G1_CREDITS_BALANCE":
		return provider.InsufficientBalance
	case "MODEL_CAPACITY_EXHAUSTED", "MODEL_CAPACITY_EXCEEDED":
		return provider.ServerOverloaded
	}
	// Some CLI builds keep only the exact user-facing error in ACP.
	switch strings.TrimSpace(message) {
	case "You have exhausted your daily quota on this model.", "You have exhausted your quota on this model.", "You've reached your quota limit.":
		return provider.UsageLimitExceeded
	case "Out of AI credits", "Your organization's prepaid balance is insufficient. Contact your administrator to add funds.":
		return provider.InsufficientBalance
	}
	return ""
}
