"use client";
import { useState } from "react";
import {
  usePricingPurchase,
  pricingRestriction,
  CyclePicker,
  PlanDetails,
  PlanMark,
  MembershipDate,
  choiceFor,
  type Choice,
} from "@goswarm/account-ui";
import { legalLinks } from "../lib/legal";
import { LocalizedLink } from "./locale";
import { localizeHref, translate, type Locale } from "../lib/i18n";
import type { PricingData } from "../lib/pricing";
import { ArrowUpRight } from "lucide-react";

export function PricingCards({
  lang: locale,
  data: initial,
  link: Link = LocalizedLink,
}: {
  lang: Locale;
  data: PricingData | null;
  link?: typeof LocalizedLink;
}) {
  const t = translate(locale);
  const [requested, choose] = useState<Choice>("month");
  const preview = Link !== LocalizedLink;
  const purchase = usePricingPurchase({
    enabled: !preview && initial?.deployment === "saas",
    choose,
    english: locale === "en",
    legal: import.meta.env ? legalLinks(locale) : undefined,
    googleLogin: import.meta.env?.VITE_GOOGLE_LOGIN === "true",
    githubLogin: import.meta.env?.VITE_GITHUB_LOGIN === "true",
  });
  const data =
    initial?.deployment === "saas" && purchase.snapshot
      ? {
          ...initial,
          plans: purchase.snapshot.plans,
          account: purchase.snapshot.account,
        }
      : initial;
  const paid =
    data?.deployment === "saas" ? data.plans.filter((p) => p.offers) : [];
  const cycle = choiceFor(paid, requested);
  const english = locale === "en";
  return (
    <>
      {purchase.dialog}
      <CyclePicker
        plans={paid}
        cycle={cycle}
        choose={choose}
        english={english}
      />
      <div className="pricing-cards">
        {!data && (
          <div className="pricing-loading">
            <h2>{t("暂时无法加载官方套餐")}</h2>
            <p>{t("请稍后重试，或前往账号页查看。")}</p>
            <a className="button" href={localizeHref("/pricing", locale)}>
              {t("重新加载")}
            </a>
          </div>
        )}
        {data?.deployment === "self-hosted" && (
          <div className="pricing-selfhost-info">
            <span className="site-eyebrow">SELF-HOSTED INSTANCE</span>
            <h2>{t("你正在访问自建服务。")}</h2>
            <p>
              {t(
                "这套自建部署不启用商业账号或套餐限制，可以直接连接自己的设备。",
              )}
            </p>
            <Link className="button primary" href="/web">
              {t("打开控制台")}
              <ArrowUpRight size={15} />
            </Link>
            <a
              className="site-text-link"
              href={`https://goswarm.ai${localizeHref("/pricing", locale)}`}
            >
              {t("了解官方服务 ↗")}
            </a>
          </div>
        )}
        {data?.deployment === "saas" &&
          data.plans.map((plan) => {
            if (plan.offers && !plan.offers[cycle]) return null;
            const term = cycle;
            const upgrade =
              data.account &&
              data.account.plan !== "free" &&
              plan.level > data.account.planLevel;
            const restriction = pricingRestriction(
              data.account,
              plan,
              term,
              english,
            );
            const busy = purchase.busyPlan === plan.id;
            return (
              <article
                key={plan.id}
                className={
                  "pricing-card " + (plan.id === "pro" ? "featured" : "")
                }
              >
                <div className="plan-heading">
                  <PlanMark level={plan.level} size={26} />
                  <h2>{plan.name}</h2>
                  {plan.id !== "free" && data.account?.plan === plan.id && (
                    <span className="site-tag">
                      {locale === "en" ? "Current plan" : "当前方案"}
                    </span>
                  )}
                </div>
                <p className="plan-description">
                  {data.account?.plan === plan.id && plan.id !== "free" ? (
                    <MembershipDate account={data.account} english={english} />
                  ) : plan.id === "free" ? (
                    t("偶尔远程，先从直连开始。")
                  ) : plan.id === "pro" ? (
                    t("适合日常远程工作。")
                  ) : null}
                </p>
                <PlanDetails plan={plan} cycle={term} english={english} />
                {plan.id === "free" ? (
                  <Link className="button" href="/download">
                    {locale === "en" ? "Download for free" : "免费下载"}
                    <ArrowUpRight size={15} />
                  </Link>
                ) : restriction ? (
                  <p className="pricing-status">{restriction}</p>
                ) : plan.purchasable ? (
                  <button
                    type="button"
                    className="button primary"
                    data-plan={plan.id}
                    data-term={term}
                    aria-haspopup={
                      !data.account || upgrade ? "dialog" : undefined
                    }
                    aria-busy={busy || undefined}
                    disabled={!!purchase.busyPlan}
                    aria-disabled={preview || undefined}
                    onClick={() => purchase.start(plan, term)}
                  >
                    {busy ? (
                      <span className="button-spinner" aria-hidden="true" />
                    ) : (
                      upgrade && <PlanMark level={plan.level} size={16} />
                    )}
                    {upgrade
                      ? (english ? "Upgrade to " : "升级到 ") + plan.name
                      : term.startsWith("once")
                        ? english
                          ? "Buy"
                          : "购买"
                        : english
                          ? "Subscribe"
                          : "订阅"}
                  </button>
                ) : (
                  <p className="pricing-status">{t("暂未开放购买")}</p>
                )}
                {plan.id === "free" && (
                  <small>{t("手机／浏览器不占被控电脑名额。")}</small>
                )}
              </article>
            );
          })}
      </div>
      <div className="selfhost-row">
        <span>
          {t("自己部署，自己决定。")} {t("无需账号与订阅")}
        </span>
        <Link className="site-text-link" href="/docs/self-hosting">
          {t("开始部署")} →
        </Link>
      </div>
      {data?.deployment === "saas" && data.plans.length === 0 && (
        <p className="pricing-status">
          {t("此服务尚未公布可用套餐，请以账号页的开放状态为准。")}
        </p>
      )}
      <p className="pricing-status">
        {t(
          "Goswarm 服务方案与 Agent 模型费用独立，模型订阅或 API 用量由你使用的模型服务计费。",
        )}
      </p>
    </>
  );
}
