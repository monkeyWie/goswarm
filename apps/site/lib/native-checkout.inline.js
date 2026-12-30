// Executed once in an isolated document. Never retry a POST after a lost response.
(async () => {
  const zh = document.documentElement.lang === "zh-CN";
  const expired = zh
    ? "此链接已失效，请回到 Goswarm 重新发起购买。"
    : "This link has expired. Start again in Goswarm.";
  const failed = zh
    ? "未能打开支付页面，请先回到 Goswarm 查看账单。"
    : "Checkout could not open. Check your billing history in Goswarm before trying again.";
  const showError = (text) => {
    document.querySelector(".loading-mark").hidden = true;
    document.querySelector("p").textContent = text;
    document.querySelector("[role=alert]").hidden = false;
  };
  const params = new URLSearchParams(location.hash.slice(1));
  const ticket = params.get("ticket");
  const checkout = params.get("checkout");
  const timeout = Number(document.currentScript.dataset.timeout);
  try {
    history.replaceState(null, "", location.pathname);
    if (
      !ticket ||
      !/^[a-f0-9]{64}$/.test(ticket) ||
      !checkout ||
      checkout.length > 2048 ||
      params.size !== 2
    )
      return showError(expired);
    const controller = new AbortController();
    addEventListener("pagehide", () => controller.abort(), { once: true });
    addEventListener("pageshow", (event) => {
      if (event.persisted) showError(expired);
    });
    const response = await fetch("/api/billing/native-checkout", {
      method: "POST",
      credentials: "same-origin",
      redirect: "error",
      cache: "no-store",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ticket, checkout }),
      signal: AbortSignal.any([
        controller.signal,
        AbortSignal.timeout(timeout),
      ]),
    });
    const result = await response.json();
    if (!response.ok) {
      if (response.status === 401) return showError(expired);
      if (
        [
          "PLAN_UNAVAILABLE",
          "BILLING_CHANGED",
          "ALREADY_SUBSCRIBED",
          "CHANGE_SCHEDULED",
        ].includes(result.code)
      )
        return showError(
          zh
            ? "套餐或价格已变更，请回到 Goswarm 重新确认。"
            : "Your plan or price changed. Review it again in Goswarm.",
        );
      if (result.code === "CHANGE_WINDOW")
        return showError(
          zh
            ? "距续费不足一小时，请在续费后升级。"
            : "Renewal is less than an hour away. Upgrade after renewal.",
        );
      if (result.code === "CHANGE_UNAVAILABLE")
        return showError(
          zh
            ? "当前订阅暂不支持这种升级方式。"
            : "This upgrade is unavailable for your current subscription.",
        );
      if (result.code === "BILLING_NOT_CONFIGURED")
        return showError(
          zh
            ? "支付暂不可用，请稍后再试。"
            : "Payments are temporarily unavailable.",
        );
      return showError(failed);
    }
    const url = new URL(result.url);
    if (url.protocol !== "https:" || url.username || url.password)
      return showError(failed);
    if (!controller.signal.aborted) location.replace(url.href);
  } catch {
    showError(failed);
  }
})();
