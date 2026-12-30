"use client";
import {
  CyclePicker,
  PlanDetails,
  PlanMark,
  MembershipDate,
  choiceFor,
  type Choice,
  type SubscriptionPlan as Plan,
} from "./subscriptions";
import { api, openBillingSession, readAccount } from "./account-api";
import { BrandMark } from "./brand-mark";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Button } from "./ui";
import { confirmAction } from "./confirmation.js";
import { checkout, upgradeTerms } from "./checkout";
import { LoginDialog } from "./login-dialog";
import { friendlyAccountError } from "./errors";
interface Limits {
  maxHostDevices: number | null;
  maxAgentsPerDevice: number | null;
  allowRelay: boolean;
}
interface Account {
  user: { id: string; name: string; email: string };
  plan: string;
  planName: string;
  planLevel: number;
  scheduledPlan?: string;
  scheduledPlanLevel?: number;
  renewalAt?: number;
  limits: Limits;
  admin: boolean;
  periodEnd?: number;
  purchase?: "once" | "subscription";
  renewing?: boolean;
  billing: {
    renewalCents?: number;
    history: {
      id: string;
      level: number;
      subscriptionId: string | null;
      periodNumber: number;
      due: number | null;
      name: string;
      purchase: string;
      cycle: string;
      created: number;
      paidAt?: number;
      status: string;
      periodEnd: number;
      paid: number | null;
      refunded: number;
      refundStatus?: string;
    }[];
    checkoutVersion: string | null;
    portals: { id: string; provider: string }[];
  };
  canSetPassword?: boolean;
  controllers?: { id: string; name: string }[];
  devices: {
    id: string;
    name: string;
    connectionId: string;
    restricted: boolean;
    disabled: boolean;
  }[];
}
function byDeviceId(a: { id: string }, b: { id: string }) {
  return a.id.localeCompare(b.id);
}
export function AccountPage({
  legal,
  googleLogin = false,
  githubLogin = false,
}: {
  legal?: { terms: string; privacy: string };
  googleLogin?: boolean;
  githubLogin?: boolean;
} = {}) {
  const [account, setAccount] = useState<Account>();
  const [requested, choose] = useState<Choice>("month");
  const [target, setTarget] = useState("");
  useEffect(() => {
    const params = new URLSearchParams(location.search);
    const key = params.get("plan") || "pro";
    setTarget(key);
    const year = params.get("cycle") === "year";
    choose(
      params.get("purchase") === "once"
        ? year
          ? "once_year"
          : "once_month"
        : year
          ? "year"
          : "month",
    );
  }, []);
  const [plans, setPlans] = useState<Plan[]>([]);
  const [providers, setProviders] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [loginOpen, setLoginOpen] = useState(true);
  const [busy, setBusy] = useState(false);
  const [code, setCode] = useState("");
  const [receipt, setReceipt] = useState<React.ReactNode>("");
  const [redeeming, setRedeeming] = useState(false);
  const [newPassword, setNewPassword] = useState("");
  const session = useRef<Promise<string | undefined> | null>(null);
  const [billingKey, setBillingKey] = useState<string>();
  const [limited, setLimited] = useState(false);
  const reading = useRef<AbortController | null>(null);
  async function refresh(background = false) {
    if (background && reading.current) return;
    reading.current?.abort();
    const request = new AbortController();
    reading.current = request;
    try {
      if (!session.current) {
        const url = new URL(location.href);
        setLimited(
          url.searchParams.has("billing") || url.hash.includes("&ticket="),
        );
        session.current = openBillingSession(url, (next) =>
          history.replaceState(history.state, "", next),
        );
      }
      const key = await session.current;
      if (request.signal.aborted) return;
      setBillingKey(key);
      const data = await readAccount<{
        account: Account | null;
        providers: string[];
        plans: Plan[];
        deployment: string;
      }>(request.signal, loading, key);
      if (request.signal.aborted) return;
      data.account?.devices.sort(byDeviceId);
      data.account?.controllers?.sort(byDeviceId);
      setAccount(data.account || undefined);
      setPlans(data.plans);
      setProviders(data.providers);
      if (background) return;
      if (data.deployment === "self-hosted")
        setError(
          "这是自行部署的开源服务，无需账号，连接与中继没有商业套餐限制。",
        );
    } catch (cause) {
      if (!background && !request.signal.aborted)
        setError(friendlyAccountError(cause));
    } finally {
      if (reading.current === request) {
        reading.current = null;
        if (!request.signal.aborted) setLoading(false);
      }
    }
  }
  useEffect(() => {
    void refresh();
    const resume = () => {
      setBusy(false);
    };
    window.addEventListener("pageshow", resume);
    return () => {
      window.removeEventListener("pageshow", resume);
      reading.current?.abort();
    };
  }, []);
  const awaiting = account?.billing?.history?.some(
    (r) => r.status === "pending" || r.status === "awaiting_receipt",
  );
  const pollBilling = useEffectEvent(() => {
    if (document.visibilityState === "visible") void refresh(true);
  });
  useEffect(() => {
    if (!awaiting) return;
    let count = 0,
      timer: number;
    function next() {
      timer = window.setTimeout(
        () => {
          pollBilling();
          if (++count < 7) next();
        },
        Math.min(15000, 1000 * 2 ** count),
      );
    }
    next();
    return () => clearTimeout(timer);
  }, [awaiting, account?.user.id]);
  const lastVisibleSync = useRef(0);
  const syncVisibleAccount = useEffectEvent(() => {
    const now = Date.now();
    if (
      !loading &&
      !busy &&
      !redeeming &&
      document.visibilityState === "visible" &&
      now - lastVisibleSync.current >= 1000
    ) {
      lastVisibleSync.current = now;
      void refresh(true);
    }
  });
  const accountId = account?.user.id;
  useEffect(() => {
    setCode("");
    setReceipt("");
    if (accountId && location.hash === "#plans")
      document.getElementById("plans")?.scrollIntoView();
    if (accountId && location.hash === "#redeem")
      document.getElementById("redeem")?.scrollIntoView({ block: "center" });
  }, [accountId]);
  async function redeem() {
    if (!account || busy || redeeming || !code.trim()) return;
    if (
      !(await confirmAction(
        "确认兑换到当前账号？",
        "确认兑换",
        account.user.email + " · 同套餐的有效期会顺延。兑换后无法转让。",
      ))
    )
      return;
    setRedeeming(true);
    setReceipt("");
    try {
      const result = await api<{
        name: string;
        level: number;
        periodEnd: number;
        alreadyUsed: boolean;
      }>(
        "/api/billing/redeem",
        { code, accountId: account.user.id },
        undefined,
        billingKey,
      );
      setCode("");
      setReceipt(
        result.alreadyUsed ? (
          "此码已兑换到当前账号，未重复增加时长。"
        ) : (
          <span className="account-plan-title">
            <PlanMark level={result.level} size={16} />
            <span>
              {result.name} 兑换成功，有效期至{" "}
              {new Date(result.periodEnd * 1000).toLocaleString()}。
            </span>
          </span>
        ),
      );
      await refresh();
    } catch (cause) {
      setReceipt(friendlyAccountError(cause, "请刷新账号确认兑换结果。"));
    } finally {
      setRedeeming(false);
    }
  }
  useEffect(() => {
    lastVisibleSync.current = Date.now();
    document.addEventListener("visibilitychange", syncVisibleAccount);
    window.addEventListener("focus", syncVisibleAccount);
    return () => {
      document.removeEventListener("visibilitychange", syncVisibleAccount);
      window.removeEventListener("focus", syncVisibleAccount);
    };
  }, [accountId]);
  const billing = account?.billing;
  const paid = plans.filter((p) => p.offers);
  const multi = paid.length > 1;
  const subscribed = account && account.plan !== "free";
  const canExtend = (p: Plan) =>
    account?.plan === p.id && !!account.periodEnd && !account.renewing;
  const higher = (p: Plan) =>
    !!account && account.plan !== "free" && p.level > account.planLevel;
  const cycle = choiceFor(paid, requested);
  const visiblePlans =
    target && multi
      ? [...plans].sort(
          (a, b) => Number(b.id === target) - Number(a.id === target),
        )
      : plans;
  async function openBilling(action: "checkout" | "portal", choice: string) {
    if (!account || !billing || busy) return;
    const selected = plans.find((p) => p.id === choice);
    const term = cycle;
    if (
      action === "checkout" &&
      (!selected?.offers?.[term] || !selected.purchasable)
    )
      return;
    const upgrade =
      action === "checkout" && selected
        ? upgradeTerms(account, selected, term)
        : undefined;
    if (upgrade && selected) {
      if (upgrade.blocked) {
        setError(upgrade.message);
        return;
      }
      if (
        !(await confirmAction(
          "从 " + account.planName + " 升级到 " + selected.name + "？",
          "确认升级",
          [
            ...upgrade.rows.map((row) => row.label + "  " + row.value),
            upgrade.renewal,
            upgrade.detail,
          ].join("\n"),
        ))
      )
        return;
    }
    setBusy(true);
    setError("");
    try {
      const result =
        action === "checkout" && selected
          ? await checkout(
              account,
              selected,
              term,
              new URLSearchParams(location.search).get("source") || "account",
              upgrade,
              billingKey,
            )
          : await api<{ url: string }>(
              "/api/billing/portal",
              { accountId: account.user.id, channelId: choice },
              undefined,
              billingKey,
            );
      location.assign(result.url);
    } catch (cause) {
      setError(
        friendlyAccountError(cause, "暂时无法打开支付页面，请稍后重试。"),
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="account-page">
      <nav>
        <a className="brand" href="/">
          <BrandMark size={32} /> goswarm
        </a>
        <a href="/web">返回控制台 ↗</a>
      </nav>
      {loading ? (
        <p>正在加载账号…</p>
      ) : account ? (
        <>
          <h1>你好，{account.user.name}</h1>
          <p className="muted">{account.user.email}</p>
          {!limited && (
            <Button
              onClick={async () => {
                try {
                  await api("/api/auth/sign-out", {});
                  reading.current?.abort();
                  setAccount(undefined);
                } catch (e) {
                  setError(
                    friendlyAccountError(e, "退出登录失败，请稍后重试。"),
                  );
                }
              }}
            >
              退出登录
            </Button>
          )}
          {account.admin && (
            <a className="button ghost" href="/admin">
              权益管理
            </a>
          )}
          {!limited && account.canSetPassword && (
            <details className="account-section">
              <summary>设置登录密码</summary>
              <form
                className="email-sign-in"
                onSubmit={async (event) => {
                  event.preventDefault();
                  if (busy) return;
                  setBusy(true);
                  try {
                    await api("/api/account/password/set", {
                      password: newPassword,
                    });
                    setNewPassword("");
                    await refresh();
                    setError("登录密码已设置。");
                  } catch (cause) {
                    setError(
                      friendlyAccountError(cause, "密码设置失败，请稍后重试。"),
                    );
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                <label htmlFor="new-password">新密码</label>
                <input
                  id="new-password"
                  className="field"
                  type="password"
                  autoCapitalize="none"
                  autoComplete="new-password"
                  minLength={8}
                  maxLength={128}
                  required
                  disabled={busy}
                  value={newPassword}
                  onChange={(ev) => setNewPassword(ev.target.value)}
                />
                <Button
                  variant="primary"
                  type="submit"
                  disabled={busy || newPassword.length < 8}
                >
                  保存密码
                </Button>
              </form>
            </details>
          )}
          {(!limited || subscribed || account.scheduledPlan) && (
            <section className="account-section">
              {subscribed && (
                <>
                  <h2 className="account-plan-title">
                    <PlanMark level={account.planLevel} />
                    当前套餐 · {account.planName}
                  </h2>
                  <p className="muted">
                    <MembershipDate account={account} />
                  </p>
                </>
              )}
              {account.scheduledPlan && (
                <p className="account-plan-title">
                  {account.scheduledPlanLevel != null && (
                    <PlanMark level={account.scheduledPlanLevel} size={16} />
                  )}
                  已预约下期升级到 {account.scheduledPlan}
                </p>
              )}
              {!limited && (
                <>
                  <p className="muted">
                    可远程控制的电脑{" "}
                    {
                      account.devices.filter(
                        (d) => !d.disabled && !d.restricted,
                      ).length
                    }{" "}
                    / {account.limits.maxHostDevices ?? "不限"} 台 · 加密中继
                    {account.limits.allowRelay
                      ? "已启用"
                      : "未启用（优先直连）"}
                  </p>
                  <small className="muted">控制端登录不占被控端名额。</small>
                </>
              )}
            </section>
          )}
          <section className="account-section" id="redeem">
            <h2>使用兑换码</h2>
            {account.renewing ? (
              <p className="muted">
                请先在「管理订阅与账单」中关闭自动续订，再使用兑换码。当前付费期仍然有效。
              </p>
            ) : (
              <form
                className="redeem-form"
                onSubmit={(event) => {
                  event.preventDefault();
                  void redeem();
                }}
              >
                <input
                  aria-label="兑换码"
                  className="field"
                  placeholder="输入兑换码"
                  value={code}
                  maxLength={64}
                  autoComplete="off"
                  spellCheck={false}
                  autoCapitalize="characters"
                  required
                  disabled={redeeming}
                  onChange={(e) => {
                    setCode(e.target.value);
                    setReceipt("");
                  }}
                />
                <Button
                  type="submit"
                  variant="primary"
                  disabled={!code.trim() || busy || redeeming}
                >
                  {redeeming ? "兑换中…" : "立即兑换"}
                </Button>
              </form>
            )}
            {receipt && <p role="status">{receipt}</p>}
          </section>
          {!limited && (
            <section className="account-section">
              <h2>设备同步</h2>
              <table>
                <thead>
                  <tr>
                    <th>设备</th>
                    <th>编号或状态</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {account.devices.map((d) => (
                    <tr key={d.id}>
                      <td>{d.name}</td>
                      <td>
                        {d.disabled ? (
                          "已关闭"
                        ) : d.restricted ? (
                          "受限"
                        ) : (
                          <a href={"/web?device=" + d.connectionId}>
                            {d.connectionId} ↗
                          </a>
                        )}
                      </td>
                      <td>
                        <Button
                          size="small"
                          variant="ghost"
                          onClick={async () => {
                            if (
                              !(await confirmAction(
                                `确认移除设备「${d.name}」？`,
                                "确认移除",
                                "移除后，使用此账号关联建立的连接将断开。",
                              ))
                            )
                              return;
                            try {
                              await api("/api/account/devices/remove", {
                                device: d.id,
                              });
                              await refresh();
                            } catch (e) {
                              setError(
                                friendlyAccountError(
                                  e,
                                  "移除设备失败，请稍后重试。",
                                ),
                              );
                            }
                          }}
                        >
                          移除
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {account.controllers?.length ? (
                <>
                  <h3>已登录的控制端</h3>
                  {account.controllers.map((c) => (
                    <div key={c.id}>
                      {c.name}{" "}
                      <Button
                        size="small"
                        variant="ghost"
                        onClick={async () => {
                          if (
                            !(await confirmAction(
                              `确认移除控制端「${c.name}」？`,
                              "确认移除",
                              "将撤销此控制端的账号访问权限。",
                            ))
                          )
                            return;
                          try {
                            await api("/api/account/devices/remove", {
                              device: c.id,
                            });
                            await refresh();
                          } catch (e) {
                            setError(
                              friendlyAccountError(
                                e,
                                "移除控制端失败，请稍后重试。",
                              ),
                            );
                          }
                        }}
                      >
                        移除
                      </Button>
                    </div>
                  ))}
                </>
              ) : null}
            </section>
          )}
        </>
      ) : limited ? (
        <section className="sign-in-panel" role="alert">
          <p>{error}</p>
          <a href="/account">登录网站账号</a>
        </section>
      ) : (
        <>
          {providers.length > 0 && (
            <Button variant="primary" onClick={() => setLoginOpen(true)}>
              登录 / 注册
            </Button>
          )}
          {loginOpen && providers.length > 0 ? (
            <LoginDialog
              providers={providers}
              googleLogin={googleLogin}
              githubLogin={githubLogin}
              legal={legal}
              onDismiss={() => setLoginOpen(false)}
              onSignedIn={async () => {
                setError("");
                await refresh();
              }}
              error={error}
            />
          ) : (
            error && (
              <p className="account-message" role="alert">
                {error}
              </p>
            )
          )}
        </>
      )}
      {plans.length > 0 && (
        <section className="account-section">
          <h2 id="plans">套餐</h2>
          {limited && account && <p className="muted">{account.user.email}</p>}
          {legal && paid.some((p) => p.purchasable) && (
            <p className="muted account-legal">
              一次性购买到期不续费。订阅会按结账页所示周期自动续费，可通过「管理订阅与账单」在线取消。购买前请阅读{" "}
              <a href={legal.terms + "#section-7"}>取消与退款政策</a>、
              <a href={legal.terms}>服务条款</a> 和{" "}
              <a href={legal.privacy}>隐私政策</a>。
            </p>
          )}
          <CyclePicker plans={paid} cycle={cycle} choose={choose} />
          <div className="plan-grid">
            {visiblePlans
              .filter((p) => !p.offers || p.offers[cycle])
              .map((p) => (
                <article className="plan" key={p.id}>
                  <h3 className="account-plan-title">
                    <PlanMark level={p.level} />
                    {p.name}
                    {subscribed && account?.plan === p.id && (
                      <small>当前套餐</small>
                    )}
                  </h3>

                  <PlanDetails plan={p} cycle={cycle} />
                  {account &&
                    p.id !== "free" &&
                    p.level < account.planLevel && (
                      <p className="muted">当前套餐到期后可购买</p>
                    )}
                  {higher(p) &&
                    account?.renewing &&
                    cycle.startsWith("once") && (
                      <p className="muted">选择自动续订以升级当前订阅。</p>
                    )}
                  {p.id !== "free" &&
                    !account?.scheduledPlan &&
                    (!subscribed ||
                      (higher(p) &&
                        !(account?.renewing && cycle.startsWith("once"))) ||
                      (canExtend(p) && cycle.startsWith("once"))) &&
                    (p.purchasable ? (
                      account && (
                        <Button
                          variant="primary"
                          disabled={busy}
                          onClick={() => openBilling("checkout", p.id)}
                        >
                          <PlanMark level={p.level} size={16} />
                          {higher(p)
                            ? "升级到"
                            : canExtend(p)
                              ? "续购"
                              : cycle.startsWith("once")
                                ? "购买"
                                : "订阅"}{" "}
                          {p.name} · {cycle.endsWith("year") ? "年付" : "月付"}
                        </Button>
                      )
                    ) : (
                      <p className="muted">暂未开放购买</p>
                    ))}
                </article>
              ))}
          </div>
          {!!billing?.history?.length && (
            <section className="billing-history">
              <h3>近期账单</h3>
              {billing.history.map((r) => (
                <div key={r.id}>
                  <strong>
                    <PlanMark level={r.level} size={16} />
                    {r.name} · {r.cycle === "year" ? "年付" : "月付"} ·{" "}
                    {r.purchase === "once" ? "一次性" : "自动续订"}
                  </strong>
                  <span>
                    {new Date((r.paidAt ?? r.created) * 1000).toLocaleString()}
                  </span>
                  <span>
                    {r.subscriptionId && "第 " + r.periodNumber + " 期 · "}
                    {r.due != null &&
                      "应付 $" + (r.due / 100).toFixed(2) + " · "}
                    {r.paid != null
                      ? "实付 $" + (r.paid / 100).toFixed(2)
                      : ((
                          {
                            pending: "等待付款确认",
                            scheduled: "已预约升级",
                            failed: "支付失败",
                            expired: "订单已过期",
                            canceled: "订单已取消",
                            awaiting_receipt: "等待同步账单",
                          } as Record<string, string>
                        )[r.status] ?? "等待同步账单")}
                    {r.refunded
                      ? " · 已退 $" + (r.refunded / 100).toFixed(2)
                      : r.refundStatus
                        ? r.refundStatus === "failed"
                          ? " · 退款失败"
                          : " · 退款处理中"
                        : ""}
                  </span>
                  <small>订单号 {r.id}</small>
                  {r.subscriptionId && <small>订阅号 {r.subscriptionId}</small>}
                </div>
              ))}
            </section>
          )}
          {billing?.portals.map((p, index) => (
            <Button
              key={p.id}
              variant="ghost"
              disabled={busy}
              onClick={() => openBilling("portal", p.id)}
            >
              管理订阅与账单
              {billing.portals.length > 1 &&
                " · " + p.provider + " " + (index + 1)}{" "}
            </Button>
          ))}
        </section>
      )}
      {error && account && (
        <p className="account-message" role="status">
          {error}
        </p>
      )}
    </main>
  );
}
export function AdminPage() {
  const [data, setData] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    void api<{ plans: unknown }>("/api/admin/plans")
      .then((r) => setData(JSON.stringify(r.plans, null, 2)))
      .catch((e) =>
        setError(friendlyAccountError(e, "无法加载套餐配置，请稍后重试。")),
      );
  }, []);
  return (
    <main className="account-page">
      <nav>
        <a className="brand" href="/">
          <BrandMark size={32} /> goswarm
        </a>
        <a href="/account">返回账号</a>
      </nav>
      <h1>权益管理</h1>
      <section className="account-section">
        <h2>当前套餐</h2>
        <pre>{data}</pre>
      </section>
      {error && <p className="account-message">{error}</p>}
    </main>
  );
}
