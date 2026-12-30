import assert from "node:assert/strict";
import test from "node:test";
import { checkout, upgradeTerms, type Buyer } from "../src/checkout";
import type { SubscriptionPlan } from "../src/subscription-plan";

const buyer: Buyer = {
  user: { id: "user", email: "demo@example.com" },
  plan: "free",
  planLevel: 0,
  planName: "Free",
  billing: { checkoutVersion: "quote" },
};
const plan: SubscriptionPlan = {
  id: "pro",
  name: "Pro",
  level: 100,
  features: [],
  limits: { maxHostDevices: 10, maxAgentsPerDevice: null, allowRelay: true },
  purchasable: true,
  offers: { month: { base: 800, due: 640, renewal: 800, introPeriods: 1 } },
};

test("pricing preserves the selected product and quotes the current account", async (t) => {
  const requests: unknown[] = [];
  t.mock.method(globalThis, "fetch", async (path, init) => {
    assert.equal(path, "/api/billing/checkout");
    assert.equal(init.method, "POST");
    assert.equal(init.headers["X-Goswarm-Billing"], undefined);
    requests.push(JSON.parse(init.body));
    return Response.json({ url: "/checkout" });
  });
  for (const [choice, cycle, purchase] of [
    ["month", "month", "subscription"],
    ["year", "year", "subscription"],
    ["once_month", "month", "once"],
    ["once_year", "year", "once"],
  ] as const) {
    const upgrade = upgradeTerms(buyer, plan, choice);
    assert.equal(upgrade, undefined);
    await checkout(buyer, plan, choice, "pricing", upgrade);
    assert.deepEqual(requests.pop(), {
      accountId: buyer.user.id,
      plan: plan.id,
      cycle,
      purchase,
      source: "pricing",
      checkoutVersion: "quote",
    });
    assert.equal(requests.length, 0);
  }
});

test("upgrades use the reviewed quote, including a scheduled charge or a credit", async (t) => {
  const now = Math.floor(Date.now() / 1000);
  const member = {
    ...buyer,
    plan: "light",
    planLevel: 50,
    renewing: true,
    renewalAt: now + 2 * 86400,
    periodEnd: now + 100 * 86400,
  };
  assert.equal(upgradeTerms(member, plan, "month")?.blocked, true);
  const offer = plan.offers!.month!;
  const quote = {
    first: 640,
    credit: 200,
    payable: 440,
    introPeriods: 1,
    expiresAt: now + 600,
    token: "test",
    timing: "immediate" as const,
  };
  offer.upgradeQuote = quote;
  const review = upgradeTerms(member, plan, "month");
  assert.ok(review && !review.blocked);
  assert.deepEqual(
    review.rows.map((r) => r.value),
    ["$8", "−$1.60", "−$2", "$4.40"],
  );
  assert.match(review.renewal, /\$8\/月/);
  t.mock.method(globalThis, "fetch", async (_path, init) => {
    const request = JSON.parse(init.body);
    assert.equal(request.quoteToken, "test");
    assert.equal(request.timing, "immediate");
    assert.equal(request.credit, undefined);
    return Response.json({ url: "/checkout" });
  });
  await checkout(member, plan, "month", "pricing", review);
  offer.upgradeQuote = {
    ...quote,
    timing: "next_period",
    credit: 0,
    payable: 0,
  };
  const later = upgradeTerms(member, plan, "month", true);
  assert.ok(later && !later.blocked);
  assert.deepEqual(
    later.rows.slice(-2).map((r) => r.value),
    ["$6.40", "$0"],
  );
  assert.equal(
    upgradeTerms({ ...member, renewalAt: now + 300 }, plan, "month")?.blocked,
    true,
  );
  offer.upgradeQuote.expiresAt = now;
  assert.equal(upgradeTerms(member, plan, "month")?.blocked, true);
});
