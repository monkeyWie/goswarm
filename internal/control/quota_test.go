package control_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/store"
)

type quotaProvider struct {
	provider.Provider
	provider.AttachmentSender
	usage   func(context.Context) (provider.Usage, error)
	history func(context.Context, string) (provider.Transcript, error)
	submit  func(context.Context, string, string, string, []string) error
	count   atomic.Int32
	sends   atomic.Int32
	cwd     string
}

func (p *quotaProvider) Status(context.Context) provider.Status {
	return provider.Status{State: "ready", ID: "fixture", Capabilities: provider.Capabilities{Usage: true, Send: true}}
}
func (p *quotaProvider) Transcript(ctx context.Context, id, cursor string) (provider.Transcript, error) {
	if cursor != "" || (provider.HistoryItems(ctx) != 1 && provider.HistoryItems(ctx) != 3) || provider.RecentTurns(ctx) != 1 {
		return provider.Transcript{}, errors.New("expected a bounded latest turn check")
	}
	if p.history != nil {
		return p.history(ctx, id)
	}
	return provider.Transcript{Session: provider.Session{ID: id, Status: "idle"}}, nil
}
func (p *quotaProvider) Usage(ctx context.Context, r provider.UsageRequest) (provider.Usage, error) {
	p.count.Add(1)
	if r.ForSend || !r.Identify || !r.VerifyAccount {
		return provider.Usage{}, errors.New("expected only a current account check")
	}
	return p.usage(ctx)
}
func (p *quotaProvider) Send(ctx context.Context, session, text string) error {
	return p.SendAttachments(ctx, session, text, "", nil)
}
func (p *quotaProvider) SendAttachments(ctx context.Context, session, text, model string, ids []string) error {
	p.sends.Add(1)
	if p.submit != nil {
		return p.submit(ctx, session, text, model, ids)
	}
	return nil
}
func (p *quotaProvider) SessionDirectory(context.Context, string) (string, error) { return p.cwd, nil }
func (p *quotaProvider) ComposerResources(context.Context, string) ([]provider.ComposerResource, error) {
	return []provider.ComposerResource{{Kind: "skill", Name: "review"}}, nil
}

type quotaAssets struct{}

func (quotaAssets) Handle(context.Context, string, string, provider.AttachmentParams) (any, error) {
	return nil, nil
}
func (quotaAssets) Input(scope, id string) (provider.Attachment, string, error) {
	if scope != "fixture\x00session" || id != "upload" {
		return provider.Attachment{}, "", errors.New("invalid scope")
	}
	return provider.Attachment{}, "fixture", nil
}

func quotaUsage(account string, percent float64) provider.Usage {
	u := provider.UsageIdentity("fixture", account, "", "")
	u.Windows = []provider.UsageWindow{{UsedPercent: percent, ResetsAt: time.Now().Unix() + 3600}}
	return u
}

func quotaRequest(id string) control.Request {
	params, _ := json.Marshal(map[string]any{"id": id, "accountKey": quotaUsage("a", 100).AccountKey, "resetsAt": time.Now().Unix() + 3600})
	return control.Request{ID: "reserve-" + id, Method: "quota.schedule", Provider: "fixture", Session: "session", Text: "private test message", Params: params}
}

type quotaDB struct {
	*store.DB
	finished chan string
}

func (db *quotaDB) UpdateQuota(ctx context.Context, id, from, to string, next int64) error {
	err := db.DB.UpdateQuota(ctx, id, from, to, next)
	if to != "sending" {
		db.finished <- to
	}
	return err
}

func newQuotaDispatcher(t *testing.T) (*control.Dispatcher, *quotaDB, *quotaProvider) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	db := &quotaDB{st, make(chan string, 16)}
	p := &quotaProvider{cwd: t.TempDir(), usage: func(context.Context) (provider.Usage, error) { return quotaUsage("a", 0), nil }}
	d := &control.Dispatcher{Execute: db.Execute, Providers: map[string]provider.Provider{"fixture": p}, Assets: quotaAssets{},
		QuotaGrant: func(peer string) string { return "paired:" + peer }}
	d.SetQuotaStore(db)
	return d, db, p
}

