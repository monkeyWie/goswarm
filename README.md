<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="apps/site/public/studio/mark.svg">
    <img src="scripts/brand/mark.svg" width="42" height="42" align="absmiddle" alt="">
  </picture>
  Goswarm
</h1>

<p align="center">A lightweight Agent IDE that brings agents from multiple computers into one session.</p>

<p align="center">
  <a href="https://github.com/monkeyWie/goswarm/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/monkeyWie/goswarm/ci.yml?branch=main&amp;style=flat-square&amp;label=CI"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/monkeyWie/goswarm?style=flat-square"></a>
  <a href="LICENSE"><img alt="License MITNC-1.0" src="https://img.shields.io/badge/license-MITNC--1.0-6366f1?style=flat-square"></a>
</p>

<p align="center">
  <a href="https://goswarm.ai/download"><strong>Download</strong></a> ·
  <a href="https://goswarm.ai/web">Open in web</a> ·
  <a href="https://goswarm.ai/docs/quick-start">Quick start</a> ·
  <a href="https://goswarm.ai/docs">Docs</a> ·
  <a href="README.zh-CN.md">中文</a>
</p>

[![Three agents build a password reset flow, tests pass on Mac mini and Windows 11, and a follow-up command is drafted on the phone](docs/images/workspace-en.png)](https://goswarm.ai/)

## Features

- **Ready out of the box** — Use Codex, Claude Code, Antigravity, Pi and [other agents](https://goswarm.ai/docs/agents).
- **Agent Swarm** — Codex plans, Claude Code builds and Antigravity tunes performance in one workspace.
- **Device Link** — Develop on your Mac. Have your agent test both Windows and Linux builds from one chat.
- **Remote access** — Scan a QR code or enter a pairing code to resume your session on another device.
- **Plans and usage** — Check agent quotas and reset times in one panel. Track token usage by device, model or session.
- **Remote terminal** — Run tests and follow logs in separate tabs. Both keep running when you hide the panel.
- **Port forwarding** — Preview `localhost` on your phone without opening a public port.
- **Cross-device search** — Search messages across computers and filter by project, device or agent.
- **[Qent](sdk/qent/README.md), our P2P engine** — Qent runs natively on Cloudflare Workers, supports QUIC, TCP and WebRTC, and selects routes based on measured latency. Direct and relayed connections are end-to-end encrypted.

## Self-hosting

To manage device connections yourself, deploy Goswarm’s connection service to Cloudflare Workers in one click or run it on your own server. It provides device pairing, encrypted relay and a web console.

[![Deploy to Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm)

[Cloudflare Worker](https://goswarm.ai/docs/self-hosting/cloudflare) · [Docker](https://goswarm.ai/docs/self-hosting/docker) · [Standalone VPS](https://goswarm.ai/docs/self-hosting/go) · [Connect your devices](https://goswarm.ai/docs/self-hosting/connect)

## Architecture and development

[![NSGo clients, Qent connections, Agent Swarm, Device Link, providers and local storage](apps/site/public/studio/architecture.en.svg)](https://goswarm.ai/docs/architecture)

[Local development](https://goswarm.ai/docs/contributing/development) · [Add an agent](https://goswarm.ai/docs/contributing/providers) · [Protocol](docs/platform/protocol.md) · [Contributing](CONTRIBUTING.md) · [Issues](https://github.com/monkeyWie/goswarm/issues) · [Report a vulnerability](SECURITY.md)

## Credits

Many of Goswarm’s core features rely on the open source projects below. Thank you to everyone who builds, documents and maintains these projects.

[NSGo](https://github.com/nsgo-dev/nsgo) · [Agent Client Protocol](https://agentclientprotocol.com/) · [ACP Go SDK](https://github.com/coder/acp-go-sdk) · [Pion WebRTC](https://github.com/pion/webrtc) · [quic-go](https://github.com/quic-go/quic-go) · [SQLite](https://sqlite.org/)

## License

The [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE) excludes Anthropic and the other parties defined in Section 2. Independent users may use Claude Code for their own non-Anthropic purposes.
