"use client";
import { useEffect, useRef } from "react";
import { useLocale } from "./locale";
import { localizeHref } from "../lib/i18n";
import { SiteShell } from "./site";
import { setupCinema } from "./cinema.mjs";
const agents = {
  "codex-app": "Codex",
  "claude-code": "Claude Code",
  gemini: "Gemini CLI",
  cursor: "Cursor",
  antigravity: "Antigravity",
  opencode: "OpenCode",
  zcode: "ZCode",
  "grok-build": "Grok Build",
  kiro: "Kiro",
  pi: "Pi",
  "deepseek-harness": "DeepSeek Harness",
  "muse-code": "Muse Code",
};
const features = [
  [
    "ports",
    "Globe",
    "点击链接，浏览远程站点",
    "Open a remote localhost",
    "在原生客户端点开会话里的 localhost，自动转发对应端口。即使服务跑在远端，手机上也能边看页面边提修改意见。",
    "Tap a localhost link in the native client. It forwards the remote port so you can preview a site and send feedback from your phone.",
  ],
  [
    "review",
    "GitCompareArrows",
    "逐行查看代码 Diff",
    "Review changes line by line",
    "点开这一轮的文件变更，查看增删行、语法高亮和完整上下文。选中相关代码，再让 Agent 追查。",
    "Open the file list for a turn. Compare added and removed lines with syntax highlighting and select the code you want the agent to investigate.",
  ],
  [
    "profile",
    "Command",
    "输入 #，点名你的专属 Agent",
    "Call a preset with #",
    "把设备、Agent、模型、思考强度和职责存为预设。下次输入 # 选中「Windows 回归测试」，就能直接安排工作。",
    "Save a device, agent, model, reasoning level and role. Next time, type # and choose your Windows regression tester.",
  ],
  [
    "usage",
    "Gauge",
    "集中看订阅用量",
    "Track subscriptions together",
    "把支持用量查询的 Agent 放在一处，看剩余额度和重置时间。一个工具快用完，就换另一个接着做。",
    "Compare remaining quotas and reset times across agents that report usage. Switch before a limit interrupts your task.",
  ],
  [
    "switch",
    "RefreshCw",
    "换个 Agent，接着聊",
    "Switch agents mid-task",
    "在当前项目切换 Agent，带上最近的文字对话开新会话，原会话仍然保留。无需从头复述需求。",
    "Start a new session in the same project with another agent and recent chat text for context. The original session stays available.",
  ],
  [
    "terminal",
    "SquareTerminal",
    "终端就在会话旁边",
    "A terminal next to your chat",
    "在桌面端打开项目终端，自己跑一遍命令，核对 Agent 的结果。多标签可以同时查看不同进程。",
    "Open a desktop terminal in your project to verify the agent’s work. Separate tabs let you follow several processes at once.",
  ],
];

