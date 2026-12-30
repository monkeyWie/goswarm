package agents

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestZCodeUsageFailureCodes(t *testing.T) {
	for _, code := range []string{"1308", `"1310"`, "1316", "1317", "1318", "1319", "1320", "1321"} {
		var event zcodeEventPayload
		if json.Unmarshal([]byte(`{"error":{"message":"PRIVATE","code":`+code+`}}`), &event) != nil ||
			event.failure() != errZCodeUsageLimit || errZCodeUsageLimit.code != provider.UsageLimitExceeded {
			t.Errorf("missing limit rejection for %s", code)
		}
	}
	for _, unrelated := range []string{"429", "1113", "1302", "1305", "1309", "1311", "1313", "quota_exceeded", "project_token_http_429", "401", "Insufficient balance"} {
		if zcodeKnownError(unrelated) == errZCodeUsageLimit {
			t.Errorf("misclassified %s", unrelated)
		}
	}
}

func TestZCodeBusinessCodePrecedesGenericRateLimit(t *testing.T) {
	for code, want := range map[string]string{
		"1308": provider.UsageLimitExceeded, "1309": provider.PlanExpired, "1314": provider.PlanExpired,
		"1113": provider.InsufficientBalance, "1302": provider.RateLimitExceeded,
		"1305": provider.ServerOverloaded, "1311": provider.ModelNotIncluded, "1313": provider.AccountRestricted,
		"1000": provider.Unauthorized, "1001": provider.Unauthorized, "1005": provider.Unauthorized,
		"1003": provider.AgentLoginExpired, "1315": provider.InvalidAPIKey,
		"credit_balance_exhausted": provider.InsufficientBalance, "organization_spend_limit_exceeded": provider.SpendLimitExceeded,
	} {
		t.Run(code, func(t *testing.T) {
			var event zcodeEventPayload
			err := json.Unmarshal([]byte(`{"error":{"code":"model_rate_limited","message":"PRIVATE","attribution":{"statusCode":429,"providerErrorCode":"`+code+`"}}}`), &event)
			if err != nil {
				t.Fatal(err)
			}
			for _, result := range []error{event.failure(), (&zcodeRuntime{}).v4CommandFailure(zcodeV4Ack{ReasonCode: code, Message: "PRIVATE"})} {
				cause, ok := result.(*turnFailure)
				if !ok || cause.code != want || cause.Error() == "" || strings.Contains(cause.Error(), "PRIVATE") {
					t.Fatalf("unexpected diagnosis for %s", code)
				}
			}
		})
	}
	for _, raw := range []string{
		`{"error":{"code":"model_request_failed","message":"PRIVATE 1309","attribution":{"statusCode":429}}}`,
		`{"error":{"code":"other","message":"PRIVATE","attribution":{"providerErrorCode":"13090"}}}`,
	} {
		var event zcodeEventPayload
		if err := json.Unmarshal([]byte(raw), &event); err != nil || event.failure() != errZCodeTurnFailed {
			t.Fatal("a generic HTTP error or unrecognized text was classified as a known service error")
		}
	}
}

func TestZCodeQuotaRespectsModelProvider(t *testing.T) {
	u, err := zcodeUsageSnapshot([]byte(`{"data":{"limits":[
		{"type":"TOKENS_LIMIT","unit":3,"number":5,"percentage":100},
		{"type":"TIME_LIMIT","unit":5,"number":1,"percentage":100}
	]}}`), provider.Usage{ModelProvider: "account:zai-individual-coding-plan"})
	if err != nil {
		t.Fatal(err)
	}
	if !u.Quota((zcodeModelRef{u.ModelProvider, "GLM-X"}).id()).Exhausted ||
		u.Quota((zcodeModelRef{"personal", "GLM-X"}).id()).Known || u.Quota("").Known {
		t.Fatal("a different provider was charged to the ZCode plan")
	}
}

func TestClaudeFailures(t *testing.T) {
	rejected := &claudeRateInfo{claudeWindow: claudeWindow{Status: "rejected"}, RateLimitType: "seven_day_opus"}
	for _, tc := range []struct {
		err  claudeRejection
		info *claudeRateInfo
		want string
	}{
		{claudeRejection{Kind: "rate_limit"}, rejected, provider.UsageLimitExceeded},
		{claudeRejection{Kind: "rate_limit"}, nil, provider.RateLimitExceeded},
		{claudeRejection{Kind: "rate_limit"}, &claudeRateInfo{claudeWindow: claudeWindow{Status: "allowed_warning"}, RateLimitType: "five_hour"}, provider.RateLimitExceeded},
		{claudeRejection{Kind: "rate_limit"}, &claudeRateInfo{ErrorCode: "credits_required"}, provider.InsufficientBalance},
		{claudeRejection{Kind: "rate_limit"}, &claudeRateInfo{claudeWindow: claudeWindow{Status: "rejected"}, RateLimitType: "overage", OverageDisabledReason: "out_of_credits"}, provider.InsufficientBalance},
		{claudeRejection{Kind: "billing_error"}, nil, provider.BillingIssue},
		{claudeRejection{Kind: "account_on_hold"}, nil, provider.AccountRestricted},
		{claudeRejection{Reason: "claude_subscription_not_supported"}, nil, provider.PlanUnavailable},
		{claudeRejection{Kind: "authentication_failed"}, nil, provider.Unauthorized},
	} {
		if got := tc.err.code(tc.info); got != tc.want {
			t.Errorf("%v != %v", got, tc.want)
		}
	}
}

func TestClaudeUsageIdentityChange(t *testing.T) {
	p := &Provider{id: "claude-code"}
	u := p.claudeAccount("user@example.com", "", "Max")
	p.observeClaudeUsage(u, &claudeRateInfo{RateLimitType: "five_hour", claudeWindow: claudeWindow{Status: "rejected", ResetsAt: time.Now().Unix() + 3600}})
	current, _ := p.Usage(t.Context(), provider.UsageRequest{})
	if len(current.Windows) != 1 || current.Windows[0].UsedPercent != 100 {
		t.Fatal("missing rejection")
	}
	p.claudeAccount("", "", "")
	p.observeClaudeUsage(u, &claudeRateInfo{RateLimitType: "five_hour", claudeWindow: claudeWindow{Utilization: ptr(0.25), ResetsAt: time.Now().Unix() + 3600}})
	current, _ = p.Usage(t.Context(), provider.UsageRequest{})
	if len(current.Windows) != 0 || current.AccountKey != "" {
		t.Fatal("late event charged to another account")
	}
}
