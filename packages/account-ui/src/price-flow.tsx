"use client";
import { useEffect, useRef, useState } from "react";
import { AccountDialog, LoginDialog, type LoginOptions } from "./login-dialog";
import { readAccount } from "./account-api";
import { friendlyAccountError } from "./errors";
import { checkout, upgradeTerms, type Buyer } from "./checkout";
import {
  PlanMark,
  PlanDetails,
  type Choice,
  type SubscriptionPlan as Plan,
} from "./subscriptions";
import { Button } from "./ui";

type Snapshot = { account: Buyer | null; providers: string[]; plans: Plan[] };
type Intent = { id: string; term: Choice; selected?: Plan };

function sameOffer(a: Plan, b: Plan, term: Choice) {
  const x = a.offers?.[term],
    y = b.offers?.[term];
  return (
    !!x &&
    !!y &&
    a.name === b.name &&
    a.level === b.level &&
    x.base === y.base &&
    x.due === y.due &&
    x.renewal === y.renewal &&
    x.introPeriods === y.introPeriods &&
    x.campaign === y.campaign
  );
}
// Use the same eligibility on the initial cards and the fresh account read
// before checkout. A fixed-term pass can be extended without a second subscription.
export function pricingRestriction(
  account: Pick<
    Buyer,
    | "plan"
    | "planLevel"
    | "periodEnd"
    | "renewalAt"
    | "renewing"
    | "scheduledPlan"
  > | null,
  plan: Plan,
  term: Choice,
  en: boolean,
) {
  if (!account || account.plan === "free") return "";
  const once = term.startsWith("once");
  const renewing = account.renewing ?? !!account.renewalAt;
  if (account.scheduledPlan) return en ? "Upgrade scheduled" : "已预约升级";
  if (account.plan === plan.id) {
    if (renewing)
      return once
        ? en
          ? "Auto-renewal is active"
          : "自动续订中"
        : en
          ? "Subscribed"
          : "已订阅";
    if (!account.periodEnd) return en ? "Active" : "已开通";
    if (once) return "";
    return en ? "Subscribe when your plan expires" : "当前套餐到期后可订阅";
  }
  if (account.planLevel >= plan.level)
    return en
      ? "Available after your current plan ends"
      : "当前套餐到期后可购买";
  if (renewing && once)
    return en
      ? "Select auto-renewal to upgrade your subscription."
      : "请切换到自动续订后再升级。";
  return "";
}

function availability(
  account: Buyer,
  plan: Plan | undefined,
  term: Choice,
  en: boolean,
) {
  if (
    !plan?.purchasable ||
    !plan.offers?.[term] ||
    !account.billing.checkoutVersion
  )
    return en
      ? "This offer is no longer available."
      : "此套餐或购买方式暂不可用。";
  const restriction = pricingRestriction(account, plan, term, en);
  if (restriction) return restriction;
  const upgrade = upgradeTerms(account, plan, term, en);
  if (upgrade?.blocked) return upgrade.message;
  return "";
}

