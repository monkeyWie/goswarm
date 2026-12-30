export class AccountRequestError extends Error {
  readonly userFacing = true;
  constructor(message: string) {
    super(message);
    this.name = "AccountRequestError";
  }
}

const codeMessages: Record<string, string> = {
  REDEMPTION_ACCOUNT_CHANGED: "登录账号已变更，请刷新后确认兑换账号。",
  REDEMPTION_LIMIT: "此账号已达到该批次的兑换上限，本次未使用兑换码。",
  INVALID_REDEMPTION: "兑换码无效、已使用或已停用，请核对后再试。",
  INCOMPATIBLE_PASS: "此兑换码的权益与当前套餐不能叠加，兑换码仍可使用。",
  RENEWING: "请先在账单中关闭自动续订，再使用兑换码。",
  PENDING_CHECKOUT:
    "已有待付款订单。请选择原套餐继续付款，或等待订单过期（最多 30 分钟）。",
  ALREADY_SUBSCRIBED: "已有生效的套餐，可在账单中查看。",
  PLAN_UNAVAILABLE: "此套餐或购买方式暂未开放。",
  CHANGE_WINDOW: "距离下次扣款不足一小时，请在续费后再升级。",
  CHANGE_UNAVAILABLE:
    "当前订阅无法通过所选方式升级，请检查订阅状态或联系支持。",
  CHANGE_SCHEDULED: "已预约升级，请在下个账期查看。",
  BILLING_EXPIRED: "请从 Goswarm 重新打开订阅与账单。",
  BILLING_CHANGED: "套餐、价格或支付方式已变更，请刷新后重新确认。",
  BILLING_NOT_CONFIGURED: "支付暂不可用，请稍后再试。",
  PORTAL_FAILED: "暂时无法打开账单，请稍后再试。",
  CHECKOUT_FAILED: "暂时无法打开支付页面，请稍后再试。",
  INVALID_EMAIL: "请输入有效的邮箱地址。",
  INVALID_CODE: "验证码不正确或已失效，请检查后重试或重新获取。",
  INVALID_CREDENTIALS: "邮箱或密码不正确，请检查后重试。",
  RATE_LIMITED: "操作过于频繁，请稍后再试。",
  EMAIL_UNAVAILABLE: "当前服务器未开启邮箱登录。",
  EMAIL_SEND_FAILED: "验证码发送失败，请稍后重试。",
  PROVIDER_DISABLED: "当前服务器未开启这种登录方式。",
  ALREADY_OWNED: "这台设备已绑定其他账号。",
  DEVICE_NOT_FOUND: "找不到这台设备，请检查后重试。",
  INVALID_DEVICE: "设备登录状态已失效，请重试。",
  DEVICE_REQUIRED: "设备登录状态已失效，请重试。",
  LOGIN_REQUIRED: "请先登录账号。",
  ACCOUNT_REQUIRED: "请先登录账号。",
  HOST_LIMIT: "该账号可绑定的电脑数量已达上限。",
  NOT_FOUND: "当前服务器不支持此操作。",
};

function looksTechnical(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed) return true;
  if (
    trimmed.startsWith("{") ||
    trimmed.startsWith("[") ||
    trimmed.startsWith("<")
  )
    return true;
  const lower = trimmed.toLowerCase();
  return [
    "typeerror:",
    "syntaxerror:",
    "referenceerror:",
    "aborterror",
    "timeouterror",
    "failed to fetch",
    "load failed",
    "networkerror",
    "unexpected token",
    "unexpected end of json",
    "http://",
    "https://",
    "<!doctype",
    "<html",
    "http 4",
    "http 5",
    "status code",
    "bad gateway",
    "gateway timeout",
    "service unavailable",
    "internal server error",
    "econnrefused",
    "etimedout",
    "enotfound",
  ].some((token) => lower.includes(token));
}

export function accountResponseError(
  status: number,
  data: { code?: string; message?: string } | null,
): AccountRequestError {
  const code = typeof data?.code === "string" ? data.code.toUpperCase() : "";
  if (code && codeMessages[code]) {
    return new AccountRequestError(codeMessages[code]);
  }
  const message = typeof data?.message === "string" ? data.message.trim() : "";
  if (status === 429) {
    return new AccountRequestError("操作过于频繁，请稍后再试。");
  }
  if (status >= 500) {
    return new AccountRequestError("服务器暂时不可用，请稍后重试。");
  }
  if (status === 404) {
    return new AccountRequestError("当前服务器不支持此操作。");
  }
  if (message && !looksTechnical(message)) {
    return new AccountRequestError(message);
  }
  if (status === 401 || status === 403) {
    return new AccountRequestError("身份验证失败，请重新登录后重试。");
  }
  return new AccountRequestError("请求无效，请检查后重试。");
}

export function friendlyAccountError(
  cause: unknown,
  fallback = "请求失败，请稍后重试。",
): string {
  if (cause instanceof AccountRequestError) {
    return cause.message;
  }
  const name = cause instanceof Error ? cause.name : "";
  const raw =
    cause instanceof Error
      ? cause.message
      : typeof cause === "string"
        ? cause
        : "";
  const lower = `${name} ${raw}`.toLowerCase();
  if (
    name === "TimeoutError" ||
    lower.includes("timed out") ||
    lower.includes("timeout")
  ) {
    return "连接服务器超时，请检查网络或代理设置后重试。";
  }
  if (name === "AbortError" || lower.includes("aborted")) {
    return "请求已取消，请重试。";
  }
  if (
    lower.includes("failed to fetch") ||
    lower.includes("load failed") ||
    lower.includes("networkerror") ||
    lower.includes("network request failed") ||
    lower.includes("err_network")
  ) {
    return "无法连接服务器，请检查网络后重试。";
  }
  const cleaned = raw.replace(/^Error:\s*/i, "").trim();
  if (cleaned && !looksTechnical(cleaned)) {
    return cleaned;
  }
  return fallback;
}
