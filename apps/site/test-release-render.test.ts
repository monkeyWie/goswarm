import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ReleaseDownloads } from "./components/release-downloads";
import {
  parseReleases,
  releasesURL,
  type ReleaseCatalog,
} from "./lib/releases";

const tag = "v1.2.3";
const filenames = [
  "macos-arm64.dmg",
  "macos-x64.dmg",
  "windows-arm64-setup.exe",
  "windows-x64-setup.exe",
  "linux-arm64.deb",
  "linux-arm64.pkg.tar.gz",
  "linux-arm64.AppImage",
  "linux-x64.deb",
  "linux-x64.pkg.tar.gz",
  "linux-x64.AppImage",
  "android-arm64.apk",
  "ios-unsigned.ipa",
].map((suffix) => `goswarm-1.2.3-${suffix}`);
filenames.push(
  ...["linux", "darwin", "windows"].flatMap((os) =>
    ["amd64", "arm64"].map(
      (arch) =>
        `goswarm-server-1.2.3-${os}-${arch}.${os === "windows" ? "zip" : "tar.gz"}`,
    ),
  ),
);
const catalog: ReleaseCatalog = {
  release: parseReleases([
    {
      tag_name: tag,
      draft: false,
      prerelease: false,
      published_at: "2026-11-14T00:00:00Z",
      assets: [
        ...filenames,
        "goswarm-web-worker-1.2.3.tar.gz",
        "goswarm-server-1.2.3-windows-arm64.tar.gz",
        "goswarm-server-packaging-1.2.3.tar.gz",
      ].map((name) => ({
        name,
        size: 9 * 1024 * 1024,
        browser_download_url: `${releasesURL}/download/${tag}/${name}`,
      })),
    },
  ]),
  checkedAt: "2026-11-14T01:00:00Z",
  stale: false,
};

test("Downloads render client requirements, all installers and one-click Worker deployment without JavaScript", () => {
  for (const lang of ["en", "zh-CN"] as const) {
    const html = renderToStaticMarkup(
      createElement(ReleaseDownloads, { lang, catalog }),
    );
    assert.ok(html.includes("v1.2.3"));
    assert.equal(html.match(/class="package-size"/g)?.length, 18);
    for (const requirement of [
      "macOS 13+",
      "Windows 10+",
      "GTK 4.14+",
      "Android 9+",
      "iOS 15+",
    ])
      assert.ok(html.includes(requirement));
    assert.ok(
      html.includes(
        'href="https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm"',
      ),
    );
    assert.doesNotMatch(html, /Apple 公证|notarized|Intel 和 AMD|Intel or AMD/);
    assert.ok(html.includes("9.00 MiB"));
    assert.ok(
      html.includes(
        lang === "en" ? 'title="9,437,184 bytes"' : 'title="9,437,184 字节"',
      ),
    );
    assert.doesNotMatch(html, /9\.4 MB/);
    for (const name of filenames)
      assert.ok(html.includes(`href="${releasesURL}/download/${tag}/${name}"`));
    assert.doesNotMatch(
      html,
      /goswarm-web-worker|goswarm-server-packaging|windows-arm64\.tar\.gz|<details/,
    );
    for (const id of ["macos", "windows", "linux", "ios", "android", "server"])
      assert.ok(html.includes(`id="${id}"`));
    const server = html.split('id="server"')[1];
    assert.ok(server.includes('/docs/self-hosting/connect"'));
    assert.ok(
      server.includes(
        lang === "en"
          ? "Connect Goswarm after deployment"
          : "部署后接入 Goswarm",
      ),
    );
    assert.ok(server.includes('id="docker"'));
    assert.ok(server.includes("docker run -d --name goswarm-server"));
    assert.ok(
      server.includes("goswarm-data:/data liwei2633/goswarm-server:latest"),
    );
    assert.deepEqual(
      [
        ...server.matchAll(/\/docs\/self-hosting\/(cloudflare|docker|go)"/g),
      ].map((m) => m[1]),
      ["cloudflare", "docker", "go"],
    );
    assert.equal(server.match(/href="[^"]*goswarm-server-/g)?.length, 6);
    assert.doesNotMatch(html, /正在获取|正在加载|Loading|Fetching|aria-busy/);
  }
});

test("stale snapshots still render downloads; an unavailable catalogue provides a GitHub fallback", () => {
  const stale = renderToStaticMarkup(
    createElement(ReleaseDownloads, {
      lang: "en",
      catalog: { ...catalog, stale: true },
    }),
  );
  assert.ok(stale.includes("v1.2.3"));
  assert.doesNotMatch(stale, /goswarm-web-worker/);
  assert.ok(stale.includes("goswarm-server-1.2.3-linux-amd64.tar.gz"));
  const unavailable = renderToStaticMarkup(
    createElement(ReleaseDownloads, {
      lang: "en",
      catalog: { release: null, checkedAt: null, stale: true },
    }),
  );
  assert.ok(unavailable.includes(`href="${releasesURL}"`));
  assert.ok(unavailable.includes('href="/web"'));
  assert.ok(unavailable.includes('id="server"'));
  assert.ok(unavailable.includes('href="/docs/self-hosting/connect"'));
  assert.doesNotMatch(
    unavailable,
    /Loading|Fetching|coming soon|\/releases\/download\//,
  );
});

test("a release without server archives links to its assets and keeps deployment guides available", () => {
  const html = renderToStaticMarkup(
    createElement(ReleaseDownloads, {
      lang: "en",
      catalog: {
        ...catalog,
        release: { ...catalog.release!, hostingAssets: [] },
      },
    }),
  );
  const server = html.split('id="server"')[1];
  assert.ok(server.includes(`href="${releasesURL}/tag/${tag}"`));
  assert.ok(server.includes('href="/docs/self-hosting/docker"'));
  assert.doesNotMatch(server, /\/releases\/download\//);
});
