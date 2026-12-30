"use client";
import { Check } from "lucide-react";

import React from "react";
import tiers from "../../../internal/brandicons/tiers.json";
import {
  cash,
  type Choice,
  type Cycle,
  type SubscriptionPlan,
} from "./subscription-plan";
export type { Choice, Cycle, SubscriptionPlan } from "./subscription-plan";
type Selection = { cycle: Choice; english?: boolean };
function saving(base: number, due: number, en: boolean) {
  if (due >= base) return "";
  const n = Math.min(99, Math.round(((base - due) * 100) / base));
  const pct = n ? n + "%" : "<1%";
  return en ? "Save " + pct : "省 " + pct;
}

// Share the effective membership timeline across hosted billing and pricing.
export function MembershipDate({
  account,
  english = false,
}: {
  account: { plan: string; periodEnd?: number; renewalAt?: number };
  english?: boolean;
}) {
  const [local, setLocal] = React.useState(false);
  React.useEffect(() => setLocal(true), []);
  if (account.plan === "free") return null;
  const timestamp = account.renewalAt ?? account.periodEnd;
  if (!timestamp) return <>{english ? "No expiry date set" : "未设到期日"}</>;
  const when = new Date(timestamp * 1000);
  const renewal = !!account.renewalAt;
  const prefix = renewal
    ? english
      ? "Expected renewal"
      : "预计下次续费"
    : english
      ? "Expires"
      : "到期时间";
  const formatted = new Intl.DateTimeFormat(english ? "en-US" : "zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    ...(!renewal
      ? { hour: "2-digit", minute: "2-digit", hourCycle: "h23" as const }
      : {}),
    timeZone: local ? undefined : "UTC",
  }).format(when);
  return (
    <>
      {prefix}{" "}
      <time dateTime={when.toISOString()}>
        {formatted}
        {!local ? " UTC" : ""}
      </time>
    </>
  );
}

export function PlanMark({
  level,
  size = 20,
}: {
  level: number;
  size?: number;
}) {
  if (level === 0) return null;
  const icon = tiers.find((t) => t.level === level)?.path;
  if (!icon) return null;
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
    >
      <path d={icon} />
    </svg>
  );
}

const choices: Choice[] = ["month", "year", "once_month", "once_year"];
export function choiceFor(
  plans: SubscriptionPlan[],
  preferred?: Choice,
): Choice {
  const has = (key: Choice) => plans.some((p) => p.offers?.[key]);
  return preferred && has(preferred)
    ? preferred
    : (choices.find(has) ?? "month");
}
export function CyclePicker({
  plans,
  cycle,
  choose,
  english = false,
}: { plans: SubscriptionPlan[]; choose: (key: Choice) => void } & Selection) {
  const paid = plans.filter((p) => p.offers);
  if (!paid.length) return null;
  const o: NonNullable<SubscriptionPlan["offers"]> = Object.assign(
    {},
    ...paid.map((p) => p.offers),
  );
  const lang = english ? "en" : "zh";
  const banners = Array.from(
    new Map(
      paid.flatMap((p) => {
        const offer = p.offers?.[cycle];
        return offer?.banner
          ? [
              [
                offer.campaign ?? offer.banner.title[lang],
                offer.banner,
              ] as const,
            ]
          : [];
      }),
    ).values(),
  );
  const once = cycle.startsWith("once");
  const month = once ? o.once_month : o.month,
    year = once ? o.once_year : o.year;
  const label =
    paid.length === 1 &&
    month &&
    year &&
    saving(month.base * 12, year.base, english);
  const change = (single: boolean): Choice => {
    if (single)
      return cycle.endsWith("year") && o.once_year
        ? "once_year"
        : o.once_month
          ? "once_month"
          : "once_year";
    return cycle.endsWith("year") && o.year
      ? "year"
      : o.month
        ? "month"
        : "year";
  };
  return (
    <>
      {banners.map((banner, i) => (
        <div key={i} className="offer-banner">
          <b>{banner.title[lang]}</b> {banner.copy[lang]}
        </div>
      ))}
      <div className="billing-controls">
        {(o.month || o.year) && (o.once_month || o.once_year) && (
          <div
            className="billing-switch"
            role="group"
            aria-label={english ? "Payment type" : "购买方式"}
          >
            <button
              type="button"
              aria-pressed={!once}
              onClick={() => choose(change(false))}
            >
              {english ? "Auto-renew" : "自动续订"}
            </button>
            <button
              type="button"
              aria-pressed={once}
              onClick={() => choose(change(true))}
            >
              {english ? "One-time" : "一次性购买"}
            </button>
          </div>
        )}
        {month && year && (
          <div
            className="billing-switch"
            role="group"
            aria-label={english ? "Billing interval" : "购买周期"}
          >
            <button
              type="button"
              aria-pressed={cycle.endsWith("month")}
              onClick={() => choose(once ? "once_month" : "month")}
            >
              {english ? "Monthly" : "月付"}
            </button>
            <button
              type="button"
              aria-pressed={cycle.endsWith("year")}
              onClick={() => choose(once ? "once_year" : "year")}
            >
              {english ? "Yearly" : "年付"}
              {label && <span>{label}</span>}
            </button>
          </div>
        )}
      </div>
    </>
  );
}
export function PlanDetails({
  plan,
  cycle,
  english = false,
}: { plan: SubscriptionPlan } & Selection) {
  const q = plan.offers?.[cycle];
  const interval: Cycle = cycle.endsWith("year") ? "year" : "month";
  const once = cycle.startsWith("once");
  const term =
    interval === "year" ? (english ? "year" : "年") : english ? "month" : "月";
  const intro = q?.introPeriods ?? 0;
  const duration =
    intro === 1 ? (english ? " first " : " 首") + term : " / " + term;
  let discount = q && saving(q.base, q.due, english);
  if (intro > 1) {
    discount = english
      ? `${discount} for ${intro} ${term}s`
      : `前 ${intro} ${interval === "month" ? "个月" : "年"}${discount}`;
  }
  return (
    <>
      <div className="plan-price" aria-live="polite">
        {q ? cash(q.due) : "$0"}
        {q && <span>{duration}</span>}
        {q && q.due < q.base && (
          <div className="plan-saving">
            <s>{cash(q.base)}</s> {discount}
          </div>
        )}
        {q && plan.purchasable && (
          <div className="plan-renewal">
            {once ? (
              english ? (
                "One-time payment · No auto-renewal"
              ) : (
                "一次性购买 · 到期不续费"
              )
            ) : (
              <>
                {intro > 0
                  ? english
                    ? "Then auto-renews at "
                    : "之后自动续订 · "
                  : english
                    ? "Auto-renews at "
                    : "自动续订 · "}
                {cash(q.renewal)} / {term}
              </>
            )}
          </div>
        )}
      </div>
      <ul>
        {(plan.termFeatures?.[cycle] ?? plan.features).map((f, i) => (
          <li key={i}>
            <Check size={16} aria-hidden />
            {english ? f.en : f.zh}
          </li>
        ))}
      </ul>
    </>
  );
}
