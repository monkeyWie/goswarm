import assert from "node:assert/strict";
import test from "node:test";
import { accountResponseError, friendlyAccountError } from "../src/errors";

test("friendlyAccountError hides raw network and syntax errors", () => {
  assert.equal(
    friendlyAccountError(new TypeError("Failed to fetch")),
    "无法连接服务器，请检查网络后重试。",
  );
  assert.equal(
    friendlyAccountError(new DOMException("signal timed out", "TimeoutError")),
    "连接服务器超时，请检查网络或代理设置后重试。",
  );
  assert.equal(
    friendlyAccountError(
      new SyntaxError(`Unexpected token '<', "<html>..." is not valid JSON`),
    ),
    "请求失败，请稍后重试。",
  );
  assert.equal(
    friendlyAccountError(new Error("Error: 登录配置尚未就绪")),
    "登录配置尚未就绪",
  );
});

test("accountResponseError maps structured codes and hides raw HTML", () => {
  assert.equal(
    accountResponseError(409, { code: "REDEMPTION_LIMIT" }).message,
    "此账号已达到该批次的兑换上限，本次未使用兑换码。",
  );
  assert.equal(
    accountResponseError(429, { code: "RATE_LIMITED", message: "raw" }).message,
    "操作过于频繁，请稍后再试。",
  );
  assert.equal(
    accountResponseError(400, { code: "INVALID_CODE", message: "bad" }).message,
    "验证码不正确或已失效，请检查后重试或重新获取。",
  );
  assert.equal(
    accountResponseError(502, { message: "<html>502 Bad Gateway</html>" })
      .message,
    "服务器暂时不可用，请稍后重试。",
  );
  assert.equal(
    accountResponseError(400, { message: "密码长度至少 8 位" }).message,
    "密码长度至少 8 位",
  );
});
