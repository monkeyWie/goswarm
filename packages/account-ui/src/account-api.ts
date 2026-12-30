import {
  AccountRequestError,
  accountResponseError,
  friendlyAccountError,
} from "./errors";
import { serviceRequestTimeout } from "./request-timeout";

function requestSignal(signal?: AbortSignal) {
  const timeout = AbortSignal.timeout(serviceRequestTimeout);
  return signal ? AbortSignal.any([signal, timeout]) : timeout;
}

export async function api<T>(
  path: string,
  body?: unknown,
  signal?: AbortSignal,
  billing?: string,
): Promise<T> {
  let r: Response;
  try {
    r = await fetch(path, {
      credentials: "include",
      signal: requestSignal(signal),
      ...(body === undefined
        ? { cache: "no-store" }
        : {
            method: "POST",
            headers: {
              "Content-Type": "application/json",
              ...(billing ? { "X-Goswarm-Billing": billing } : {}),
            },
            body: JSON.stringify(body),
          }),
    });
  } catch (cause) {
    throw new AccountRequestError(friendlyAccountError(cause));
  }
  return parseResponse<T>(r);
}

async function parseResponse<T>(r: Response): Promise<T> {
  const data = (await r.json().catch(() => null)) as {
    code?: string;
    message?: string;
  } | null;
  if (!r.ok) throw accountResponseError(r.status, data);
  if (data === null) {
    throw new AccountRequestError("服务器响应异常，请稍后重试。");
  }
  return data as T;
}

// Read a native ticket once, outside the retried account GET. A page refresh
// during exchange must never fall through to a different website account.
export async function openBillingSession(
  url: URL,
  replace: (url: URL) => void,
) {
  const [anchor, ...fields] = url.hash.slice(1).split("&");
  const params = new URLSearchParams(fields.join("&"));
  const failure = () =>
    new AccountRequestError("请从 Goswarm 重新打开订阅与账单。");
  if (params.has("ticket")) {
    url.hash = anchor === "redeem" ? "redeem" : "plans";
    url.searchParams.set("billing", "pending");
    replace(url);
    const ticket = params.get("ticket")!;
    if (!/^[a-f0-9]{64}$/.test(ticket) || params.getAll("ticket").length !== 1)
      throw failure();
    const { billing } = await api<{ billing: string }>(
      "/api/billing/exchange",
      { ticket },
    );
    if (!/^[a-f0-9]{32}$/.test(billing)) throw failure();
    url.searchParams.set("billing", billing);
    replace(url);
  }
  const selector = url.searchParams.get("billing");
  if (selector === null) return;
  if (!/^[a-f0-9]{32}$/.test(selector)) throw failure();
  return selector;
}

function waitForRetry(signal: AbortSignal, delay: number) {
  return new Promise<void>((resolve, reject) => {
    signal.throwIfAborted();
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", cancel);
      resolve();
    }, delay);
    function cancel() {
      clearTimeout(timer);
      reject(signal.reason);
    }
    signal.addEventListener("abort", cancel, { once: true });
  });
}

// Only the initial account GET retries. Authentication and billing actions
// remain outside the loop even when the page was opened via a login link.
export async function readAccount<T>(
  signal: AbortSignal,
  initial: boolean,
  billing?: string,
): Promise<T> {
  let delay = 1000;
  for (;;) {
    signal.throwIfAborted();
    const attempt = requestSignal(signal);
    let response: Response | undefined;
    try {
      response = await fetch("/api/account", {
        headers: billing ? { "X-Goswarm-Billing": billing } : undefined,
        credentials: "include",
        cache: "no-store",
        signal: attempt,
      });
      return await parseResponse<T>(response);
    } catch (error) {
      signal.throwIfAborted();
      const transient =
        attempt.aborted ||
        !response ||
        response.status === 408 ||
        response.status >= 500;
      if (!initial || !transient) throw error;
    }
    await waitForRetry(signal, delay);
    delay = Math.min(30000, delay * 2);
  }
}
