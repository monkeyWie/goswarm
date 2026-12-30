#!/usr/bin/env node
/**
 * Generate all platform-optimized Goswarm brand icons from the two SVG sources:
 *   - scripts/brand/artwork.svg  (1024x1024 transparent foreground emblem)
 *   - scripts/brand/mark.svg     (24x24 monochrome single-path silhouette)
 *
 * Usage (macOS, requires Node.js 20+, pnpm install, iconutil):
 *   node scripts/generate-icons.mjs
 *   node scripts/generate-icons.mjs --cloud ../goswarm-cloud
 *
 * Outputs updated in place:
 *   - clients/nsgo/assets/AppIcon.icns           (macOS Dock HIG: 824x824 white squircle + 100px padding + shadow)
 *   - clients/nsgo/assets/Icon.png               (iOS/Android: 1024x1024 opaque 24-bit RGB full-bleed white)
 *   - dist/brand/github-oauth.png               (GitHub OAuth application logo and authorization badge)
 *   - dist/brand/google-oauth.png               (Google OAuth consent screen, 120x120)
 *   - clients/nsgo/assets/IconRounded.png        (Linux and Android fallback)
 *   - clients/nsgo/assets/IconWindows.png        (Windows taskbar)
 *   - clients/nsgo/assets/Setup.ico              (Windows installer: 6-size PNG-in-ICO 16..256)
 *   - apps/site/app/icon.png                     (Website favicon & Web splash: 256x256 rounded white)
 *   - clients/nsgo/hubui/assets/tray-template.png (macOS menu bar: 36x36 monochrome black template on transparent)
 *   - clients/nsgo/hubui/assets/tray.png         (Linux tray)
 *   - clients/nsgo/hubui/assets/tray-windows.png (Windows notification area)
 *   - clients/nsgo/native/android/res/mipmap-anydpi-v26/goswarm_launcher.xml
 *   - clients/nsgo/native/android/res/drawable/ic_stat_goswarm.xml
 *   - internal/brandicons/paths.json             ("goswarm" path entry)
 *   - apps/site/public/studio/mark.svg
 *   - packages/account-ui/src/brand-mark.tsx
 */

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import sharp from "sharp";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const ARTWORK_SVG_PATH = path.join(ROOT, "scripts/brand/artwork.svg");
const MARK_SVG_PATH = path.join(ROOT, "scripts/brand/mark.svg");

function parseArgs(argv) {
  let cloudDir = null;
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "--cloud" && argv[i + 1]) {
      cloudDir = path.resolve(argv[++i]);
    }
  }
  return { cloudDir };
}

function extractInnerSvg(svgText) {
  const match = svgText.match(/<svg[^>]*>([\s\S]*?)<\/svg>/i);
  if (!match) {
    throw new Error("Could not extract inner SVG content");
  }
  return match[1].trim();
}

function extractSinglePath(svgText) {
  const match = svgText.match(/<path[^>]*\bd="([^"]+)"/i);
  if (!match || svgText.match(/<path\b/g)?.length !== 1) {
    throw new Error(
      'scripts/brand/mark.svg must contain a single <path d="...">',
    );
  }
  return match[1].trim();
}

// Quick Look composites SVG thumbnails over white, which destroys the tray
// mask and adds a second tile behind the macOS icon. Check actual pixels.
async function render(svg, size, opaque = false) {
  let image = sharp(Buffer.from(svg)).resize(size, size);
  if (opaque) image = image.flatten({ background: "#fff" });
  const { data, info } = await image
    .png()
    .toBuffer({ resolveWithObject: true });
  if (
    info.width !== size ||
    info.height !== size ||
    info.channels !== (opaque ? 3 : 4)
  ) {
    throw new Error(`Unexpected PNG format at ${size}px`);
  }
  if (!opaque) {
    const alpha = await sharp(data).extractChannel("alpha").raw().toBuffer();
    if (!alpha.includes(0) || !alpha.includes(255)) {
      throw new Error(`Missing transparency or solid pixels at ${size}px`);
    }
  }
  return data;
}

