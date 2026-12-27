package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
)

// Only the unmodified ACP entry point is a known Antigravity CLI. Never
// reinterpret an arbitrary custom wrapper's arguments as discovery or usage commands.
func (p *Provider) standardAgyCLI() bool {
	name := strings.ToLower(filepath.Base(p.def.Command))
	return p.id == "antigravity" && p.def.Protocol == "acp" && (name == "agy" || name == "agy.exe") && slices.Equal(p.def.Args, []string{"acp"})
}

type usageOutput struct {
	buf      bytes.Buffer
	max      int
	overflow bool
}

func (w *usageOutput) Write(b []byte) (int, error) {
	n := min(len(b), w.max-w.buf.Len())
	if n < len(b) {
		w.overflow = true
	}
	w.buf.Write(b[:n])
	return len(b), nil
}

// The CLI owns sign-in, credentials and the network transport. Never forward
// raw subprocess output or use a prompt to obtain quota.
func (p *Provider) agyCommand(ctx context.Context, args ...string) ([]byte, error) {
	return p.runAgy(ctx, "", args...)
}

func (p *Provider) runAgy(ctx context.Context, cwd string, args ...string) ([]byte, error) {
	def := p.def
	def.Args = nil
	cmd, err := agentCommand(ctx, def, args, cwd)
	if err != nil {
		return nil, provider.ErrUnavailable
	}
	out, diag := usageOutput{max: 256 << 10}, usageOutput{max: 16 << 10}
	cmd.Stdout, cmd.Stderr = &out, &diag
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if out.overflow {
		return nil, provider.ErrUnavailable
	}
	if err != nil {
		detail := diag.buf.String() + " " + out.buf.String()
		if failure := provider.UsageFailure(detail); failure != provider.ErrUnavailable {
			return nil, failure
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && args[0] == "login" {
			return nil, &provider.UsageError{Reason: provider.UsageUnsupported}
		}
		return nil, provider.ErrUnavailable
	}
	// Both top-level and subcommand help can be printed on stderr.
	if len(args) > 0 && args[len(args)-1] == "--help" {
		if diag.overflow {
			return nil, provider.ErrUnavailable
		}
		return bytes.Join([][]byte{out.buf.Bytes(), diag.buf.Bytes()}, []byte("\n")), nil
	}
	return out.buf.Bytes(), nil
}

// agyLimit is a live limit notice awaiting a reading. The vendor can refuse
// work while its meter stops just short of empty.
type agyLimit struct {
	account string
	unbound bool   // recorded before UsageCache observed an account in this epoch
	epoch   uint64 // UsageCache epoch when an unbound notice was recorded
	group   string
	reset   int64 // Unix seconds announced by the notice
}

// agyResetSlack is how far a read reset instant may differ from the one a
// live notice announced, to absorb clock skew and completion delay.
const agyResetSlack = 5 * 60 // seconds

// recordAgyLimit runs under p.mu when a reply ends with a limit notice.
// The countdown is exact only at completion. History never records one.
func (p *Provider) recordAgyLimit(notice agyLimitNotice, group string) {
	now := time.Now()
	nowSec := now.Unix()
	reset := now.Add(notice.countdown).Unix()
	accountKey, epoch, observed := p.usageCache.Mutate(func(u provider.Usage) (provider.Usage, bool) {
		match := matchAgyWindow(u.Windows, group, reset, nowSec)
		if match < 0 || u.Windows[match].UsedPercent == 100 {
			return u, false
		}
		u.Windows = slices.Clone(u.Windows)
		u.Windows[match].UsedPercent = 100
		u.ObservedAt = max(u.ObservedAt+1, now.UnixMilli())
		return u, true
	})
	limit := agyLimit{
		account: accountKey,
		unbound: accountKey == "" && !observed,
		epoch:   epoch,
		group:   group,
		reset:   reset,
	}
	// A repeated notice for the same window replaces the earlier one.
	kept := p.agyLimits[:0]
	for _, l := range p.agyLimits {
		if l.reset <= nowSec {
			continue
		}
		if l.account != limit.account || l.unbound != limit.unbound || l.group != limit.group || max(l.reset-limit.reset, limit.reset-l.reset) > agyResetSlack {
			kept = append(kept, l)
		}
	}
	p.agyLimits = append(kept, limit)
}

// bindAgyLimits pins any unbound live notices from the current cache epoch to
// the first verified account identity so a later account switch never inherits them.
func (p *Provider) bindAgyLimits(accountKey string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.agyLimits) == 0 {
		return
	}
	epoch := p.usageCache.Epoch()
	now := time.Now().Unix()
	live := p.agyLimits[:0]
	for _, l := range p.agyLimits {
		if l.reset <= now {
			continue
		}
		if l.unbound {
			if l.epoch != epoch {
				continue
			}
			l.account = accountKey
			l.unbound = false
		}
		live = append(live, l)
	}
	p.agyLimits = live
}

