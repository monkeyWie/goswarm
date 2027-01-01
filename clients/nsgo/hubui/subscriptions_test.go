package hubui

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestOfficialService(t *testing.T) {
	for _, origin := range []string{"https://goswarm.ai", "https://goswarm.ai/"} {
		if !isOfficialService(origin) {
			t.Errorf("expected official origin %q", origin)
		}
	}
	for _, origin := range []string{
		"", "http://goswarm.ai", "https://other.goswarm.ai", "https://goswarm.ai.example.org",
		"https://goswarm.ai@other.test", "https://goswarm.ai:8443", "https://goswarm.ai/path",
		"https://goswarm.ai?test", "https://goswarm.ai#test",
	} {
		if isOfficialService(origin) {
			t.Errorf("unexpected official origin %q", origin)
		}
	}
}

func TestBillingRequiresOfficialAccount(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, newDemoAPI())
		s.applyColors()
		s.accountOrigin = "https://self.example.test"
		s.accountDevices = []Object{{"id": "mac", "service": s.accountOrigin}}
		s.accountStatus = Object{"linked": true, "plan": "free", "planName": "Free", "limits": Object{"allowRelay": false}}
		return core.View{Children: []core.Node{s.accountPlanBadge(cx), s.billingEntry(cx, false), s.hostingExplanation(cx, func() bool { return false })}}
	}, nsgotest.Size(390, 700))
	check := func(visible bool) {
		t.Helper()
		app.Settle()
		if app.Exists("id:account-plan") {
			t.Fatal("Free has no membership badge")
		}
		for _, id := range []string{"account-billing", "hosting-plans"} {
			if app.Exists("id:"+id) != visible {
				t.Errorf("expected visibility %t for %s", visible, id)
			}
		}
		if locked := previewValue(app, func() bool { return s.relayPolicy("mac") == "locked" }); locked != visible {
			t.Errorf("unexpected relay lock %t", locked)
		}
	}
	check(false)
	app.Post(func() {
		s.accountOrigin = officialServiceOrigin + "/"
		s.accountDevices[0]["service"] = officialServiceOrigin
		s.changed()
	})
	check(true)
	app.Post(func() { s.accountStatus["linked"] = false; s.changed() })
	check(false)
}

func TestBillingPriceLabels(t *testing.T) {
	if savings(9600, 8800) != "8%" || savings(8800, 7800) != "11%" || savings(8800, 8800) != "" || dollars(8800) != "$88" || dollars(640) != "$6.40" {
		t.Fatal("incorrect price or savings")
	}
}
func TestBillingRefreshOnOpen(t *testing.T) {
	f := &accountPanelFixture{newDemoAPI(), make(chan Object, 1)}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = newState(cx, f)
		s.applyColors()
		s.accountOrigin = officialServiceOrigin
		s.accountStatus = Object{"linked": true, "plan": "pro", "planName": "Pro"}
		s.dialog.Set("subscriptions")
		return core.Dynamic(func(cx *core.Scope) core.Node { return s.dialogView(cx, s.dialog.Get()) })
	}, nsgotest.Size(360, 660), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
	const warning = "text:暂时无法更新套餐信息，请重新打开套餐页面。"
	app.WaitFor("id:billing-membership", time.Second)
	f.status <- nil
	app.WaitFor(warning, time.Second)
	app.Find("id:billing-membership")
	if app.Exists("id:account-refresh") || app.Exists("id:relay-plans-retry") {
		t.Fatal("unexpected refresh action after a failed read")
	}
	app.Key("escape")
	app.WaitForGone("id:subscriptions", time.Second)
	app.Post(func() { s.dialog.Set("subscriptions") })
	app.WaitFor("id:billing-membership", time.Second)
	f.status <- Object{"linked": true, "service": officialServiceOrigin, "plan": "free", "planName": "Free"}
	app.WaitForGone("id:billing-membership", time.Second)
	app.Find("id:billing-view")
	app.Settle()
	if app.Exists(warning) || previewValue(app, func() bool { return s.accountStatusLoading }) {
		t.Fatal("reopening did not resolve the failure or issued a duplicate request")
	}
}

