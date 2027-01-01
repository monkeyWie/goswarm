"use client";
import { DockerCommand } from "./docker-command";
import { SwarmIcon } from "./swarm-icon";
import { useEffect, useState } from "react";
import { useLocale } from "./locale";
import { homeFaq } from "../lib/home-faq";
import { localizeHref } from "../lib/i18n";
import { SiteShell } from "./site";
import { Example, Showcase } from "./home-showcase";
import { PlatformIcon, type PlatformIconName } from "./platform-icon";
import {
  ArrowRight,
  ChevronDown,
  Plus,
  Download,
  Hand,
  Layers,
  Maximize2,
  Minimize2,
} from "lucide-react";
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
] as const;

function Hero() {
  const locale = useLocale();
  const en = locale === "en";
  const path = (url: string) => localizeHref(url, locale);
  const [platform, setPlatform] = useState<PlatformIconName>();
  useEffect(() => {
    const ua = navigator.userAgent;
    if (/Android/.test(ua)) setPlatform("android");
    else if (
      /iPhone|iPad|iPod/.test(ua) ||
      (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1)
    )
      setPlatform("ios");
    else if (/Macintosh/.test(ua)) setPlatform("macos");
    else if (/Windows/.test(ua)) setPlatform("windows");
    else if (/Linux/.test(ua)) setPlatform("linux");
  }, []);
  const names = {
    macos: "Mac",
    windows: "Windows",
    linux: "Linux",
    ios: "iOS",
    android: "Android",
    web: "Web",
  };
  return (
    <section className="studio-hero">
      <div className="sky" aria-hidden="true"></div>
      <div className="orbit" aria-hidden="true">
        <div className="tile one">
          <img src="/studio/codex-app.svg" alt="" />
        </div>
        <div className="tile two">
          <img src="/studio/antigravity.svg" alt="" />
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
          <span className="spark" />
          {en
            ? "A lightweight Agent IDE, ready out of the box"
            : "开箱即用的轻量级 Agent IDE"}
          <svg aria-hidden="true">
            <use href="/studio/icons.svg#ChevronRight" />
          </svg>
        </a>
        <h1>Go Swarm it.</h1>
        <p>
          {en
            ? "Open a project. Start with Codex, Claude Code or Pi."
            : "打开项目，直接用 Codex、Claude Code 或 Pi。"}
          <br />
          {en
            ? "Bring in other agents or pick up on another device."
            : "需要时，让 Agent 分工，换台设备也能接着做。"}
        </p>
        <div className="cta">
          <a
            href={path("/download") + (platform ? "#" + platform : "")}
            className="btn primary"
          >
            {platform ? <PlatformIcon platform={platform} /> : <Download />}
            {platform
              ? platform === "ios"
                ? en
                  ? "Get iOS build"
                  : "获取 iOS 版"
                : en
                  ? "Download for " + names[platform]
                  : "下载 " + names[platform] + " 版"
              : en
                ? "Download Goswarm"
                : "下载 Goswarm"}
          </a>
          <a className="btn ghost" href="/web">
            {en ? "Open in web" : "打开网页版"}
          </a>
        </div>
        <a className="all-downloads" href={path("/download")}>
          {en ? "All platforms" : "所有平台下载"}
          <ArrowRight aria-hidden="true" />
        </a>
      </div>
      <Showcase />
      <div className="metrics">
        <dl>
          <div>
            <dt>{en ? "Mac download" : "Mac 安装包"}</dt>
            <dd>
              14.7 <small>MiB</small>
            </dd>
          </div>
          <div>
            <dt>{en ? "Idle memory" : "空闲内存"}</dt>
            <dd>
              49.5 <small>MiB</small>
            </dd>
          </div>
          <div>
            <dt>{en ? "Cold start" : "冷启动时间"}</dt>
            <dd>
              0.4 <small>s</small>
            </dd>
          </div>
        </dl>
        <a href={path("/docs/architecture/performance")}>
          {en ? "Measured on a MacBook Pro with M5" : "MacBook Pro M5 实测"}
        </a>
      </div>
    </section>
  );
}