// markAgyLimits treats each live notice as the exhaustion of the window whose
// reset it announced. The reading still owns the reset time, and the mark
// ends with that window or the account.
func (p *Provider) markAgyLimits(u provider.Usage) provider.Usage {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.agyLimits) == 0 {
		return u
	}
	epoch := p.usageCache.Epoch()
	u, _ = p.applyAgyLimitsLocked(u, epoch)
	return u
}

// reconcileAgyLimits closes the race where an in-flight read completed right
// after finish() recorded a live limit notice on a previously cold cache.
func (p *Provider) reconcileAgyLimits(u provider.Usage) provider.Usage {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.agyLimits) == 0 {
		return u
	}
	epoch := p.usageCache.Epoch()
	next, changed := p.applyAgyLimitsLocked(u, epoch)
	if !changed {
		return u
	}
	next.ObservedAt = max(next.ObservedAt+1, time.Now().UnixMilli())
	p.usageCache.Patch(func(cur provider.Usage) (provider.Usage, bool) {
		if cur.AccountKey != next.AccountKey {
			return cur, false
		}
		updated, ok := p.applyAgyLimitsLocked(cur, epoch)
		if !ok {
			return cur, false
		}
		updated.ObservedAt = max(updated.ObservedAt+1, next.ObservedAt)
		return updated, true
	})
	return next
}

// applyAgyLimitsLocked expects p.mu held and never calls into p.usageCache.
func (p *Provider) applyAgyLimitsLocked(u provider.Usage, epoch uint64) (provider.Usage, bool) {
	now := time.Now().Unix()
	live := p.agyLimits[:0]
	changed := false
	var windows []provider.UsageWindow
	for _, l := range p.agyLimits {
		if l.reset <= now {
			continue
		}
		if l.unbound {
			if l.epoch != epoch {
				continue
			}
			l.account = u.AccountKey
			l.unbound = false
		}
		live = append(live, l)
		if l.account != u.AccountKey {
			continue
		}
		src := u.Windows
		if windows != nil {
			src = windows
		}
		if match := matchAgyWindow(src, l.group, l.reset, now); match >= 0 && src[match].UsedPercent != 100 {
			if windows == nil {
				windows = slices.Clone(u.Windows)
			}
			windows[match].UsedPercent = 100
			changed = true
		}
	}
	p.agyLimits = live
	if changed {
		u.Windows = windows
	}
	return u, changed
}

func matchAgyWindow(windows []provider.UsageWindow, group string, reset, now int64) int {
	match, nearest := -1, int64(agyResetSlack)
	seenGroup, matchedGroup, ambiguous := false, "", false
	for i, w := range windows {
		if w.ResetsAt <= now {
			continue
		}
		wg := agyWindowGroup(w.Name)
		if group != "" && wg != group {
			continue
		}
		gap := max(w.ResetsAt-reset, reset-w.ResetsAt)
		if gap > agyResetSlack {
			continue
		}
		if group == "" {
			if seenGroup && wg != matchedGroup {
				ambiguous = true
			}
			seenGroup, matchedGroup = true, wg
		}
		if match < 0 || gap < nearest {
			match, nearest = i, gap
		}
	}
	if ambiguous {
		return -1
	}
	return match
}

func agyWindowGroup(name string) string {
	switch name {
	case "Gemini":
		return provider.QuotaGroupGemini
	case "Claude / GPT":
		return provider.QuotaGroupThirdParty
	}
	return ""
}

var agyVersion = regexp.MustCompile(`\b[vV]?(\d+\.\d+\.\d+)\b`)
var agyIdentity = regexp.MustCompile(`(?im)^\s*(?:signed|logged) in as ([^\s@]+@[^\s@()]+)`)

func (p *Provider) agyIdentity(ctx context.Context) (provider.Usage, error) {
	status, err := p.agyCommand(ctx, "login", "--status")
	if err != nil {
		return provider.Usage{}, err
	}
	if m := agyIdentity.FindSubmatch(status); m != nil {
		return provider.UsageIdentity("antigravity", "", strings.TrimSuffix(string(m[1]), "."), ""), nil
	}
	return provider.Usage{}, nil
}

