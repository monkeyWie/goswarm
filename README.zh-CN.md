<div align="center">
  <img src="apps/site/app/icon.png" width="88" alt="">
  <h1>Goswarm</h1>
  <p>让多台电脑上的编程 Agent 一起工作，随时换个屏幕继续。</p>
  <p><a href="README.md">English</a> · <strong>简体中文</strong></p>
  <p><a href="https://goswarm.ai/zh-CN/download">下载应用</a> · <a href="https://goswarm.ai/web">网页版</a> · <a href="https://goswarm.ai/zh-CN/docs">使用文档</a> · <a href="https://github.com/monkeyWie/goswarm/releases">版本记录</a></p>
</div>

![Goswarm 桌面工作区中的项目会话、运行任务和手机布局检查](docs/images/workspace-zh-CN.png)

在 Mac 上让 Codex 实现功能，交给 Linux 工作站上的 Claude Code 审查，出门后用手机查看结果。项目、工具和执行权限都留在原来的电脑上。

## 核心功能

| | |
| --- | --- |
| **分配协作任务** | 为每位成员选择设备和模型，在会话里输入 `#` 就能邀请成员协作。 |
| **跟进多个项目** | 按项目整理会话，置顶重要任务，随时查看工作进度和待处理请求。 |
| **在手机上审查** | 查看代码差异、发送附件、处理审批，跟进远程终端的输出。 |
| **预览开发服务** | 打开已配对电脑上的开发页面，无需将本地端口暴露到公网。 |
| **选择连接方式** | 优先通过 P2P 直连，网络受限时可使用 Pro 加密中继，也可以自建服务。 |

支持 [Codex、Claude Code、Gemini CLI、Cursor、OpenCode、Pi 等工具](https://goswarm.ai/zh-CN/docs/agents)，也能[接入自定义 ACP Agent](https://goswarm.ai/zh-CN/docs/agents/acp)。

## 快速上手

1. 在运行 Agent 的电脑上[安装 Goswarm](https://goswarm.ai/zh-CN/download)，并登录需要使用的 Agent。
2. 打开项目，发起会话。需要远程使用时，从设备面板配对手机或[浏览器](https://goswarm.ai/web)。
3. 保持这台电脑上的应用运行，在已配对的设备中选中原会话即可继续。

[入门指南](https://goswarm.ai/zh-CN/docs/quick-start) · [设备配对](https://goswarm.ai/zh-CN/docs/guides/devices) · [官方套餐](https://goswarm.ai/zh-CN/pricing)

## 工作原理

桌面、移动端和网页共用 Go 与 NSGo 界面。主机通过原生接口或 ACP 调用本地 Agent。Go 服务或 Cloudflare Worker 负责设备发现、配对和信令。已配对设备之间的会话流量采用端到端加密，包括经由中继转发的流量。

[架构概览](https://goswarm.ai/zh-CN/docs/architecture) · [协议](docs/platform/protocol.md) · [隐私说明](https://goswarm.ai/zh-CN/docs/privacy)

## 自部署

在仓库根目录运行以下命令，启动使用 SQLite 的独立 Go 服务。

```sh
docker compose -f deploy/service/compose.yaml up -d --build
```

也可以部署到 Cloudflare，使用 Worker、D1 和 Durable Objects。

[![部署到 Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm)

将各设备的服务地址设为同一个地址。自部署无需 Goswarm 账号和订阅，基础设施和模型费用另计。[Go 部署指南](https://goswarm.ai/zh-CN/docs/self-hosting/go) · [Cloudflare 部署指南](https://goswarm.ai/zh-CN/docs/self-hosting/cloudflare)

## 参与开发

使用 `go.mod` 指定的 Go 版本、Node.js 24 和 pnpm 10.34.5。平台依赖、构建和验证方式见[贡献指南](CONTRIBUTING.md)和[工程文档](docs/engineering/README.md)。

## 许可

源代码按 [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE) 提供。第 2 条排除了 Anthropic、其关联方及其他指定主体。独立用户仍可为自身与 Anthropic 无关的用途使用 Claude Code。再分发时须保留许可声明和排除条款。
