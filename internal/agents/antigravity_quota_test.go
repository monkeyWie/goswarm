package agents

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/provider"
)

const agyQuotaNotice = "\n⚠ 5-hour third-party usage limit reached. Switch to Gemini models or wait for your limit to reset. Resets in 4h47m59s.\n"

const agyWeeklyQuotaNotice = "\n⚠ Third-party quota reached. Please switch to Gemini models or upgrade your subscription to increase your limits. Resets in 162h51m37s.\n"

// The plan-level notice names no model group and can close either window.
const agyIndividualQuotaNotice = "\n⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 2h18m38s.\n"

type agyQuotaCase struct {
	name, notice, model, group string
	countdown                  time.Duration
}

var agyQuotaCases = []agyQuotaCase{
	{"five-hour", agyQuotaNotice, "claude-opus-5-5", provider.QuotaGroupThirdParty, agyCountdown(4, 47, 59)},
	{"weekly", agyWeeklyQuotaNotice, "claude-opus-5-5", provider.QuotaGroupThirdParty, agyCountdown(162, 51, 37)},
	{"individual gemini", agyIndividualQuotaNotice, "gemini-neon", provider.QuotaGroupGemini, agyCountdown(2, 18, 38)},
	{"individual third-party", agyIndividualQuotaNotice, "claude-opus-5-5", provider.QuotaGroupThirdParty, agyCountdown(2, 18, 38)},
}

func agyCountdown(hours, minutes, seconds int) time.Duration {
	return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
}

func agyQuotaFixture(t *testing.T, model string) *Provider {
	p := New(t.Context(), "antigravity", config.Agent{Protocol: "acp", Command: "agy", Args: []string{"acp"}}, t.TempDir(), nil)
	t.Cleanup(func() { p.Close() })
	p.sessions["s"] = &session{}
	p.sessions["s"].Session = provider.Session{ID: "s", Status: "completed", ProviderID: p.id, Model: model}
	return p
}

func TestAGYQuotaStreamAndQueue(t *testing.T) {
	for _, tc := range agyQuotaCases {
		t.Run(tc.name, func(t *testing.T) { checkAGYQuotaStreamAndQueue(t, tc) })
	}
}

func checkAGYQuotaStreamAndQueue(t *testing.T, tc agyQuotaCase) {
	t.Helper()
	p := agyQuotaFixture(t, tc.model)
	p.caps.QueueInput = true
	p.enabled = true
	s := p.sessions["s"]
	s.turn, s.sending = "t", true
	s.pending = []queuedInput{{QueuedMessage: provider.QueuedMessage{ID: "pending"}}}
	s.Turns = []provider.Turn{{ID: "t", Status: "inProgress", Items: []provider.Item{{ID: "u", Type: "userMessage", Role: "user", Text: "request"}}}}
	s.mark(0, 0)
	epoch, cursor := p.log.Position()
	rev := p.usageCache.Revision()
	p.text("s", "partial response")
	p.updateTool("s", toolItem("tool", "read", "completed", "read", nil))
	p.text("s", tc.notice[:25])
	p.text("s", tc.notice[25:])
	p.finish("s", "t", nil)
	if p.usageCache.Revision() == rev || !s.paused || s.preparing {
		t.Fatal("queue continued or usage cache not invalidated")
	}
	p.mu.Lock()
	limits := slices.Clone(p.agyLimits)
	p.mu.Unlock()
	// The reading owns the reset time, so the live notice only records it.
	if len(limits) != 1 || limits[0].group != tc.group || limits[0].account != "" || !limits[0].unbound {
		t.Fatal("live notice was not recorded as unbound for the reply's model group", limits)
	}
	if left := time.Until(time.Unix(limits[0].reset, 0)); left > tc.countdown || left < tc.countdown-time.Minute {
		t.Fatal("recorded reset does not match the announced countdown", left, tc.countdown)
	}
	// A repeated notice for the same window replaces the earlier one.
	p.mu.Lock()
	p.recordAgyLimit(agyLimitNotice{countdown: tc.countdown - time.Second}, tc.group)
	limits = slices.Clone(p.agyLimits)
	p.mu.Unlock()
	if len(limits) != 1 || limits[0].group != tc.group {
		t.Fatal("a repeated notice accumulated", limits)
	}
	batch, err := p.log.Probe(t.Context(), "s", epoch, cursor)
	if err != nil {
		t.Fatal(err)
	}
	var cleared, terminal bool
	for _, e := range batch.Events {
		if e.Kind == "item" && e.Item != nil && e.Item.Role == "assistant" && e.Item.Text == "" && e.Item.Status == "failed" {
			cleared = true
		}
		if e.Kind == "turn" && e.Status == "failed" && e.FailureCode == provider.UsageLimitExceeded && e.QuotaGroup == tc.group && cleared {
			terminal = true
		}
	}
	if !terminal {
		t.Fatal("notice was not cleared before the terminal quota event")
	}
	h, err := p.Transcript(t.Context(), "s", "")
	if err != nil || len(h.Turns) != 1 || h.Turns[0].QuotaGroup != tc.group || h.Turns[0].Status != "failed" {
		t.Fatalf("missing persisted quota failure: %v", err)
	}
	items := h.Turns[0].Items
	if len(items) < 3 || items[1].Text != "partial response" || items[2].Role != "tool" || joinedAssistantText(items) != "partial response" {
		t.Fatal("lost the reply/tool or retained the raw warning")
	}
}

