import assert from "node:assert/strict";
import test from "node:test";
import { siteIntegrations, publicPage } from "./lib/site-integrations";

test("site integrations are independent and disabled by default", () => {
  assert.deepEqual(Object.values(siteIntegrations({})), ["", "", ""]);
  assert.equal(
    siteIntegrations({ GOOGLE_SITE_VERIFICATION: "abc_123" }).GA_MEASUREMENT_ID,
    "",
  );
  assert.throws(() => siteIntegrations({ GA_MEASUREMENT_ID: "G-/bad" }));
  assert.throws(() => siteIntegrations({ BING_SITE_VERIFICATION: "<meta>" }));
});
test("measure only public site routes", () => {
  for (const path of [
    "/",
    "/zh-CN",
    "/zh-CN/download",
    "/docs/quick-start",
    "/pricing",
  ])
    assert.ok(publicPage(path));
  for (const path of [
    "/chat",
    "/web",
    "/admin",
    "/account",
    "/zh-CN/account",
    "/api/auth",
    "/checkout",
    "/docs?code=123",
  ])
    assert.ok(!publicPage(path));
});