func (db *quotaDB) due(t *testing.T) {
	t.Helper()
	if _, err := db.Exec("UPDATE quota_sends SET next_at=0 WHERE status='waiting'"); err != nil {
		t.Fatal(err)
	}
}
func (db *quotaDB) run(t *testing.T, d *control.Dispatcher, want string) {
	t.Helper()
	db.due(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); d.RunQuota(ctx) }()
	defer func() { cancel(); <-done }()
	select {
	case state := <-db.finished:
		if state != want {
			t.Fatalf("transition to %q, want %q", state, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("due work did not run")
	}
}
func TestQuotaRemoteDisconnectedRunsOnceWithReferences(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	r := quotaRequest("first")
	r.Targets = []control.ComposerTarget{{Device: "local"}}
	r.Text = "#Studio"
	r.PromptSpans = provider.PromptSpans{{Start: 0, End: len(r.Text), Label: "#Studio", Kind: "device", Device: "local", Target: 1}}
	r.Model = "fixture-model"
	r.Attachments = []string{"upload"}
	r.Resources = []provider.ComposerResource{{Kind: "skill", Name: "review"}}
	r.Options.CWD = p.cwd
	ctx, cancel := context.WithCancel(control.WithRemoteIdentity(t.Context(), "host/phone"))
	defer cancel()
	if bad := d.HandleRemote(t.Context(), r); bad.Error == "" {
		t.Fatal("unauthenticated controller scheduled a send")
	}
	r.ID = "reservation"
	resp := d.HandleRemote(ctx, r)
	if resp.Error != "" {
		t.Fatal(resp.Error)
	}
	if strings.Contains(string(resp.Result), "Device Link") || !strings.Contains(string(resp.Result), "#Studio") {
		t.Fatal("schedule exposed execution text")
	}
	if replay := d.HandleRemote(ctx, r); replay.Error != "" || string(replay.Result) != string(resp.Result) {
		t.Fatal("missing original schedule receipt", replay.Error)
	}
	cancel()
	if p.count.Load() != 0 {
		t.Fatal("schedule read quota twice")
	}
	wantText := (provider.PromptRoute{Device: "local"}).Expand("#Studio", false)
	wantSpans := provider.PromptSpans{{Start: 0, End: len(wantText), Label: "#Studio", Kind: "device", Device: "local"}}
	var raw []byte
	if err := db.QueryRow("SELECT response FROM command_receipts WHERE id=?", r.ID).Scan(&raw); err != nil || strings.Contains(string(raw), wantText) {
		t.Fatal("stored prompt in command receipt", err)
	}
	p.submit = func(ctx context.Context, session, text, model string, ids []string) error {
		if session != r.Session || text != wantText || model != r.Model || !slices.Equal(ids, r.Attachments) || !slices.Equal(provider.SelectedResources(ctx), r.Resources) || !slices.Equal(provider.SelectedSpans(ctx), wantSpans) {
			t.Errorf("send fields not preserved: text=%q spans=%+v", text, provider.SelectedSpans(ctx))
		}
		return nil
	}
	db.run(t, d, "")
	if p.sends.Load() != 1 || p.count.Load() != 1 {
		t.Fatal("wrong number of sends or checks")
	}
	if rows, err := db.ListQuota(t.Context(), control.QuotaScope{Provider: r.Provider, Session: r.Session}); err != nil || len(rows) != 0 {
		t.Fatal("sent reservation retained", err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM command_receipts WHERE owner='remote:host/phone' AND id LIKE 'quota/%' AND state='done'").Scan(&count); err != nil || count != 1 {
		t.Fatal("wrong command owner", err)
	}
}

func TestQuotaListAndCancellationScope(t *testing.T) {
	d, _, p := newQuotaDispatcher(t)
	d.QuotaGrant = func(peer string) string {
		if peer == "host/revoked" {
			return ""
		}
		return "paired:" + peer
	}
	ctxA := control.WithRemoteIdentity(t.Context(), "host/phone")
	ctxC := control.WithRemoteIdentity(t.Context(), "host/laptop")
	revoked := control.WithRemoteIdentity(t.Context(), "host/revoked")

	r := quotaRequest("phone")
	if resp := d.HandleRemote(ctxA, r); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	// Host B, creator A, and another authorized controller C all see the session's reservation.
	r.Method = "quota.list"
	for _, c := range []context.Context{ctxA, ctxC, t.Context()} {
		var jobs []control.QuotaItem
		result := d.HandleRequest(c, r)
		if result.Error != "" || json.Unmarshal(result.Result, &jobs) != nil || len(jobs) != 1 || jobs[0].Status != "waiting" || jobs[0].Text != r.Text {
			t.Fatalf("missing scheduled delivery: %s %s", result.Error, result.Result)
		}
	}
	// Unauthenticated and revoked controllers are rejected.
	if result := d.HandleRemote(t.Context(), r); result.Error == "" {
		t.Fatal("unauthenticated controller listed scheduled deliveries")
	}
	if result := d.HandleRemote(revoked, r); result.Error == "" {
		t.Fatal("revoked controller listed scheduled deliveries")
	}
	// Other sessions stay isolated.
	r.Session = "other"
	if result := d.HandleRemote(ctxC, r); string(result.Result) != "[]" {
		t.Fatal("shared with another session")
	}
	r.Session = "session"
	// Revoked controller cannot cancel.
	r.ID, r.Method = "cancel-revoked", "quota.cancel"
	if result := d.HandleRemote(revoked, r); result.Error == "" {
		t.Fatal("revoked controller cancelled the delivery")
	}
	// Authorized controller C can cancel A's reservation on host B.
	r.ID = "cancel-c"
	if result := d.HandleRemote(ctxC, r); result.Error != "" {
		t.Fatal("authorized controller C cancellation failed", result.Error)
	}
	r.Method = "quota.list"
	for _, c := range []context.Context{ctxA, ctxC, t.Context()} {
		if result := d.HandleRequest(c, r); string(result.Result) != "[]" || p.sends.Load() != 0 {
			t.Fatalf("cancelled item remained active: %s %s", result.Error, result.Result)
		}
	}
	// Reservations scheduled locally on host B are also visible to paired controllers A and C.
	localReq := quotaRequest("host-local")
	if resp := d.HandleRequest(t.Context(), localReq); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	localReq.Method = "quota.list"
	for _, c := range []context.Context{ctxA, ctxC, t.Context()} {
		var jobs []control.QuotaItem
		result := d.HandleRequest(c, localReq)
		if result.Error != "" || json.Unmarshal(result.Result, &jobs) != nil || len(jobs) != 1 || jobs[0].ID != "host-local" {
			t.Fatalf("host-local reservation missing on controller: %s %s", result.Error, result.Result)
		}
	}
}

func TestQuotaRetryDirectlyForTenMinutes(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	p.usage = func(context.Context) (provider.Usage, error) {
		return quotaUsage("a", 100), nil
	}
	p.submit = func(_ context.Context, _, text, _ string, _ []string) error {
		if text != "private test message" {
			t.Error("changed payload")
		}
		return &provider.Failure{Code: provider.UsageLimitExceeded, Cause: errors.New("refused")}
	}
	if r := d.HandleRequest(t.Context(), quotaRequest("recheck")); r.Error != "" {
		t.Fatal(r.Error)
	}
	start := time.Now().Unix()
	if _, err := db.Exec("UPDATE quota_sends SET resets_at=?", start); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 10; attempt++ {
		db.run(t, d, "waiting")
		var next int64
		var attempts int
		if err := db.QueryRow("SELECT next_at, attempts FROM quota_sends").Scan(&next, &attempts); err != nil || attempts != attempt || next != start+int64(attempt)*60 {
			t.Fatal("wrong retry slot", attempts, next-start, err)
		}
	}
	db.run(t, d, "failed")
	if p.sends.Load() != 11 || p.count.Load() != 11 {
		t.Fatal("stale meter blocked a send or a receipt was reused", p.sends.Load())
	}
}

func TestQuotaSkipsMissedMinutesAndExpires(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	p.usage = func(context.Context) (provider.Usage, error) { return provider.Usage{}, provider.ErrUnavailable }
	if r := d.HandleRequest(t.Context(), quotaRequest("late")); r.Error != "" {
		t.Fatal(r.Error)
	}
	reset := time.Now().Unix() - 9*60 - 5
	if _, err := db.Exec("UPDATE quota_sends SET resets_at=?", reset); err != nil {
		t.Fatal(err)
	}
	db.run(t, d, "waiting")
	due, err := db.UpcomingQuota(t.Context())
	if err != nil || len(due) != 1 || due[0].Next != reset+600 {
		t.Fatal("missed slots extended the window", due, err)
	}
	if _, err := db.Exec("UPDATE quota_sends SET resets_at=?", time.Now().Unix()-601); err != nil {
		t.Fatal(err)
	}
	db.run(t, d, "failed")
	if p.sends.Load() != 0 || p.count.Load() != 1 {
		t.Fatal("expired reservation triggered an attempt")
	}
}

func TestQuotaStopsOnSuccessEvenWithNoMeter(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	p.usage = func(context.Context) (provider.Usage, error) {
		return provider.UsageIdentity("fixture", "a", "", ""), nil
	}
	p.submit = func(context.Context, string, string, string, []string) error {
		if p.sends.Load() == 1 {
			return &provider.Failure{Code: provider.RateLimitExceeded, Cause: errors.New("slow down")}
		}
		return nil
	}
	r := quotaRequest("recover")
	if result := d.HandleRequest(t.Context(), r); result.Error != "" {
		t.Fatal(result.Error)
	}
	db.run(t, d, "waiting")
	db.run(t, d, "")
	if due, err := db.UpcomingQuota(t.Context()); err != nil || len(due) != 0 || p.sends.Load() != 2 {
		t.Fatal("success did not retire the job", due, err)
	}
}

func TestQuotaAsyncRefusalNeedsExactUnusedTurn(t *testing.T) {
	for _, scenario := range []string{"turn", "client", "other-client", "other-turn", "progress", "tool", "partial", "billing", "success"} {
		t.Run(scenario, func(t *testing.T) {
			d, db, p := newQuotaDispatcher(t)
			log := provider.NewEventLog()
			p.submit = func(ctx context.Context, session, text, model string, files []string) error {
				s := provider.ScheduledSubmissionFrom(ctx)
				s.Begin(log)
				if scenario == "client" || scenario == "other-client" {
					s.ClientID = "client"
				} else {
					s.TurnID = "attempt"
				}
				event := provider.StreamEvent{Kind: "turn", SessionID: session, TurnID: "attempt", Status: "failed", FailureCode: provider.UsageLimitExceeded}
				switch scenario {
				case "progress":
					log.Publish(provider.StreamEvent{Kind: "text", SessionID: session, TurnID: "attempt", Delta: "answer"})
				case "success":
					event.Status, event.FailureCode = "completed", ""
				case "billing":
					event.FailureCode = provider.BillingIssue
				}
				log.Publish(event)
				return nil
			}
			p.history = func(ctx context.Context, id string) (provider.Transcript, error) {
				h := provider.Transcript{Session: provider.Session{ID: id, Status: "idle"}}
				if p.sends.Load() == 0 {
					return h, nil
				}
				input := provider.Item{Type: "userMessage", Role: "user", ClientMessageID: "client"}
				turn := provider.Turn{ID: "attempt", Status: "failed", FailureCode: provider.UsageLimitExceeded, Items: []provider.Item{input, {Role: "system", Type: "error"}}}
				switch scenario {
				case "other-client":
					turn.Items[0].ClientMessageID = "someone-else"
				case "other-turn":
					turn.ID = "someone-else"
				case "tool":
					turn.Items = append(turn.Items, provider.Item{Role: "tool", Type: "commandExecution"})
				case "partial":
					h.PartialTurn = turn.ID
				}
				h.Turns = []provider.Turn{turn}
				return h, nil
			}
			if r := d.HandleRequest(t.Context(), quotaRequest("async")); r.Error != "" {
				t.Fatal(r.Error)
			}
			if scenario == "turn" || scenario == "client" {
				db.run(t, d, "waiting")
				p.submit = nil
				db.run(t, d, "")
				if p.sends.Load() != 2 {
					t.Fatal("refusal did not create a new attempt")
				}
			} else {
				db.run(t, d, "")
			}
			if jobs, err := db.UpcomingQuota(t.Context()); err != nil || len(jobs) != 0 {
				t.Fatal("unexpected replay", jobs, err)
			}
		})
	}
}

func TestQuotaAccountGrantAndUncertainWrite(t *testing.T) {
	for _, scenario := range []string{"account", "authorization", "uncertain", "failed", "removed"} {
		t.Run(scenario, func(t *testing.T) {
			d, db, p := newQuotaDispatcher(t)
			ctx := control.WithRemoteIdentity(t.Context(), "host/phone")
			if result := d.HandleRemote(ctx, quotaRequest(scenario)); result.Error != "" {
				t.Fatal(result.Error)
			}
			want, sends := "failed", int32(0)
			switch scenario {
			case "account":
				p.usage = func(context.Context) (provider.Usage, error) { return quotaUsage("b", 10), nil }
			case "authorization":
				d.QuotaGrant = func(string) string { return "new-pairing" }
			case "uncertain":
				want, sends = "uncertain", 1
				p.submit = func(context.Context, string, string, string, []string) error {
					return &control.ResponseError{Code: control.WriteOutcomeUnknown, Message: "transport lost"}
				}
			case "failed":
				sends = 1
				p.submit = func(context.Context, string, string, string, []string) error { return provider.ErrSessionReadOnly }
			case "removed":
				if _, err := db.Exec("INSERT INTO removed_sessions VALUES('fixture','session')"); err != nil {
					t.Fatal(err)
				}
			}
			db.run(t, d, want)
			if err := db.RecoverQuota(t.Context()); err != nil {
				t.Fatal(err)
			}
			if jobs, err := db.UpcomingQuota(t.Context()); err != nil || len(jobs) != 0 || p.sends.Load() != sends {
				t.Fatal("incorrect submission or replay", err)
			}
		})
	}
}

func TestQuotaPreviewMatchesListAndReplayWithoutChangingSend(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	r := quotaRequest("preview")
	r.Text = "  一\r\n\t二\u2028" + strings.Repeat("文", 180) + " "
	want := "一 二 " + strings.Repeat("文", 155) + "…"
	for range 2 {
		var row control.QuotaItem
		resp := d.HandleRequest(t.Context(), r)
		if resp.Error != "" || json.Unmarshal(resp.Result, &row) != nil || row.Text != want {
			t.Fatalf("unexpected preview: %q, %v", row.Text, resp.Error)
		}
	}
	list := d.HandleRequest(t.Context(), control.Request{Method: "quota.list", Provider: r.Provider, Session: r.Session})
	var rows []control.QuotaItem
	if list.Error != "" || json.Unmarshal(list.Result, &rows) != nil || len(rows) != 1 || rows[0].Text != want {
		t.Fatal("list and scheduling preview differ", list.Error)
	}
	var raw []byte
	if err := db.QueryRow("SELECT response FROM command_receipts WHERE id=?", r.ID).Scan(&raw); err != nil || strings.Contains(string(raw), "文") {
		t.Fatal("saved preview in permanent receipt", err)
	}
	p.submit = func(_ context.Context, _, text, _ string, _ []string) error {
		if text != r.Text {
			t.Error("the preview replaced the original message")
		}
		return nil
	}
	db.run(t, d, "")
}

func TestQuotaDefersUntilSessionAndQueueAreIdle(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	for _, id := range []string{"first", "second"} {
		r := quotaRequest(id)
		r.Text = id
		if result := d.HandleRequest(t.Context(), r); result.Error != "" {
			t.Fatal(result.Error)
		}
	}
	p.history = func(ctx context.Context, id string) (provider.Transcript, error) {
		h := provider.Transcript{Session: provider.Session{ID: id, Status: "idle"}}
		if p.sends.Load() > 0 {
			h.Session.ActiveTurnID = "first"
		}
		return h, nil
	}
	p.submit = func(_ context.Context, _, text, _ string, _ []string) error {
		if p.sends.Load() == 1 && text != "first" || p.sends.Load() == 2 && text != "second" {
			t.Error("changed reservation order")
		}
		return nil
	}
	db.due(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); d.RunQuota(ctx) }()
	defer func() { cancel(); <-done }()
	for _, want := range []string{"", "waiting"} {
		select {
		case got := <-db.finished:
			if got != want {
				t.Fatalf("unexpected transition %q, want %q", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("did not process both reservations")
		}
	}
	cancel()
	<-done
	for _, history := range []provider.Transcript{
		{Session: provider.Session{ID: "session", Status: "unknown"}},
		{Session: provider.Session{ID: "session", Status: "idle"}, Turns: []provider.Turn{{Status: "inProgress"}}},
		{Session: provider.Session{ID: "session", Status: "idle"}, Queue: &provider.MessageQueue{State: "unknown"}},
		{Session: provider.Session{ID: "session", Status: "completed"}, Queue: &provider.MessageQueue{State: "ready", Messages: []provider.QueuedMessage{{ID: "other"}}}},
	} {
		p.history = func(context.Context, string) (provider.Transcript, error) { return history, nil }
		db.run(t, d, "waiting")
	}
	if p.sends.Load() != 1 {
		t.Fatal("sent into a busy or uncertain session")
	}
	p.history = nil
	db.run(t, d, "")
	if p.sends.Load() != 2 {
		t.Fatal("did not resume when idle")
	}
}

type checkingQuotaProvider struct {
	*quotaProvider
	ready  bool
	checks int
}

func (p *checkingQuotaProvider) Status(ctx context.Context) provider.Status {
	status := p.quotaProvider.Status(ctx)
	status.Capabilities.QueueInput = true
	return status
}

func (p *checkingQuotaProvider) ScheduledSessionReady(ctx context.Context, history provider.Transcript) bool {
	p.checks++
	return p.ready && ctx.Err() == nil && (history.Session.Status == "notLoaded" || history.Session.Status == "systemError")
}

func quotaFailedTurn(status string) provider.Transcript {
	return provider.Transcript{
		Session: provider.Session{ID: "session", Status: status},
		Turns:   []provider.Turn{{ID: "last", Status: "failed"}},
		Queue:   &provider.MessageQueue{State: "ready"},
	}
}

func TestQuotaProviderConfirmsReadinessAfterFailedTurn(t *testing.T) {
	for _, status := range []string{"notLoaded", "systemError"} {
		t.Run(status, func(t *testing.T) {
			d, db, p := newQuotaDispatcher(t)
			p.history = func(context.Context, string) (provider.Transcript, error) {
				return quotaFailedTurn(status), nil
			}
			r := quotaRequest("recovery")
			if result := d.HandleRequest(t.Context(), r); result.Error != "" {
				t.Fatal(result.Error)
			}
			db.run(t, d, "waiting") // No provider-specific evidence.
			checker := &checkingQuotaProvider{quotaProvider: p}
			d.Providers[r.Provider] = checker
			db.run(t, d, "waiting")
			if checker.checks != 1 || p.sends.Load() != 0 {
				t.Fatal("did not wait for the provider to confirm readiness")
			}
			checker.ready = true
			db.run(t, d, "")
			if checker.checks != 2 || p.sends.Load() != 1 {
				t.Fatal("did not send exactly once after recovery")
			}
			if jobs, err := db.UpcomingQuota(t.Context()); err != nil || len(jobs) != 0 {
				t.Fatal("sent message remained scheduled", err)
			}
		})
	}
}

func TestQuotaProviderReadinessCannotOverrideSessionSafety(t *testing.T) {
	for name, change := range map[string]func(*provider.Transcript){
		"different session": func(h *provider.Transcript) { h.Session.ID = "other" },
		"read only":         func(h *provider.Transcript) { h.Session.WriteAccess = provider.WriteReadOnly },
		"unconfirmed":       func(h *provider.Transcript) { h.Session.WriteAccess = provider.WriteUnconfirmed },
		"active":            func(h *provider.Transcript) { h.Session.ActiveTurnID = "active" },
		"delegation":        func(h *provider.Transcript) { h.Session.DelegationRunning = true },
		"missing turn":      func(h *provider.Transcript) { h.Turns = nil },
		"unfinished turn":   func(h *provider.Transcript) { h.Turns[0].Status = "inProgress" },
		"missing queue":     func(h *provider.Transcript) { h.Queue = nil },
		"unknown queue":     func(h *provider.Transcript) { h.Queue.State = "unknown" },
		"queued message":    func(h *provider.Transcript) { h.Queue.Messages = []provider.QueuedMessage{{ID: "pending"}} },
	} {
		t.Run(name, func(t *testing.T) {
			d, db, p := newQuotaDispatcher(t)
			r := quotaRequest("unsafe")
			checker := &checkingQuotaProvider{quotaProvider: p, ready: true}
			d.Providers[r.Provider] = checker
			p.history = func(context.Context, string) (provider.Transcript, error) {
				history := quotaFailedTurn("notLoaded")
				change(&history)
				return history, nil
			}
			if result := d.HandleRequest(t.Context(), r); result.Error != "" {
				t.Fatal(result.Error)
			}
			db.run(t, d, "waiting")
			if checker.checks != 0 || p.sends.Load() != 0 {
				t.Fatal("provider-specific check bypassed a shared precondition")
			}
		})
	}
}

func TestQuotaCancelDuringUsagePreventsSend(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	r := quotaRequest("inflight")
	if result := d.HandleRequest(t.Context(), r); result.Error != "" {
		t.Fatal(result.Error)
	}
	// The controller may cancel while the provider is refreshing usage.
	// A late successful read must not revive the cancelled reservation.
	p.usage = func(ctx context.Context) (provider.Usage, error) {
		cancel := control.Request{ID: "cancel", Method: "quota.cancel", Provider: r.Provider, Session: r.Session, Params: r.Params}
		if result := d.HandleRequest(ctx, cancel); result.Error != "" {
			t.Error("cancel failed", result.Error)
		}
		return quotaUsage("a", 0), nil
	}
	db.run(t, d, "failed")
	rows, err := db.ListQuota(t.Context(), control.QuotaScope{Provider: r.Provider, Session: r.Session})
	if err != nil || len(rows) != 0 || p.sends.Load() != 0 {
		t.Fatal("late result revived a cancelled reservation", err)
	}
}

type streamingQuotaProvider struct {
	*quotaProvider
	log *provider.EventLog
}

func (p *streamingQuotaProvider) Watch(ctx context.Context, session, epoch string, after int64) (provider.StreamBatch, error) {
	return p.log.Watch(ctx, session, epoch, after)
}

func (p *streamingQuotaProvider) Probe(ctx context.Context, session, epoch string, after int64) (provider.StreamBatch, error) {
	return p.log.Probe(ctx, session, epoch, after)
}

func TestQuotaWatchWakesControllersOnScheduleAndCancel(t *testing.T) {
	d, _, p := newQuotaDispatcher(t)
	sp := &streamingQuotaProvider{quotaProvider: p, log: provider.NewEventLog()}
	d.Providers["fixture"] = sp
	ctxA := control.WithRemoteIdentity(t.Context(), "host/a")
	ctxC := control.WithRemoteIdentity(t.Context(), "host/c")

	// Initial probe supplies the session's stream boundary and quotaRevision.
	probeResp := d.HandleRemote(ctxC, control.Request{Method: "watch", Provider: "fixture", Session: "session", Probe: true})
	var probe provider.StreamBatch
	if probeResp.Error != "" || json.Unmarshal(probeResp.Result, &probe) != nil || probe.QuotaRevision == 0 {
		t.Fatalf("initial probe missing quotaRevision: %s %s", probeResp.Error, probeResp.Result)
	}

	// Start a blocking watch on controller C and an unrelated session watch.
	watchDone := make(chan provider.StreamBatch, 1)
	go func() {
		resp := d.HandleRemote(ctxC, control.Request{Method: "watch", Provider: "fixture", Session: "session", Epoch: probe.Epoch, After: probe.Cursor, QuotaRevision: probe.QuotaRevision})
		var b provider.StreamBatch
		if resp.Error == "" {
			_ = json.Unmarshal(resp.Result, &b)
		}
		watchDone <- b
	}()
	otherCtx, cancelOther := context.WithCancel(ctxC)
	defer cancelOther()
	otherDone := make(chan struct{})
	go func() {
		defer close(otherDone)
		_ = d.HandleRemote(otherCtx, control.Request{Method: "watch", Provider: "fixture", Session: "other-session", Epoch: probe.Epoch, After: probe.Cursor, QuotaRevision: probe.QuotaRevision})
	}()
	// Give the watch goroutines a moment to register.
	time.Sleep(25 * time.Millisecond)

	// Controller A schedules a quota send on B; C's watch wakes immediately.
	r := quotaRequest("shared-watch")
	if resp := d.HandleRemote(ctxA, r); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	var afterSchedule provider.StreamBatch
	select {
	case afterSchedule = <-watchDone:
	case <-time.After(2 * time.Second):
		t.Fatal("controller C watch did not wake on quota.schedule")
	}
	if afterSchedule.QuotaRevision <= probe.QuotaRevision || afterSchedule.Epoch != probe.Epoch || afterSchedule.Cursor != probe.Cursor {
		t.Fatalf("unexpected wake batch: %+v", afterSchedule)
	}
	select {
	case <-otherDone:
		t.Fatal("unrelated session watch woke up on another session's quota change")
	default:
	}

	// Gap-free check: passing a stale QuotaRevision wakes immediately without waiting.
	staleResp := d.HandleRemote(ctxC, control.Request{Method: "watch", Provider: "fixture", Session: "session", Epoch: probe.Epoch, After: probe.Cursor, QuotaRevision: probe.QuotaRevision})
	var staleBatch provider.StreamBatch
	if staleResp.Error != "" || json.Unmarshal(staleResp.Result, &staleBatch) != nil || staleBatch.QuotaRevision != afterSchedule.QuotaRevision {
		t.Fatalf("stale QuotaRevision did not return immediately: %s %+v", staleResp.Error, staleBatch)
	}

	// Next watch wakes when C cancels the reservation.
	go func() {
		resp := d.HandleRemote(ctxA, control.Request{Method: "watch", Provider: "fixture", Session: "session", Epoch: afterSchedule.Epoch, After: afterSchedule.Cursor, QuotaRevision: afterSchedule.QuotaRevision})
		var b provider.StreamBatch
		if resp.Error == "" {
			_ = json.Unmarshal(resp.Result, &b)
		}
		watchDone <- b
	}()
	time.Sleep(25 * time.Millisecond)
	r.ID, r.Method = "cancel-shared", "quota.cancel"
	if resp := d.HandleRemote(ctxC, r); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	select {
	case afterCancel := <-watchDone:
		if afterCancel.QuotaRevision <= afterSchedule.QuotaRevision {
			t.Fatalf("quotaRevision did not advance on cancel: %+v", afterCancel)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("controller A watch did not wake on quota.cancel")
	}

	// Lifecycle watches remain scoped strictly to turn/approval metadata.
	lifeResp := d.HandleRemote(ctxC, control.Request{Method: "watch", Provider: "fixture", Session: "session", Lifecycle: true, Probe: true})
	var life provider.StreamBatch
	if lifeResp.Error != "" || json.Unmarshal(lifeResp.Result, &life) != nil || life.QuotaRevision != 0 {
		t.Fatalf("lifecycle watch should omit quotaRevision: %s %+v", lifeResp.Error, life)
	}
}

func TestQuotaEditWaitingMessage(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	ctx := control.WithRemoteIdentity(t.Context(), "host/phone")
	r := quotaRequest("edit")
	r.Text = strings.Repeat("长消息\n", 80) + "tail"
	r.Attachments = []string{"upload"}
	r.Model = "original"
	if res := d.HandleRemote(ctx, r); res.Error != "" {
		t.Fatal(res.Error)
	}
	scope := control.QuotaScope{Provider: r.Provider, Session: r.Session}
	before, err := db.WaitingQuota(ctx, scope, "edit")
	if err != nil {
		t.Fatal(err)
	}
	read := control.Request{ID: "read", Method: "quota.read", Provider: r.Provider, Session: r.Session, Params: json.RawMessage(`{"id":"edit"}`)}
	var detail struct {
		Text, EditVersion string
		AttachmentCount   int
	}
	resp := d.HandleRequest(t.Context(), read)
	if resp.Error != "" || json.Unmarshal(resp.Result, &detail) != nil || detail.Text != r.Text || detail.EditVersion == "" || detail.AttachmentCount != 1 || strings.Contains(string(resp.Result), "upload") {
		t.Fatal("missing full scoped input or leaked upload ID", resp.Error)
	}
	read.Session = "other"
	if d.HandleRemote(ctx, read).Error == "" {
		t.Fatal("wrong session read")
	}
	edit := control.Request{ID: "edit-once", Provider: r.Provider, Session: r.Session, Method: "quota.edit", Text: "更新\n" + r.Text}
	edit.Params, _ = json.Marshal(map[string]string{"id": "edit", "version": detail.EditVersion})
	if resp = d.HandleRequest(t.Context(), edit); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	if resp = d.HandleRequest(t.Context(), edit); resp.Error != "" {
		t.Fatal("replayed edit", resp.Error)
	}
	edit.ID = "stale-edit"
	if d.HandleRemote(ctx, edit).Error == "" {
		t.Fatal("replaced newer text")
	}
	after, err := db.WaitingQuota(ctx, scope, "edit")
	if err != nil || after.Send.ID == before.Send.ID || after.Send.Text != edit.Text || after.QuotaScope != before.QuotaScope || after.ResetsAt != before.ResetsAt || after.Send.Model != r.Model || !slices.Equal(after.Send.Attachments, r.Attachments) {
		t.Fatal("reservation changed", err)
	}
	if err := db.DB.UpdateQuota(ctx, before.Send.ID, "waiting", "sending", 0); err == nil {
		t.Fatal("old payload claimed after edit")
	}
	rows, err := db.ListQuota(ctx, scope)
	if err != nil || len(rows) != 1 || rows[0].Text != control.QuotaPreview(edit.Text) {
		t.Fatal("preview did not refresh", err)
	}
	p.submit = func(_ context.Context, session, text, model string, files []string) error {
		if text != edit.Text || session != r.Session || model != r.Model || !slices.Equal(files, r.Attachments) {
			t.Error("sent wrong input")
		}
		return nil
	}
	db.run(t, d, "")
	if p.sends.Load() != 1 {
		t.Fatal("edited delivery was not sent exactly once")
	}
}

func TestQuotaEditUnexpandedSelection(t *testing.T) {
	d, db, p := newQuotaDispatcher(t)
	r := quotaRequest("selection")
	r.Text = "#Studio"
	r.Targets = []control.ComposerTarget{{Device: "local"}}
	r.PromptSpans = provider.PromptSpans{{End: len(r.Text), Label: r.Text, Target: 1}}
	if res := d.HandleRequest(t.Context(), r); res.Error != "" {
		t.Fatal(res.Error)
	}
	read := control.Request{ID: "read", Provider: r.Provider, Session: r.Session, Method: "quota.read", Params: json.RawMessage(`{"id":"selection"}`)}
	var detail struct{ Text, EditVersion string }
	resp := d.HandleRequest(t.Context(), read)
	if resp.Error != "" || json.Unmarshal(resp.Result, &detail) != nil || detail.Text != r.Text || detail.EditVersion == "" {
		t.Fatal("missing selection", resp.Error)
	}
	edit := control.Request{ID: "edit", Provider: r.Provider, Session: r.Session, Method: "quota.edit", Text: "去掉引用"}
	edit.Params, _ = json.Marshal(map[string]string{"id": "selection", "version": detail.EditVersion})
	if res := d.HandleRequest(t.Context(), edit); res.Error == "" {
		t.Fatal("silently removed selection")
	}
	const prefix = "请检查\n"
	edit.ID, edit.Text = "update", prefix+r.Text
	if res := d.HandleRequest(t.Context(), edit); res.Error != "" {
		t.Fatal(res.Error)
	}
	p.submit = func(ctx context.Context, session, text, model string, ids []string) error {
		spans := provider.SelectedSpans(ctx)
		if text != prefix+(provider.PromptRoute{Device: "local"}).Expand(r.Text, false) || len(spans) != 1 || spans[0].Start != len(prefix) || spans[0].End != len(text) {
			t.Error("wrong expansion after editing")
		}
		return nil
	}
	db.run(t, d, "")
	if p.sends.Load() != 1 {
		t.Fatal("no edited delivery")
	}
}
