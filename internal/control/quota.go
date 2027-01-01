package control

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/monkeyWie/goswarm/internal/device"
	"github.com/monkeyWie/goswarm/internal/provider"
)

type QuotaItem struct {
	ID       string `json:"id"`
	ResetsAt int64  `json:"resetsAt"`
	Status   string `json:"status"`
	Text     string `json:"text"`
	Model    string `json:"model"`
}

// Reservations still contain the composer's unexpanded target indices.
// Fill optional display kinds before projecting labels or moving spans.
func (r Request) quotaSpans() provider.PromptSpans {
	spans := slices.Clone(r.PromptSpans)
	for i, span := range spans {
		if span.Kind == "" && span.Target > 0 && span.Target <= len(r.Targets) {
			spans[i].Kind = targetSpanKind(r.Targets[span.Target-1])
		}
	}
	return spans
}

func (r Request) QuotaPreview() string { return QuotaPreview(r.quotaSpans().PlainText(r.Text)) }

// QuotaPreview bounds the list and scheduling response, including receipt
// replays. The queued request keeps the exact message until it is delivered.
func QuotaPreview(text string) string {
	const limit = 160
	line := make([]rune, 0, limit+2)
	space := false
	for _, ch := range text {
		if unicode.IsSpace(ch) || unicode.IsControl(ch) {
			space = len(line) != 0
			continue
		}
		if space {
			line = append(line, ' ')
			space = false
		}
		line = append(line, ch)
		if len(line) > limit {
			return strings.TrimSpace(string(line[:limit-1])) + "…"
		}
	}
	return string(line)
}

// Peer is the authenticated incoming route. A blank peer is the host itself.
type QuotaScope struct {
	Provider, Session, Peer, Grant string
}

type QuotaJob struct {
	QuotaScope
	ID, AccountKey string
	ResetsAt       int64
	Attempts       int
	Send           Request
	started        bool
	recheck        bool
}

const (
	quotaRetryInterval = 60 // Unix seconds
	quotaRetries       = 10
)

func (j QuotaJob) deadline() int64 { return j.ResetsAt + quotaRetries*quotaRetryInterval }

// Anchor retries to the reset, skipping missed slots instead of replaying
// a burst after sleep or adding the duration of each provider call.
func (j QuotaJob) nextRetry(now int64) (int64, bool) {
	if j.Attempts >= quotaRetries || now >= j.deadline() {
		return 0, false
	}
	slot := max(int64(j.Attempts)+1, (now-j.ResetsAt)/quotaRetryInterval+1)
	return j.ResetsAt + slot*quotaRetryInterval, true
}

type QuotaDue struct {
	Command, Provider, Session string
	Next                       int64
}

type QuotaStore interface {
	ReserveQuota(context.Context, QuotaJob) error
	ListQuota(context.Context, QuotaScope) ([]QuotaItem, error)
	CancelQuota(context.Context, QuotaScope, string) error
	WaitingQuota(context.Context, QuotaScope, string) (QuotaJob, error)
	EditQuota(context.Context, QuotaJob, string) error
	RecoverQuota(context.Context) error
	UpcomingQuota(context.Context) ([]QuotaDue, error)
	LoadQuota(context.Context, string) (QuotaJob, error)
	UpdateQuota(ctx context.Context, command, from, to string, next int64) error
}

type quotaScheduler struct {
	store   QuotaStore
	wake    chan struct{}
	mu      sync.Mutex
	nextRev uint64
	revs    map[mutationKey]uint64
	waiters map[mutationKey]map[chan struct{}]struct{}
}

// SetQuotaStore is called during host construction, before starting RPCs.
func (d *Dispatcher) SetQuotaStore(store QuotaStore) {
	d.quota = &quotaScheduler{
		store:   store,
		wake:    make(chan struct{}, 1),
		nextRev: 1,
		revs:    map[mutationKey]uint64{},
		waiters: map[mutationKey]map[chan struct{}]struct{}{},
	}
}