// The usage gate serializes access. A follow-up read can consume the
// preflight from discovery once, and still checks the login after the read.
type agyLookup struct {
	account provider.Usage
	at      time.Time
}

func (p *Provider) agyAccount(ctx context.Context) (provider.Usage, error) {
	// Check the installed version before passing a subcommand to an older CLI.
	version, err := p.agyCommand(ctx, "--version")
	if err != nil {
		return provider.Usage{}, err
	}
	var major, minor, patch int
	match := agyVersion.FindSubmatch(version)
	if match == nil {
		return provider.Usage{}, provider.ErrUnavailable
	}
	_, err = fmt.Sscanf(string(match[1]), "%d.%d.%d", &major, &minor, &patch)
	if err != nil || major < 1 || major == 1 && (minor < 5 || minor == 5 && patch < 22) {
		return provider.Usage{}, &provider.UsageError{Reason: provider.UsageUnsupported}
	}
	if major > 1 || minor > 5 || patch >= 28 {
		return p.agyIdentity(ctx)
	}
	return provider.Usage{}, nil
}

func (p *Provider) readAntigravityUsage(ctx context.Context, identify bool) (provider.Usage, error) {
	preflight := p.agyLookup
	p.agyLookup = agyLookup{}
	u := preflight.account
	if identify || time.Since(preflight.at) >= provider.UsageCooldown {
		var err error
		u, err = p.agyAccount(ctx)
		if err != nil {
			return u, err
		}
		if identify {
			p.bindAgyLimits(u.AccountKey)
			p.agyLookup = agyLookup{account: u, at: time.Now()}
			return u, nil
		}
	}
	raw, err := p.agyCommand(ctx, "usage", "--json")
	if err != nil {
		return u, err
	}
	snapshot, err := antigravitySnapshot(raw, u)
	if err != nil {
		return u, err
	}
	if u.AccountKey != "" {
		current, err := p.agyIdentity(ctx)
		if err != nil {
			return u, err
		}
		if current.AccountKey != u.AccountKey {
			p.usageCache.Invalidate()
			return provider.Usage{}, provider.ErrUnavailable
		}
	}
	return p.markAgyLimits(snapshot), nil
}

func antigravitySnapshot(raw []byte, u provider.Usage) (provider.Usage, error) {
	var result struct {
		Status  string
		Command struct {
			Name string
			Data struct {
				Groups []struct {
					Name    string
					Buckets []struct {
						ID, Window string
						Disabled   bool
						Remaining  *float64 `json:"remaining_fraction"`
						Reset      string   `json:"reset_time"`
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Status != "SUCCESS" || result.Command.Name != "usage" {
		return u, provider.UsageFailure(string(raw))
	}
	for _, group := range result.Command.Data.Groups {
		name := strings.TrimSpace(group.Name)
		switch strings.ToLower(name) {
		case "gemini models":
			name = "Gemini"
		case "claude and gpt models", "claude and gpt":
			name = "Claude / GPT"
		}
		var windows []provider.UsageWindow
		for _, b := range group.Buckets {
			// A disabled bucket does not apply, such as the 5-hour window
			// while the weekly limit is exhausted. Its full remainder is not usage.
			if b.Disabled || b.Remaining == nil || *b.Remaining < 0 || *b.Remaining > 1 {
				continue
			}
			w := provider.UsageWindow{Name: name, UsedPercent: 100 * (1 - *b.Remaining)}
			if name == "" {
				switch {
				case strings.HasPrefix(b.ID, "gemini-"):
					w.Name = "Gemini"
				case strings.HasPrefix(b.ID, "3p-"):
					w.Name = "Claude / GPT"
				default:
					// A missing group is not evidence of a shared quota.
					continue
				}
			}
			switch b.Window {
			case "5h":
				w.Minutes = 300
			case "weekly":
				w.Minutes = 10080
			default:
				continue
			}
			if reset, err := time.Parse(time.RFC3339, b.Reset); err == nil && reset.Unix() > 0 {
				w.ResetsAt = reset.Unix()
			}
			windows = append(windows, w)
		}
		slices.SortStableFunc(windows, func(a, b provider.UsageWindow) int { return int(a.Minutes - b.Minutes) })
		u.Windows = append(u.Windows, windows...)
	}
	if len(u.Windows) == 0 {
		return u, &provider.UsageError{Reason: provider.UsageUnsupported}
	}
	u.ObservedAt = time.Now().UnixMilli()
	return u, nil
}
