package agents

import (
	"context"
	"slices"
	"time"

	"github.com/monkeyWie/goswarm/internal/provider"
)

type claudeWindow struct {
	Utilization *float64
	ResetsAt    int64
	Status      string
}

type claudeRateInfo struct {
	claudeWindow
	RateLimitType, ErrorCode, OverageStatus, OverageDisabledReason string
	IsUsingOverage, OverageInUse                                   bool
	UnifiedWindows                                                 map[string]claudeWindow
}

func (i *claudeRateInfo) overageAllowed() bool {
	return i.OverageStatus == "allowed" || i.OverageStatus == "allowed_warning" || i.IsUsingOverage || i.OverageInUse
}

func (p *Provider) observeClaudeUsage(account provider.Usage, info *claudeRateInfo) {
	if account.AccountKey == "" || account.Plan == "" || info == nil || info.ErrorCode == "credits_required" {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if account.AccountKey != p.usage.AccountKey || account.Plan != p.usage.Plan {
		return
	}
	now := time.Now()
	for _, item := range []struct {
		key, name string
		mins      int64
	}{
		{"five_hour", "", 300}, {"seven_day", "", 10080}, {"seven_day_opus", "Opus", 10080}, {"seven_day_sonnet", "Sonnet", 10080},
	} {
		w := info.UnifiedWindows[item.key]
		if info.RateLimitType == item.key && (info.Utilization != nil || info.Status == "rejected") {
			w = info.claudeWindow
		}
		// A full included window need not block a request paid by overage.
		// Also retire a prior refusal when Claude clears it without a reading.
		cleared := info.Status == "allowed" || info.Status == "allowed_warning"
		if info.RateLimitType == item.key && (info.overageAllowed() || cleared && (w.Utilization == nil || *w.Utilization == 1)) {
			before := len(p.usage.Windows)
			p.usage.Windows = slices.DeleteFunc(p.usage.Windows, func(old provider.UsageWindow) bool {
				return old.Name == item.name && old.Minutes == item.mins && old.UsedPercent == 100
			})
			if before != len(p.usage.Windows) {
				p.usageCache.Changed(nil)
			}
			continue
		}
		// The SDK specifies Unix seconds. Ignore stale resets and timestamps
		// outside the meter period, allowing five minutes for clock skew.
		if w.ResetsAt <= now.Unix() || w.ResetsAt > now.Unix()+item.mins*60+300 {
			continue
		}
		// Rejected windows may have no utilization in the SDK. A reset
		// time by itself never establishes exhaustion.
		percent := 100.0
		if w.Status != "rejected" {
			if w.Utilization == nil || *w.Utilization < 0 || *w.Utilization > 1 {
				continue
			}
			percent = *w.Utilization * 100
		}
		window := provider.UsageWindow{Name: item.name, Minutes: item.mins, UsedPercent: percent, ResetsAt: w.ResetsAt}
		index := len(p.usage.Windows)
		for i, old := range p.usage.Windows {
			if old.Name == window.Name && old.Minutes == window.Minutes {
				index = i
				break
			}
		}
		if index == len(p.usage.Windows) {
			p.usage.Windows = append(p.usage.Windows, window)
		} else {
			p.usage.Windows[index] = window
		}
		p.usage.ObservedAt = now.UnixMilli()
		p.usageCache.Changed(nil)
	}
}

func (p *Provider) Usage(ctx context.Context, r provider.UsageRequest) (provider.Usage, error) {
	if p.zcodeLogin != nil {
		return p.zcodeUsage(ctx, r)
	}
	if p.standardAgyCLI() {
		u, err := p.usageCache.Read(ctx, r, p.readAntigravityUsage)
		if err == nil && !r.CachedOnly && !r.Identify && u.ObservedAt != 0 && u.Issue != provider.UsageDenied {
			u = p.reconcileAgyLimits(u)
		}
		return u, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.usage
	u.Windows = nil
	now := time.Now().Unix()
	for _, w := range p.usage.Windows {
		if w.ResetsAt > now {
			u.Windows = append(u.Windows, w)
		}
	}
	return u, ctx.Err()
}
