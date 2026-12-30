# Shared brand icons

`paths.json` contains monochrome SVG paths on a 24 × 24 viewBox, embedded locally
by the NSGo client and available to the website. Preserve the upstream paths and
render with semantic foreground colors; never fetch artwork during navigation.
Brand names and logos remain the property of their respective owners.

The [tier marks](tiers.json) use monochrome 24 × 24 filled paths shared by the site, account UI, Admin and native clients. The stable level selects the artwork. Display names are editable and are never used as lookup keys.

## Regenerating Goswarm icons

Edit [artwork.svg](../../scripts/brand/artwork.svg) for the transparent
1024 × 1024 foreground and [mark.svg](../../scripts/brand/mark.svg) for the
24 × 24 monochrome silhouette. Use one filled path with transforms applied
in the silhouette. The generator supplies the background, mask and margins.

On macOS, run `pnpm install` at the repository root and then
`node scripts/generate-icons.mjs`. Add `--cloud ../goswarm-cloud` to update
the admin favicon, admin mark and legal mark in a sibling checkout.
The hosted site uses its pinned public submodule. Update that pin when
shipping a new brand. The generator uses Sharp
to preserve transparency and Apple's `iconutil` to assemble the icon set.
It checks PNG dimensions, RGB output for mobile and the presence of both
transparent and solid pixels in desktop and web assets. Rebuild the relevant
packages to include the new resources.

Upload `dist/brand/github-oauth.png` as the GitHub OAuth application logo
with a white badge background. GitHub adds padding to the same image when
displaying the circular badge. The generator enlarges this mark independently
of the mobile artwork.

Use `dist/brand/google-oauth.png` for the Google Auth Platform consent
screen. This 120 × 120 image keeps all three pointers inside a circular crop.

## Platform and sign-in marks

[Simple Icons 11.15.0](https://github.com/simple-icons/simple-icons/tree/11.15.0/icons)
provides the platform, browser, GitHub and Google paths under
[CC0 1.0](https://github.com/simple-icons/simple-icons/blob/16.38.0/LICENSE.md).
Upstream slugs include `windows11`, `googlechrome`, `microsoftedge` and `firefoxbrowser`.

## Agent artwork

Each file in [agents](agents) is named after the exact built-in Provider ID.
The shared controller loads these SVGs once, preserving fixed fills and gradients.
Use `currentColor` for monochrome artwork so it remains legible in both themes.

- [LobeHub icons-static-svg 1.107.0](https://www.npmjs.com/package/@lobehub/icons-static-svg/v/1.107.0)
  supplies the color variants of `claudecode`, `deepseek`, `gemini`,
  `kiro` and `muse`, and the single-color `grok` and `openai` paths. Codex uses the
  ChatGPT knot (`openai`) in the theme foreground. The Antigravity mark
  uses LobeHub's outline and palette with SVG gradients in place of the
  masks and blur filters unsupported by NSGo's native renderer.
  See the [MIT license](LICENSE-LobeHub.txt).
- Cursor and Pi use [Simple Icons 16.38.0](https://github.com/simple-icons/simple-icons/tree/16.38.0/icons)
  under CC0. The Pi source is [pi.dev](https://pi.dev/favicon.svg).
- [OpenCode](https://opencode.ai/brand/files/opencode-logo-transparent-light.svg)
  uses the transparent two-tone variant centered in a square viewBox.

The `zcode` path is the ZCode product mark from the header of the
[official ZCode documentation](https://zcode.z.ai/en/docs/install).
Its three contours are scaled together from the original 256 × 218 viewBox
and centered in the shared square.

The controller lookup lives in
[`brand_icons.go`](../../clients/nsgo/hubui/brand_icons.go), shared by the home
overview, Agent settings, session rows, Agent tree nodes and conversation identity.
Select logos by exact Provider ID, never by arbitrary display-name substrings or
by the selected model. Each built-in Provider has a brand mark. Unrecognized
Providers use Lucide Bot.
