import { cash, type Choice, type SubscriptionPlan } from "./subscription-plan";
import { api } from "./account-api";

export type Buyer = {
  user: { id: string; email: string };
  plan: string;
  planLevel: number;
  planName: string;
  periodEnd?: number;
  renewalAt?: number;
  renewing?: boolean;
  scheduledPlan?: string;
  purchase?: "once" | "subscription";
  billing: { checkoutVersion: string | null; renewalCents?: number };
};

export function upgradeTerms(
  buyer: Buyer,
  plan: SubscriptionPlan,
  term: Choice,
  english = false,
) {
  if (buyer.plan === "free" || plan.level <= buyer.planLevel) return;
  const offer = plan.offers?.[term];
  const quote = offer?.upgradeQuote;
  const now = Date.now() / 1000;
  const locked =
    buyer.renewing && buyer.renewalAt && buyer.renewalAt - now <= 3600;
  if (
    locked ||
    !offer ||
    !quote?.token ||
    quote.expiresAt <= now ||
    (quote.timing === "next_period" && !buyer.renewalAt)
  ) {
    const message = locked
      ? english
        ? "Upgrade after your next renewal."
        : "距续费不足一小时，请在续费后升级。"
      : english
        ? "Refresh to get a new upgrade price."
        : "请刷新后重新获取升级价格。";
    return { blocked: true as const, message };
  }
  const { timing, credit, first, payable, introPeriods } = quote;
  const rows = [
    { label: english ? "Plan price" : "套餐原价", value: cash(offer.base) },
  ];
  if (first < offer.base)
    rows.push({
      label:
        first < offer.due
          ? english
            ? "Previous discount"
            : "原订阅优惠"
          : english
            ? "Promotion"
            : "活动优惠",
      value: "−" + cash(offer.base - first),
    });
  if (credit)
    rows.push({
      label: english ? "Unused time credit" : "剩余时长抵扣",
      value: "−" + cash(credit),
    });
  if (timing === "next_period") {
    const day = new Date(buyer.renewalAt! * 1000).toLocaleDateString(
      english ? "en-US" : "zh-CN",
    );
    rows.push({
      label: english ? "Due " + day : day + " 续费",
      value: cash(first),
    });
  }
  rows.push({
    label: english ? "Due today" : "本次应付",
    value: cash(payable),
  });
  const period = term.endsWith("year")
    ? english
      ? "year"
      : "年"
    : english
      ? "month"
      : "月";
  const rate = cash(offer.renewal) + "/" + period;
  const renewal = !offer.renewal
    ? english
      ? "One-time purchase"
      : "一次性购买，到期不续费"
    : introPeriods > 1
      ? english
        ? `First ${introPeriods} periods at ${cash(first)}/${period}, then ${rate}`
        : `前 ${introPeriods} 期 ${cash(first)}/${period}，之后按 ${rate} 续费`
      : english
        ? "Then renews at " + rate
        : "之后按 " + rate + " 自动续费";
  const detail = buyer.renewing
    ? timing === "next_period"
      ? english
        ? "Keep your current plan until renewal."
        : "本期继续使用当前套餐，续费时升级。"
      : english
        ? "Your new plan starts on confirmation."
        : "确认付款后立即升级。"
    : !buyer.periodEnd
      ? english
        ? "Your previous plan will resume if still valid when the new plan ends."
        : "新套餐到期后，将恢复仍然有效的原套餐。"
      : buyer.purchase === "subscription"
        ? english
          ? "The new plan starts after payment. Your old subscription will not renew."
          : "新套餐付款后生效，原订阅已关闭续费。"
        : english
          ? "The new plan starts after payment. Unused time on your previous plan is preserved."
          : "新套餐付款后生效，原套餐的剩余时长会保留。";
  return {
    timing,
    detail,
    rows,
    renewal,
    token: quote.token,
    blocked: false as const,
  };
}

export function checkout(
  buyer: Buyer,
  plan: SubscriptionPlan,
  term: Choice,
  source: string,
  upgrade: ReturnType<typeof upgradeTerms>,
  billingKey?: string,
) {
  if (upgrade?.blocked) throw new Error(upgrade.message);
  return api<{ url: string }>(
    "/api/billing/checkout",
    {
      accountId: buyer.user.id,
      plan: plan.id,
      cycle: term.endsWith("year") ? "year" : "month",
      purchase: term.startsWith("once") ? "once" : "subscription",
      source,
      checkoutVersion: buyer.billing.checkoutVersion,
      ...(upgrade
        ? {
            upgradeFrom: buyer.plan,
            currentEnd: buyer.periodEnd ?? null,
            timing: upgrade.timing,
            quoteToken: upgrade.token,
          }
        : {}),
    },
    undefined,
    billingKey,
  );
}
