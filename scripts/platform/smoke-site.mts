// Read-only smoke checks, reusable against local builds and deployed sites.
import assert from "node:assert/strict";
import { publicLocalePath } from "../../apps/site/lib/language-routing";
import { pathToFileURL } from "node:url";
import { gunzipSync } from "node:zlib";

type WasmModule = { wasmGzip: string; wasmSize: number };

export async function smokeConsole(origin: string, html: string) {
  const base = origin + "/assets/chat/";
  const manifest = await fetch(base + "nsgo.json");
  assert.equal(manifest.status, 200);
  const config = (await manifest.json()) as WasmModule & {
    loader: string;
    wasmChunks: {
      boot: WasmModule[];
      data: { gzip: string; size: number }[];
      lazy?: Record<string, WasmModule>;
    };
  };
  assert.deepEqual(
    JSON.parse(html.match(/const config = (\{[^;]+\});/)![1]),
    config,
  );
  assert.ok(html.includes("/assets/chat/" + config.loader));
  const { boot, data, lazy } = config.wasmChunks;
  assert.ok(boot.length && data.length);
  const check = async (file: string, size: number, magic: string) => {
    const response = await fetch(base + file);
    assert.equal(response.status, 200, file);
    assert.match(
      response.headers.get("Cache-Control") || "",
      /immutable/,
      file,
    );
    const compressed = Buffer.from(await response.arrayBuffer());
    assert.ok(compressed.length <= 25 * 1024 * 1024, file);
    const decoded = gunzipSync(compressed);
    assert.equal(decoded.length, size, file);
    assert.equal(decoded.toString("latin1", 0, 4), magic, file);
  };
  for (const m of [config, ...boot, ...Object.values(lazy ?? {})])
    await check(m.wasmGzip, m.wasmSize, "\0asm");
  for (const d of data) await check(d.gzip, d.size, "NSGD");
}