// Pure-Node PNG-in-ICO encoder (Windows Vista+ standard multi-size .ico)
// ============================================================================
function buildIcoFromPngs(entries) {
  const header = Buffer.alloc(6);
  header.writeUInt16LE(0, 0); // reserved
  header.writeUInt16LE(1, 2); // type 1 = ICO
  header.writeUInt16LE(entries.length, 4);

  let dataOffset = 6 + entries.length * 16;
  const dirEntries = [];
  const dataBuffers = [];

  for (const { size, data } of entries) {
    const entry = Buffer.alloc(16);
    entry[0] = size >= 256 ? 0 : size;
    entry[1] = size >= 256 ? 0 : size;
    entry[2] = 0; // color palette
    entry[3] = 0; // reserved
    entry.writeUInt16LE(1, 4); // planes
    entry.writeUInt16LE(32, 6); // bits per pixel
    entry.writeUInt32LE(data.length, 8);
    entry.writeUInt32LE(dataOffset, 12);
    dirEntries.push(entry);
    dataBuffers.push(data);
    dataOffset += data.length;
  }

  return Buffer.concat([header, ...dirEntries, ...dataBuffers]);
}

// ============================================================================
// SVG Templates for each platform's visual rules
// ============================================================================

// macOS Dock HIG: 824x824 white-pearl squircle inside 1024x1024 transparent canvas
// (~100px outer margin per side, subtle Apple bottom drop shadow, hairline light/dark rim)
function buildMacOsAppSvg(artworkInner) {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
  <defs>
    <linearGradient id="macBg" x1="0%" y1="0%" x2="0%" y2="100%">
      <stop offset="0%" stop-color="#ffffff"/>
      <stop offset="58%" stop-color="#fbfbfc"/>
      <stop offset="100%" stop-color="#efeff4"/>
    </linearGradient>
    <linearGradient id="macRim" x1="0%" y1="0%" x2="0%" y2="100%">
      <stop offset="0%" stop-color="rgba(255,255,255,0.95)"/>
      <stop offset="100%" stop-color="rgba(9,9,11,0.11)"/>
    </linearGradient>
    <filter id="macShadow" x="-14%" y="-10%" width="128%" height="132%">
      <feDropShadow dx="0" dy="14" stdDeviation="16" flood-color="#000000" flood-opacity="0.24"/>
    </filter>
    <clipPath id="macClip">
      <rect x="100" y="100" width="824" height="824" rx="186" ry="186"/>
    </clipPath>
  </defs>
  <g filter="url(#macShadow)">
    <rect x="100" y="100" width="824" height="824" rx="186" ry="186" fill="url(#macBg)"/>
    <g clip-path="url(#macClip)">
      <g transform="translate(512 512) scale(0.92) translate(-512 -512)">
        ${artworkInner}
      </g>
    </g>
    <rect x="101.5" y="101.5" width="821" height="821" rx="184.5" ry="184.5" fill="none" stroke="url(#macRim)" stroke-width="3"/>
  </g>
</svg>`;
}

// Match the white backgrounds of the Android launcher and GitHub OAuth badge.
function buildFullBleedIconSvg(artworkInner, scale) {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
  <rect width="1024" height="1024" fill="#ffffff"/>
  <g transform="translate(512 512) scale(${scale}) translate(-512 -512)">
    ${artworkInner}
  </g>
</svg>`;
}

// Windows, Linux, Web Favicon & Tray rounded white squircle:
// Windows uses the full square so the shell does not shrink the tile twice.
function buildRoundedWhiteSvg(
  artworkInner,
  { rimWidth = 6, inset = 48, scale = 0.84 } = {},
) {
  const side = 1024 - 2 * inset;
  const radius = Math.round((side * 212) / 928);
  return `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
  <defs>
    <linearGradient id="winBg" x1="0%" y1="0%" x2="0%" y2="100%">
      <stop offset="0%" stop-color="#ffffff"/>
      <stop offset="60%" stop-color="#fafafc"/>
      <stop offset="100%" stop-color="#eeeef3"/>
    </linearGradient>
    <clipPath id="winClip">
      <rect x="${inset}" y="${inset}" width="${side}" height="${side}" rx="${radius}"/>
    </clipPath>
  </defs>
  <rect x="${inset}" y="${inset}" width="${side}" height="${side}" rx="${radius}" fill="url(#winBg)"/>
  <g clip-path="url(#winClip)">
    <g transform="translate(512 512) scale(${scale}) translate(-512 -512)">
      ${artworkInner}
    </g>
  </g>
  <rect x="${inset + rimWidth / 2}" y="${inset + rimWidth / 2}" width="${side - rimWidth}" height="${side - rimWidth}" rx="${radius - rimWidth / 2}" ry="${radius - rimWidth / 2}" fill="none" stroke="rgba(9,9,11,0.12)" stroke-width="${rimWidth}"/>
</svg>`;
}