function Architecture() {
  const en = useLocale() === "en";
  const [zoom, setZoom] = useState(false);
  const title = en ? "Architecture" : "技术架构";
  return (
    <section className="wrap architecture" id="architecture">
      <div className="label">
        <Layers />
        {title}
      </div>
      <h2>
        {en ? "Agents run on your computer." : "Agent 在你的电脑上运行。"}
      </h2>
      <div
        className="architecture-canvas"
        data-zoom={zoom}
        tabIndex={zoom ? 0 : undefined}
        role="group"
        aria-label={title}
      >
        <img
          loading="lazy"
          width={1200}
          height={492}
          src={
            en
              ? "/studio/architecture.en.svg"
              : "/studio/architecture.zh-CN.svg"
          }
          alt={
            en
              ? "The NSGo client connects locally or through encrypted Qent links. Goswarm Core coordinates agents with Agent Swarm and controls paired computers and transfers files with Device Link. A shared provider interface connects Codex, Claude Code, Pi and ACP. Each side uses SQLite."
              : "NSGo 控制端通过本机调用或 Qent 加密连接访问 Goswarm Core。Agent Swarm 负责多 Agent 分工，Device Link 支持远程控制与文件传输。统一 Provider 接入 Codex、Claude Code、Pi 与 ACP，两端使用 SQLite。"
          }
        />
      </div>
      <button aria-pressed={zoom} onClick={() => setZoom(!zoom)}>
        {zoom ? <Minimize2 /> : <Maximize2 />}
        {zoom
          ? en
            ? "Fit to width"
            : "查看全图"
          : en
            ? "Zoom in"
            : "放大查看"}
      </button>
    </section>
  );
}

