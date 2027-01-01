# CI 与 Release

GitHub Actions 工作流：[CI / Prepare Release](../.github/workflows/ci.yml)。客户端只构建共享 NSGo / Go 实现，服务分别验证 Go 和 Cloudflare Worker。客户端构建统一使用根目录 `scripts/build.sh`，默认产物在根目录 `dist/`，发布清单在 `dist/release/`。

## Triggers and versions

- PRs run all tests and packaging checks using `<nsgo.yaml version>-dev.<run_number>`, a temporary Android identity and no update feed. Their artifacts are ineligible for release.
- Pushes to `main` run the full checks with the next stable version and the same public update configuration as manual preparation. Official main builds require the persistent Android signing certificate and update public key. Tag pushes have no release action.
- A manual run on `main` prepares a GitHub draft at the exact dispatch commit. New pushes to `main` cannot cancel it. Only the draft job has `contents: write`.
- Publishing the draft in GitHub starts [distribution](../.github/workflows/publish.yml). The official repository mirrors assets to R2 and publishes Docker images independently.

[Version resolution](../scripts/ci/release.py) uses the highest published stable `vX.Y.Z` on GitHub, compared numerically. With **Version** blank, `v1.2.9` yields `v1.2.10`. Drafts and prereleases are excluded. Without a stable release the first version comes from [nsgo.yaml](../clients/nsgo/nsgo.yaml). Failed API requests stop preparation. Existing remote tags, drafts and releases block reuse. Local tags have no effect.

Manual preparation defaults to reusing a successful `ci.yml` push on the same repository, `main` branch and exact commit. The release bundle and four Linux Docker inputs must still be available (14 days). The Docker artifact name includes a fingerprint of the version, Android certificate, update public key, server URL and sign-in flags. The draft job verifies the packages again, keeps a copy of the Docker inputs for publication, and generates fresh notes and update signatures. A checksum failure stops preparation.

Select **Ignore cached artifacts and rerun all tests and builds** to force a clean run. A missing or incompatible build, including a different requested version, also starts a full run. The run summary identifies the source build when reused. The original build number stays with the packages and the signed manifest.

The workflow passes one version to NSGo, the client About page, Inno Setup, Android repackaging, the embedded Web console, Go servers and the update signer. The server packager rejects mismatched Web versions. The `ci.yml` run number supplies the Apple build number and Android version code. Neither the version nor the signing configuration requires a source commit. Keep changes to protocol compatibility or feature behavior in the code under review.

## 验证与产物

Linux 和 macOS 对三个 Go module 运行 `go vet`、竞态检测与覆盖率检查。客户端在 CI 使用 `go test -short -race` 运行逻辑测试，渲染交互在本地运行。Web CI 保留浏览器到被控端的 WebRTC 和中继互通测试。其他检查覆盖 Go 格式、构建脚本、版本解析、发布清单与校验和。

| 产物                                           | 格式                                                                                         |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------- |
| macOS arm64 / x64                              | `.dmg`，拖入 Applications 安装                                                               |
| Windows x64 / arm64                            | `-setup.exe`，包含快捷方式与卸载程序                                                         |
| Linux x64 / arm64 桌面                         | `.deb`、`.pkg.tar.gz`（Arch）与 `.AppImage`，运行需要 GTK 4.14+                                  |
| Android arm64                                  | 含原生 QR host 的 APK                                                                        |
| iOS                                            | `-unsigned.ipa`，需自行签名才能安装                                                          |
| iOS Simulator                                  | 编译验证，不作为设备安装包发布                                                               |
| Go 服务 Linux / macOS / Windows，amd64 / arm64 | `goswarm-server-<version>-<os>-<arch>.tar.gz`（Windows 为 ZIP），含 Web、SQLite、中继和探测 |