// A provider return restores UI state only. Only a deliberate click can initiate checkout.
export function usePricingPurchase(
  options: LoginOptions & {
    enabled: boolean;
    choose: (term: Choice) => void;
  },
) {
  const { english: en = false, legal } = options;
  const [intent, setIntent] = useState<Intent>();
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [error, setError] = useState("");
  const [checking, setChecking] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const reading = useRef<AbortController | null>(null);
  const posting = useRef(false);
  const returned = useRef<Intent | null>(null);
  function dismiss() {
    if (posting.current) return;
    reading.current?.abort();
    reading.current = null;
    setIntent(undefined);
    setError("");
  }
  async function pay(account: Buyer, plan: Plan, term: Choice) {
    if (posting.current) return;
    const review = upgradeTerms(account, plan, term, en);
    if (review?.blocked) {
      setError(review.message);
      return;
    }
    posting.current = true;
    setSubmitting(true);
    try {
      const result = await checkout(account, plan, term, "pricing", review);
      location.assign(result.url);
    } catch (e) {
      setError(
        en
          ? "Could not open checkout. Check your account before trying again."
          : friendlyAccountError(e, "暂时无法打开支付页面，请稍后重试。"),
      );
      posting.current = false;
      setSubmitting(false);
    }
  }
  async function load(next: Intent, afterLogin = false) {
    if (posting.current) return;
    reading.current?.abort();
    const req = new AbortController();
    reading.current = req;
    setIntent(next);
    setError("");
    setChecking(!afterLogin);
    try {
      const data = await readAccount<Snapshot>(req.signal, false);
      if (req.signal.aborted) return;
      if (!Array.isArray(data.plans) || !Array.isArray(data.providers))
        throw new Error();
      setSnapshot(data);
      const buyer = data.account;
      if (!buyer) {
        if (afterLogin)
          setError(
            en
              ? "Sign-in could not be confirmed."
              : "未能确认登录状态，请重新登录。",
          );
        return;
      }
      const plan = data.plans.find((p) => p.id === next.id);
      const reason = availability(buyer, plan, next.term, en);
      if (reason) {
        setError(reason);
        return;
      }
      if (
        next.selected &&
        plan &&
        (buyer.plan === "free" || buyer.plan === plan.id) &&
        sameOffer(next.selected, plan, next.term)
      )
        await pay(buyer, plan, next.term);
    } catch (e) {
      if (!req.signal.aborted)
        setError(
          en
            ? "Could not load your account. Please try again."
            : friendlyAccountError(e),
        );
    } finally {
      if (reading.current === req) {
        reading.current = null;
        setChecking(false);
      }
    }
  }
  useEffect(() => {
    if (!options.enabled) return;
    const url = new URL(location.href);
    if (url.hash === "#confirm-plan") {
      const id = url.searchParams.get("plan");
      const term = url.searchParams.get("term");
      if (
        id &&
        term &&
        ["month", "year", "once_month", "once_year"].includes(term)
      ) {
        returned.current = { id, term: term as Choice };
        options.choose(term as Choice);
      }
      url.searchParams.delete("plan");
      url.searchParams.delete("term");
      url.hash = "";
      history.replaceState(history.state, "", url);
    }
    if (returned.current) void load(returned.current);
    const resume = (event: PageTransitionEvent) => {
      if (event.persisted) {
        posting.current = false;
        setSubmitting(false);
        dismiss();
      }
    };
    window.addEventListener("pageshow", resume);
    return () => {
      reading.current?.abort();
      window.removeEventListener("pageshow", resume);
    };
  }, [options.enabled]);
  function start(plan: Plan, term: Choice) {
    if (options.enabled && !intent && !reading.current)
      void load({ id: plan.id, term, selected: plan });
  }
  const account = snapshot?.account;
  const plan = snapshot?.plans.find((p) => p.id === intent?.id);
  const busyPlan =
    intent?.selected &&
    (checking ||
      (submitting &&
        (account?.plan === "free" || account?.plan === intent.id))) &&
    !error
      ? intent.id
      : undefined;
  function panel() {
    if (!intent || busyPlan) return null;
    if (!checking && snapshot && !account) {
      const back = new URL(location.pathname, location.origin);
      back.searchParams.set("plan", intent.id);
      back.searchParams.set("term", intent.term);
      back.hash = "confirm-plan";
      return (
        <LoginDialog
          {...options}
          providers={snapshot.providers}
          error={error}
          onDismiss={dismiss}
          callbackURL={back.href}
          onSignedIn={() => load(intent, true)}
        />
      );
    }
    const title = en ? "Confirm plan" : "确认套餐";
    const upgrade =
      account && plan && upgradeTerms(account, plan, intent.term, en);
    const once = intent.term.startsWith("once");
    return (
      <AccountDialog
        title={title}
        english={en}
        locked={submitting}
        onDismiss={dismiss}
      >
        {error ? (
          <>
            <p role="alert" className="account-message">
              {error}
            </p>
            <Button onClick={dismiss}>
              {en ? "Back to plans" : "返回套餐"}
            </Button>
          </>
        ) : checking || !account || !plan || submitting ? (
          <p role="status" className="auth-progress">
            <span className="button-spinner" />
            {submitting
              ? en
                ? "Opening checkout…"
                : "正在打开支付页面…"
              : en
                ? "Loading account…"
                : "正在加载账号…"}
          </p>
        ) : (
          <div className="purchase-review">
            <h2 className="account-plan-title">
              <PlanMark level={plan.level} />
              {plan.name} ·{" "}
              {intent.term.endsWith("year")
                ? en
                  ? "Yearly"
                  : "年付"
                : en
                  ? "Monthly"
                  : "月付"}
            </h2>
            <p className="muted">{account.user.email}</p>
            {upgrade ? (
              upgrade.blocked ? (
                <p>{upgrade.message}</p>
              ) : (
                <>
                  <dl className="upgrade-prices">
                    {upgrade.rows.map(({ label, value }) => (
                      <div key={label}>
                        <dt>{label}</dt>
                        <dd>{value}</dd>
                      </div>
                    ))}
                  </dl>
                  <p>{upgrade.renewal}</p>
                  <p>{upgrade.detail}</p>
                </>
              )
            ) : (
              <PlanDetails plan={plan} cycle={intent.term} english={en} />
            )}
            {legal && (
              <p className="account-legal">
                <a href={legal.terms} target="_blank" rel="noreferrer">
                  {en ? "Terms of service" : "服务条款"}
                </a>{" "}
                ·{" "}
                <a href={legal.privacy} target="_blank" rel="noreferrer">
                  {en ? "Privacy policy" : "隐私政策"}
                </a>
              </p>
            )}
            <Button
              variant="primary"
              onClick={() => pay(account, plan, intent.term)}
            >
              {upgrade
                ? en
                  ? "Confirm upgrade"
                  : "确认升级"
                : once
                  ? en
                    ? "Confirm purchase"
                    : "确认购买"
                  : en
                    ? "Confirm subscription"
                    : "确认订阅"}
            </Button>
          </div>
        )}
      </AccountDialog>
    );
  }
  return { start, dialog: panel(), snapshot, busyPlan };
}