export async function smokeSite(origin: string) {
  // A broken D1 binding used to pass this check via the fallback GitHub link.
  // An upstream outage still returns a valid (possibly empty) catalogue.
  const releases = await fetch(origin + "/api/releases");
  assert.equal(releases.status, 200, "Release cache unavailable");
  const catalog = (await releases.json()) as { release: unknown };
  assert.ok(Object.hasOwn(catalog, "release"));
  const pending = new Set(
    ["en", "zh-CN"].flatMap((lang) =>
      ["", "/technology", "/pricing", "/download", "/docs"].map((path) =>
        publicLocalePath(path || "/", lang as "en" | "zh-CN"),
      ),
    ),
  );
  const visited = new Set<string>();
  let canonicalOrigin: string | undefined;
  while (pending.size) {
    const path = pending.values().next().value!;
    pending.delete(path);
    const response = await fetch(origin + path, {
      headers: { Cookie: "goswarm_locale=en" },
      redirect: "manual",
    });
    assert.equal(response.status, 200, path);
    const html = await response.text();
    const lang = path.startsWith("/zh-CN") ? "zh-CN" : "en";
    assert.match(html, new RegExp(`<html[^>]*lang="${lang}"`), path);
    assert.match(html, /<h1[\s>]/, path);
    assert.doesNotMatch(
      html,
      /<(?:link|meta)\b[^>]*(?:href|content)="https?:\/\/[^/"<>\s]+\/en(?:\/|")/i,
      `English-prefixed SEO URL: ${path}`,
    );
    assert.doesNotMatch(
      html,
      /\[object Object\]/,
      `Invalid rendered content: ${path}`,
    );
    assert.match(html, /<title>[^<]+Goswarm|<title>Goswarm/, path);
    assert.match(html, /<meta name="description" content="[^\"]+"/, path);
    assert.match(
      html,
      new RegExp(
        `property="og:locale" content="${lang === "en" ? "en_US" : "zh_CN"}"`,
      ),
      path,
    );
    const canonical = html.match(/<link rel="canonical" href="([^"]+)"/);
    if (canonical) {
      canonicalOrigin = new URL(canonical[1]).origin;
      assert.equal(canonical[1], canonicalOrigin + path, path);
      for (const alternate of ["en", "zh-CN", "x-default"]) {
        const alternatePath = publicLocalePath(
          path,
          alternate === "zh-CN" ? "zh-CN" : "en",
        );
        assert.ok(
          html.includes(
            `hrefLang="${alternate}" href="${canonicalOrigin}${alternatePath}"`,
          ) ||
            html.includes(
              `hreflang="${alternate}" href="${canonicalOrigin}${alternatePath}"`,
            ),
          `Missing alternate ${alternate}: ${path}`,
        );
      }
      assert.match(
        html,
        /property="og:image" content="https?:\/\/[^\"]+\/og\/(en|zh-CN)\.png"/,
        path,
      );
    }
    if (/\/(pricing|download)$/.test(path)) {
      const markup = html.replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, "");
      if (path.endsWith("/pricing")) {
        assert.match(
          markup,
          /class="(?:plan-price|pricing-selfhost-info)"/,
          path,
        );
      } else {
        assert.ok(markup.includes('id="server"'), path);
        assert.ok(markup.includes('href="#server"'), path);
        const connect = publicLocalePath("/docs/self-hosting/connect", lang);
        assert.ok(markup.includes(`href="${connect}"`), path);
        assert.match(
          markup,
          /href="https:\/\/github.com\/monkeyWie\/goswarm\/releases(?:\/|")/,
          path,
        );
      }
    }
    if (path === "/" || path === "/zh-CN") {
      const header = html.match(
        /<header class="site-header">([\s\S]+?)<\/header>/,
      )?.[1];
      const downloads = publicLocalePath("/download", lang);
      const hero = html.match(
        /<div class="pitch">([\s\S]*?)<div class="showcase">/,
      )?.[1];
      assert.ok(hero?.includes(`href="${downloads}"`), path);
      assert.ok(
        hero.includes(lang === "en" ? "Open in web" : "打开网页版"),
        path,
      );
      assert.deepEqual(
        [
          ...html.matchAll(
            /<section[^>]+id="(swarm|link|remote|terminal|tools|faq)"/g,
          ),
        ].map((m) => m[1]),
        ["swarm", "link", "remote", "terminal", "tools", "faq"],
        path,
      );
      const terminal = html.match(
        /<section[^>]*id="terminal"[^>]*>([\s\S]*?)<\/section>/,
      )?.[1];
      assert.match(
        terminal ?? "",
        /class="term-pane"[\s\S]*class="term-grid"[\s\S]*npm test[\s\S]*12 passed/,
        `Remote terminal must show test output before autoplay on ${path}`,
      );
      const structured = [
        ...html.matchAll(
          /<script[^>]*type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/g,
        ),
      ].map((m) => JSON.parse(m[1]));
      const product = structured.find(
        (s) => s["@type"] === "SoftwareApplication",
      );
      assert.equal(product?.name, "Goswarm");
      if (canonicalOrigin)
        assert.equal(product.downloadUrl, canonicalOrigin + downloads);
      const faq = structured.find((s) => s["@type"] === "FAQPage");
      assert.equal(faq?.inLanguage, lang);
      const section = html.match(
        /<section[^>]*id="faq"[^>]*>([\s\S]*?)<\/section>/,
      )?.[1];
      assert.ok(section && faq.mainEntity.length > 0);
      assert.equal(section.match(/<summary>/g)?.length, faq.mainEntity.length);
      for (const { name, acceptedAnswer } of faq.mainEntity) {
        assert.ok(
          section.includes(name) && section.includes(acceptedAnswer.text),
          path,
        );
      }
      assert.equal(
        header?.split(`href="${downloads}"`).length,
        3,
        "Desktop and mobile download links on " + path,
      );
      assert.ok(
        html.includes(
          lang === "en"
            ? "A lightweight Agent IDE"
            : "开箱即用的轻量级 Agent IDE",
        ),
        `Missing localized homepage introduction: ${path}`,
      );
      assert.doesNotMatch(
        html,
        /<video\b|\/studio\/films\/|stage-actions|demo-track|scene-tabs/i,
        path,
      );
      const menu = html.match(
        /<details[^>]*class="site-language"[^>]*>([\s\S]*?)<\/details>/,
      )?.[1];
      assert.ok(
        menu?.includes("<summary"),
        "Missing language selector on " + path,
      );
      for (const option of ["en", "zh-CN"]) {
        assert.ok(
          menu?.includes("?lang=" + option + '"'),
          "Missing language choice on " + path,
        );
      }
      const methods = [
        ...html.matchAll(
          /<button[^>]*aria-controls="(worker|docker|vps)"[^>]*>/g,
        ),
      ];
      assert.deepEqual(
        methods.map((match) => match[1]),
        ["worker", "docker", "vps"],
        path,
      );
      assert.match(methods[0][0], /aria-pressed="true"/, path);
      for (const text of [
        "Swarm it.",
        "SignIn.tsx",
        'data-scene="local"',
        'data-scene="remote"',
        'data-scene="swarm"',
        'data-scene="link"',
        'data-scene="ports"',
        'data-scene="search"',
        'data-scene="terminal"',
        'data-scene="connection"',
        'data-scene="hosting"',
        `/studio/architecture.${lang}.svg`,
        "/docs/architecture/performance",
        "/docs/self-hosting/cloudflare",
        "/docs/self-hosting/docker",
        "/docs/self-hosting/go",
        "/docs/self-hosting/connect",
        "Claude Code",
        "/docs/guides/terminal",
        "macOS",
        "Windows",
        "Linux",
        "iOS",
        "Android",
        "Web",
      ])
        assert.ok(
          html.includes(text),
          `Missing product highlight ${text}: ${path}`,
        );
    }
    const diagramKind =
      path.endsWith("/technology") || path.endsWith("/docs/architecture")
        ? "overview"
        : path.endsWith("/docs/architecture/stack")
          ? "stack"
          : path.endsWith("/docs/architecture/protocol") ||
              path.endsWith("/docs/guides/connections")
            ? "connection"
            : path.endsWith("/docs/agents/codex-app")
              ? "codex"
              : undefined;
    if (diagramKind)
      assert.ok(
        html.includes(`id="architecture-${diagramKind}-${lang}-title"`),
        `Missing localized architecture diagram: ${path}`,
      );
    assert.ok(
      !/(?<!\/p2p)\/v2\//.test(html),
      `Internal migration history in public content: ${path}`,
    );
    visited.add(path);
    for (const match of html.matchAll(
      /href="(\/(?:zh-CN\/)?docs(?:\/[^"?#]*)?)(?:[?#][^"]*)?"/g,
    )) {
      const linked = match[1];
      if (!visited.has(linked)) pending.add(linked);
    }
    assert.ok(
      !/href="\/en(?:["/?#])/.test(html),
      `English prefix in public links: ${path}`,
    );
    if (lang === "zh-CN")
      for (const match of html.matchAll(
        /href="(\/(?:docs|features|technology|pricing|download)(?:[^"\s]*))"/g,
      )) {
        assert.equal(
          new URL(match[1], origin).searchParams.get("lang"),
          "en",
          `Chinese page has an unlocalized content link: ${path} -> ${match[1]}`,
        );
      }
  }
  for (const lang of ["en", "zh-CN"]) {
    for (const path of [
      "self-hosting/cloudflare",
      "self-hosting/docker",
      "self-hosting/go",
      "self-hosting/connect",
      "guides/swarm",
      "guides/device-link",
      "guides/devices",
      "guides/terminal",
      "guides/preview",
      "contributing/development",
      "architecture/stack",
      "architecture/performance",
    ]) {
      assert.ok(
        visited.has(publicLocalePath(`/docs/${path}`, lang as "en" | "zh-CN")),
        `Unlinked translation: ${lang}/${path}`,
      );
    }
    assert.equal(
      (
        await fetch(
          origin +
            publicLocalePath(
              "/docs/not-a-goswarm-page",
              lang as "en" | "zh-CN",
            ),
          { headers: { Cookie: "goswarm_locale=en" } },
        )
      ).status,
      404,
    );
  }
  assert.equal((await fetch(origin + "/fr/docs")).status, 404);
  for (const path of ["/", "/docs/quick-start", "/download"]) {
    const neutral = await fetch(origin + path, { redirect: "manual" });
    assert.equal(neutral.status, 200, path);
    const chinese = await fetch(origin + path, {
      headers: { "Accept-Language": "zh-CN,en;q=0.8" },
      redirect: "manual",
    });
    assert.equal(chinese.status, 307, path);
    assert.equal(
      new URL(chinese.headers.get("Location")!, origin).pathname,
      publicLocalePath(path, "zh-CN"),
    );
    assert.match(chinese.headers.get("Cache-Control")!, /no-store/);
    const selected = await fetch(origin + path + "?lang=en&from=check", {
      headers: { "Accept-Language": "zh-CN", Cookie: "goswarm_locale=zh-CN" },
      redirect: "manual",
    });
    assert.equal(selected.status, 303);
    assert.match(selected.headers.get("Set-Cookie")!, /goswarm_locale=en/);
    assert.equal(
      new URL(selected.headers.get("Location")!, origin).search,
      "?from=check",
    );
    const remembered = await fetch(origin + path, {
      headers: { "Accept-Language": "zh-CN", Cookie: "goswarm_locale=en" },
      redirect: "manual",
    });
    assert.equal(remembered.status, 200, path);
  }
  assert.equal(
    (await fetch(origin + "/en/docs", { redirect: "manual" })).status,
    404,
  );
  for (const path of [
    "/en/technology",
    "/fr/technology",
    "/en/pricing",
    "/fr/download",
  ]) {
    assert.equal(
      (await fetch(origin + path, { redirect: "manual" })).status,
      404,
      path,
    );
  }
  for (const [from, to] of [
    ["/docs/", "/docs"],
    ["/zh-CN/docs/", "/zh-CN/docs"],
    ["/features", "/#tools"],
    ["/zh-CN/features", "/zh-CN#tools"],
    ["/docs/agents/codex-cli", "/docs/agents/codex"],
  ]) {
    const res = await fetch(origin + from, { redirect: "manual" });
    assert.equal(res.status, 308, from);
    assert.equal(
      new URL(res.headers.get("Location")!, origin).href,
      origin + to,
      from,
    );
  }
  const icon = await fetch(origin + "/icon.png");
  assert.equal(icon.status, 200);
  assert.equal(icon.headers.get("Content-Type")?.split(";")[0], "image/png");
  const search = await fetch(origin + "/api/search");
  assert.equal(search.status, 200);
  const index = await search.json();
  assert.equal(index.type, "advanced");
  assert.equal(index.i18n, true, "Browser search must filter by locale");
  const serialized = JSON.stringify(index);
  assert.match(serialized, /自建/);
  assert.match(serialized, /Self-hosting/);
  for (const path of visited) {
    if (path.includes("/docs"))
      assert.ok(serialized.includes(path), `Search index missing ${path}`);
  }
  for (const path of ["/web", "/chat", "/account", "/admin"]) {
    const html = await (await fetch(origin + path)).text();
    assert.match(html, /name="robots" content="noindex, nofollow"/, path);
  }
  const consoleResponse = await fetch(origin + "/web");
  const consoleHTML = await consoleResponse.text();
  assert.doesNotMatch(consoleHTML, /\/assets\/[^/"]+\.js|__TSR_SSR/);
  assert.match(consoleResponse.headers.get("Cache-Control") || "", /no-cache/);
  await smokeConsole(origin, consoleHTML);
  const robots = await (await fetch(origin + "/robots.txt")).text();
  for (const path of ["/web", "/chat", "/account", "/admin", "/api/", "/p2p/"])
    assert.ok(robots.includes(`Disallow: ${path}`));
  const sitemap = await (await fetch(origin + "/sitemap.xml")).text();
  assert.doesNotMatch(sitemap, /<loc>[^<]*\/en(?:\/|<)/);
  if (canonicalOrigin) {
    assert.ok(robots.includes(`Sitemap: ${canonicalOrigin}/sitemap.xml`));
    for (const path of visited)
      assert.ok(
        sitemap.includes(`<loc>${canonicalOrigin}${path}</loc>`),
        `Sitemap missing ${path}`,
      );
    assert.ok(sitemap.includes('hreflang="x-default"'));
  } else
    assert.ok(
      !sitemap.includes("<loc>"),
      "An unconfigured self-hosted site must not claim another domain",
    );
  for (const lang of ["en", "zh-CN"]) {
    const card = await fetch(`${origin}/og/${lang}.png`);
    assert.equal(card.status, 200);
    assert.match(card.headers.get("content-type") ?? "", /image\/png/);
  }
  console.log(
    `Bilingual website, ${visited.size - 10} linked docs, localized metadata/search, first-visit language choice, remembered preference, noindex and sitemap passed`,
  );
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href)
  await smokeSite(process.argv[2] || "http://127.0.0.1:8787");