export function Landing() {
  const locale = useLocale(),
    en = locale === "en";
  const path = (url: string) => localizeHref(url, locale);
  const [tool, selectTool] = useState(0);
  const [pairing, startPairing] = useState(0);
  const [hosting, setHosting] = useState<"worker" | "docker" | "vps">("worker");
  return (
    <SiteShell>
      <div className="cinema">
        <main id="main">
          <Hero />
          <section className="integrations wrap" id="agents">
            <h2>
              {en ? (
                "Bring your agents and subscriptions"
              ) : (
                <>沿用你熟悉的 Agent 和订阅</>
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
          <section className="wrap feature flip" id="swarm">
            <div className="words">
              <div className="label">
                <SwarmIcon />
                {en ? "Agent Swarm" : "Agent 协同"}
              </div>
              <h2>
                {en ? (
                  "Multiple agents. One workspace."
                ) : (
                  <>
                    多个 Agent，
                    <br />
                    一个工作台。
                  </>
                )}
              </h2>
              <p>
                {en
                  ? "Have Codex plan the feature, Claude Code build it and Antigravity optimize performance."
                  : "让 Codex 出方案，Claude Code 实现功能，Antigravity 优化性能。"}
              </p>
              <p>
                {en
                  ? "Whether your agents run on one computer or several, you can assign tasks, follow progress and review changes in one place."
                  : "无论 Agent 运行在一台还是多台电脑上，你都能在一个工作台里分配任务、跟进进度、审查改动。"}
              </p>
            </div>
            <Example kind="swarm" title={en ? "Agent Swarm" : "Agent 协同"} />
          </section>
          <section className="wrap feature" id="link">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Cable" />
                </svg>
                {en ? "Device Link" : "设备互联"}
              </div>
              <h2>
                {en ? (
                  "One agent. Many environments."
                ) : (
                  <>
                    一个 Agent，
                    <br />
                    多套运行环境。
                  </>
                )}
              </h2>
              <p>
                {en
                  ? "Install your agent once. It can use the operating system and tools on every computer you authorize in Goswarm."
                  : "Agent 只需安装在开发机上，就能直接使用其他已授权电脑的系统和工具。"}
              </p>
              <p>
                {en
                  ? "Develop on your Mac. In one chat, ask your agent to test the Windows and Linux builds on their target machines and report which tests passed."
                  : "在 Mac 上开发，发布前只需一个会话，就能让 Agent 分别在 Windows 和 Linux 上跑验收测试，告诉你哪些测试通过了。"}
              </p>
              <a className="text-link" href={path("/docs/guides/device-link")}>
                {en ? "Device Link guide" : "查看设备互联指南"}
                <ArrowRight aria-hidden="true" />
              </a>
            </div>
            <Example kind="link" title={en ? "Device Link" : "设备互联"} />
          </section>
          <section className="wrap feature flip" id="remote">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Laptop" />
                </svg>
                <span>{en ? "Remote Access" : "远程访问"}</span>
              </div>
              <h2>
                {en ? (
                  "Like remote desktop for your agents."
                ) : (
                  <>
                    连上你的 Agent，
                    <br />
                    像用远程桌面一样简单。
                  </>
                )}
              </h2>
              <p>
                {en
                  ? "Your agent keeps running on its original computer. Pick up the same chat on another device to check progress, reply or approve commands."
                  : "Agent 留在原电脑上运行。换台设备也能打开同一段会话，看进度、回消息、审批命令。"}
              </p>
              <p>
                {en
                  ? "Enter the pairing code on another computer or in a browser, or scan the QR code with your phone. Approve the connection on the host."
                  : "在另一台电脑或浏览器里输入配对码，用手机也可以直接扫码。原电脑确认后即可连接。"}
              </p>
              <div className="pair-actions">
                <button
                  type="button"
                  className="sample-action"
                  onClick={() => startPairing((n) => n + 1)}
                >
                  <Hand />
                  {en ? "Try pairing" : "试试配对"}
                </button>
                <a href={path("/docs/guides/devices")} className="text-link">
                  <span>{en ? "How to connect" : "查看连接指南"}</span>
                  <svg aria-hidden="true">
                    <use href="/studio/icons.svg#ArrowUpRight" />
                  </svg>
                </a>
              </div>
            </div>
            <Example
              key={pairing}
              startManually={pairing > 0}
              kind="remote"
              title={en ? "Pair a computer" : "配对电脑"}
            />
          </section>
          <section className="wrap feature" id="usage">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Gauge" />
                </svg>
                {en ? "Plans and usage" : "套餐与用量"}
              </div>
              <h2>
                {en ? (
                  "Multiple plans. One panel."
                ) : (
                  <>
                    多个套餐，
                    <br />
                    一个面板。
                  </>
                )}
              </h2>
              <p>
                {en
                  ? "How much Codex quota is left? When does Claude Code reset? Check remaining limits and reset times for your agents side by side."
                  : "Codex 还剩多少额度？Claude Code 什么时候重置？打开一个面板，就能看清各个 Agent 的套餐和剩余额度。"}
              </p>
              <p>
                {en
                  ? "Track token usage across your computers over the past 52 weeks. Pick a day to see which agents, models and sessions used the most."
                  : "一张热力图汇总多台电脑近 52 周的 Token 用量。点开某一天，就能看出哪个 Agent、哪个模型、哪段会话用得最多。"}
              </p>
            </div>
            <Example
              kind="usage"
              title={
                en
                  ? "Agent quotas and token usage"
                  : "Agent 套餐额度与 Token 用量"
              }
            />
          </section>
          <section className="wrap feature flip" id="terminal">
            <div className="words">
              <div className="label">
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#SquareTerminal" />
                </svg>
                {en ? "Remote Terminal" : "远程终端"}
              </div>
              <h2>
                {en ? (
                  "Run the tests from wherever you are."
                ) : (
                  <>
                    换台设备，
                    <br />
                    照样能跑测试。
                  </>
                )}
              </h2>
              <p>
                {en
                  ? "Want to check your agent’s fix? Open the terminal in the chat and run npm test in the project directory on your paired computer."
                  : "想亲自验证 Agent 的修复？在会话里打开终端，输入 npm test，测试就在已配对电脑的项目目录里运行。"}
              </p>
              <p>
                {en
                  ? "Keep logs open in one tab and run commands in another. Collapse the terminal to chat without stopping the process."
                  : "一个标签看日志，另一个跑命令。收起终端回去聊天，进程继续运行，随时展开看结果。"}
              </p>
              <a className="text-link" href={path("/docs/guides/terminal")}>
                {en ? "Remote terminal guide" : "查看终端指南"}
                <ArrowRight aria-hidden="true" />
              </a>
            </div>
            <Example
              kind="terminal"
              phone
              title={en ? "Remote terminal on Mac" : "Mac 远程终端"}
            />
          </section>
          <section className="tools wrap" id="tools">
            <h2>
              {en ? "More tools, when you need them." : "更多工具，随用随开。"}
            </h2>{" "}
            <div className="workbench">
              <div id="tool-list">
                {features.map(
                  ([id, glyph, zh, name, detail, description], i) => (
                    <div key={id}>
                      <button
                        aria-expanded={i === tool}
                        onClick={() => selectTool(i)}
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
                      <p id={"tool-" + i} hidden={i !== tool}>
                        {en ? description : detail}
                      </p>
                    </div>
                  ),
                )}
              </div>
              <Example
                kind={features[tool][0]}
                key={tool}
                title={features[tool][en ? 3 : 2]}
              />
            </div>
          </section>
          <details className="extra wrap" name="more-features">
            <summary>
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#ScanLine" />
              </svg>
              {en ? "Search across devices" : "跨设备搜索会话"}
              <ChevronDown />
            </summary>
            <section className="wrap feature" id="search">
              <div className="words">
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
                    "Was it Codex on your Mac or Claude Code on Windows? Search for “double tap” across devices, projects and agents. Expand a result and jump straight to your original message."
                  ) : (
                    <>
                      上次说「重复下单」，是在 Mac 上问的 Codex，还是在 Windows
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
              </div>
              <Example
                kind="search"
                title={en ? "Session search" : "会话搜索"}
              />
            </section>
          </details>
          <details className="extra wrap" name="more-features">
            <summary>
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#ShieldCheck" />
              </svg>
              {en ? "Connections and encryption" : "设备连接与加密"}
              <ChevronDown />
            </summary>
            <section className="connect" id="connection">
              <div className="wrap">
                <h2>
                  {en ? (
                    "A faster path between devices."
                  ) : (
                    <>局域网直连，跨网自动选路。</>
                  )}
                </h2>
                <p>
                  {en ? (
                    "Goswarm uses a local connection when available. Across networks, it compares direct connections and available encrypted relays to find the faster path."
                  ) : (
                    <>
                      同一局域网内优先直连。跨网时，Goswarm
                      比较直连和可用加密中继的往返延迟，选择更快的线路。
                    </>
                  )}
                </p>
                <Example
                  kind="connection"
                  title={en ? "Connection routes" : "连接线路"}
                />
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
          </details>
          <details className="extra wrap" name="more-features">
            <summary>
              <svg aria-hidden="true">
                <use href="/studio/icons.svg#Server" />
              </svg>
              {en ? "Self-hosting" : "自托管"}
              <ChevronDown />
            </summary>
            <section className="wrap feature" id="hosting">
              <div className="words">
                <h2>
                  {en ? "Host your own connection service." : "自建连接服务。"}
                </h2>
                <p>
                  {en
                    ? "If you need to manage device pairing and encrypted relay on your own infrastructure, deploy to Cloudflare Workers or run Goswarm on your server. Enter the service URL on each device to pair them."
                    : "需要自行管理设备配对和加密中继时，可以一键部署到 Cloudflare Workers，或在自己的服务器上运行。各台设备填入相同的服务地址即可配对。"}
                </p>
                <div className="setup-links">
                  <a href={path("/docs/self-hosting")} className="text-link">
                    {en ? "Setup guide" : "查看部署指南"}
                  </a>
                  <a
                    href={path("/docs/self-hosting/connect")}
                    className="text-link"
                  >
                    {en ? "Connect your devices" : "部署后接入 Goswarm"}
                    <ArrowRight aria-hidden="true" />
                  </a>
                </div>
              </div>
              <Example
                kind="hosting"
                title={en ? "Connect to your own service" : "连接自托管服务"}
              />
              <div className="setup">
                <div className="tabs">
                  {(
                    [
                      ["worker", "Cloud", "Cloudflare"],
                      ["docker", "SquareTerminal", "Docker"],
                      ["vps", "Server", "VPS"],
                    ] as const
                  ).map(([id, icon, name]) => (
                    <button
                      type="button"
                      key={id}
                      aria-controls={id}
                      onClick={() => setHosting(id)}
                      aria-pressed={hosting === id}
                    >
                      <svg aria-hidden="true">
                        <use href={"/studio/icons.svg#" + icon} />
                      </svg>
                      {name}
                    </button>
                  ))}
                </div>
                <div id="worker" hidden={hosting !== "worker"}>
                  <p>
                    {en
                      ? "Use the Cloudflare wizard to create a Worker with D1 and Durable Objects. Copy the HTTPS address to your devices. Cloudflare quotas and fees apply."
                      : "按 Cloudflare 向导创建 Worker、D1 和 Durable Objects。把生成的 HTTPS 地址填到各台设备，用量和费用按 Cloudflare 规则计算。"}
                  </p>
                  <div className="setup-links">
                    <a
                      href="https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm"
                      className="text-link"
                    >
                      {en ? "Deploy to Cloudflare" : "一键部署到 Cloudflare"}
                      <svg aria-hidden="true">
                        <use href="/studio/icons.svg#ArrowUpRight" />
                      </svg>
                    </a>
                    <a
                      className="text-link"
                      href={path("/docs/self-hosting/cloudflare")}
                    >
                      {en ? "Worker setup guide" : "Worker 部署指南"}
                    </a>
                  </div>
                </div>
                <div id="docker" hidden={hosting !== "docker"}>
                  <p>
                    {en
                      ? "Start the connection service and web console in one command on a trusted network. Docker selects your CPU architecture and stores pairings in a volume."
                      : "在可信网络中一行命令启动连接服务和 Web 控制台。Docker 自动匹配 CPU 架构，设备和配对记录保存在数据卷中。"}
                  </p>
                  {hosting === "docker" && <DockerCommand lang={locale} />}
                  <a
                    className="text-link"
                    href={path("/docs/self-hosting/docker")}
                  >
                    {en
                      ? "Configure ports and connect Goswarm"
                      : "配置端口并接入 Goswarm"}{" "}
                    <ArrowRight />
                  </a>
                </div>
                <div id="vps" hidden={hosting !== "vps"}>
                  <p>
                    {en
                      ? "Download the server binary for your VPS, extract it and run it alongside config.json. Use HTTPS for public access."
                      : "下载与 VPS 系统和 CPU 匹配的服务端压缩包，解压后在 config.json 所在目录运行。公网访问时请配置 HTTPS。"}
                  </p>
                  <div className="setup-links">
                    <a className="text-link" href={path("/download#server")}>
                      {en ? "Download server" : "下载服务端"}
                    </a>
                    <a
                      className="text-link"
                      href={path("/docs/self-hosting/go")}
                    >
                      {en ? "VPS setup guide" : "VPS 部署指南"}
                    </a>
                  </div>
                </div>
              </div>
            </section>
          </details>{" "}
          <Architecture />
          <section
            className="wrap home-faq"
            id="faq"
            aria-labelledby="faq-heading"
          >
            <div>
              <h2 id="faq-heading">
                {en ? "Frequently asked questions" : "常见问题"}
              </h2>
              <a
                className="text-link"
                href={path("/docs/guides/troubleshooting")}
              >
                {en ? "Troubleshooting guide" : "查看问题排查指南"}
                <ArrowRight aria-hidden="true" />
              </a>
            </div>
            <div>
              {homeFaq(locale).map(([question, answer]) => (
                <details key={question}>
                  <summary>
                    {question}
                    <Plus aria-hidden="true" />
                  </summary>
                  <p>{answer}</p>
                </details>
              ))}
            </div>
          </section>
          <section className="final">
            <img width="60" src="/studio/mark.svg" alt="" />
            <h2>Go Swarm it.</h2>
            <div className="cta">
              <a className="btn primary" href={path("/download")}>
                <svg aria-hidden="true">
                  <use href="/studio/icons.svg#Download" />
                </svg>
                <span>{en ? "Download Goswarm" : <>下载 Goswarm</>}</span>
              </a>
              <a className="btn ghost" href={path("/web")}>
                {en ? "Open in web" : "打开网页版"}
              </a>
            </div>
            <p>
              macOS &nbsp; Windows &nbsp; Linux &nbsp; iOS &nbsp; Android &nbsp;
              Web
            </p>
          </section>
        </main>
      </div>
    </SiteShell>
  );
}
