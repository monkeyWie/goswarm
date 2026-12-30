package agents

import (
	"bufio"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
)

func TestClaudeStreamRejections(t *testing.T) {
	const failed = `{"type":"result","subtype":"success","is_error":true,"session_id":"session"}`
	const success = `{"type":"result","subtype":"success","is_error":false,"session_id":"session","result":"You've hit your session limit"}`
	const blocked = `{"type":"assistant","error":"rate_limit","api_error":"usage_limit_reached","api_error_params":{"rate_limit_info":{"status":"rejected","rateLimitType":"seven_day_opus","resetsAt":%d}},"message":{"content":"PRIVATE"}}`
	const warning = `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed_warning","rateLimitType":"five_hour"}}`
	const window = `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","resetsAt":%d}}`
	reset := time.Now().Unix() + 3600
	opus := fmt.Sprintf(blocked, reset)
	five := fmt.Sprintf(window, reset)
	for _, tc := range []struct{ name, frames, want, scope string }{
		{"assistant only", opus + "\n" + failed, provider.UsageLimitExceeded, "opus"},
		{"SDK retry wait", fmt.Sprintf(`{"type":"system","subtype":"api_retry","error":"rate_limit","usage_limit":{"rate_limit_type":"five_hour","resets_at":%d}}`, reset) + "\n" + failed, provider.UsageLimitExceeded, "all"},
		{"typed refusal without clock", `{"type":"result","session_id":"session","is_error":true,"api_error":"usage_limit_reached"}`, provider.UsageLimitExceeded, ""},
		{"standalone rejection", five + "\n" + failed, provider.UsageLimitExceeded, "all"},
		{"unrelated warning", strings.Replace(opus, `"api_error":"usage_limit_reached",`, "", 1) + "\n" + warning + "\n" + failed, provider.UsageLimitExceeded, "opus"},
		{"credits", `{"type":"result","session_id":"session","subtype":"success","is_error":true,"api_error":"model_requires_usage_credits"}`, provider.InsufficientBalance, ""},
		{"recovered", five + "\n" + warning + "\n" + success, "", ""},
		{"usage line", `{"type":"result","session_id":"session","is_error":true,"result":"API Error: Request rejected (429) · You've hit your session limit · resets 11pm (Asia/Shanghai)"}`, provider.UsageLimitExceeded, ""},
		{"text in error", `{"type":"assistant","error":"rate_limit","message":{"content":[{"type":"text","text":"You’ve hit your weekly limit · resets Nov 20 at 3:30pm (America/New_York)"}]}}` + "\n" + failed, provider.UsageLimitExceeded, ""},
		{"other error overrides", `{"type":"assistant","error":"authentication_failed","message":{"content":"You've hit your weekly limit"}}` + "\n" + failed, provider.Unauthorized, ""},
		{"bare 429", `{"type":"result","session_id":"session","is_error":true,"api_error_status":429,"result":"PRIVATE"}`, provider.RateLimitExceeded, ""},
		{"overage", `{"type":"assistant","error":"rate_limit","api_error_params":{"rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","overageStatus":"allowed","resetsAt":` + fmt.Sprint(reset) + `}}}` + "\n" + failed, provider.RateLimitExceeded, ""},
		{"tool and nested agent", `{"type":"user","message":{"content":[{"type":"tool_result","content":"You've hit your limit"}]}}` + "\n" + strings.Replace(opus, `"type":"assistant"`, `"type":"assistant","parent_tool_use_id":"child"`, 1) + "\n" + success, "", ""},
		{"retry success", `{"type":"assistant","error":"rate_limit","api_error":"usage_limit_reached"}` + "\n" + success, "", ""},
		{"unknown delivery", opus, "connection", "opus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Provider{id: "claude-code"}
			account := p.claudeAccount("user@example.com", "org", "Claude Max")
			r := claudeRuntime{host: p, native: "session"}
			err := r.receive(t.Context(), &process{}, bufio.NewScanner(strings.NewReader(tc.frames)), account)
			switch tc.want {
			case "":
				if err != nil {
					t.Fatal(err)
				}
			case "connection":
				if !errors.Is(err, errClaudeConnection) {
					t.Fatal(err)
				}
			default:
				var failure *turnFailure
				if !errors.As(err, &failure) || failure.code != tc.want || err.Error() != provider.FailureMessage(tc.want) {
					t.Fatalf("got %v, want %s", err, tc.want)
				}
			}
			u, _ := p.Usage(t.Context(), provider.UsageRequest{})
			if tc.scope == "" && len(u.Windows) != 0 {
				t.Fatalf("unexpected quota %+v", u.Windows)
			}
			if tc.scope != "" {
				q := u.Quota("claude-opus-4-6")
				if !q.Exhausted || q.ResetsAt != reset || q.AccountKey != account.AccountKey || u.Quota("sonnet").Exhausted != (tc.scope == "all") {
					t.Fatalf("wrong limits %+v", u.Windows)
				}
			}
		})
	}
}

func TestClaudeHistoryRejections(t *testing.T) {
	const records = `{"type":"user","uuid":"a","sessionId":"s","message":{"content":"You've hit your weekly limit"}}
{"type":"assistant","uuid":"b","parentUuid":"a","sessionId":"s","message":{"content":"You've hit your session limit"}}
{"type":"user","uuid":"c","parentUuid":"b","sessionId":"s","message":{"content":"test"}}
{"type":"assistant","uuid":"d","parentUuid":"c","sessionId":"s","isApiErrorMessage":true,"error":"rate_limit","apiErrorParams":{"rate_limit_info":{"status":"rejected","rateLimitType":"seven_day"}},"message":{"content":"PRIVATE"}}
`
	turns, err := claudeHistory(t.Context(), strings.NewReader(records), "s", "")
	if err != nil || len(turns) != 2 || turns[0].Status != "completed" || turns[1].Status != "failed" || turns[1].FailureCode != provider.UsageLimitExceeded || len(turns[1].Items) != 1 {
		t.Fatalf("failed replay %+v, %v", turns, err)
	}
	retry := records + `{"type":"assistant","uuid":"e","parentUuid":"d","sessionId":"s","message":{"content":"ok"}}`
	turns, err = claudeHistory(t.Context(), strings.NewReader(retry), "s", "")
	if err != nil || len(turns) != 2 || turns[1].Status != "completed" || turns[1].FailureCode != "" || joinedAssistantText(turns[1].Items) != "ok" {
		t.Fatalf("recovered replay %+v, %v", turns, err)
	}
}
