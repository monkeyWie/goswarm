package agents

import (
	"regexp"
	"strings"

	"github.com/monkeyWie/goswarm/internal/provider"
)

type claudeErrorParams struct {
	Rate   *claudeRateInfo `json:"rate_limit_info"`
	Reason string          `json:"reason"`
}

type claudeRejection struct {
	Kind, API, Reason string
	Status            int
	LimitLine         bool
}

// Only call this on an explicit CLI error or failed result. Human-readable
// reset clocks lack a reliable date and cannot authorize a timed send.
var claudeLimitLine = regexp.MustCompile(`(?i)^(?:Claude AI usage limit reached\|[0-9]{9,11}|` +
	`You['’]ve hit your (?:(?:session|5-hour|weekly|usage|opus|sonnet|fable) )?limit` +
	`(?: *· *resets (?:[a-z]{3} [0-9]{1,2}(?:, [0-9]{4})?(?:,| at) )?[0-9]{1,2}(?::[0-9]{2})? ?[ap]m(?: \([a-z0-9_+./-]+\))?)?` +
	`(?: *· */(?:usage-credits|upgrade)(?: [^·\r\n]+)?)?\.?)$`)

func isClaudeLimitLine(text string) bool {
	if len(text) > 512 {
		return false
	}
	return claudeLimitLine.MatchString(strings.TrimPrefix(strings.TrimSpace(text), "API Error: Request rejected (429) · "))
}

func (e claudeRejection) code(limit *claudeRateInfo) string {
	if e.Reason == "claude_subscription_not_supported" || e.API == "claude_subscription_not_supported" {
		return provider.PlanUnavailable
	}
	switch e.Kind {
	case "authentication_failed":
		return provider.Unauthorized
	case "oauth_org_not_allowed", "account_on_hold", "verification_required":
		return provider.AccountRestricted
	case "billing_error":
		return provider.BillingIssue
	case "overloaded":
		return provider.ServerOverloaded
	}
	if e.API == "model_requires_usage_credits" || limit != nil && limit.ErrorCode == "credits_required" {
		return provider.InsufficientBalance
	}
	if e.API == "usage_limit_reached" {
		return provider.UsageLimitExceeded
	}
	if (e.Status != 0 && e.Status != 429) || (e.Kind != "" && e.Kind != "rate_limit" && e.Kind != "unknown") {
		return ""
	}
	if e.API == "" && (limit == nil || !limit.overageAllowed()) {
		if limit != nil && limit.Status == "rejected" {
			switch limit.RateLimitType {
			case "five_hour", "seven_day", "seven_day_opus", "seven_day_sonnet", "seven_day_overage_included":
				return provider.UsageLimitExceeded
			case "overage":
				if limit.OverageDisabledReason == "out_of_credits" {
					return provider.InsufficientBalance
				}
				return provider.BillingIssue
			}
		}
		if e.LimitLine {
			return provider.UsageLimitExceeded
		}
	}
	if e.Kind == "rate_limit" || e.Status == 429 || limit != nil && limit.Status == "rejected" {
		return provider.RateLimitExceeded
	}
	return ""
}
