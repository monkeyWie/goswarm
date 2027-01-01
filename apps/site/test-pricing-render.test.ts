import tiers from "../../internal/brandicons/tiers.json";
import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { PricingCards } from "./components/pricing";
import { LocaleProvider } from "./components/locale";
import type { PricingData } from "./lib/pricing";

function render(lang: "en" | "zh-CN", data: PricingData | null) {
  return renderToStaticMarkup(
    createElement(LocaleProvider, {
      locale: lang,
      children: createElement(PricingCards, { lang, data }),
    }),
  );
}

const plans = [
  {
    id: "free",
    name: "Free",
    level: 0,
    features: [],
    offers: null,
    purchasable: false,
    limits: { maxHostDevices: 2, maxAgentsPerDevice: null, allowRelay: false },
  },
  {
    id: "pro",
    name: "Pro",
    level: 100,
    features: [
      {
        id: "relay",
        type: "boolean" as const,
        zh: "加密中继",
        en: "Encrypted relay",
      },
    ],
    offers: {
      month: { base: 1700, due: 1700, renewal: 1700, introPeriods: 0 },
      year: { base: 18700, due: 18700, renewal: 18700, introPeriods: 0 },
    },
    purchasable: true,
    limits: { maxHostDevices: 7, maxAgentsPerDevice: null, allowRelay: true },
  },
];