PR 和 main 构建的产物在对应 Actions run 的 Artifacts 中，保留 14 天；覆盖率保留 7 天。每次完整构建都会把公开产物合并到 `release-bundle` artifact，验证 12 个客户端安装包、6 个独立服务端归档及其 SHA-256。发布任务按验证清单上传这 18 个文件，GitHub 为每个附件提供 SHA-256。缺失、额外文件或校验和错误都会阻止发布。

Go server job 复用 Web job 上传的控制台静态资源，交叉编译六个平台，并通过随机端口验证打包二进制的 Web 分片、SQLite、TCP/UDP，以及 TypeScript 控制端到隔离 Go Agent 的加密中继互通。另构建并启动非 root、根文件系统只读的 Docker 服务，验证同样的加密客户端互通。

Web job 构建 NSGo Web 和独立 Worker，执行部署预检，并使用完整建表脚本初始化的本地 D1 验证原生客户端互通、根路径跳转、分片资源与官网路径 404。官网由独立的 `site.yml` 工作流使用 `pnpm build:site` 构建、验证；仅官方仓库开启 `GOSWARM_DEPLOY_OFFICIAL_SITE=true` 并配置 Cloudflare secrets 后发布，不进入开源归档。同一个 Linux amd64 服务程序读取 `{"services":{"control":{"enable":false},"relay":{"enable":false}}}` 的 JSON 配置并在随机本地端口启动，验证 TCP/UDP 探测，不承载 Web 或账号服务。

## Build configuration

仓库 Settings → Secrets and variables → Actions：

| 名称                         | 类型     | 用途                                                                                 |
| ---------------------------- | -------- | ------------------------------------------------------------------------------------ |
| `GOSWARM_SERVER_URL`        | Variable | 构建时写入原生客户端的默认服务地址，缺省为 `https://goswarm.ai`。Web 默认使用当前 origin |
| `GOSWARM_GOOGLE_LOGIN` | Variable | 设为 `true` 后，非 PR 构建显示 Google 登录入口 |
| `GOSWARM_GITHUB_LOGIN` | Variable | 设为 `true` 后，非 PR 构建显示 GitHub 登录入口 |
| `GA_MEASUREMENT_ID` | Secret | Optional public GA4 web stream ID (G-…). Load the tag after opt-in on public pages only. |
| `GOOGLE_SITE_VERIFICATION` | Secret | Optional Google Search Console HTML tag content. |
| `BING_SITE_VERIFICATION` | Secret | Optional Bing Webmaster Tools HTML tag content. |
| `ANDROID_SIGNING_PEM_BASE64` | Secret   | Persistent NSGo PEM identity (RSA private key + certificate), required for drafts     |

在 Actions 的 Variables 页签设置上述两个仓库变量。设为 `false` 或留空时，对应入口关闭。PR 构建始终关闭两项。打包后修改配置需要重新构建。示例命令 `GOSWARM_GOOGLE_LOGIN=true ./scripts/build.sh android_arm64` 只开启 Google 入口。构建网站时可对 `pnpm build:site` 使用相同的开关。

账号服务自行配置对应的 OAuth Client ID、Client Secret 和回调地址。不要向客户端构建传入 Client Secret。只打开客户端入口无法启用实际授权。自部署服务继续支持免账号配对。

PR 和非官方仓库的推送检查可在缺少签名 Secret 时完成。Android 包名会加 `-debug.apk`，使用本次临时生成的调试身份，无法覆盖安装另一签名的旧包。需要跨版本覆盖安装时，将已有 NSGo `.nsgo/android/debug.pem`（或同格式的专用发布身份）Base64 后保存到上述 Secret，之后持续使用同一身份。不要提交密钥文件；流水线不会把 `.nsgo` 或密钥上传为产物，PR 也不会恢复这个 Secret。这不是 Google Play 上传密钥 / JKS 配置。

macOS 目前是 ad hoc 签名、未公证；iOS 为未签名包。Apple Developer 证书、Provisioning、Notarization 和商店发布尚未接入，不能把 CI 构建成功视为可直接上架。