func TestAGYQuotaStoredAndReplayed(t *testing.T) {
	for _, tc := range agyQuotaCases {
		t.Run(tc.name, func(t *testing.T) { checkAGYQuotaStoredAndReplayed(t, tc) })
	}
}

func checkAGYQuotaStoredAndReplayed(t *testing.T, tc agyQuotaCase) {
	t.Helper()
	p := agyQuotaFixture(t, tc.model)
	fixture := func() provider.Turn {
		return provider.Turn{ID: "orig", Status: "completed", Items: []provider.Item{
			{ID: "u", Role: "user", Type: "userMessage", Text: "request"},
			{ID: "a", Role: "assistant", Type: "agentMessage", Text: "partial" + tc.notice},
		}}
	}
	p.replaceHistory("s", []provider.Turn{fixture()})
	if err := p.persist("s"); err != nil {
		t.Fatal(err)
	}
	h, err := p.Transcript(t.Context(), "s", "")
	if err != nil || h.Session.Status != "failed" || len(h.Turns) != 1 || h.Turns[0].FailureCode != provider.UsageLimitExceeded || h.Turns[0].QuotaGroup != tc.group || joinedAssistantText(h.Turns[0].Items) != "partial" {
		t.Fatalf("stored warning projection failed: %v", err)
	}
	replay := []provider.Turn{fixture()}
	replay[0].ID = "replay"
	if err := p.retainReplayIDs(t.Context(), "s", replay); err != nil {
		t.Fatal(err)
	}
	if replay[0].ID != "orig" || replay[0].QuotaGroup != tc.group || replay[0].Status != "failed" || joinedAssistantText(replay[0].Items) != "partial" {
		t.Fatal("replay lost quota context")
	}
	// History carries no trustworthy countdown and must not mark a live limit.
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.agyLimits) != 0 {
		t.Fatal("history recorded a live limit")
	}
}

func TestAGYQuotaWrappedCountdown(t *testing.T) {
	notice := strings.Replace(agyWeeklyQuotaNotice, ". Resets in ", ".\r\nResets in ", 1)
	notice = strings.Replace(notice, "⚠", "⚠️", 1)
	turn := provider.Turn{Status: "completed", Items: []provider.Item{{Role: "assistant", Type: "agentMessage", Text: "prior reply" + notice}}}
	if _, ok := agyQuotaTail(&turn, "gemini-neon"); !ok || turn.Items[0].Text != "prior reply" || turn.FailureCode != provider.UsageLimitExceeded || turn.QuotaGroup != provider.QuotaGroupThirdParty {
		t.Fatal("wrapped weekly notice did not preserve the preceding reply and report quota exhaustion")
	}
}

func TestAGYQuotaPlanLevelGroup(t *testing.T) {
	planLevel := func(model string) provider.Turn {
		turn := provider.Turn{Status: "completed", Items: []provider.Item{{Role: "assistant", Type: "agentMessage", Text: agyIndividualQuotaNotice}}}
		if notice, ok := agyQuotaTail(&turn, model); !ok || notice.group != "" || notice.countdown != agyCountdown(2, 18, 38) || turn.Status != "failed" {
			t.Fatal("plan-level notice was not recognized", model)
		}
		return turn
	}
	if turn := planLevel("gemini-neon"); turn.QuotaGroup != provider.QuotaGroupGemini {
		t.Fatal("Gemini reply did not own the plan-level limit")
	}
	if turn := planLevel("claude-opus-5-5"); turn.QuotaGroup != provider.QuotaGroupThirdParty {
		t.Fatal("third-party reply did not own the plan-level limit")
	}
	if turn := planLevel("orchestrator"); turn.QuotaGroup != "" {
		t.Fatal("an unknown model implied a model group")
	}
	named := provider.Turn{Status: "completed", Items: []provider.Item{{Role: "assistant", Type: "agentMessage", Text: agyWeeklyQuotaNotice}}}
	agyQuotaTail(&named, "gemini-neon")
	if named.QuotaGroup != provider.QuotaGroupThirdParty {
		t.Fatal("a named group followed the selected model")
	}
}