func TestBillingPlanSelection(t *testing.T) {
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s := workspaceLayoutFixture(cx)
		s.accountOrigin = "https://goswarm.ai"
		s.accountStatus = Object{"linked": true, "plan": "free", "planName": "Free", "freePlan": Object{"id": "free", "level": 0, "name": "Free"}, "paidPlans": []Object{{"id": "pro", "name": "Pro", "purchasable": true, "offers": Object{"month": Object{"base": 800, "due": 800, "renewal": 800}, "year": Object{"base": 8800, "due": 8800, "renewal": 8800}}, "features": []Object{{"id": "relay", "zh": "加密中继", "en": "Encrypted relay"}}}}}
		s.dialog.Set("subscriptions")
		return s.workspaceView(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN", Dark: true}))
	app.WaitFor("id:billing-year", time.Second)
	if app.Exists("id:billing-membership") {
		t.Fatal("Free has no membership summary")
	}
	app.Find("text:免费版")
	app.Find("text:每月自动续费 $8，可随时取消")
	app.Press("id:billing-year")
	app.WaitFor("text:每年自动续费 $88，可随时取消", time.Second)
	app.Find("id:billing-checkout")
	app.Find("id:billing-checkout >> text:订阅 Pro")
	app.Settle()
	app.Advance(500 * time.Millisecond)
	app.Screenshot("subscribe")
	app.Find("id:billing-redeem")
}

func TestBillingMonthlyOnly(t *testing.T) {
	for _, available := range []bool{true, false} {
		app := startRenderedView(t, func(cx *core.Scope) core.Node {
			s := workspaceLayoutFixture(cx)
			s.accountOrigin = "https://goswarm.ai"
			s.accountStatus = Object{"linked": true, "plan": "free", "paidPlans": []Object{{"id": "pro", "name": "Pro",
				"purchasable": available,
				"offers":      Object{"month": Object{"base": 800, "due": 800, "renewal": 800}},
			}}}
			s.dialog.Set("subscriptions")
			return s.workspaceView(cx)
		}, nsgotest.Size(360, 800), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN"}))
		app.WaitFor("text:$8 >> nth=0", time.Second)
		if app.Exists("id:billing-year") || app.Exists("id:billing-month") || app.Exists("id:billing-checkout") != available {
			t.Fatal("monthly plan exposes an invalid action")
		}
		if !available {
			app.Find("text:暂未开放购买")
		}
	}
}

func TestBillingOneTimeChoice(t *testing.T) {
	for _, dark := range []bool{true, false} {
		var s *State
		app := startRenderedView(t, func(cx *core.Scope) core.Node {
			s = workspaceLayoutFixture(cx)
			s.accountOrigin = "https://goswarm.ai"
			s.accountStatus = Object{"linked": true, "plan": "free", "paidPlans": []Object{{"id": "pro", "name": "Pro", "purchasable": true, "offers": Object{"month": Object{"base": 800, "due": 800, "renewal": 800}, "once_year": Object{"base": 8800, "due": 8800}}, "termFeatures": Object{"once_year": []Object{{"zh": "年度权益", "en": "Annual benefit"}}}}}}
			s.dialog.Set("subscriptions")
			return s.workspaceView(cx)
		}, nsgotest.Size(340, 740), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN", Dark: dark}))
		app.Post(func() { s.setAppearance(choose(dark, "dark", "light")) })
		app.WaitFor("id:billing-once", time.Second)
		app.Press("id:billing-once")
		app.WaitFor("text:年付 · 到期不续费", time.Second)
		app.Find("text:$88")
		app.Find("text:年度权益")
		app.Find("id:billing-checkout >> text:购买 Pro")
		app.Settle()
		app.Advance(500 * time.Millisecond)
		app.Screenshot(choose(dark, "buy-dark", "buy-light"))
		if app.Exists("id:billing-month") {
			t.Fatal("month must be hidden")
		}
		app.Press("id:billing-auto")
		app.WaitFor("text:每月自动续费 $8，可随时取消", time.Second)
	}
}

func TestBillingIntroSelection(t *testing.T) {
	for _, dark := range []bool{true, false} {
		app := startRenderedView(t, func(cx *core.Scope) core.Node {
			s := workspaceLayoutFixture(cx)
			s.accountOrigin = "https://goswarm.ai"
			s.accountStatus = Object{"linked": true, "plan": "free", "paidPlans": []Object{{"id": "pro", "name": "Pro", "purchasable": true,
				"offers": Object{
					"month": Object{"base": 800, "due": 640, "renewal": 800, "introPeriods": 3, "banner": Object{"title": Object{"zh": "春节"}, "copy": Object{"zh": "限时优惠"}}},
					"year":  Object{"base": 9600, "due": 8800, "renewal": 9600, "introPeriods": 1},
				},
			}}}
			s.dialog.Set("subscriptions")
			return s.workspaceView(cx)
		}, nsgotest.Size(340, 740), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN", Dark: dark}))
		app.WaitFor("text:月付 · 前 3 期优惠，之后自动续订 $8", time.Second)
		app.Find("text:春节")
		app.Find("text:限时优惠")
		app.Find("text:省 20%")
		app.Find("text:$6.40")
		app.Press("id:billing-year")
		app.WaitFor("text:次年起每年自动续费 $96，可随时取消", time.Second)
		if app.Exists("text:春节") {
			t.Fatal("showing a different product's banner")
		}
	}
}

func TestBillingRedeemAndExtend(t *testing.T) {
	for _, renewing := range []bool{false, true} {
		app := startRenderedView(t, func(cx *core.Scope) core.Node {
			s := workspaceLayoutFixture(cx)
			s.accountOrigin = "https://goswarm.ai"
			s.accountStatus = Object{"linked": true, "plan": "pro", "planName": "Pro", "planLevel": 100, "renewing": renewing, "renewalAt": choose(renewing, int64(1999000000), int64(0)), "periodEnd": int64(2000000000)}
			s.dialog.Set("subscriptions")
			return s.workspaceView(cx)
		}, nsgotest.Size(340, 700), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "zh-CN", Dark: renewing}))
		app.WaitFor("id:billing-redeem", time.Second)
		if renewing {
			app.Find("text:预计下次续费 " + time.Unix(1999000000, 0).Local().Format("2006-01-02"))
		} else {
			app.Find("text:到期时间 " + time.Unix(2000000000, 0).Local().Format("2006-01-02 15:04"))
		}
		if app.Exists("id:billing-extend") {
			t.Fatal("cannot offer an extension without a published price")
		}
	}
}

func TestBillingMemberCatalog(t *testing.T) {
	for _, phone := range []bool{true, false} {
		for _, dark := range []bool{false, true} {
			title := choose(phone, "phone", "desktop") + choose(dark, "-dark", "-light")
			t.Run(title, func(t *testing.T) {
				size := nsgotest.Size(960, 800)
				env := core.Environment{OS: core.OSMacOS, Locale: "zh-CN", Dark: dark}
				if phone {
					size = nsgotest.Size(350, 780)
					env.OS = core.OSAndroid
					env.Idiom = core.IdiomPhone
				}
				var s *State
				app := startRenderedView(t, func(cx *core.Scope) core.Node {
					s = workspaceLayoutFixture(cx)
					s.accountOrigin = officialServiceOrigin
					plan := func(id, name string, level, price int) Object {
						return Object{"id": id, "name": name, "level": level, "purchasable": true,
							"offers":   Object{"month": Object{"due": price, "base": price, "renewal": price, "upgradeQuote": Object{"token": "test", "timing": "immediate", "first": price, "credit": 400, "payable": price - 400, "expiresAt": time.Now().Unix() + 600}}, "year": Object{"due": price * 12, "base": price * 12, "renewal": price * 12}, "once_month": Object{"due": price, "base": price}},
							"features": catalogBenefits(choose(id == "pro", 10, 25), true, true)}
					}
					pro := plan("pro", "Pro", 100, 800)
					object(pro["offers"])["month"] = Object{"due": 640, "base": 800, "renewal": 800, "introPeriods": 1, "banner": Object{"title": Object{"zh": "首发限时优惠"}, "copy": Object{"zh": "月付 8 折，年付 6.5 折。一次性购买同享，订阅仅首期优惠，续费恢复原价。"}}}
					s.accountStatus = Object{"linked": true, "plan": "pro", "planName": "Pro", "planLevel": 100, "freePlan": Object{"id": "free", "level": 0, "name": "Free", "features": catalogBenefits(1, false, false)}, "paidPlans": []Object{pro, plan("max", "Max", 200, 1600)}}
					s.dialog.Set("subscriptions")
					return s.workspaceView(cx)
				}, size, nsgotest.Environment(env))
				app.WaitFor("text:当前套餐 · Pro", time.Second)
				app.Find("text:未设到期日")
				app.Post(func() {
					s.accountStatus["periodEnd"] = int64(2000000000)
					s.accountStatus["renewing"] = true
					s.accountStatus["renewalAt"] = int64(2000000000)
					s.changed()
				})
				app.WaitFor("text:预计下次续费 "+time.Unix(2000000000, 0).Local().Format("2006-01-02"), time.Second)
				app.Find("text:$6.40")
				app.Find("id:billing-manage")
				app.Find("id:billing-upgrade")
				app.Find("text:本次应付 $12 · 每月自动续费 $16，可随时取消")
				app.Press("id:billing-tier-pro")
				app.WaitFor("text:首发限时优惠", time.Second)
				app.Find("text:加密中继")
				app.Post(func() { s.setAppearance(choose(dark, "dark", "light")) })
				app.Settle()
				app.Advance(500 * time.Millisecond)
				app.Screenshot("member-" + title)
				for _, id := range []string{"billing-checkout", "billing-upgrade", "billing-extend"} {
					if app.Exists("id:" + id) {
						t.Fatal("unexpected current action", id)
					}
				}
				app.Press("id:billing-tier-max")
				app.WaitFor("id:billing-upgrade", time.Second)
				app.Find("text:当前套餐 · Pro")
				app.Settle()
				app.Advance(500 * time.Millisecond)
				app.Screenshot("upgrade-" + title)
				app.Press("id:billing-upgrade")
				app.WaitFor("id:billing-confirm-upgrade", time.Second)
				app.Find("text:从 Pro 升级到 Max")
				app.Find("text:−$4")
				app.Find("text:$12")
				app.Find("text:本次应付")
				if app.Exists("id:billing-tier-max") || app.Exists("id:billing-manage") {
					t.Fatal("review still shows catalog")
				}
				app.Settle()
				app.Advance(500 * time.Millisecond)
				app.Screenshot("review-" + title)
				app.Press("id:billing-cancel-upgrade")
				app.WaitFor("id:billing-upgrade", time.Second)
				app.Press("id:billing-year")
				app.Press("id:billing-tier-pro")
				app.WaitFor("text:$96 >> nth=0", time.Second)
				app.Press("id:billing-month")
				app.Find("text:免费版")
				if app.Exists("id:billing-tier-free") {
					t.Fatal("free is a comparison column only")
				}
				if app.Exists("id:billing-upgrade") || app.Exists("id:billing-checkout") {
					t.Fatal("downgrade available")
				}
				app.Post(func() { s.accountStatus["renewing"] = false; delete(s.accountStatus, "renewalAt"); s.changed() })
				app.WaitFor("text:到期时间 "+time.Unix(2000000000, 0).Local().Format("2006-01-02 15:04"), time.Second)
				app.Settle()
				app.Press("id:billing-tier-pro")
				app.WaitFor("text:$6.40", time.Second)
				app.Press("id:billing-once")
				app.WaitFor("id:billing-extend", time.Second)
				app.Post(func() { s.accountStatus["renewing"] = true; s.changed() })
				app.Settle()
				if app.Exists("id:billing-extend") {
					t.Fatal("renewing member can extend")
				}
			})
		}
	}
}

func TestBillingDestination(t *testing.T) {
	path := billingManagementPath
	ticket := strings.Repeat("a", 64)
	for _, path := range []string{path, "/account?source=client#redeem"} {
		u, err := url.Parse(billingURL(path, ticket))
		if err != nil || u.Host != "goswarm.ai" || strings.Contains(u.RequestURI(), ticket) || !strings.HasSuffix(u.Fragment, "&ticket="+ticket) {
			t.Fatal("invalid handoff")
		}
	}
	for _, bad := range []string{"bad", strings.Repeat("g", 64), ticket + "&redirect=evil"} {
		if billingURL(path, bad) != "" {
			t.Error("malformed billing ticket accepted")
		}
	}
}

func TestPlanMark(t *testing.T) {
	for _, level := range []int64{50, 100, 200, 300} {
		mark := planMark(level)
		if mark == nil || mark() == nil {
			t.Fatalf("missing tier mark for %d", level)
		}
	}
	s := &State{accountStatus: Object{"planLevel": 100, "planName": "Studio"}}
	if s.currentMark()() != s.upgradeMark()() || planMark(0) != nil || planMark(77) != nil {
		t.Fatal("tier marks must follow rank, independent of display name")
	}
}

func TestAccountPlanIdentity(t *testing.T) {
	for _, tc := range []struct {
		status Object
		want   int64
	}{
		{Object{"plan": "pro", "planName": "Pro"}, 100},
		{Object{"plan": "pro", "planLevel": 0, "planName": "Studio"}, 100},
		{Object{"plan": "free", "planName": "Pro"}, 0},
		{Object{"plan": "p123", "planName": "Pro", "planLevel": 200}, 200},
		{Object{"plan": "p123", "planName": "Pro"}, -1},
		{Object{"linked": true}, -1},
	} {
		s := &State{accountStatus: tc.status}
		mark := s.currentMark()
		if tc.want <= 0 {
			if mark != nil {
				t.Error("unknown membership rendered a tier mark")
			}
		} else if mark == nil || mark() != tierLogos[tc.want] {
			t.Errorf("wrong icon for plan %q, want level %d", str(tc.status, "plan"), tc.want)
		}
	}
}

func TestAccountPlanRefresh(t *testing.T) {
	for _, dark := range []bool{true, false} {
		var s *State
		app := startRenderedView(t, func(cx *core.Scope) core.Node {
			s = workspaceLayoutFixture(cx)
			s.accountOrigin = officialServiceOrigin
			s.accountStatusLoading = true
			s.accountStatus = Object{"linked": true, "plan": "free", "planName": "Free", "planLevel": 0, "user": Object{"name": "Alex", "email": "alex@example.org"}}
			s.dialog.Set("account")
			return s.workspaceView(cx)
		}, nsgotest.Size(460, 520), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-CN", Dark: dark}))
		app.WaitFor("id:account-billing", time.Second)
		if app.Exists("id:account-plan") {
			t.Fatal("Free has no membership badge")
		}
		app.Post(func() {
			s.accountStatus["plan"] = "pro"
			s.accountStatus["planName"] = "Pro"
			delete(s.accountStatus, "planLevel")
			s.changed()
		})
		app.WaitFor("id:account-plan >> text:Pro", time.Second)
		app.Find("id:account-billing")
		app.Settle()
		app.Advance(500 * time.Millisecond)
		app.Screenshot("account-pro-" + choose(dark, "dark", "light"))
	}
}

func TestBillingTicketPurpose(t *testing.T) {
	path := billingManagementPath
	token := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	issued := Object{"ticket": token}
	if nativeBillingURL(path, "offer", issued) != "" || nativeBillingURL(path, "", issued) != billingURL(path, token) {
		t.Fatal("unbound ticket triggered checkout")
	}
	issued["checkout"] = "plan=pro&term=month"
	if nativeBillingURL(path, "offer", issued) != "" {
		t.Fatal("mismatched selection accepted")
	}
	if nativeBillingURL(path, "plan=pro&term=month", issued) != officialServiceOrigin+"/checkout#checkout=plan%3Dpro%26term%3Dmonth&ticket="+token {
		t.Fatal("invalid checkout fragment")
	}
}

func TestNativeCheckoutSelection(t *testing.T) {
	got := checkoutSelection("pro&x", "once_year", "free", Object{"base": 9600, "due": 7200})
	if got != "base=9600&due=7200&from=free&introPeriods=0&plan=pro%26x&renewal=0&term=once_year" {
		t.Fatal(got)
	}
}

func TestUpgradeTimingAndSelection(t *testing.T) {
	now := int64(1700000000)
	status := Object{"plan": "pro", "planName": "Pro", "renewing": true, "purchase": "subscription", "periodEnd": now + 86400*50, "renewalAt": now + 172800, "renewalCents": 800}
	quote := Object{"timing": "immediate", "token": "test", "expiresAt": now + 600}
	if upgradeTiming(status, quote, now) != "immediate" || upgradeTiming(status, quote, now+600) != "" || upgradeTiming(status, nil, now) != "" {
		t.Fatal("require a current quote")
	}
	quote["timing"] = "next_period"
	if upgradeTiming(status, quote, now) != "next_period" {
		t.Fatal("must use server timing")
	}
	status["renewing"] = false
	if upgradeTiming(status, quote, now) != "" {
		t.Fatal("fixed term upgrade cannot be scheduled")
	}
	if got := upgradeSelection("plan=max", "immediate", status, 200); got != "plan=max&end=1704320000&level=200&priorPurchase=subscription&renewalAt=1700172800&renewing=false&timing=immediate" {
		t.Fatal(got)
	}
}

func TestBillingScheduledReviewEnglish(t *testing.T) {
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.accountOrigin = officialServiceOrigin
		boundary := time.Now().Unix() + 7200
		s.accountStatus = Object{"linked": true, "plan": "pro", "planName": "Pro", "planLevel": 100, "purchase": "subscription", "renewing": true, "periodEnd": boundary, "renewalAt": boundary, "renewalCents": 800, "paidPlans": []Object{{"id": "max", "name": "Max", "level": 200, "purchasable": true, "offers": Object{"month": Object{"base": 1600, "due": 1280, "renewal": 1600, "introPeriods": 1, "upgradeQuote": Object{"token": "test", "timing": "next_period", "first": 1280, "credit": 0, "payable": 0, "introPeriods": 1, "expiresAt": time.Now().Unix() + 600}}}}}}
		s.dialog.Set("subscriptions")
		return s.workspaceView(cx)
	}, nsgotest.Size(320, 610), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US", Dark: true}))
	app.WaitFor("id:billing-upgrade", time.Second)
	app.Press("id:billing-upgrade")
	app.WaitFor("id:billing-confirm-upgrade", time.Second)
	app.Find("text:Upgrade from Pro to Max")
	app.Find("text:$0")
	app.Find("text:−$3.20")
	app.Find("text:$12.80")
	app.Settle()
	app.Advance(400 * time.Millisecond)
	app.Screenshot("review-scheduled-en")
	app.Post(func() { s.accountStatus["renewalAt"] = time.Now().Unix() + 300; s.changed() })
	app.WaitForGone("id:billing-confirm-upgrade", time.Second)
	if app.Exists("id:billing-upgrade") {
		t.Fatal("must block last-hour changes")
	}
}

func catalogBenefits(hosts int, relay, smart bool) []Object {
	f := []Object{
		{"id": "hosts", "type": "quantity", "value": hosts, "name": Object{"zh": "可控设备", "en": "Controlled computers"}, "display": Object{"zh": fmt.Sprint(hosts) + " 台", "en": fmt.Sprint(hosts)}, "zh": "最多 " + fmt.Sprint(hosts) + " 台被控电脑", "en": "Up to " + fmt.Sprint(hosts) + " controlled computers"},
		{"id": "sync", "zh": "设备目录同步", "en": "Device sync"},
	}
	if relay {
		f = append(f, Object{"id": "relay", "zh": "加密中继", "en": "Encrypted relay"})
	}
	if smart {
		f = append(f, Object{"id": "relay-auto", "zh": "线路优选", "en": "Smart routing"})
	}
	return append(f,
		Object{"id": "agent-tools", "zh": "每台电脑不限 Agent 产品", "en": "Unlimited agent tools per computer"},
		Object{"id": "sessions", "zh": "跨设备项目与会话管理", "en": "Manage projects and sessions across devices"},
		Object{"id": "direct", "zh": "P2P 直连", "en": "Direct P2P connections"},
		Object{"id": "encryption", "zh": "会话与附件端到端加密", "en": "End-to-end encryption for sessions and attachments"},
	)
}

func catalogPlan(id, name string, level, hosts, monthly int) Object {
	offers, features := Object{}, Object{}
	for _, term := range []string{"month", "year", "once_month", "once_year"} {
		base := monthly
		if strings.HasSuffix(term, "year") {
			base *= 12
		}
		once := strings.HasPrefix(term, "once")
		offer := Object{"base": base, "due": base, "renewal": choose(once, 0, base)}
		if id == "pro" {
			offer["due"] = choose(base == 800, 640, 6240)
			offer["introPeriods"] = choose(once, 0, 1)
			offer["banner"] = Object{"title": Object{"zh": "Goswarm Pro 首发限时优惠", "en": "Goswarm Pro Launch Offer"}, "copy": Object{"zh": "月付 8 折，年付 6.5 折。一次性购买同享，订阅仅首期优惠，续费恢复原价。", "en": "Save 20% on monthly plans or 35% on annual plans. Valid for one-time purchases and the first subscription term. Renewals are at full price."}}
		}
		offers[term] = offer
		features[term] = catalogBenefits(hosts, true, true)
	}
	return Object{"id": id, "name": name, "level": level, "purchasable": true, "offers": offers, "termFeatures": features}
}

type billingPreview struct {
	name            string
	width, height   int
	multi, dark, en bool
}

func TestBillingCatalogSingle(t *testing.T) {
	checkBillingCatalog(t, billingPreview{"single", 390, 844, false, true, false})
}
func TestBillingCatalogTiers(t *testing.T) {
	checkBillingCatalog(t, billingPreview{"tiers", 375, 822, true, true, false})
}
func TestBillingCatalogDesktop(t *testing.T) {
	checkBillingCatalog(t, billingPreview{"desktop", 1050, 890, true, false, false})
}
func TestBillingCatalogNarrow(t *testing.T) {
	checkBillingCatalog(t, billingPreview{"narrow", 320, 640, true, false, true})
}
func checkBillingCatalog(t *testing.T, tc billingPreview) {
	t.Helper()
	env := core.Environment{OS: core.OSAndroid, Pointer: core.PointerCoarse, Idiom: core.IdiomPhone, Locale: choose(tc.en, "en-US", "zh-CN"), Dark: tc.dark}
	if tc.width > 600 {
		env.OS, env.Idiom, env.Pointer = core.OSMacOS, core.IdiomDesktop, core.PointerFine
	}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.accountOrigin = officialServiceOrigin
		pro := catalogPlan("pro", "Pro", 100, 10, 800)
		terms := object(pro["termFeatures"])
		terms["once_year"] = append(objects(terms["once_year"]), Object{"id": "yearly", "zh": "年度专属权益", "en": "Annual benefit"})
		plans := []Object{pro}
		if tc.multi {
			plans = append(plans, catalogPlan("max", "Max", 200, 25, 1600))
		}
		s.accountStatus = Object{"linked": true, "plan": "free", "freePlan": Object{"id": "free", "name": "Free", "features": catalogBenefits(1, false, false)}, "paidPlans": plans}
		s.dialog.Set("subscriptions")
		return s.workspaceView(cx)
	}, nsgotest.Size(core.Points(tc.width), core.Points(tc.height)), nsgotest.Environment(env))
	app.Post(func() { s.setAppearance(choose(tc.dark, "dark", "light")) })
	app.WaitFor("id:billing-comparison", time.Second)
	app.Find("text:" + choose(tc.en, "Controlled computers", "可控设备"))
	routing := "id:billing-comparison >> text:" + choose(tc.en, "Smart routing", "线路优选")
	app.Find(routing)
	app.Find("text:" + choose(tc.en, "Included in all plans", "包含以下权益"))
	app.Find("text:" + choose(tc.en, "Subscribe to Pro", "订阅 Pro"))
	common := "text:" + choose(tc.en, "Unlimited agent tools per computer", "每台电脑不限 Agent 产品")
	if app.Exists(common) || app.Exists("id:billing-tier-free") || app.Exists("id:billing-tier-pro") != tc.multi {
		t.Fatal("unexpected initial plan or benefit state")
	}
	app.Settle()
	app.Advance(500 * time.Millisecond)
	app.Screenshot("catalog-" + tc.name)
	if tc.en {
		app.ScrollIntoView("id:billing-checkout")
		app.Settle()
		app.Advance(500 * time.Millisecond)
		app.Screenshot("catalog-narrow-action")
	}
	app.ScrollIntoView("id:billing-shared")
	app.Press("id:billing-shared")
	app.WaitFor(common, time.Second)
	app.ScrollIntoView("id:billing-year")
	app.Press("id:billing-year")
	app.WaitFor("text:$62.40", time.Second)
	app.Find("text:" + choose(tc.en, "/ first year", "/ 首年"))
	app.Find("text:" + choose(tc.en, "Save 35%", "省 35%"))
	if tc.multi {
		app.Press("id:billing-tier-max")
		app.WaitForGone("id:billing-banner", time.Second)
		app.Find("text:" + choose(tc.en, "Subscribe to Max", "订阅 Max"))
		app.Find("id:billing-tier-max >> text:$192")
		app.Find(common)
		app.Settle()
		app.Advance(500 * time.Millisecond)
		app.Screenshot("shared-" + tc.name)
	}
	app.Press("id:billing-once")
	app.WaitFor("text:"+choose(tc.en, "Annual benefit", "年度专属权益"), time.Second)
	app.Find(routing)
	app.Find(common)
	app.Find("text:" + choose(tc.en, "Buy ", "购买 ") + choose(tc.multi, "Max", "Pro"))
	app.ScrollIntoView("id:billing-shared")
	app.Press("id:billing-shared")
	app.WaitForGone(common, time.Second)
}

