package agents

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestACPFailureCategories(t *testing.T) {
	quotaDetails := map[string]any{"details": []any{
		map[string]any{"@type": "type.googleapis.com/google.rpc.RetryInfo", "reason": "RATE_LIMIT_EXCEEDED"},
		map[string]any{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "domain": "cloudcode-pa.googleapis.com", "reason": "QUOTA_EXHAUSTED"},
	}}
	rejected := func(window string) any {
		return map[string]any{"status": "rejected", "rateLimitType": window}
	}
	for _, tc := range []struct {
		id            string
		code          int
		data          map[string]any
		message, want string
	}{
		{"antigravity", -32603, map[string]any{"reason": "QUOTA_EXHAUSTED"}, "", provider.UsageLimitExceeded},
		{"antigravity", -32603, quotaDetails, "", provider.UsageLimitExceeded},
		{"gemini", 429, map[string]any{"error": quotaDetails}, "", provider.UsageLimitExceeded},
		{"gemini", 429, map[string]any{"details": []any{map[string]any{"reason": "QUOTA_EXHAUSTED"}}}, "", provider.RateLimitExceeded},
		{"antigravity", -32603, nil, "You've reached your quota limit.", provider.UsageLimitExceeded},
		{"antigravity", -32603, nil, "Your organization's prepaid balance is insufficient. Contact your administrator to add funds.", provider.InsufficientBalance},
		{"gemini", 429, map[string]any{"reason": "RATE_LIMIT_EXCEEDED"}, "", provider.RateLimitExceeded},
		{"gemini", 429, map[string]any{"reason": "MODEL_CAPACITY_EXHAUSTED"}, "", provider.ServerOverloaded},
		{"gemini", 429, map[string]any{"reason": "INSUFFICIENT_G1_CREDITS_BALANCE"}, "", provider.InsufficientBalance},
		{"gemini", 429, nil, "Rate limit exceeded. Try again later.", provider.RateLimitExceeded},
		{"other", -32003, nil, "", provider.BillingIssue},
		{"other", -32003, map[string]any{"resetsAt": "not-a-date"}, "", provider.BillingIssue},
		{"other", -32003, map[string]any{"resetsAt": time.Now().Add(-time.Hour).Format(time.RFC3339)}, "", provider.BillingIssue},
		{"other", -32003, map[string]any{"resetsAt": time.Now().Add(time.Hour).Format(time.RFC3339)}, "", provider.UsageLimitExceeded},
		{"other", -32000, nil, "", provider.Unauthorized},
		{"other", -32004, nil, "", provider.ServerOverloaded},
		{"other", -32603, map[string]any{"errorKind": "rate_limit", "rateLimit": rejected("five_hour")}, "", ""},
		{"other", -32603, nil, "You have exhausted your quota on this model.", ""},
		{"gemini", -32603, nil, "RESOURCE_EXHAUSTED", ""},
		{"antigravity", -32603, nil, "tool output: You've reached your quota limit.", ""},
	} {
		r := &acpRuntime{host: &Provider{id: tc.id, def: Catalog(nil)[tc.id]}}
		if tc.message == "" {
			tc.message = "PRIVATE_FIXTURE"
		}
		err := r.mapRequestError(&acp.RequestError{Code: tc.code, Message: tc.message, Data: tc.data})
		var failure *turnFailure
		if tc.want == "" {
			if err == nil || strings.Contains(err.Error(), tc.message) {
				t.Errorf("unknown ACP rejection exposed native message or was lost for %s", tc.id)
			}
			if errors.As(err, &failure) {
				t.Errorf("%s %d misclassified as %s", tc.id, tc.code, failure.code)
			}
			continue
		}
		if !errors.As(err, &failure) || failure.code != tc.want || failure.Error() == "" || strings.Contains(failure.Error(), "PRIVATE_FIXTURE") {
			t.Errorf("%s %d = %v, want safe %s", tc.id, tc.code, err, tc.want)
		}
	}
}

func TestACPFailurePreservesCancellationAndSessionLookup(t *testing.T) {
	r := &acpRuntime{host: &Provider{id: "other"}}
	if err := r.mapRequestError(acp.NewRequestCancelled(nil)); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled prompt reported as a failed turn")
	}
	for _, code := range []int{-32002, -32603} {
		err := r.mapRequestError(&acp.RequestError{Code: code, Message: "PRIVATE_FIXTURE", Data: map[string]any{"sessionId": "PRIVATE_ID", "details": "PRIVATE_DETAILS"}})
		if err == nil || strings.Contains(err.Error(), "PRIVATE") || (code == -32002 && !strings.Contains(err.Error(), "会话")) {
			t.Fatal("lost recovery information or leaked request details")
		}
	}
}