## Prepare and publish a release

1. Open **Actions → CI / Prepare Release → Run workflow** and select `main`. Leave **Version** blank for automatic selection or enter a specific version such as `1.0.0`, `v1.1.0` or `1.1.0-rc.1`. A suffix selects the prerelease checkbox.
2. Wait for the whole workflow to succeed. Preparation requires a persistent Android signing identity. Official builds also require the update key pair below. The draft contains 18 verified packages and the signed update manifest for official builds. CI checks the uploaded digests and links to the draft in the run summary.
3. Inspect the draft and test its packages. Keep the tag, commit, assets and prerelease setting intact. Editing the description on GitHub leaves the already signed native changelog unchanged.
4. Select **Publish release** in GitHub. GitHub creates the tag at the prepared commit. For a new stable release, check that GitHub marks it as latest. Wait for **Distribute published release** to finish. The distribution jobs reuse the original packages.

Before retrying a failed upload, inspect Releases for a partial draft. Delete only the abandoned unpublished draft if you intend to rebuild the same version. CI never overwrites a draft. Keep published tags and files immutable and use a new version for changed binaries.

## Docker Hub publication

Create the public `liwei2633/goswarm-server` repository on Docker Hub. Add these GitHub Actions repository secrets to `monkeyWie/goswarm`.

| Secret | Value |
| --- | --- |
| `DOCKERHUB_USERNAME` | Docker Hub username with push access, normally `liwei2633` |
| `DOCKERHUB_TOKEN` | A Docker Hub access token with Read & Write permissions. Delete access is unnecessary. |

The server job prepares Linux amd64 and arm64 archives from the release build and produces 386 and ARMv7 archives solely for Docker. All four use the same verified Web console. [The image builder](../scripts/ci/build-server-images.sh) verifies their checksums, builds each platform with Buildx and checks the non-root runtime and version using QEMU where needed. The amd64 image also runs the encrypted pairing smoke test with a read-only root filesystem. The [image](../deploy/service/Dockerfile.release) runs the packaged program without a compiler or package manager.

The `release.published` event links the release ID to the preparation run through its `release-<id>` checksum artifact. The Docker job verifies the run's workflow, branch, status, repository and commit before downloading `docker-linux`. It checks the amd64 and arm64 digests against the release and publishes a multi-platform tag such as `v1.2.3` or `v1.2.4-rc.1`. Only the current GitHub stable release also updates `latest`.

Both artifacts request 90 days of retention, subject to repository policy. Publish while the artifacts are available. If a draft outlives them, discard the unpublished draft and prepare a fresh build. If Docker Hub rejects authentication, fix the secrets and rerun the failed distribution job. Check the manifest with `docker buildx imagetools inspect liwei2633/goswarm-server:vX.Y.Z`.

## 官网自动下载

官网 `/download` 在服务端读取与同源 `/api/releases` 共用的版本缓存；首屏直接包含安装包链接。缓存从 GitHub Release API 获取最新已发布且带客户端附件的版本，包括预览版本。按平台显示实际安装包 URL 和大小。对应版本已完整镜像时直接从公共下载域名下载，否则链接指向 GitHub。安装包不经官网 Worker 转发。

版本快照在 D1 永久保留，不设数据过期时间。有缓存就立即返回，只有首次没有缓存时同步读取 GitHub；距离上次 API 请求至少一小时才在后台异步刷新，并更新 D1、内存和边缘缓存。D1 同时保存 ETag。跨 Worker 实例通过 D1 短租约合并刷新，单实例合并并发请求，边缘缓存 5 分钟，浏览器缓存 1 分钟。GitHub 限流或故障时遵守 Retry-After / X-RateLimit-Reset 并继续提供上次成功的列表；空结果和冷启动失败也记录一小时的刷新间隔，不会由不同用户重复拉取。客户端不能指定仓库或强制刷新上游。