func TestBillingRoutingComparison(t *testing.T) {
	plans := []Object{
		{"features": catalogBenefits(1, false, false)},
		{"features": catalogBenefits(5, true, false)},
		{"features": catalogBenefits(10, true, true)},
	}
	rows, _, complete := compareBenefits(plans, "month", "zh")
	if !complete || len(rows) != 3 || !rows[0].valued || number(rows[0].cells[1], "value") != 5 {
		t.Fatal("missing controlled computer limits")
	}
	if rows[1].title != "加密中继" || rows[1].cells[0] != nil || rows[1].cells[1] == nil || rows[1].cells[2] == nil ||
		rows[2].title != "线路优选" || rows[2].cells[0] != nil || rows[2].cells[1] != nil || rows[2].cells[2] == nil {
		t.Fatal("relay and smart routing must have independent comparison rows")
	}
}

func TestBillingVariableCatalog(t *testing.T) {
	checkVariableCatalog(t, false)
}
func TestBillingVariableEnglish(t *testing.T) {
	checkVariableCatalog(t, true)
}
func checkVariableCatalog(t *testing.T, en bool) {
	t.Helper()
	env := core.Environment{OS: core.OSAndroid, Pointer: core.PointerCoarse, Idiom: core.IdiomPhone, Locale: choose(en, "en-US", "zh-CN"), Dark: en}
	var s *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		s = workspaceLayoutFixture(cx)
		s.accountOrigin = officialServiceOrigin
		pro, max := catalogPlan("pro", "Pro", 100, 10, 800), catalogPlan("max", "Max", 200, 25, 1600)
		for _, p := range []Object{pro, max} {
			higher := str(p, "id") == "max"
			terms := object(p["termFeatures"])
			features := objects(terms["month"])
			add := func(id, kind, zh, english string, v any, z, e string) {
				features = append(features, Object{"id": id, "type": kind, "name": Object{"zh": zh, "en": english}, "value": v, "display": Object{"zh": z, "en": e}, "zh": zh + " · " + z, "en": english + " · " + e})
			}
			rate := choose(higher, 200, 100)
			add("relay-bandwidth", "quantity", "中继带宽上限", "Relay bandwidth limit", rate, fmt.Sprint(rate)+" Mbps", fmt.Sprint(rate)+" Mbps")
			add("relay-traffic", "quantity", "中继流量", "Relay traffic", choose[any](higher, "unlimited", 500), choose(higher, "不限", "500 GB/月"), choose(higher, "Unlimited", "500 GB / month"))
			add("support-level", "choice", "支持等级", "Support level", choose(higher, "priority", "standard"), choose(higher, "优先", "标准"), choose(higher, "Priority", "Standard"))
			terms["month"] = features
		}
		s.accountStatus = Object{"linked": true, "plan": "free", "freePlan": Object{"id": "free", "name": "Free", "features": catalogBenefits(1, false, false)}, "paidPlans": []Object{pro, max}}
		s.dialog.Set("subscriptions")
		return s.workspaceView(cx)
	}, nsgotest.Size(choose(en, core.Points(320), core.Points(390)), 844), nsgotest.Environment(env))
	app.Post(func() { s.setAppearance(choose(en, "dark", "light")) })
	app.WaitFor("id:billing-comparison", time.Second)
	for _, cell := range []string{"100 Mbps", "200 Mbps", choose(en, "500 GB / month", "500 GB/月"), choose(en, "Unlimited", "不限"), choose(en, "Priority", "优先")} {
		app.Find("id:billing-comparison >> text:" + cell)
	}
	app.ScrollIntoView("id:billing-checkout")
	app.Settle()
	app.Advance(500 * time.Millisecond)
	app.Screenshot(choose(en, "variables-en", "variables-zh"))
	app.ScrollIntoView("id:billing-year")
	app.Press("id:billing-year")
	app.WaitForGone("text:100 Mbps", time.Second)
}

