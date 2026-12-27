//go:build unix

package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
)

const agyOutput = `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
	{"name":"Gemini Models","buckets":[
		{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.45,"reset_time":"2030-01-01T01:02:03Z"},
		{"id":"gemini-5h","window":"5h","remaining_fraction":0,"reset_time":"1970-01-01T00:00:00Z"},
		{"window":"5h","remaining_fraction":1.8},{"window":"weekly"}]},
	{"name":"Claude and GPT models","buckets":[{"window":"5h","remaining_fraction":1}]}
]}}}`

func agyFixture(t *testing.T, version, action string) (*Provider, func() string) {
	t.Helper()
	dir := t.TempDir()
	def := Catalog(nil)["antigravity"]
	def.Command = filepath.Join(dir, "agy")
	def.Env = map[string]string{"HOME": dir, "PATH": "/bin:/usr/bin"}
	script := `#!/bin/sh
echo "$*" >> "$HOME/args"
case "$*" in
  "--version") echo "agy version ` + version + `" ;;
  "login --status")
    if [ -f "$HOME/changed" ]; then echo 'Signed in as another@example.org (consumer).'
    else echo 'Signed in as Somebody@example.org (consumer).'; fi ;;
  "usage --json") ` + action + ` ;;
  *) exit 97 ;;
esac
`
	if err := os.WriteFile(def.Command, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	p := &Provider{def: def, id: "antigravity"}
	return p, func() string { data, _ := os.ReadFile(filepath.Join(dir, "args")); return string(data) }
}

func TestAntigravityUsageCLI(t *testing.T) {
	p, calls := agyFixture(t, "1.5.28", "echo '"+agyOutput+"'")
	if u, err := p.Usage(t.Context(), provider.UsageRequest{CachedOnly: true}); err != nil || u.AccountKey != "" || calls() != "" {
		t.Fatal("passive lookup started the CLI")
	}
	u, err := p.Usage(t.Context(), provider.UsageRequest{Identify: true})
	if err != nil || !u.NeedsRead || u.AccountKey == "" || calls() != "--version\nlogin --status\n" {
		t.Fatal("identity lookup", err, calls())
	}
	snapshot, err := p.Usage(t.Context(), provider.UsageRequest{})
	if err != nil || snapshot.AccountKey != u.AccountKey || snapshot.Account != "s•••@example.org" || len(snapshot.Windows) != 3 {
		t.Fatal("quota read", err, calls())
	}
	w := snapshot.Windows
	if w[0].Name != "Gemini" || w[0].Minutes != 300 || w[0].UsedPercent != 100 || w[0].ResetsAt != 0 || w[1].Minutes != 10080 || w[1].UsedPercent < 54.99 || w[1].UsedPercent > 55.01 || w[1].ResetsAt != time.Date(2030, 1, 1, 1, 2, 3, 0, time.UTC).Unix() || w[2].Name != "Claude / GPT" || w[2].UsedPercent != 0 {
		t.Fatal("incorrect windows")
	}
	raw, _ := json.Marshal(snapshot)
	if strings.Contains(strings.ToLower(string(raw)), "somebody") {
		t.Fatal("identity leaked")
	}
	_, _ = p.Usage(t.Context(), provider.UsageRequest{})
	cached, _ := p.Usage(t.Context(), provider.UsageRequest{Manual: true})
	if !cached.Cooldown || calls() != "--version\nlogin --status\nusage --json\nlogin --status\n" {
		t.Fatal("redundant refresh", calls())
	}
	p, calls = agyFixture(t, "1.5.22", "echo '"+agyOutput+"'")
	u, err = p.Usage(t.Context(), provider.UsageRequest{})
	if err != nil || u.AccountKey != "" || len(u.Windows) != 3 || calls() != "--version\nusage --json\n" {
		t.Fatal("unsupported login probe", calls())
	}
}

func TestAntigravityUsageGuards(t *testing.T) {
	p, calls := agyFixture(t, "1.5.21", "exit 99")
	u, err := p.Usage(t.Context(), provider.UsageRequest{})
	if err != nil || u.Issue != provider.UsageUnsupported || calls() != "--version\n" {
		t.Fatal("old CLI got a prompt", calls())
	}
	p.def.Args = []string{"acp", "--custom"}
	if p.standardAgyCLI() {
		t.Fatal("custom launcher reused")
	}
	p, _ = agyFixture(t, "2.0.1", `touch "$HOME/changed"; echo '`+agyOutput+"'")
	u, err = p.Usage(t.Context(), provider.UsageRequest{})
	if err == nil || len(u.Windows) > 0 || u.AccountKey != "" {
		t.Fatal("accepted result across account switch")
	}
	for _, tc := range []struct{ action, issue string }{
		{`echo "private 403 permission denied" >&2; exit 7`, provider.UsageDenied},
		{`echo '{"status":"ERROR","message":"private 429 Retry-After: 120"}'`, provider.UsageLimited},
		{`echo "private bad json"`, provider.UsageFailed},
		{`printf "%0300000d" 1`, provider.UsageFailed},
	} {
		p, calls = agyFixture(t, "1.5.29", tc.action)
		u, err = p.Usage(t.Context(), provider.UsageRequest{})
		raw, _ := json.Marshal(u)
		if err != nil || u.Issue != tc.issue || u.AccountKey == "" || strings.Contains(string(raw), "private") {
			t.Fatal("unsafe failure", u.Issue, err)
		}
		if tc.issue == provider.UsageLimited && time.Until(time.UnixMilli(u.RetryAt)) < time.Minute {
			t.Fatal("ignored retry time")
		}
		_, _ = p.Usage(t.Context(), provider.UsageRequest{Manual: true})
		if strings.Count(calls(), "usage --json") != 1 {
			t.Fatal(calls())
		}
	}
}

// A reading taken right after a plan-level notice: the meter stops just short
// of empty and the third-party 5-hour bucket does not apply.
func TestAntigravityUsageLimitNotice(t *testing.T) {
	p, _ := agyFixture(t, "1.5.28", `cat "$HOME/usage.json"`)
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	reset := time.Now().Add(agyCountdown(2, 18, 38)).Truncate(time.Second).Unix()
	reading := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[
			{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.257,"reset_time":"` + at(72*time.Hour) + `"},
			{"id":"gemini-5h","window":"5h","remaining_fraction":0.0054,"reset_time":"` + time.Unix(reset, 0).UTC().Format(time.RFC3339) + `"}]},
		{"name":"Claude and GPT models","buckets":[
			{"id":"3p-weekly","window":"weekly","remaining_fraction":0,"reset_time":"` + at(96*time.Hour) + `"},
			{"id":"3p-5h","window":"5h","disabled":true,"remaining_fraction":1}]}]}}}`
	if err := os.WriteFile(filepath.Join(filepath.Dir(p.def.Command), "usage.json"), []byte(reading), 0600); err != nil {
		t.Fatal(err)
	}
	read := func(limits ...agyLimit) provider.Usage {
		p.mu.Lock()
		p.agyLimits = limits
		p.mu.Unlock()
		p.usageCache.Invalidate()
		u, err := p.Usage(t.Context(), provider.UsageRequest{})
		if err != nil || len(u.Windows) != 3 {
			t.Fatal("usage read failed or a disabled bucket was reported", err, len(u.Windows))
		}
		return u
	}
	u := read()
	if status := u.Quota("gemini-neon"); status.Exhausted || !status.Known {
		t.Fatal("a meter below 100% reported exhaustion")
	}
	thirdParty := func(u provider.Usage) provider.QuotaStatus { return u.Quota("claude-opus-5-5") }
	if status := thirdParty(u); !status.Exhausted || status.ResetsAt != u.Windows[2].ResetsAt {
		t.Fatal("an empty weekly meter did not report exhaustion")
	}
	// Only the window whose reset the notice announced is marked, for the
	// notice's group or any group when the reply's model was unknown.
	for _, group := range []string{provider.QuotaGroupGemini, ""} {
		u := read(agyLimit{account: u.AccountKey, group: group, reset: reset})
		if status := u.Quota("gemini-neon"); status.ResetsAt != reset || u.Windows[0].UsedPercent != 100 || u.Windows[1].UsedPercent < 74 || u.Windows[1].UsedPercent > 75 {
			t.Fatal("the announced window was not marked exhausted", group)
		}
		if status := thirdParty(u); !status.Exhausted || status.ResetsAt != u.Windows[2].ResetsAt {
			t.Fatal("a Gemini notice marked third-party quota")
		}
	}
	account := u.AccountKey
	u = read(
		agyLimit{account: "another", group: provider.QuotaGroupGemini, reset: reset},
		agyLimit{account: account, group: provider.QuotaGroupGemini, reset: time.Now().Add(-time.Minute).Unix()},
		agyLimit{account: account, group: provider.QuotaGroupGemini, reset: reset + agyResetSlack + 60},
		agyLimit{account: account, group: provider.QuotaGroupThirdParty, reset: reset},
	)
	if status := u.Quota("gemini-neon"); status.Exhausted || u.Windows[0].UsedPercent > 99.5 {
		t.Fatal("another account, an elapsed notice, another reset or another group marked the reading")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.agyLimits) != 3 {
		t.Fatal("an elapsed notice was retained", len(p.agyLimits))
	}
}

func agyLiveUsageFixture(t *testing.T, model string, reading string) (*Provider, string, func() string) {
	t.Helper()
	base, calls := agyFixture(t, "1.5.28", `cat "$HOME/usage.json"`)
	dir := filepath.Dir(base.def.Command)
	if err := os.WriteFile(filepath.Join(dir, "usage.json"), []byte(reading), 0600); err != nil {
		t.Fatal(err)
	}
	p := New(t.Context(), "antigravity", base.def, dir, nil)
	t.Cleanup(func() { _ = p.Close() })
	p.enabled = true
	p.sessions["s"] = &session{}
	p.sessions["s"].Session = provider.Session{ID: "s", Status: "completed", ProviderID: p.id, Model: model}
	return p, dir, calls
}

func triggerAgyQuotaTurn(p *Provider, turnID, notice string) {
	p.mu.Lock()
	s := p.sessions["s"]
	s.turn, s.sending = turnID, true
	s.Turns = append(s.Turns, provider.Turn{ID: turnID, Status: "inProgress", Items: []provider.Item{{ID: "u-" + turnID, Role: "user", Type: "userMessage", Text: "request"}}})
	s.mark(len(s.Turns)-1, 0)
	p.mu.Unlock()
	p.text("s", notice)
	p.finish("s", turnID, nil)
}

func TestAntigravityColdCacheNoticeAndAccountSwitch(t *testing.T) {
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	reset := time.Now().Add(agyCountdown(2, 18, 38)).Truncate(time.Second).Unix()
	reading := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[
			{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.257,"reset_time":"` + at(72*time.Hour) + `"},
			{"id":"gemini-5h","window":"5h","remaining_fraction":0.0054,"reset_time":"` + time.Unix(reset, 0).UTC().Format(time.RFC3339) + `"}]},
		{"name":"Claude and GPT models","buckets":[
			{"id":"3p-weekly","window":"weekly","remaining_fraction":0.5,"reset_time":"` + at(96*time.Hour) + `"}]}]}}}`
	p, dir, _ := agyLiveUsageFixture(t, "gemini-4-neon", reading)

	// Cold cache: hit Individual quota reached before any Usage read.
	triggerAgyQuotaTurn(p, "t1", agyIndividualQuotaNotice)

	// First ForSend read (e.g. clicking Send to schedule) must bind and mark 100%.
	u, err := p.Usage(t.Context(), provider.UsageRequest{ForSend: true})
	if err != nil {
		t.Fatal(err)
	}
	status := u.Quota("gemini-4-neon")
	if !status.Known || !status.Exhausted || status.ResetsAt != reset || u.AccountKey == "" || u.Windows[0].UsedPercent != 100 {
		t.Fatalf("cold-cache limit was not applied on first ForSend read: status=%+v u=%+v", status, u)
	}
	if other := u.Quota("claude-opus-5-5"); other.Exhausted {
		t.Fatalf("Gemini notice leaked to Claude / GPT: %+v", other)
	}
	p.mu.Lock()
	if len(p.agyLimits) != 1 || p.agyLimits[0].unbound || p.agyLimits[0].account != u.AccountKey {
		p.mu.Unlock()
		t.Fatalf("unbound limit was not pinned to first account: %+v", p.agyLimits)
	}
	p.mu.Unlock()

	// Switching to another account must never inherit the first account's mark.
	if err := os.WriteFile(filepath.Join(dir, "changed"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	p.usageCache.Invalidate()
	u2, err := p.Usage(t.Context(), provider.UsageRequest{})
	if err != nil || u2.AccountKey == "" || u2.AccountKey == u.AccountKey {
		t.Fatalf("expected second account reading: u2=%+v err=%v", u2, err)
	}
	if status2 := u2.Quota("gemini-4-neon"); status2.Exhausted || u2.Windows[0].UsedPercent > 99.5 {
		t.Fatalf("switched account inherited previous account's limit: status=%+v u=%+v", status2, u2)
	}
}

func TestAntigravityCooldownNoticeUpdatesCache(t *testing.T) {
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	reset := time.Now().Add(agyCountdown(2, 18, 38)).Truncate(time.Second).Unix()
	reading := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[
			{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.257,"reset_time":"` + at(72*time.Hour) + `"},
			{"id":"gemini-5h","window":"5h","remaining_fraction":0.0054,"reset_time":"` + time.Unix(reset, 0).UTC().Format(time.RFC3339) + `"}]}]}}}`
	p, _, calls := agyLiveUsageFixture(t, "gemini-4-neon", reading)

	// Warm the cache inside the 30s cooldown window with 99.46% used.
	warm, err := p.Usage(t.Context(), provider.UsageRequest{})
	if err != nil || warm.Quota("gemini-4-neon").Exhausted {
		t.Fatalf("expected non-exhausted warm reading: %+v %v", warm, err)
	}
	readsBefore := strings.Count(calls(), "usage --json")

	// Immediately hit Individual quota reached inside UsageCooldown.
	triggerAgyQuotaTurn(p, "t1", agyIndividualQuotaNotice)

	// CachedOnly (watchCachedUsage), automatic Usage panel refresh, and manual
	// refresh during cooldown must all observe exhaustion immediately.
	cached, err := p.Usage(t.Context(), provider.UsageRequest{CachedOnly: true})
	if err != nil || !cached.Quota("gemini-4-neon").Exhausted || cached.ObservedAt <= warm.ObservedAt {
		t.Fatalf("cached-only read missed pushed exhaustion: cached=%+v warm=%+v err=%v", cached, warm, err)
	}
	for _, req := range []provider.UsageRequest{{}, {Manual: true}} {
		u, err := p.Usage(t.Context(), req)
		if err != nil || !u.Quota("gemini-4-neon").Exhausted || u.Windows[0].UsedPercent != 100 {
			t.Fatalf("cooldown read %+v missed pushed exhaustion: u=%+v err=%v", req, u, err)
		}
	}
	if strings.Count(calls(), "usage --json") != readsBefore {
		t.Fatalf("cooldown read spent an extra CLI call: %s", calls())
	}
}

func TestAntigravityIdentifyBindsUnboundLimitBeforeAccountSwitch(t *testing.T) {
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	reset := time.Now().Add(agyCountdown(2, 18, 38)).Truncate(time.Second).Unix()
	reading := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[
			{"id":"gemini-5h","window":"5h","remaining_fraction":0.0054,"reset_time":"` + time.Unix(reset, 0).UTC().Format(time.RFC3339) + `"},
			{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.5,"reset_time":"` + at(72*time.Hour) + `"}]}]}}}`
	p, dir, _ := agyLiveUsageFixture(t, "gemini-4-neon", reading)

	triggerAgyQuotaTurn(p, "t1", agyIndividualQuotaNotice)
	idSnap, err := p.Usage(t.Context(), provider.UsageRequest{Identify: true})
	if err != nil || idSnap.AccountKey == "" {
		t.Fatalf("identify failed: %+v %v", idSnap, err)
	}
	// Switch accounts externally after Identify pinned the unbound notice to the
	// first account. The next read catches the account change against the
	// Identify preflight and invalidates; the follow-up read succeeds for the
	// new account and must never inherit the first account's notice.
	if err := os.WriteFile(filepath.Join(dir, "changed"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Usage(t.Context(), provider.UsageRequest{}); err == nil {
		t.Fatal("expected preflight account-switch guard to reject the mismatched read")
	}
	u2, err := p.Usage(t.Context(), provider.UsageRequest{})
	if err != nil || u2.AccountKey == "" || u2.AccountKey == idSnap.AccountKey {
		t.Fatalf("expected second account: %+v %v", u2, err)
	}
	if u2.Quota("gemini-4-neon").Exhausted {
		t.Fatalf("account after switch inherited notice pinned during Identify: %+v", u2)
	}
}

func TestAntigravityReconcilesInFlightReadWithLiveNotice(t *testing.T) {
	reset := time.Now().Add(agyCountdown(2, 18, 38)).Truncate(time.Second).Unix()
	reading := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[
			{"id":"gemini-5h","window":"5h","remaining_fraction":0.0054,"reset_time":"` + time.Unix(reset, 0).UTC().Format(time.RFC3339) + `"}]}]}}}`
	p, _, _ := agyLiveUsageFixture(t, "gemini-4-neon", reading)

	// Simulate an in-flight read completing just after a cold-cache notice was
	// recorded: cache receives the unmarked 99.46% snapshot, and reconcileAgyLimits
	// closes the window for both the returned snapshot and the cache.
	stale, err := p.Usage(t.Context(), provider.UsageRequest{})
	if err != nil || stale.Quota("gemini-4-neon").Exhausted {
		t.Fatalf("expected unmarked initial reading: %+v %v", stale, err)
	}
	p.mu.Lock()
	p.agyLimits = []agyLimit{{unbound: true, epoch: p.usageCache.Epoch(), group: provider.QuotaGroupGemini, reset: reset}}
	p.mu.Unlock()
	reconciled := p.reconcileAgyLimits(stale)
	if !reconciled.Quota("gemini-4-neon").Exhausted || reconciled.Windows[0].UsedPercent != 100 {
		t.Fatalf("reconcileAgyLimits did not mark returned snapshot: %+v", reconciled)
	}
	cached, err := p.Usage(t.Context(), provider.UsageRequest{CachedOnly: true})
	if err != nil || !cached.Quota("gemini-4-neon").Exhausted || cached.Windows[0].UsedPercent != 100 {
		t.Fatalf("reconcileAgyLimits did not patch cached snapshot: %+v %v", cached, err)
	}
}

func TestAntigravityUnknownGroupDoesNotGuessAcrossAmbiguousGroups(t *testing.T) {
	reset := time.Now().Add(agyCountdown(2, 18, 38)).Truncate(time.Second).Unix()
	resetRFC := time.Unix(reset, 0).UTC().Format(time.RFC3339)
	reading := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[{"id":"gemini-5h","window":"5h","remaining_fraction":0.0054,"reset_time":"` + resetRFC + `"}]},
		{"name":"Claude and GPT models","buckets":[{"id":"3p-5h","window":"5h","remaining_fraction":0.0054,"reset_time":"` + resetRFC + `"}]}]}}}`
	p, _, _ := agyLiveUsageFixture(t, "", reading)

	// Unknown model group with two groups sharing the same reset time must not guess.
	triggerAgyQuotaTurn(p, "t1", agyIndividualQuotaNotice)
	u, err := p.Usage(t.Context(), provider.UsageRequest{ForSend: true})
	if err != nil {
		t.Fatal(err)
	}
	if u.Quota("gemini-4-neon").Exhausted || u.Quota("claude-opus-5-5").Exhausted {
		t.Fatalf("ambiguous unknown-group notice guessed a model group: %+v", u)
	}

	// When the reply's group is known, only that group is marked even on a reset tie.
	p.mu.Lock()
	p.agyLimits = nil
	p.sessions["s"].Session.Model = "claude-opus-5-5"
	p.mu.Unlock()
	triggerAgyQuotaTurn(p, "t2", agyIndividualQuotaNotice)
	u2, err := p.Usage(t.Context(), provider.UsageRequest{ForSend: true})
	if err != nil {
		t.Fatal(err)
	}
	if !u2.Quota("claude-opus-5-5").Exhausted || u2.Quota("gemini-4-neon").Exhausted {
		t.Fatalf("known third-party notice did not mark only Claude / GPT: %+v", u2)
	}
}