可选地为实际部署的 Worker 设置 `GITHUB_RELEASE_TOKEN` secret，提高 GitHub API 配额；公开仓库读取无需 token。token 仅在 Worker 使用，不进入浏览器或响应。下载目录仅在官网部署中启用，开源自部署不包含官网路由或下载缓存运行代码。

macOS（`.dmg`）和 Linux（`.deb`、`.pkg.tar.gz`、`.AppImage`）安装包由 NSGo `build.installers: true` 生成；Windows（`-setup.exe`）在 `nsgo.yaml` 中配置 `skip_installers: [windows]`，统一由 `scripts/build-windows-installer.py` 调用 Inno Setup 6（LZMA2 固实压缩、支持中英文向导、Restart Manager 优雅关停与 `agent uninstall-skill` 卸载钩子）打包。CI 会挂载 DMG 验证应用和签名，在 Windows runner 上校验 Inno Setup 安装包与目标架构并执行 x64 真实静默安装/卸载冒烟检查，同时验证 Linux DEB 架构、GTK 依赖、桌面入口、Arch 包和 AppImage 标识。缺失任何安装包都会阻止发布。

## Signed native updates and the official R2 mirror

GitHub Releases is authoritative. The 18-file bundle check runs before signing. Cloudflare Workers deploy directly from source through the [setup wizard](https://goswarm.ai/docs/self-hosting/cloudflare).
The [draft job](../.github/workflows/ci.yml) adds `nsgo-update.yaml` when signing is enabled.
After manual publication the [distribution workflow](../.github/workflows/publish.yml)
calls the [mirror workflow](../.github/workflows/mirror-release.yml).
Publishing through the repository's own `GITHUB_TOKEN` would suppress the downstream release event.

| Setting | Location | Purpose |
| --- | --- | --- |
| `GOSWARM_UPDATE_PUBLIC_KEY` | Actions variable | Public Ed25519 key embedded in native release builds |
| `NSGO_UPDATES_KEY` | Actions secret | Matching signing key, available only to the signing step |
| `GOSWARM_RELEASE_BUCKET` | Actions variable and official site build environment | Name of a dedicated public R2 Standard bucket, such as `goswarm-releases`. Enables mirroring and the site's `RELEASES` binding |
| `CLOUDFLARE_ACCOUNT_ID` | Actions secret | Account containing that bucket |
| `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY` | Actions secrets | R2 S3 credentials scoped to object read and write in this bucket |

Run `go tool nsgo keygen` once in `clients/nsgo` in a private terminal.
Keep the secret out of source, build artifacts and logs. Preserve the key pair
across releases. Configure the website bucket at build time in the deployment
that serves goswarm.ai, including when it composes the site from a pinned
submodule. Both the hosted and standalone site builds use the same site code.
The Go and Worker self-hosted services need no account, bucket or update route.

### Public distribution

Connect the [R2 custom domain](https://developers.cloudflare.com/r2/buckets/public-buckets/)
`dl.goswarm.ai` before enabling the website binding. Keep the development
`r2.dev` URL disabled. Everything in this bucket is public by object name.
Store only published release files and public metadata here. Keep credentials
and signing keys separate. The website Worker only reads metadata.

Each tag has permanent URLs under `https://dl.goswarm.ai/releases/v<version>/`.
Third parties can fetch `catalog.json` and follow each asset's `mirror_url`
without a login, token or referrer. Each entry includes the original GitHub
`browser_download_url`, size and `sha256:` digest. The same directory contains
`SHA256SUMS` for checking downloaded files. Verify the digest against GitHub
or the signed native manifest before trusting a third-party copy.

Set a Cloudflare Cache Rule for `dl.goswarm.ai` paths starting with
`/releases/v` to make all package extensions eligible for cache. Respect
origin cache headers and avoid caching 404 responses during uploads.
Versioned objects have a one-year immutable TTL. Keep `/releases/latest/`
outside any long-lived cache rule. The feed can change and has a 60-second TTL.
The public domain handles single-connection downloads and HTTP byte ranges
directly. [Standard R2 egress is free](https://developers.cloudflare.com/r2/pricing/).
Cache misses can generate billable R2 reads and public URLs allow repeated
requests. Monitor Class B operations and Worker requests separately.

### Release and update behavior

- [Signing](../scripts/ci/updates.py) uses the final DMGs, Inno EXEs, Linux packages and persistently signed APK. NSGo signs the manifest with the application ID `ai.goswarm.app`, tag-specific GitHub URLs, sizes and SHA-256 digests. A configured public key requires its matching secret. Forks can leave both unset to keep update checks off. Previously installed builds without the updater need a manual upgrade.
- The draft job generates the GitHub changelog once and embeds its Markdown in the signed update manifest, omitting GitHub's trailing comparison link. GitHub and the website mirror return the notes in the update check itself. NSGo accepts up to 64 KiB per language. The desktop client and Android use NSGo's silent Find API. A failed automatic check retries after an hour.
- For a local UI preview build with `GOSWARM_UPDATE_PREVIEW=true ./scripts/build.sh macos_arm64 -installers=false`. In Settings → About select **Preview update flow**, then click **Update** at the bottom of the sidebar. This opt-in fixture is hidden on builds with a live feed. Its simulated download, install and restart never write packages or restart the application.
- [Mirroring](../scripts/ci/mirror_release.py) downloads only the release allowlist, checks all sizes and GitHub digests before writing, and keeps immutable objects under `releases/v<version>/`. The versioned catalog is written last and marks the files ready for the website. Only a fully mirrored, signed, current GitHub stable release can atomically replace `releases/latest/nsgo-update.yaml`. RCs have versioned files only. An unsigned release can be archived without advancing the signed feed.
- A mirror failure leaves the published GitHub release available. Run **Mirror published release to R2** manually with its existing tag to resume. Identical objects are skipped. For changed binaries publish a new version. Never reuse a published tag or overwrite conflicting mirror objects.
- [Native checks](../clients/nsgo/update_transport.go) try the GitHub latest release first on every check. The primary manifest request has a ten-second budget within NSGo's check timeout. A failed request, blocked redirect, incomplete response or non-manifest landing page falls back to `https://goswarm.ai/api/updates/nsgo-update.yaml`. NSGo checks signatures, previously accepted builds and downloaded package digests. A failed verification rejects the data. A package request that cannot start on GitHub retries the same version at `https://dl.goswarm.ai/releases/v<version>/<filename>`. Interrupted streams can resume on a subsequent request.
- The [official site mirror](../apps/site/lib/update-mirror.ts) reads `releases/latest/nsgo-update.yaml` from R2 and caches its unmodified bytes at the edge for 60 seconds. It supports GET, HEAD and ETag revalidation. A missing feed returns 404 and an unavailable binding returns 503. The separate `/api/releases` JSON catalog follows GitHub and may include previews. Both the catalog and the download page use public mirror links when the selected version is complete.
- Direct desktop and Android builds check the stable feed on launch or activation when due, normally daily. Downloads require user approval. iOS and Web do not use this feed.
- On Windows the [client](../clients/nsgo/update_setup_windows.go) uses the signed full setup package when the executable is in the writable directory registered by Inno Setup under the current user's `ai.goswarm.app_is1` entry. The [installer](../scripts/windows/goswarm.iss) waits up to ten seconds for the exiting process specified by `NSGO_RESTART_AFTER`. Only an explicit restart adds `/STARTAPP=1`. Installing on quit leaves the app closed. The version-specific `/download?release=v<version>` page remains available for manual downloads.
- The [client module](../clients/nsgo/go.mod) pins the Windows setup extension from `monkeyWie/nsgo` on the `goswarm/v0.8.0-inno` branch. Keep the original NSGo import path. Pin updates to a tested commit and remove the replacement when an upstream release provides the same installer support.
