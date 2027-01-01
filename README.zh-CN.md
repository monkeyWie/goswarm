<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="apps/site/public/studio/mark.svg">
    <img src="scripts/brand/mark.svg" width="42" height="42" align="absmiddle" alt="">
  </picture>
  Goswarm
</h1>

<p align="center">轻量级 Agent IDE，让不同电脑上的 Agent 在同一个会话里协作。</p>

<p align="center">
  <a href="https://github.com/monkeyWie/goswarm/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/monkeyWie/goswarm/ci.yml?branch=main&amp;style=flat-square&amp;label=CI"></a>
  <a href="go.mod"><img alt="Go 版本" src="https://img.shields.io/github/go-mod/go-version/monkeyWie/goswarm?style=flat-square"></a>
  <a href="LICENSE"><img alt="许可 MITNC-1.0" src="https://img.shields.io/badge/license-MITNC--1.0-6366f1?style=flat-square"></a>
</p>

<p align="center">
  <a href="https://goswarm.ai/zh-CN/download"><strong>下载</strong></a> ·
  <a href="https://goswarm.ai/web">打开网页版</a> ·
  <a href="https://goswarm.ai/zh-CN/docs/quick-start">快速开始</a> ·
  <a href="https://goswarm.ai/zh-CN/docs">文档</a> ·
  <a href="README.md">English</a>
</p>

[![三个 Agent 协同实现找回密码功能，Mac mini 和 Windows 11 验收通过，手机端正在输入远控指令](docs/images/workspace-zh-CN.png)](https://goswarm.ai/zh-CN)

## 特性

- **开箱即用**　支持 Codex、Claude Code、Antigravity、Pi 等[多款 Agent](https://goswarm.ai/zh-CN/docs/agents)。
- **Agent 协同**　在一个工作台里，让 Codex 出方案、Claude Code 写代码、Antigravity 优化性能。
- **设备互联**　让其他电脑成为 Agent 的运行环境。在 Mac 上开发，用一个会话就能在 Windows 和 Linux 上完成验收。
- **远程访问**　扫码或输入配对码，在手机、浏览器或另一台电脑上继续会话、查看 Diff、处理审批。
- **套餐与用量**　在一个面板查看各个 Agent 的剩余额度和重置时间，按设备、模型和会话追踪 Token 用量。
- **远程终端**　一个标签跑测试，另一个看日志。收起面板后进程继续运行。
- **端口转发**　用手机预览电脑上的 `localhost` 页面，开发端口无需对公网开放。
- **跨设备搜索**　用关键词查找多台电脑上的历史消息，按项目、设备或 Agent 筛选。
- **自研 P2P 引擎 [Qent](sdk/qent/README.md)**　原生支持 Cloudflare Workers 运行时，兼容 QUIC、TCP 和 WebRTC，按实测时延动态选路。直连与中继均采用端到端加密。

## 自托管

如需自行管理设备连接，可以将 Goswarm 连接服务一键部署到 Cloudflare Workers，也可以部署到自己的服务器上。服务提供设备配对、加密中继和 Web 控制台。

[![一键部署到 Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm)

[Cloudflare Worker](https://goswarm.ai/zh-CN/docs/self-hosting/cloudflare) · [Docker](https://goswarm.ai/zh-CN/docs/self-hosting/docker) · [VPS 独立部署](https://goswarm.ai/zh-CN/docs/self-hosting/go) · [连接客户端](https://goswarm.ai/zh-CN/docs/self-hosting/connect)

## 架构与开发

[![NSGo 客户端、Qent 连接、Agent 协同、设备互联、Provider 和本地存储](apps/site/public/studio/architecture.zh-CN.svg)](https://goswarm.ai/zh-CN/docs/architecture)

[本地开发](https://goswarm.ai/zh-CN/docs/contributing/development) · [接入新 Agent](https://goswarm.ai/zh-CN/docs/contributing/providers) · [连接协议](docs/platform/protocol.md) · [贡献指南](CONTRIBUTING.md) · [提交问题](https://github.com/monkeyWie/goswarm/issues) · [报告漏洞](SECURITY.md)

## 致谢

Goswarm 的许多核心功能都离不开以下开源项目。感谢每一位为这些项目编写代码、完善文档和持续维护的贡献者。

[NSGo](https://github.com/nsgo-dev/nsgo) · [Agent Client Protocol](https://agentclientprotocol.com/) · [ACP Go SDK](https://github.com/coder/acp-go-sdk) · [Pion WebRTC](https://github.com/pion/webrtc) · [quic-go](https://github.com/quic-go/quic-go) · [SQLite](https://sqlite.org/)

## 许可

[MIT + NO CLAUDE License (MITNC-1.0)](LICENSE) 不向 Anthropic 及第 2 条列明的其他主体授权。独立用户仍可为自身与 Anthropic 无关的用途使用 Claude Code。