func (q *quotaScheduler) notify() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *quotaScheduler) revision(provider, session string) uint64 {
	if q == nil {
		return 0
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if rev := q.revs[mutationKey{provider, session}]; rev != 0 {
		return rev
	}
	return 1
}

func (q *quotaScheduler) changed(provider, session string) {
	if q == nil {
		return
	}
	key := mutationKey{provider, session}
	q.mu.Lock()
	q.nextRev++
	rev := q.nextRev
	if _, ok := q.revs[key]; !ok && len(q.revs) >= 1024 {
		clear(q.revs)
	}
	q.revs[key] = rev
	for ch := range q.waiters[key] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	q.mu.Unlock()
}

func (q *quotaScheduler) changedAll() {
	if q == nil {
		return
	}
	q.mu.Lock()
	q.nextRev++
	rev := q.nextRev
	for key, group := range q.waiters {
		q.revs[key] = rev
		for ch := range group {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
	q.mu.Unlock()
}

func (q *quotaScheduler) subscribe(provider, session string) (uint64, <-chan struct{}, func()) {
	if q == nil {
		return 0, nil, func() {}
	}
	key := mutationKey{provider, session}
	ch := make(chan struct{}, 1)
	q.mu.Lock()
	rev := q.revs[key]
	if rev == 0 {
		rev = 1
	}
	group := q.waiters[key]
	if group == nil {
		group = map[chan struct{}]struct{}{}
		q.waiters[key] = group
	}
	group[ch] = struct{}{}
	q.mu.Unlock()
	unsub := func() {
		q.mu.Lock()
		if group := q.waiters[key]; group != nil {
			delete(group, ch)
			if len(group) == 0 {
				delete(q.waiters, key)
			}
		}
		q.mu.Unlock()
	}
	return rev, ch, unsub
}

var quotaID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func (d *Dispatcher) quotaScope(ctx context.Context, r Request) (QuotaScope, error) {
	var scope QuotaScope
	if d.quota == nil || d.Execute == nil || r.Provider == "" || r.Session == "" || len(r.Session) > 512 || strings.ContainsRune(r.Session, 0) {
		return scope, errors.New("无法确认定时发送的会话")
	}
	scope.Provider, scope.Session = r.Provider, r.Session
	if peer, remote := ctx.Value(remoteIdentityKey{}).(string); remote {
		if peer == "" || d.QuotaGrant == nil {
			return scope, errors.New("设备授权不可用")
		}
		scope.Peer, scope.Grant = peer, d.QuotaGrant(peer)
		if scope.Grant == "" {
			return scope, errors.New("设备授权已失效")
		}
	}
	return scope, nil
}

func (d *Dispatcher) manageQuota(ctx context.Context, r Request) (any, error) {
	scope, err := d.quotaScope(ctx, r)
	if err != nil {
		return nil, err
	}
	if r.Method == "quota.list" {
		return d.quota.store.ListQuota(ctx, scope)
	}
	var in struct{ ID, Version string }
	if json.Unmarshal(r.Params, &in) != nil || !quotaID.MatchString(in.ID) {
		return nil, errors.New("请选择定时发送的消息")
	}
	switch r.Method {
	case "quota.read", "quota.edit":
		job, err := d.quota.store.WaitingQuota(ctx, scope, in.ID)
		if err != nil {
			return nil, err
		}
		send := &job.Send
		version := provider.QueueVersion([]byte(send.ID))
		if r.Method == "quota.read" {
			return map[string]any{"text": send.quotaSpans().PlainText(send.Text), "editVersion": version, "attachmentCount": len(send.Attachments)}, nil
		}
		if in.Version != version {
			return nil, provider.ErrTurnChanged
		}
		if len(r.Text) > 1<<20 || strings.TrimSpace(r.Text) == "" && len(send.Attachments) == 0 {
			return nil, errors.New("无效的待发送消息")
		}
		send.Text, send.PromptSpans, err = send.quotaSpans().EditPrompt(send.Text, r.Text)
		if err != nil {
			return nil, err
		}
		if !validComposerSelection(*send) {
			return nil, provider.ErrQueueReference
		}
		// Invalidate a preflight already holding the old payload. It may no
		// longer claim, retry or fail the edited reservation by its old command.
		previous := send.ID
		send.ID = "quota/" + device.Random()
		if err = d.quota.store.EditQuota(ctx, job, previous); err != nil {
			return nil, err
		}
	case "quota.cancel":
		if err := d.quota.store.CancelQuota(ctx, scope, in.ID); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("无效的定时发送操作")
	}
	d.quota.changed(scope.Provider, scope.Session)
	d.quota.notify()
	return nil, nil
}

func (d *Dispatcher) scheduleQuota(ctx context.Context, r Request, p provider.Provider, status provider.Status) (any, error) {
	scope, err := d.quotaScope(ctx, r)
	if err != nil {
		return nil, err
	}
	var in struct {
		ID, AccountKey string
		ResetsAt       int64
	}
	if json.Unmarshal(r.Params, &in) != nil || !quotaID.MatchString(in.ID) || in.ResetsAt <= time.Now().Unix() || len(in.AccountKey) != 64 {
		return nil, errors.New("请重新检查额度和恢复时间")
	}
	if _, err := hex.DecodeString(in.AccountKey); err != nil {
		return nil, errors.New("无法确认额度账号")
	}
	if _, ok := p.(provider.UsageReader); !ok || !status.Capabilities.Usage || !status.Capabilities.Send {
		return nil, errors.New("此 Agent 暂不支持定时发送")
	}
	if r.Delegated || len(r.Attachments) > 32 || (strings.TrimSpace(r.Text) == "" && len(r.Attachments) == 0) || len(r.Model) > 4096 || !validComposerSelection(r) || len(r.Resources) > 0 && !validComposerWorkspace(r) {
		return nil, errors.New("无效的待发送消息")
	}
	if len(r.Attachments) > 0 {
		if _, ok := p.(provider.AttachmentSender); !ok || d.Assets == nil {
			return nil, errors.New("此 Agent 暂不支持附件")
		}
		for _, id := range r.Attachments {
			if id == "" || len(id) > 512 {
				return nil, errors.New("无效的附件")
			}
			if _, _, err := d.Assets.Input(r.Provider+"\x00"+r.Session, id); err != nil {
				return nil, errors.New("附件不可用，请重新上传")
			}
		}
	}
	// Keep only send inputs. A reservation cannot turn into a steer, inherit
	// an arbitrary delegation origin, or reuse the scheduling receipt.
	send := Request{ID: "quota/" + device.Random(), Provider: r.Provider, Session: r.Session, Method: "send", Text: r.Text, Model: r.Model, Attachments: r.Attachments, Targets: r.Targets, Resources: r.Resources, PromptSpans: r.PromptSpans}
	send.Options.CWD = r.Options.CWD
	job := QuotaJob{QuotaScope: scope, ID: in.ID, AccountKey: in.AccountKey, ResetsAt: in.ResetsAt, Send: send}
	if err := d.quota.store.ReserveQuota(ctx, job); err != nil {
		return nil, err
	}
	d.quota.changed(scope.Provider, scope.Session)
	d.quota.notify()
	return QuotaItem{ID: job.ID, ResetsAt: job.ResetsAt, Status: "waiting", Text: r.QuotaPreview(), Model: r.Model}, nil
}

// RunQuota belongs to the embedded host lifetime. At most four independent
// sessions can check or submit at once. The next due time drives the timer.
func (d *Dispatcher) RunQuota(ctx context.Context) {
	q := d.quota
	if q == nil {
		return
	}
	active := map[mutationKey]bool{}
	done := make(chan mutationKey, 4)
	var observers sync.WaitGroup
	defer observers.Wait()
	defer func() {
		for len(active) > 0 {
			delete(active, <-done)
		}
	}()
	recovered := false
	for ctx.Err() == nil {
		delay := time.Minute
		if !recovered {
			if q.store.RecoverQuota(ctx) == nil {
				recovered = true
				q.changedAll()
			}
		}
		if recovered && len(active) < cap(done) {
			if due, err := q.store.UpcomingQuota(ctx); err == nil {
				delay = 0
				for _, row := range due {
					key := mutationKey{row.Provider, row.Session}
					if active[key] {
						continue
					}
					if wait := time.Until(time.Unix(row.Next, 0)); wait > 0 {
						delay = min(wait, time.Minute)
						break
					}
					active[key] = true
					go func() {
						if err := d.runScheduledSend(ctx, row.Command, &observers); err != nil {
							// Avoid a hot loop if local storage is unavailable.
							select {
							case <-ctx.Done():
							case <-time.After(time.Second):
							}
						}
						done <- key
					}()
					if len(active) == cap(done) {
						break
					}
				}
			}
		}
		var timer <-chan time.Time
		if delay > 0 {
			timer = time.After(delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		case key := <-done:
			delete(active, key)
		case <-timer:
		}
	}
}

func (d *Dispatcher) checkQuotaGrant(ctx context.Context, job *QuotaJob) error {
	if job.Peer != "" && (d.QuotaGrant == nil || d.QuotaGrant(job.Peer) != job.Grant) {
		return errors.New("设备授权已失效")
	}
	return ctx.Err()
}

// A mutation can finish before its Agent turn. Require a current, idle
// session and an empty input queue while holding the session mutation lock.
func quotaSessionIdle(ctx context.Context, p provider.Provider, history provider.Transcript, id string, hasQueue bool) bool {
	s := history.Session
	if s.ID != id || provider.SessionBusy(s) || s.DelegationRunning || (s.WriteAccess != "" && s.WriteAccess != provider.WriteAllowed) {
		return false
	}
	if q := history.Queue; q == nil {
		if hasQueue {
			return false
		}
	} else if q.State != "ready" || len(q.Messages) != 0 {
		return false
	}
	if n := len(history.Turns); n > 0 {
		switch history.Turns[n-1].Status {
		case "completed", "failed", "interrupted":
		default:
			return false
		}
	}
	switch s.Status {
	case "idle", "completed", "failed", "interrupted":
		return true
	}
	checker, ok := p.(provider.ScheduledSessionChecker)
	return ok && len(history.Turns) > 0 && checker.ScheduledSessionReady(ctx, history)
}

// Claim only after acquiring the session queue. Cancellation can still win
// during account discovery or a previous session mutation.
func (d *Dispatcher) beginScheduledSend(ctx context.Context, job *QuotaJob) error {
	if err := d.checkQuotaGrant(ctx, job); err != nil {
		return err
	}
	p := d.Providers[job.Provider]
	status := p.Status(ctx)
	history, err := p.Transcript(provider.WithHistoryItems(provider.WithRecentTurns(ctx, 1), 1), job.Session, "")
	if err != nil || !status.Ready() || !quotaSessionIdle(ctx, p, history, job.Session, status.Capabilities.QueueInput) {
		job.recheck = true
		return errors.New("会话尚未就绪")
	}
	if err := d.checkQuotaGrant(ctx, job); err != nil {
		return err
	}
	if err := d.quota.store.UpdateQuota(ctx, job.Send.ID, "waiting", "sending", 0); err != nil {
		return err
	}
	d.quota.changed(job.Provider, job.Session)
	job.started = true
	return nil
}

func (d *Dispatcher) runScheduledSend(life context.Context, command string, observers *sync.WaitGroup) error {
	store := d.quota.store
	job, err := store.LoadQuota(life, command)
	if err != nil {
		return err
	}
	update := func(to string, next int64) error {
		from := "waiting"
		if job.started {
			from = "sending"
		}
		err := store.UpdateQuota(life, command, from, to, next)
		if err == nil && from != to {
			d.quota.changed(job.Provider, job.Session)
			if to == "waiting" {
				d.quota.notify()
			}
		}
		return err
	}
	retry := func() error {
		next, ok := job.nextRetry(time.Now().Unix())
		if !ok {
			return update("failed", 0)
		}
		return update("waiting", next)
	}
	if time.Now().Unix() > job.deadline() {
		return update("failed", 0)
	}
	p := d.Providers[job.Provider]
	if p == nil || d.ProviderEnabled != nil && !d.ProviderEnabled(job.Provider) {
		return update("failed", 0)
	}
	ctx := life
	if job.Peer != "" {
		if d.QuotaGrant == nil {
			return update("failed", 0)
		}
		grant := d.QuotaGrant(job.Peer)
		// The host may still be restoring its authenticated directory.
		if grant == "" {
			return retry()
		}
		if grant != job.Grant {
			return update("failed", 0)
		}
		ctx = WithRemoteIdentity(ctx, job.Peer)
	}
	reader, ok := p.(provider.UsageReader)
	if !ok {
		return update("failed", 0)
	}
	read, cancel := context.WithTimeout(ctx, usageReadTimeout)
	defer cancel()
	status := p.Status(read)
	if !status.Ready() {
		return retry()
	}
	if !status.Capabilities.Send || !status.Capabilities.Usage {
		return update("failed", 0)
	}
	// The vendor's usage meter can lag the actual reset. Verify only that
	// the reservation still belongs to the current billing identity.
	usage, err := reader.Usage(read, provider.UsageRequest{Identify: true, VerifyAccount: true})
	if err != nil || read.Err() != nil {
		return retry()
	}
	if usage.AccountKey == "" || usage.Issue != "" {
		return retry()
	}
	if _, ok := usage.SubscriptionModel(job.Send.Model); !ok || usage.AccountKey != job.AccountKey {
		return update("failed", 0)
	}
	r := job.Send
	r.scheduled = &job
	var submission provider.ScheduledSubmission
	send, stop := context.WithTimeout(provider.WithScheduledSubmission(ctx, &submission), sessionActionTimeout)
	defer stop()
	result := d.HandleRequest(send, r)
	switch {
	case job.recheck:
		return retry()
	case !job.started:
		return update("failed", 0)
	case result.Error == "":
		if submission.Log != nil && (submission.TurnID != "" || submission.ClientID != "") {
			// One observer per claimed row, bounded by the reservation limit.
			// Release the mutation queue and scheduler slot while the agent starts.
			observers.Go(func() {
				observe, cancel := context.WithDeadline(ctx, time.Unix(job.deadline(), 0).Add(sessionActionTimeout))
				defer cancel()
				if scheduledRefusal(observe, p, job.Session, submission) {
					_ = retry()
				} else {
					_ = update("", 0)
				}
			})
			return nil
		}
		return update("", 0)
	case result.Code == WriteOutcomeUnknown || strings.HasPrefix(result.Error, "outcomeUnknown:") || send.Err() != nil:
		return update("uncertain", 0)
	case quotaRefusal(result.Code):
		return retry()
	default:
		return update("failed", 0)
	}
}

func quotaRefusal(code string) bool {
	return code == provider.UsageLimitExceeded || code == provider.RateLimitExceeded
}

// Some executors acknowledge turn creation before the model accepts input.
// Observe startup outside the session lock. A missed event, normal progress
// or an unrelated turn cannot authorize a second submission.
func scheduledRefusal(ctx context.Context, p provider.Provider, session string, s provider.ScheduledSubmission) bool {
	for ctx.Err() == nil {
		batch, err := s.Log.Watch(ctx, session, s.Epoch, s.After)
		if err != nil || batch.Reset {
			return false
		}
		s.After = batch.Cursor
		for _, e := range batch.Events {
			if e.TurnID == "" || s.TurnID != "" && e.TurnID != s.TurnID {
				continue
			}
			switch e.Kind {
			case "approval", "text", "reasoning":
				return false
			case "item":
				if e.Item != nil && e.Item.Role != "user" && e.Item.Type != "error" {
					return false
				}
			case "turn":
				if e.Status == "inProgress" {
					continue
				}
				if e.Status != "failed" || !quotaRefusal(e.FailureCode) {
					return false
				}
				return confirmedQuotaRefusal(ctx, p, session, s.ClientID, e)
			}
		}
	}
	return false
}

// Require the complete failed turn and its original user input. Never infer
// ownership from matching text or event timing.
func confirmedQuotaRefusal(ctx context.Context, p provider.Provider, session, clientID string, event provider.StreamEvent) bool {
	read, cancel := context.WithTimeout(ctx, sessionActionTimeout)
	defer cancel()
	h, err := p.Transcript(provider.WithHistoryItems(provider.WithRecentTurns(read, 1), 3), session, "")
	if err != nil || h.Session.ID != session || h.PartialTurn != "" || len(h.Turns) == 0 {
		return false
	}
	t := h.Turns[len(h.Turns)-1]
	if t.ID != event.TurnID || t.Status != "failed" || t.FailureCode != event.FailureCode || len(t.Items) == 0 {
		return false
	}
	input := t.Items[0]
	if input.Role != "user" || input.Type != "userMessage" || clientID != "" && input.ClientMessageID != clientID {
		return false
	}
	for _, item := range t.Items[1:] {
		if item.Role != "system" || item.Type != "error" {
			return false
		}
	}
	return true
}
