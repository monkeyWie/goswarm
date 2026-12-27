package agents

import (
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
)

const agyWeek = 7 * 24 * time.Hour

// agyLimitNotice is a vendor limit notice that ends a reply. group is empty
// for a plan-level notice that names no model group. window is the longest
// window its countdown can describe.
type agyLimitNotice struct {
	group     string
	window    time.Duration
	countdown time.Duration
}

var agyLimitNotices = map[string]agyLimitNotice{
	"5-hour third-party usage limit reached. Switch to Gemini models or wait for your limit to reset.":                {group: provider.QuotaGroupThirdParty, window: 5 * time.Hour},
	"Third-party quota reached. Please switch to Gemini models or upgrade your subscription to increase your limits.": {group: provider.QuotaGroupThirdParty, window: agyWeek},
	// A plan-level notice closes either window of the model that was used.
	"Individual quota reached. Please upgrade your subscription to increase your limits.": {window: agyWeek},
}

// AGY can report a successful end_turn and deliver its limit notice in
// several ACP text chunks. Only inspect the final assistant notice. Usage
// owns the reset time, never the countdown on an old message. The model that
// produced the reply supplies the group of a plan-level notice.
func agyQuotaTail(t *provider.Turn, model string) (agyLimitNotice, bool) {
	if len(t.Items) == 0 {
		return agyLimitNotice{}, false
	}
	last := &t.Items[len(t.Items)-1]
	if last.Role != "assistant" || last.Type != "agentMessage" {
		return agyLimitNotice{}, false
	}
	text := strings.TrimRight(last.Text, " \t\r\n")
	start := strings.LastIndex(text, "⚠")
	if start < 0 || len(text)-start > 256 || start > 0 && text[start-1] != '\n' {
		return agyLimitNotice{}, false
	}
	// The countdown can start on its own line. Match the whole vendor
	// message so ordinary discussion of limits remains part of the reply.
	body := strings.TrimPrefix(text[start+len("⚠"):], "\ufe0f")
	message, countdown, ok := strings.Cut(strings.Join(strings.Fields(body), " "), " Resets in ")
	if !ok || !strings.HasSuffix(countdown, ".") {
		return agyLimitNotice{}, false
	}
	notice, ok := agyLimitNotices[message]
	if !ok {
		return agyLimitNotice{}, false
	}
	var err error
	if notice.countdown, err = time.ParseDuration(strings.TrimSuffix(countdown, ".")); err != nil || notice.countdown < 0 || notice.countdown > notice.window {
		return agyLimitNotice{}, false
	}
	last.Text, last.Status = strings.TrimRight(text[:start], "\r\n"), "failed"
	t.Status, t.FailureCode = "failed", provider.UsageLimitExceeded
	if t.QuotaGroup = notice.group; t.QuotaGroup == "" {
		t.QuotaGroup = provider.AntigravityQuotaGroup(model)
	}
	return notice, true
}

func agyQuotaHistory(turns []provider.Turn, model string) {
	for i := range turns {
		if turns[i].Status == "completed" {
			agyQuotaTail(&turns[i], model)
		}
	}
}