export function Landing() {
  const locale = useLocale(),
    en = locale === "en";
  const path = (url: string) => localizeHref(url, locale);
  const container = useRef<HTMLDivElement>(null);
  useEffect(() => setupCinema(container.current!, en, features), [en]);
  return (
    <SiteShell>
      <div className="cinema" ref={container}>
        <main id="main">
          <section className="studio-hero">
            <div className="sky" aria-hidden="true"></div>
            <div className="orbit" aria-hidden="true">
              <div className="tile one">
                <img src="/studio/codex-app.svg" alt="" />
              </div>
              <div className="tile two">
                <img src="/studio/gemini.svg" alt="" />
              </div>
              <div className="tile three">
                <img src="/studio/claude-code.svg" alt="" />
              </div>
              <div className="tile four">
                <img src="/studio/cursor.svg" alt="" />
              </div>
            </div>
            <div className="pitch">
              <a href="#agents" className="tag">
                <span className="spark"></span>
                <span>
                  {en ? (
                    "12 built-in agents + custom ACP"
                  ) : (
                    <>已接入 12 款 Agent，支持自定义 ACP</>
                  )}
                </span>
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#ChevronRight" />
                </svg>
              </a>
              <h1>
                <span>{en ? "Your agents. " : <>让 Agent </>}</span>
                <em>{en ? "Every device." : <>跨设备协同</>}</em>
              </h1>
              <p>
                {en ? (
                  "Let Codex code on your Mac and Claude Code review on Linux. Pick up the same chat and approve requests on your phone."
                ) : (
                  <>
                    Mac 上的 Codex 写代码，Linux 上的 Claude&nbsp;Code 做审查。
                    <br />
                    电脑开工，手机同步进度、回复和审批。
                  </>
                )}
              </p>
              <div className="cta">
                <a href={path("/download")} className="btn primary">
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#Download" />
                  </svg>
                  <span>{en ? "Download goswarm" : <>下载 goswarm</>}</span>
                </a>
                <button className="btn ghost" data-sync="">
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#Play" />
                  </svg>
                  <span>{en ? "Watch sync" : <>看双端同步</>}</span>
                </button>
              </div>
            </div>
            <div className="duet">
              <video
                id="sync"
                muted
                playsInline
                loop
                aria-hidden="true"
              ></video>
              <button
                className="screens"
                data-sync=""
                aria-label={en ? "Enlarge demo" : "放大双端演示"}
              >
                <canvas width="1514" height="960"></canvas>
                <canvas width="500" height="960"></canvas>
              </button>
              <div className="cue">
                <button id="pause"></button>
                <span></span>
              </div>
            </div>
          </section>
          <section className="integrations wrap" id="agents">
            <h2>
              {en ? (
                "Keep your tools and subscriptions"
              ) : (
                <>继续用你熟悉的工具和订阅</>
              )}
            </h2>
            <div id="brands">
              {Object.entries(agents).map(([key, title]) => (
                <a
                  key={key}
                  href={path(
                    "/docs/agents/" + (key === "codex-app" ? "codex" : key),
                  )}
                >
                  <img src={"/studio/" + key + ".svg"} alt="" />
                  {title}
                </a>
              ))}
            </div>
            <a href={path("/docs/agents")} className="text-link">
              <span>{en ? "Connect an agent" : <>接入你的 Agent</>}</span>
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#ArrowUpRight" />
              </svg>
            </a>
          </section>
          <section className="wrap feature" id="swarm">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Workflow" />
                </svg>
                {en ? "Agent Swarm" : "Agent 协同"}
              </div>
              <h2>
                {en ? (
                  "Give your agents one brief."
                ) : (
                  <>
                    一条指令，
                    <br />
                    多台电脑同时开工。
                  </>
                )}
              </h2>
              <p>
                {en ? (
                  "Ask Codex on your Mac to fix a bug. Let Claude Code review the change while Gemini CLI runs tests on Linux. See who needs approval and get the results in the original chat."
                ) : (
                  <>
                    让 Mac 上的 Codex 改代码，Claude Code 做审查，Linux 上的
                    Gemini CLI
                    同时跑测试。谁在等审批、哪步已完成，结果都回到发起任务的会话。
                  </>
                )}
              </p>
              <p>
                {en ? (
                  "Work on one computer or several. Run tasks in parallel or in order, with each agent using its own tools."
                ) : (
                  <>
                    只有一台电脑也能用。不同 Agent
                    可以并行开工，也可以等上一步完成再接手。
                  </>
                )}
              </p>
              <button className="text-link" data-demo="0">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Play" />
                </svg>
                <span>{en ? "Watch the handoff" : <>看任务如何交接</>}</span>
              </button>
            </div>
            <button
              className="film"
              data-film="swarm"
              aria-label={en ? "Expand demo" : "放大演示"}
            >
              <video muted playsInline loop preload="none"></video>
            </button>
          </section>
          <section className="wrap feature flip" id="link">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Cable" />
                </svg>
                {en ? "Device Link" : "设备互联"}
              </div>
              <h2>
                {en ? (
                  "Send the build. Get the logs."
                ) : (
                  <>
                    远程运行命令，
                    <br />
                    把日志带回来。
                  </>
                )}
              </h2>
              <p>
                {en ? (
                  "Ask an agent to transfer a build, run a command on a paired machine and fetch the log. Check progress, file checksums and exit codes in the conversation."
                ) : (
                  <>
                    告诉 Agent 把安装包发到已配对的 Linux
                    测试机，运行版本检查，再取回日志。传输进度、文件校验和命令退出码，都在这段会话里。
                  </>
                )}
              </p>
              <p>
                {en ? (
                  "Give each target computer separate permission for Device Link, independent of Agent Swarm."
                ) : (
                  <>设备互联按目标电脑单独授权，和 Agent 协同分开控制。</>
                )}
              </p>
              <button className="text-link" data-demo="9">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Play" />
                </svg>
                <span>{en ? "See a transfer" : <>看一次跨设备传输</>}</span>
              </button>
            </div>
            <button
              className="film"
              data-film="link"
              aria-label={en ? "Expand demo" : "放大演示"}
            >
              <video muted playsInline loop preload="none"></video>
            </button>
          </section>
          <section className="wrap feature" id="search">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#ScanLine" />
                </svg>
                <span>{en ? "Session search" : <>跨设备会话搜索</>}</span>
              </div>
              <h2>
                {en ? (
                  "Find the chat from a few words."
                ) : (
                  <>
                    只记得一句话，
                    <br />
                    也能找回那次会话。
                  </>
                )}
              </h2>
              <p>
                {en ? (
                  "Was it Codex on your Mac or Claude Code on Linux? Search for “double tap” across devices, projects and agents. Expand a result and jump straight to your original message."
                ) : (
                  <>
                    上次说「重复下单」，是在 Mac 上问的 Codex，还是在 Linux
                    上问的 Claude Code？搜这四个字就能跨设备、跨 Agent
                    找到相关会话。展开匹配片段，点一下就回到原话。
                  </>
                )}
              </p>
              <p>
                {en ? (
                  "Search titles and your own loaded messages, including cached messages from offline devices. Narrow results by device, project or agent."
                ) : (
                  <>
                    可搜会话标题和本端已加载的本人消息。设备离线时，本地缓存照样能搜。还能按设备、项目或
                    Agent 筛选。
                  </>
                )}
              </p>
              <div className="steps">
                <button data-step="results">
                  {en ? "Search all" : <>搜索全部</>}
                </button>
                <button data-step="expanded">
                  {en ? "Show matches" : <>展看片段</>}
                </button>
                <button data-step="located">
                  {en ? "Jump to message" : <>定位原话</>}
                </button>
                <button data-step="filtered">
                  {en ? "Linux only" : <>只看 Linux</>}
                </button>
              </div>
            </div>
            <button
              className="film"
              data-film="search"
              aria-label={en ? "Expand demo" : "放大演示"}
            >
              <video muted playsInline loop preload="none"></video>
            </button>
          </section>
          <section className="wrap feature flip" id="remote">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Laptop" />
                </svg>
                <span>{en ? "Remote access" : <>远程设备管理</>}</span>
              </div>
              <h2>
                {en ? (
                  "Leave your desk. Keep the session."
                ) : (
                  <>
                    离开工位，
                    <br />
                    会话还在手里。
                  </>
                )}
              </h2>
              <p>
                {en ? (
                  "Pair a computer by QR code or device ID. Browse projects, start a session, send files and approve requests from a phone or browser. The agent keeps running on its own machine."
                ) : (
                  <>
                    用二维码或设备编号配对电脑。手机、浏览器都能按项目查找会话、新建任务、发送附件和处理审批。Agent
                    继续在原来的电脑上运行。
                  </>
                )}
              </p>
              <p>
                {en ? (
                  "Open a terminal on the project machine, manage trusted devices and revoke access when needed."
                ) : (
                  <>
                    需要亲自排查时，直接打开项目所在电脑的终端。已授权的设备随时可以撤销。
                  </>
                )}
              </p>
              <a href={path("/docs/guides/devices")} className="text-link">
                <span>
                  {en ? "Pair your first device" : <>配对第一台设备</>}
                </span>
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#ArrowUpRight" />
                </svg>
              </a>
            </div>
            <button
              className="film"
              data-film="remote"
              aria-label={en ? "Expand demo" : "放大演示"}
            >
              <video muted playsInline loop preload="none"></video>
            </button>
          </section>
          <section className="wrap feature" id="terminal">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#SquareTerminal" />
                </svg>
                <span>{en ? "Remote terminal" : <>远程终端</>}</span>
              </div>
              <h2>
                {en ? (
                  "Run the tests yourself. From your phone."
                ) : (
                  <>
                    手机上敲命令，
                    <br />
                    远端电脑跑测试。
                  </>
                )}
              </h2>
              <p>
                {en ? (
                  "Open More → Terminal in a mobile session. Start in the project directory on your paired computer, run the checkout tests and read the output alongside the chat."
                ) : (
                  <>
                    想亲自验证 Agent 的修复？在手机会话里点「更多 →
                    终端」，就能在已授权的远程电脑上打开项目目录。跑一次回归测试，输出就在对话下方。
                  </>
                )}
              </p>
              <p>
                {en ? (
                  "Keep logs open in one tab and run commands in another. Collapse the panel to chat, then reopen it to check progress."
                ) : (
                  <>
                    一个标签追日志，另一个跑命令。收起终端回去聊天，进程继续运行，随时展开看结果。
                  </>
                )}
              </p>
              <button className="text-link" data-picture="terminal">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Maximize2" />
                </svg>
                <span>
                  {en ? "See the mobile terminal" : <>查看手机端终端</>}
                </span>
              </button>
            </div>
            <button
              className="film"
              data-film="console"
              aria-label={en ? "Expand demo" : "放大演示"}
            >
              <video muted playsInline loop preload="none"></video>
            </button>
          </section>
          <section className="connect" id="connection">
            <div className="wrap">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#ShieldCheck" />
                </svg>
                P2P
              </div>
              <h2>
                {en ? (
                  "A direct line between your devices."
                ) : (
                  <>设备之间，优先直连。</>
                )}
              </h2>
              <p>
                {en ? (
                  "Native clients try QUIC and TCP in parallel. Browsers use WebRTC. If a network blocks direct connections, Pro switches to encrypted relay."
                ) : (
                  <>
                    原生客户端并行尝试 QUIC 和 TCP，浏览器使用
                    WebRTC。无法直连时，Pro 可自动切换到加密中继。
                  </>
                )}
              </p>
              <button
                className="film"
                data-film="connection"
                aria-label={en ? "Expand demo" : "放大演示"}
              >
                <video muted playsInline loop preload="none"></video>
              </button>
              <div className="route">
                <div>
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#LockKeyhole" />
                  </svg>
                  <strong>
                    {en ? "End-to-end encryption" : <>端到端加密</>}
                  </strong>
                  <p>
                    {en ? (
                      "Your devices hold the keys. Even the relay cannot read your conversations."
                    ) : (
                      <>
                        密钥由设备持有。即使经过中继，服务器也读不到对话内容。
                      </>
                    )}
                  </p>
                </div>
                <div>
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#RefreshCw" />
                  </svg>
                  <strong>
                    {en ? "Reconnect and resume" : <>断线后继续</>}
                  </strong>
                  <p>
                    {en ? (
                      "Read cached messages while offline. Reconnect to see how the task progressed."
                    ) : (
                      <>
                        网络中断时先看本地缓存。重新连上，就能跟进任务的新进展。
                      </>
                    )}
                  </p>
                </div>
              </div>
            </div>
          </section>
          <section className="wrap feature" id="hosting">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Server" />
                </svg>
                {en ? "Self-hosted" : "自部署"}
              </div>
              <h2>
                {en ? "Run the service yourself." : <>服务也能自己掌管。</>}
              </h2>
              <p>
                {en ? (
                  "Run the open-source service on your server or Cloudflare. Enter one address on your devices. No goswarm account, subscription or commercial device limits."
                ) : (
                  <>
                    把开源服务部署到自己的服务器或
                    Cloudflare。客户端填入同一个服务地址就能配对。无需注册
                    goswarm 账号，没有平台订阅和商业设备数限制。
                  </>
                )}
              </p>
              <a href={path("/docs/self-hosting")} className="text-link">
                <span>{en ? "Read the setup guide" : <>查看部署指南</>}</span>
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#ArrowUpRight" />
                </svg>
              </a>
            </div>
            <div className="setup">
              <div className="tabs">
                <button data-deploy="docker" aria-pressed="true">
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#SquareTerminal" />
                  </svg>
                  Docker
                </button>
                <button data-deploy="worker" aria-pressed="false">
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#Cloud" />
                  </svg>
                  Cloudflare
                </button>
              </div>
              <div id="docker">
                <button
                  className="film"
                  data-film="hosting"
                  aria-label={en ? "Expand demo" : "放大演示"}
                >
                  <video muted playsInline loop preload="none"></video>
                </button>
                <p>
                  {en ? (
                    "Run from the root of the open-source repository. The Go server includes SQLite, discovery, a relay and the web client."
                  ) : (
                    <>
                      在开源仓库根目录运行。Go 服务内置
                      SQLite、设备发现、中继和网页端。
                    </>
                  )}
                </p>
                <pre>
                  <code>
                    docker compose -f deploy/service/compose.yaml up -d --build
                  </code>
                </pre>
                <button id="copy" className="text-link">
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#Copy" />
                  </svg>
                  <span>{en ? "Copy command" : <>复制命令</>}</span>
                </button>
                <span role="status" id="copied"></span>
              </div>
              <div id="worker" hidden>
                <p>
                  {en ? (
                    "Deploy the Worker with D1 and Durable Objects. Use the returned service URL on your devices. Cloudflare quotas and fees may apply."
                  ) : (
                    <>
                      用 Workers、D1 和 Durable Objects
                      运行服务，把部署得到的地址填到各台设备。用量与费用按
                      Cloudflare 规则计算。
                    </>
                  )}
                </p>
                <a
                  href="https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm"
                  className="text-link"
                >
                  Deploy to Cloudflare{" "}
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#ArrowUpRight" />
                  </svg>
                </a>
              </div>
            </div>
          </section>
          <section className="tools wrap" id="tools">
            <div className="label">
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#Layers" />
              </svg>
              <span>{en ? "Inside the workspace" : <>工作台细节</>}</span>
            </div>
            <h2>
              {en ? (
                "Everything around the prompt."
              ) : (
                <>写完提示词，才刚刚开始。</>
              )}
            </h2>
            <div className="workbench">
              <div id="tool-list">
                {features.map(
                  ([id, glyph, zh, name, detail, description], i) => (
                    <div key={id}>
                      <button
                        aria-expanded={i === 0}
                        aria-controls={"tool-" + i}
                      >
                        <svg aria-hidden="true">
                          <use href={"/studio/icons.svg#" + glyph} />
                        </svg>
                        <span>{en ? name : zh}</span>
                        <svg aria-hidden="true">
                          <use href="/studio/icons.svg#ChevronRight" />
                        </svg>
                      </button>
                      <p id={"tool-" + i} hidden={i !== 0}>
                        {en ? description : detail}
                      </p>
                    </div>
                  ),
                )}
              </div>
              <button
                className="film"
                data-film="ports"
                aria-label={en ? "Expand demo" : "放大演示"}
              >
                <video muted playsInline loop preload="none"></video>
              </button>
            </div>
          </section>
          <section className="metrics wrap">
            <div className="label">
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#Gauge" />
              </svg>
              <span>{en ? "Native UI" : <>原生界面</>}</span>
            </div>
            <h2>
              {en ? (
                "A small download. A fast start."
              ) : (
                <>轻装上阵，打开就用。</>
              )}
            </h2>
            <p>
              {en ? (
                "Native views power the desktop and mobile workspace. WebViews are reserved for web content such as site previews."
              ) : (
                <>
                  桌面和移动工作台使用原生视图，无需 WebView
                  加载主界面。网页预览等 Web 内容才使用 WebView。
                </>
              )}
            </p>
            <dl>
              <div>
                <dt>
                  10.42 <small>MiB</small>
                </dt>
                <dd>{en ? "macOS arm64 DMG" : <>macOS arm64 安装包</>}</dd>
              </div>
              <div>
                <dt>
                  54.3 <small>MiB</small>
                </dt>
                <dd>{en ? "Idle physical memory" : <>空闲物理内存</>}</dd>
              </div>
              <div>
                <dt>
                  774 <small>ms</small>
                </dt>
                <dd>
                  {en ? (
                    "Median time to first window"
                  ) : (
                    <>新进程到窗口可见的中位数</>
                  )}
                </dd>
              </div>
            </dl>
            <a
              href={path("/docs/architecture/performance")}
              className="footnote"
            >
              <span>
                {en ? (
                  "Apple M5 · macOS 26.6 · 1.0.0-dev.20261125.11 · Five launches of a demo workspace, excluding agent startup and network time."
                ) : (
                  <>
                    Apple M5 · macOS 26.6 · 1.0.0-dev.20261125.11 ·
                    隔离工作区启动五次，不含 Agent 启动和远程连接。
                  </>
                )}
              </span>
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#ArrowUpRight" />
              </svg>
            </a>
          </section>
          <section className="final">
            <img width="60" src="/studio/mark.svg" alt="" />
            <h2>
              {en ? (
                "Put your agents to work together."
              ) : (
                <>让你的 Agent 一起工作。</>
              )}
            </h2>
            <div className="cta">
              <a className="btn primary" href={path("/download")}>
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Download" />
                </svg>
                <span>{en ? "Download goswarm" : <>下载 goswarm</>}</span>
              </a>
              <a className="btn ghost" href={path("/web")}>
                <span>{en ? "Open web app" : <>打开网页版</>}</span>
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#ArrowUpRight" />
                </svg>
              </a>
            </div>
            <p>
              macOS &nbsp; Windows &nbsp; Linux &nbsp; iOS &nbsp; Android &nbsp;
              Web
            </p>
          </section>
        </main>
        <div className="note">
          {en ? (
            "Demos use simulated data and edited client captures. Deployment output is illustrative."
          ) : (
            <>演示使用模拟数据与客户端画面剪辑，部署输出为示例。</>
          )}
        </div>
        <dialog>
          <div className="modal-head">
            <span id="modal-title"></span>
            <button
              className="icon"
              id="close"
              aria-label={en ? "Close" : "关闭"}
            >
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#X" />
              </svg>
            </button>
          </div>
          <div id="screening"></div>
          <div className="note">
            {en ? "Simulated data · Edited playback" : <>模拟数据 · 剪辑回放</>}
          </div>
        </dialog>
      </div>
    </SiteShell>
  );
}
