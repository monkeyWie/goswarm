<div align="center">
  <img src="apps/site/app/icon.png" width="88" alt="">
  <h1>Goswarm</h1>
  <p>Run coding agents on your computers. Pick up the work from any screen.</p>
  <p><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a></p>
  <p><a href="https://goswarm.ai/download">Download</a> · <a href="https://goswarm.ai/web">Web app</a> · <a href="https://goswarm.ai/docs">Documentation</a> · <a href="https://github.com/monkeyWie/goswarm/releases">Releases</a></p>
</div>

![Goswarm desktop workspace with active tasks and a mobile layout review](docs/images/workspace-en.png)

Start a change with Codex on your Mac, ask Claude Code on a Linux workstation to review it, and check the result from your phone. Your tools, projects and permissions stay on the computers where you set them up.

## What you can do

| | |
| --- | --- |
| **Coordinate agents** | Pick a model and a device for each member. Use `#` to bring a teammate into the conversation. |
| **Keep track of tasks** | Group sessions by project, pin important work and see which tasks need your input. |
| **Review on the go** | Inspect diffs, share attachments, respond to approvals and follow terminal output from another screen. |
| **Preview local services** | Open a development server running on a paired computer without exposing its port publicly. |
| **Choose your connection** | Connect directly when possible. Use encrypted relay on supported plans or run your own service. |

Goswarm works with [Codex, Claude Code, Gemini CLI, Cursor, OpenCode, Pi and more](https://goswarm.ai/docs/agents). You can also [connect an ACP agent](https://goswarm.ai/docs/agents/acp).

## Get started

1. [Install Goswarm](https://goswarm.ai/download) on the computer that runs your agents. Sign in to the agents you want to use.
2. Open a project and start a session. To work remotely, pair your phone or [browser](https://goswarm.ai/web) from the device panel.
3. Keep the host running. Select its session on the paired device to continue.

[Quick start](https://goswarm.ai/docs/quick-start) · [Device pairing](https://goswarm.ai/docs/guides/devices) · [Hosted plans](https://goswarm.ai/pricing)

## How it works

Desktop, mobile and web share a Go + NSGo interface. Hosts connect to local agents through native integrations or ACP. A Go server or Cloudflare Worker handles discovery, pairing and signaling. Paired devices encrypt session traffic end to end, including when a relay forwards it.

[Architecture](https://goswarm.ai/docs/architecture) · [Protocol](docs/platform/protocol.md) · [Privacy](https://goswarm.ai/docs/privacy)

## Self-hosting

Run the standalone Go service with SQLite from the repository root.

```sh
docker compose -f deploy/service/compose.yaml up -d --build
```

Alternatively, deploy the Worker with D1 and Durable Objects.

[![Deploy to Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm)

Set the same service address on every device. Self-hosting requires no Goswarm account or subscription. Infrastructure and model costs are separate. [Go setup](https://goswarm.ai/docs/self-hosting/go) · [Cloudflare setup](https://goswarm.ai/docs/self-hosting/cloudflare)

## Development

Use the Go version in `go.mod`, Node.js 24 and pnpm 10.34.5. See [Contributing](CONTRIBUTING.md) and the [engineering guide](docs/engineering/README.md) for platform requirements and build commands.

```sh
pnpm install --frozen-lockfile
pnpm check && pnpm test
GOWORK=off go test ./...
(cd clients/nsgo && GOWORK=off go test ./...)
```

## License

Goswarm is source-available under the [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE). Section 2 excludes Anthropic, PBC, its affiliates and other defined parties. Independent users may use Claude Code for their own non-Anthropic purposes. Redistributors must preserve the notices and exclusion.