func TestAGYQuotaConservative(t *testing.T) {
	for _, item := range []provider.Item{
		{Role: "user", Type: "userMessage", Text: agyQuotaNotice},
		{Role: "assistant", Type: "agentMessage", Text: "quoted " + strings.TrimSpace(agyWeeklyQuotaNotice)},
		{Role: "assistant", Type: "agentMessage", Text: agyWeeklyQuotaNotice + "more text"},
		{Role: "assistant", Type: "agentMessage", Text: strings.Replace(agyWeeklyQuotaNotice, "162h51m37s", "invalid", 1)},
		{Role: "assistant", Type: "agentMessage", Text: strings.Replace(agyQuotaNotice, "4h47m59s", "162h51m37s", 1)},
		{Role: "tool", Type: "tool", Text: agyQuotaNotice},
		{Role: "assistant", Type: "agentMessage", Text: agyQuotaNotice + "normal reply"},
		{Role: "assistant", Type: "agentMessage", Text: "quoted " + strings.TrimSpace(agyQuotaNotice)},
		{Role: "assistant", Type: "agentMessage", Text: strings.Replace(agyQuotaNotice, "4h47m59s", "broken", 1)},
		{Role: "assistant", Type: "agentMessage", Text: "quoted " + strings.TrimSpace(agyIndividualQuotaNotice)},
		{Role: "assistant", Type: "agentMessage", Text: strings.Replace(agyIndividualQuotaNotice, "2h18m38s", "170h", 1)},
		{Role: "assistant", Type: "agentMessage", Text: "\n⚠ Weekly quota reached. Resets in 2h18m38s.\n"},
	} {
		turns := []provider.Turn{{Status: "completed", Items: []provider.Item{item}}}
		agyQuotaHistory(turns, "gemini-neon")
		if turns[0].Status != "completed" || turns[0].FailureCode != "" || turns[0].QuotaGroup != "" || turns[0].Items[0].Text != item.Text {
			t.Fatal("misclassified a nonterminal or malformed warning")
		}
	}
}

func TestAGYQuotaReplayPreservesPersistedGroupAfterModelSwitch(t *testing.T) {
	for _, tc := range []struct {
		name      string
		origModel string
		wantGroup string
	}{
		{"known gemini preserved after switch to claude", "gemini-4-neon", provider.QuotaGroupGemini},
		{"unknown model stays empty after switch to claude", "orchestrator", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := agyQuotaFixture(t, tc.origModel)
			p.enabled = true
			s := p.sessions["s"]
			s.turn, s.sending = "orig", true
			s.Turns = []provider.Turn{{ID: "orig", Status: "inProgress", Items: []provider.Item{{ID: "u", Role: "user", Type: "userMessage", Text: "request"}}}}
			s.mark(0, 0)
			p.text("s", "partial"+agyIndividualQuotaNotice)
			p.finish("s", "orig", nil)

			// User switches the session model after hitting the Gemini quota.
			p.mu.Lock()
			s.Session.Model = "claude-opus-5-5"
			p.mu.Unlock()

			replay := []provider.Turn{{
				ID:     "replay-0",
				Status: "completed",
				Items: []provider.Item{
					{ID: "r-u", Role: "user", Type: "userMessage", Text: "request"},
					{ID: "r-a", Role: "assistant", Type: "agentMessage", Text: "partial" + agyIndividualQuotaNotice},
				},
			}}
			if err := p.retainReplayIDs(t.Context(), "s", replay); err != nil {
				t.Fatal(err)
			}
			if replay[0].ID != "orig" || replay[0].Status != "failed" || replay[0].FailureCode != provider.UsageLimitExceeded || replay[0].QuotaGroup != tc.wantGroup {
				t.Fatalf("replay overwrote persisted quota group: got %+v, want group %q", replay[0], tc.wantGroup)
			}
		})
	}
}

func TestAGYQuotaRecordPrunesExpiredLimits(t *testing.T) {
	p := agyQuotaFixture(t, "gemini-4-neon")
	p.mu.Lock()
	p.agyLimits = []agyLimit{{account: "acct", group: provider.QuotaGroupGemini, reset: time.Now().Add(-time.Minute).Unix()}}
	p.recordAgyLimit(agyLimitNotice{countdown: time.Hour}, provider.QuotaGroupGemini)
	got := slices.Clone(p.agyLimits)
	p.mu.Unlock()
	if len(got) != 1 || got[0].reset <= time.Now().Unix() {
		t.Fatalf("expired limit was not pruned on record: %+v", got)
	}
}