for (const lang of ["en", "zh-CN"] as const) {
  const prefix = lang === "en" ? "" : "/zh-CN";
  test(`${lang} pricing HTML includes live prices and account-specific actions`, () => {
    const visitor = render(lang, { deployment: "saas", plans, account: null });
    const quota = render(lang, {
      deployment: "saas",
      plans: [
        plans[0],
        {
          ...plans[1],
          termFeatures: {
            month: [
              {
                id: "traffic",
                type: "quantity",
                zh: "中继流量 · 500 GB/月",
                en: "Relay traffic · 500 GB / month",
                name: { zh: "中继流量", en: "Relay traffic" },
                display: { zh: "500 GB/月", en: "500 GB / month" },
                value: 500,
              },
            ],
          },
        },
      ],
      account: null,
    });
    assert.ok(
      quota.includes(
        lang === "en"
          ? "Relay traffic · 500 GB / month"
          : "中继流量 · 500 GB/月",
      ),
    );
    assert.match(visitor, /\$17/);
    assert.match(visitor, /8%/);
    assert.doesNotMatch(visitor, /官方加密中继|Official encrypted relay/);
    assert.match(visitor, lang === "en" ? /Encrypted relay/ : /加密中继/);
    assert.ok(visitor.includes(`href="${prefix}/download"`));
    assert.match(visitor, lang === "en" ? />Subscribe<\// : />订阅<\//);
    assert.match(
      visitor,
      /data-plan="pro" data-term="month" aria-haspopup="dialog"/,
    );
    assert.doesNotMatch(
      visitor,
      /href="\/account|查看订阅|Review subscription/,
    );
    assert.doesNotMatch(
      visitor,
      /Current plan|当前方案|Loading plans|正在加载方案/,
    );
    const signedIn = render(lang, {
      deployment: "saas",
      plans,
      account: { plan: "free", planLevel: 0 },
    });
    assert.match(signedIn, /data-plan="pro" data-term="month"/);
    assert.match(signedIn, /<h2>Free<\/h2>/);
    assert.doesNotMatch(
      signedIn,
      /Current plan|当前方案|Manage account|管理账号/,
    );
    assert.ok(signedIn.includes(`href="${prefix}/download"`));
    assert.ok(!signedIn.includes(tiers[0].path));
    assert.doesNotMatch(signedIn, /Test payments|测试支付/);
  });

  test(`${lang} keeps subscription status separate from one-time extensions`, () => {
    const pro = plans[1];
    const pass = {
      ...pro,
      offers: {
        once_month: { base: 800, due: 800, renewal: 0, introPeriods: 0 },
      },
    };
    const active = {
      plan: "pro",
      planLevel: 100,
      periodEnd: 2000000000,
      renewalAt: 1900000000,
    };
    const recurring = render(lang, {
      deployment: "saas",
      plans,
      account: active,
    });
    assert.match(recurring, lang === "en" ? />Subscribed</ : />已订阅</);
    const overlap = render(lang, {
      deployment: "saas",
      plans: [pass],
      account: active,
    });
    assert.match(
      overlap,
      lang === "en" ? /Auto-renewal is active/ : /自动续订中/,
    );
    const fixed = { plan: "pro", planLevel: 100, periodEnd: 2000000000 };
    const extension = render(lang, {
      deployment: "saas",
      plans: [pass],
      account: fixed,
    });
    assert.match(extension, /data-plan="pro" data-term="once_month"/);
    assert.match(extension, lang === "en" ? />Buy</ : />购买</);
    const granted = render(lang, {
      deployment: "saas",
      plans: [pass],
      account: { plan: "pro", planLevel: 100 },
    });
    for (const html of [recurring, overlap, granted]) {
      assert.doesNotMatch(
        html,
        /data-plan="pro"|Manage account|管理账号|href="[^"]*account/,
      );
    }
  });

  test(`${lang} only offers configured intervals and never shows disabled choices`, () => {
    const pro = plans[1];
    const monthly = {
      ...pro,
      offers: { month: pro.offers!.month },
    };
    for (const purchasable of [true, false]) {
      const html = render(lang, {
        deployment: "saas",
        plans: [plans[0], { ...monthly, purchasable }],
        account: { plan: "free", planLevel: 0 },
      });
      assert.match(html, /\$17/);
      assert.doesNotMatch(html, /billing-switch|Yearly|年付|8%|disabled/);
      assert.equal(
        html.includes('data-plan="pro" data-term="month"'),
        purchasable,
      );
    }
  });

  test(`${lang} respects the remaining offers when Pro is unpublished`, () => {
    const free = render(lang, {
      deployment: "saas",
      plans: [plans[0]],
      account: { plan: "pro", planLevel: 100 },
    });
    assert.doesNotMatch(free, /billing-switch|>Pro<|#plans|8%/);
    const alternate = render(lang, {
      deployment: "saas",
      plans: [plans[0], { ...plans[1], id: "studio", name: "Studio" }],
      account: { plan: "free", planLevel: 0 },
    });
    assert.match(alternate, /billing-switch/);
    assert.match(alternate, /8%/);
    assert.match(alternate, /data-plan="studio" data-term="month"/);
    assert.doesNotMatch(alternate, />Pro</);
  });

  test(`${lang} self-hosted and recovery links work without JavaScript`, () => {
    const self = render(lang, { deployment: "self-hosted" });
    assert.match(self, /href="\/web"/);
    assert.ok(self.includes(`href="https://goswarm.ai${prefix}/pricing"`));
    assert.doesNotMatch(self, /plan-price/);
    assert.ok(render(lang, null).includes(`href="${prefix}/pricing"`));
  });
}

for (const lang of ["en", "zh-CN"] as const) {
  test(lang + " handles pass-only years and hides unavailable terms", () => {
    const plan = {
      ...plans[1],
      offers: {
        once_year: { base: 8800, due: 8800, renewal: 0, introPeriods: 0 },
      },
      termFeatures: {
        once_year: [{ en: "Annual extra", zh: "年付附加权益" }],
        month: [],
      },
    };
    const html = render(lang, {
      deployment: "saas",
      account: null,
      plans: [plan],
    });
    assert.match(html, /data-term="once_year"/);
    assert.match(html, lang === "en" ? />Buy<\// : />购买<\//);
    assert.match(html, /Annual extra|年付附加权益/);
    assert.doesNotMatch(html, /加密中继|encrypted relay/i);
    assert.match(html, /No auto-renewal|到期不续费/);
    assert.doesNotMatch(
      html,
      /Auto-renews at|自动续订|billing-switch|Monthly|月付/,
    );
  });
  test(
    lang +
      " renders recurring and one-time choices and defaults to recurring monthly",
    () => {
      const plan = {
        ...plans[1],
        offers: {
          ...plans[1].offers!,
          once_year: { base: 8800, due: 8800, renewal: 0, introPeriods: 0 },
        },
      };
      const html = render(lang, {
        deployment: "saas",
        account: null,
        plans: [plan],
      });
      assert.match(html, /One-time|一次性购买/);
      assert.match(html, /Auto-renews at |自动续订 · /);
      assert.doesNotMatch(html, /data-term="once_/);
    },
  );
}

for (const lang of ["en", "zh-CN"] as const) {
  for (const [interval, count] of [
    ["month", 3],
    ["year", 2],
    ["month", 1],
  ] as const) {
    test(
      lang +
        " shows only the selected banner and the " +
        count +
        "-" +
        interval +
        " introductory price",
      () => {
        const offers = {
          [interval]: {
            base: 800,
            due: 640,
            renewal: 800,
            introPeriods: count,
            banner: {
              title: { zh: "特惠", en: "Special" },
              copy: { zh: "限时", en: "Limited" },
            },
          },
          once_year: {
            base: 9600,
            due: 9000,
            renewal: 0,
            introPeriods: 0,
            banner: {
              title: { zh: "年卡", en: "Annual pass" },
              copy: { zh: "额外", en: "Extra" },
            },
          },
        };
        const html = render(lang, {
          deployment: "saas",
          account: null,
          plans: [{ ...plans[1], offers }],
        });
        assert.match(html, lang === "en" ? /Special/ : /特惠/);
        assert.doesNotMatch(html, /年卡|Annual pass/);
        assert.match(html, /\$6\.40/);
        assert.match(html, /20%/);
        assert.match(html, /Then auto-renews at \$8|之后自动续订 · \$8/);
        assert.match(
          html,
          count === 1
            ? /first month|首月/
            : interval === "month"
              ? /for 3 months|前 3 个月/
              : /for 2 years|前 2 年/,
        );
      },
    );
  }
}

test("offers only higher tier upgrades independently of names or position", () => {
  const html = render("zh-CN", {
    deployment: "saas",
    account: { plan: "pro", planLevel: 100 },
    plans: [
      plans[0],
      { ...plans[1], id: "max", name: "Max", level: 200 },
      plans[1],
      { ...plans[1], id: "lite", name: "Lite", level: 50 },
    ],
  });
  assert.match(html, /升级到 Max/);
  assert.match(html, /当前方案/);
  assert.match(html, /当前套餐到期后可购买/);
  assert.doesNotMatch(html, /plan=lite/);
});

test("shared controls precede built-in icons even for renamed tiers", () => {
  const html = render("en", {
    deployment: "saas",
    account: null,
    plans: [
      plans[0],
      ...tiers.slice(1).map(({ name, level }) => ({
        ...plans[1],
        name: "Custom " + name,
        level,
        id: name.toLowerCase(),
      })),
    ],
  });
  assert.equal(html.match(/class="billing-controls"/g)?.length, 1);
  assert.ok(
    html.indexOf('class="billing-controls"') <
      html.indexOf('class="plan-heading"'),
  );
  assert.match(html, /Custom Pro/);
  assert.ok(!html.includes(tiers[0].path));
  for (const { path } of tiers.slice(1)) assert.ok(html.includes(path));
});

test("current membership shows a single renewal or expiry date, independent of offer selection", () => {
  const renderMember = (dates: { renewalAt?: number; periodEnd?: number }) =>
    render("en", {
      deployment: "saas",
      plans,
      account: { plan: "pro", planLevel: 100, ...dates },
    });
  const recurring = renderMember({
    renewalAt: 1900000000,
    periodEnd: 2000000000,
  });
  assert.match(recurring, /Expected renewal/);
  assert.ok(recurring.includes(new Date(1900000000000).toISOString()));
  assert.doesNotMatch(recurring, /Expires|No expiry date set/);
  assert.match(renderMember({ periodEnd: 2000000000 }), /Expires/);
  assert.match(renderMember({}), /No expiry date set/);
});