func TestBillingVariableBenefits(t *testing.T) {
	value := func(id, kind, name string, v any, display string) Object {
		return Object{"id": id, "type": kind, "name": Object{"zh": name}, "zh": name + " · " + display, "display": Object{"zh": display}, "value": v}
	}
	plan := func(amount any, display, level string) Object {
		return Object{"features": []Object{
			value("rate", "quantity", "带宽", 100, "100 Mbps"),
			value("traffic", "quantity", "中继流量", amount, display),
			value("support", "choice", "服务等级", level, level),
		}}
	}
	rows, shared, complete := compareBenefits([]Object{plan(500, "500 GB/月", "普通"), plan("unlimited", "不限", "优先")}, "month", "zh")
	if !complete || len(rows) != 2 || len(shared) != 1 || shared[0] != "带宽 · 100 Mbps" || rows[0].title != "中继流量" || !rows[1].valued || rows[1].title != "服务等级" {
		t.Fatalf("unexpected typed comparison: %v %v", rows, shared)
	}
}

func TestBillingBenefitIdentity(t *testing.T) {
	plans := []Object{
		{"features": []Object{{"id": "one", "zh": "同名"}, {"id": "both", "zh": "公共"}}},
		{"features": []Object{{"id": "two", "zh": "同名"}, {"id": "both", "zh": "公共"}}},
	}
	rows, shared, complete := compareBenefits(plans, "month", "zh")
	if !complete || len(rows) != 2 || rows[0].cells[1] != nil || rows[1].cells[0] != nil || len(shared) != 1 || shared[0] != "公共" {
		t.Fatal("benefit identity was lost")
	}
	plans[1]["termFeatures"] = Object{"month": []Object{}}
	if rows, shared, complete = compareBenefits(plans, "month", "zh"); !complete || len(rows) != 2 || len(shared) != 0 {
		t.Fatal("empty product benefits inherited another term")
	}
}
