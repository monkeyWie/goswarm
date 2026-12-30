import assert from "node:assert/strict";
import test from "node:test";
import { setImmediate } from "node:timers/promises";
import { api, openBillingSession, readAccount } from "../src/account-api";

test("initial GET backs off, caps the interval, and recovers", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const waits = [1000, 2000, 4000, 8000, 16000, 30000, 30000];
  let calls = 0;
  t.mock.method(globalThis, "fetch", async (path, options) => {
    assert.equal(path, "/api/account");
    assert.equal(options.method, undefined);
    calls++;
    if (calls === 1) throw new TypeError("Failed to fetch");
    if (calls <= waits.length) return Response.json({}, { status: 503 });
    return Response.json({ deployment: "saas" });
  });
  const result = readAccount(new AbortController().signal, true);
  for (const [i, delay] of waits.entries()) {
    await setImmediate();
    t.mock.timers.tick(delay - 1);
    await setImmediate();
    assert.equal(calls, i + 1);
    t.mock.timers.tick(1);
  }
  assert.deepEqual(await result, { deployment: "saas" });
  assert.equal(calls, 8);
});

test("leaving the page cancels the pending retry", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const get = t.mock.method(globalThis, "fetch", async () =>
    Response.json({}, { status: 408 }),
  );
  const controller = new AbortController();
  const result = readAccount(controller.signal, true);
  await setImmediate();
  controller.abort();
  await assert.rejects(result, { name: "AbortError" });
  t.mock.timers.tick(60000);
  assert.equal(get.mock.callCount(), 1);
});

test("permanent errors, background reads and mutations are never replayed", async (t) => {
  const statuses = [403, 503];
  const calls = t.mock.method(globalThis, "fetch", async (_path, options) => {
    if (options.method === "POST") throw new TypeError("Failed to fetch");
    return Response.json({}, { status: statuses.shift() });
  });
  const signal = new AbortController().signal;
  await assert.rejects(readAccount(signal, true), {
    name: "AccountRequestError",
  });
  await assert.rejects(readAccount(signal, false), {
    name: "AccountRequestError",
  });
  await assert.rejects(api("/api/billing/checkout", {}), {
    name: "AccountRequestError",
  });
  assert.equal(calls.mock.callCount(), 3);
});

test("account reads and writes share a minute budget and honor caller cancellation", async (t) => {
  const limits: number[] = [];
  const timeout = AbortSignal.timeout.bind(AbortSignal);
  t.mock.method(AbortSignal, "timeout", (ms: number) => {
    limits.push(ms);
    return timeout(ms);
  });
  const controller = new AbortController();
  const requests: AbortSignal[] = [];
  t.mock.method(globalThis, "fetch", async (_path, options) => {
    requests.push(options.signal);
    return Response.json({ ok: true });
  });
  await readAccount(controller.signal, false);
  await api("/api/account/email/send", {}, controller.signal);
  assert.deepEqual(limits, [60000, 60000]);
  controller.abort();
  assert.ok(requests.every((signal) => signal.aborted));
});

test("native billing strips the ticket before exchange and keeps credentials off subsequent URLs", async (t) => {
  const ticket = "a".repeat(64),
    billing = "b".repeat(32);
  const url = new URL(
    "https://example.test/account?source=client&plan=pro&cycle=year&purchase=once#plans&ticket=" +
      ticket,
  );
  const changes: string[] = [];
  const requests: string[] = [];
  t.mock.method(
    globalThis,
    "fetch",
    async (path: string, options: RequestInit) => {
      requests.push(path);
      assert.equal(options.credentials, "include");
      if (path === "/api/billing/exchange") {
        assert.equal(changes.length, 1);
        assert.equal(changes[0].includes(ticket), false);
        assert.equal(options.body, JSON.stringify({ ticket }));
        return Response.json({ billing });
      }
      assert.equal(
        new Headers(options.headers).get("X-Goswarm-Billing"),
        billing,
      );
      return Response.json({ ok: true });
    },
  );
  const key = await openBillingSession(url, (u) => changes.push(u.href));
  assert.equal(key, billing);
  assert.equal(changes.length, 2);
  assert.equal(
    url.href,
    "https://example.test/account?source=client&plan=pro&cycle=year&purchase=once&billing=" +
      billing +
      "#plans",
  );
  assert.equal(await openBillingSession(url, () => assert.fail()), key);
  await readAccount(new AbortController().signal, true, key);
  await api("/api/billing/checkout", {}, undefined, key);
  assert.deepEqual(requests, [
    "/api/billing/exchange",
    "/api/account",
    "/api/billing/checkout",
  ]);
});
test("web uses only the current cookie and a failed handoff never falls back to that account", async (t) => {
  const fetch = t.mock.method(globalThis, "fetch", async () =>
    Response.json({}, { status: 401 }),
  );
  const normal = new URL("https://example.test/account?source=client#plans");
  assert.equal(
    await openBillingSession(normal, () => assert.fail()),
    undefined,
  );
  assert.equal(fetch.mock.callCount(), 0);
  normal.hash = "redeem&ticket=" + "a".repeat(64);
  await assert.rejects(openBillingSession(normal, () => {}));
  assert.equal(normal.hash, "#redeem");
  await assert.rejects(openBillingSession(normal, () => assert.fail()));
  assert.equal(fetch.mock.callCount(), 1);
});
