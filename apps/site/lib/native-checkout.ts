import paths from "../../../internal/brandicons/paths.json";
import wave from "../components/loading-mark.css?raw";
import script from "./native-checkout.inline.js?raw";
import { serviceRequestTimeout } from "../../../packages/account-ui/src/request-timeout";
import { preferredLocale, rememberedLocale } from "./language-routing";

// Inline the mark and the small handoff script so the first paint and ticket
// removal never wait on site hydration, the console, or a separate asset.
const mask = btoa(
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="${paths.goswarm}"/></svg>`,
);
export function nativeCheckoutPage(request: Request) {
  if (!["GET", "HEAD"].includes(request.method))
    return new Response(null, { status: 405, headers: { Allow: "GET, HEAD" } });
  const lang =
    rememberedLocale(request) ??
    preferredLocale(request.headers.get("Accept-Language"));
  const zh = lang === "zh-CN";
  const html = `<!doctype html>
<html lang="${lang}"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex,nofollow"><title>Goswarm</title>
<link rel="icon" href="data:,">
<style>
${wave}
:root {color-scheme: light dark; --goswarm-mark: url("data:image/svg+xml;base64,${mask}"); --mark-size: clamp(80px,20svh,124px)}
body {margin:0; background:light-dark(#fff,#09090b); color:light-dark(#18181b,#fafafa); font: 15px/1.6 system-ui,sans-serif}
main {display:grid; place-content:center; min-height:100dvh; padding-inline:24px; text-align:center}
[hidden]{display:none}
p {max-width: 28em; margin:0 auto 20px}
a {display:inline-block; color:inherit; padding:10px 20px; border:1px solid color-mix(in srgb,currentColor 25%,transparent); border-radius:12px; text-decoration:none}
</style></head><body>
<main>
<span class="loading-mark" role="status" aria-label="${zh ? "正在打开支付页面" : "Opening checkout"}"></span>
<div hidden role="alert"><p></p><a href="${zh ? "/zh-CN" : ""}/pricing">${zh ? "返回套餐页" : "Back to plans"}</a></div>
</main>
<script data-timeout="${serviceRequestTimeout}">${script}</script>
</body></html>`;
  return new Response(request.method === "HEAD" ? null : html, {
    headers: {
      "Content-Type": "text/html; charset=utf-8",
      "Cache-Control": "private, no-store",
      "Referrer-Policy": "no-referrer",
      "Content-Security-Policy":
        "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'",
    },
  });
}