// NSGo displays this template at 18 pt. Keep a small clear edge and give
// the two trailing pointers enough weight to survive menu bar downsampling.
function buildTrayTemplateSvg(markPath) {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0.6 0.6 22.8 22.8">
  <path fill="black" stroke="black" stroke-width="0.32" stroke-linejoin="round" d="${markPath}"/>
</svg>`;
}

async function main() {
  const { cloudDir } = parseArgs(process.argv.slice(2));
  const artworkRaw = fs.readFileSync(ARTWORK_SVG_PATH, "utf8");
  const markRaw = fs.readFileSync(MARK_SVG_PATH, "utf8");
  const artworkInner = extractInnerSvg(artworkRaw);
  const markPath = extractSinglePath(markRaw);

  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "goswarm-icons-"));
  try {
    // 1. macOS AppIcon.icns (all 10 standard iconset sizes)
    const macSvg = buildMacOsAppSvg(artworkInner);
    const iconsetDir = path.join(tmpDir, "AppIcon.iconset");
    fs.mkdirSync(iconsetDir);
    const macSpecs = [
      ["icon_16x16.png", 16],
      ["icon_16x16@2x.png", 32],
      ["icon_32x32.png", 32],
      ["icon_32x32@2x.png", 64],
      ["icon_128x128.png", 128],
      ["icon_128x128@2x.png", 256],
      ["icon_256x256.png", 256],
      ["icon_256x256@2x.png", 512],
      ["icon_512x512.png", 512],
      ["icon_512x512@2x.png", 1024],
    ];
    const macRendered = new Map();
    for (const [filename, px] of macSpecs) {
      if (!macRendered.has(px)) {
        macRendered.set(px, await render(macSvg, px));
      }
      fs.writeFileSync(path.join(iconsetDir, filename), macRendered.get(px));
    }
    execFileSync("iconutil", [
      "-c",
      "icns",
      iconsetDir,
      "-o",
      path.join(ROOT, "clients/nsgo/assets/AppIcon.icns"),
    ]);

    const save = (file, data) => fs.writeFileSync(path.join(ROOT, file), data);
    const fullBleed = (scale, size = 1024) =>
      render(buildFullBleedIconSvg(artworkInner, scale), size, true);
    save("clients/nsgo/assets/Icon.png", await fullBleed(0.84));
    // GitHub adds its own clearance around the square logo in the circular badge.
    fs.mkdirSync(path.join(ROOT, "dist/brand"), { recursive: true });
    save("dist/brand/github-oauth.png", await fullBleed(1.25));
    // Keep the pointer tips inside a circular crop at Google's recommended size.
    save("dist/brand/google-oauth.png", await fullBleed(1.1, 120));
    const rounded = (px, rimWidth) =>
      render(buildRoundedWhiteSvg(artworkInner, { rimWidth }), px);
    save("clients/nsgo/assets/IconRounded.png", await rounded(1024, 6));
    const windows = (size, rimWidth) =>
      render(
        buildRoundedWhiteSvg(artworkInner, { inset: 0, scale: 1.14, rimWidth }),
        size,
      );
    save("clients/nsgo/assets/IconWindows.png", await windows(1024, 10));
    // A heavier single-color silhouette keeps the small pointers distinct at 16 px.
    const trayMark = `<g transform="scale(42.666667)"><path d="${markPath}" fill="#101014" stroke="#101014" stroke-width="0.48" stroke-linejoin="round"/></g>`;
    save(
      "clients/nsgo/hubui/assets/tray-windows.png",
      await render(
        buildRoundedWhiteSvg(trayMark, { inset: 0, scale: 0.9, rimWidth: 20 }),
        96,
      ),
    );
    const icoEntries = [];
    for (const size of [16, 24, 32, 48, 64, 256]) {
      const data = await windows(size, size <= 32 ? 20 : size <= 64 ? 12 : 8);
      icoEntries.push({ size, data });
    }
    save("clients/nsgo/assets/Setup.ico", buildIcoFromPngs(icoEntries));
    const webIcon = await rounded(256, 10);
    save("apps/site/app/icon.png", webIcon);
    save(
      "clients/nsgo/hubui/assets/tray-template.png",
      await render(buildTrayTemplateSvg(markPath), 36),
    );
    save("clients/nsgo/hubui/assets/tray.png", await rounded(96, 14));

    // 7. Android Adaptive Launcher & Monochrome Notification VectorDrawable
    fs.writeFileSync(
      path.join(
        ROOT,
        "clients/nsgo/native/android/res/mipmap-anydpi-v26/goswarm_launcher.xml",
      ),
      `<?xml version="1.0" encoding="utf-8"?>
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@android:color/white" />
    <foreground>
        <!-- The padded 84 dp tile keeps all pointer tips within the 66 dp safe circle. -->
        <inset android:drawable="@mipmap/goswarm_artwork" android:inset="11.1111%" />
    </foreground>
</adaptive-icon>
`,
      "utf8",
    );

    fs.writeFileSync(
      path.join(
        ROOT,
        "clients/nsgo/native/android/res/drawable/ic_stat_goswarm.xml",
      ),
      `<?xml version="1.0" encoding="utf-8"?>
<!-- SystemUI tints the alpha mask for status bar and notifications. -->
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp" android:height="24dp"
    android:viewportWidth="24" android:viewportHeight="24">
    <path android:fillColor="#FFFFFFFF"
        android:pathData="${markPath}" />
</vector>
`,
      "utf8",
    );

    // 8. Shared Go brand path (internal/brandicons/paths.json)
    const pathsFile = path.join(ROOT, "internal/brandicons/paths.json");
    const pathsJson = JSON.parse(fs.readFileSync(pathsFile, "utf8"));
    pathsJson.goswarm = markPath;
    fs.writeFileSync(
      pathsFile,
      `${JSON.stringify(pathsJson, null, 2)}\n`,
      "utf8",
    );

    // 9. Website studio monochrome mark (apps/site/public/studio/mark.svg)
    const whiteStudioSvg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="white" d="${markPath}"/></svg>\n`;
    fs.writeFileSync(
      path.join(ROOT, "apps/site/public/studio/mark.svg"),
      whiteStudioSvg,
      "utf8",
    );

    // 10. React BrandMark component (packages/account-ui/src/brand-mark.tsx)
    fs.writeFileSync(
      path.join(ROOT, "packages/account-ui/src/brand-mark.tsx"),
      `export function BrandMark({ size = 24 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      aria-hidden="true"
      fill="currentColor"
    >
      <path d="${markPath}" />
    </svg>
  );
}
`,
      "utf8",
    );

    // Optional: sync sibling goswarm-cloud repository if explicitly passed via --cloud
    if (cloudDir && fs.existsSync(cloudDir)) {
      const cloudAdminMark = path.join(cloudDir, "apps/admin/public/mark.svg");
      if (fs.existsSync(cloudAdminMark)) {
        fs.writeFileSync(cloudAdminMark, whiteStudioSvg, "utf8");
        fs.writeFileSync(
          path.join(cloudDir, "apps/admin/public/icon.png"),
          webIcon,
        );
      }
      const cloudLegalScript = path.join(cloudDir, "scripts/legal.mjs");
      if (fs.existsSync(cloudLegalScript)) {
        const src = fs.readFileSync(cloudLegalScript, "utf8");
        const updated = src.replace(
          /<svg width="28" height="28" aria-hidden="true" xmlns="http:\/\/www\.w3\.org\/2000\/svg" viewBox="[^"]+"><path fill="currentColor" d="[^"]+"\/><\/svg>/,
          `<svg width="28" height="28" aria-hidden="true" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="${markPath}"/></svg>`,
        );
        if (updated !== src) {
          fs.writeFileSync(cloudLegalScript, updated, "utf8");
        }
      }
      console.log("Synced cloud marks in", cloudDir);
    }

    console.log("Generated all Goswarm platform icons successfully.");
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

await main();
