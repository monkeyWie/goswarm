"use client";
import { useEffect, useState } from "react";
import { useLocale } from "./locale";
import { localizeHref } from "../lib/i18n";
const providers = [
  ["codex-app", "Codex"],
  ["claude-code", "Claude Code"],
  ["cursor", "Cursor"],
  ["gemini", "Gemini CLI"],
  ["antigravity", "Antigravity"],
  ["opencode", "OpenCode"],
  ["pi", "Pi"],
  ["deepseek-harness", "DeepSeek Harness"],
  ["muse-code", "Muse Code"],
  ["grok-build", "Grok Build"],
  ["zcode", "ZCode"],
  ["kiro", "Kiro"],
];

export function Landing() {
  const locale = useLocale(),
    en = locale === "en";
  const copy = (zh: string, english: string) => (en ? english : zh);
  const path = (href: string) => localizeHref(href, locale);
  const [step, setStep] = useState(0),
    [open, setOpen] = useState(false),
    [expanded, setExpanded] = useState(false),
    [dark, setDark] = useState(false);
  useEffect(() => {
    const saved = localStorage.getItem("theme");
    setDark(
      saved
        ? saved === "dark"
        : matchMedia("(prefers-color-scheme: dark)").matches,
    );
    const close = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("keydown", close);
    return () => document.removeEventListener("keydown", close);
  }, []);
  const theme = dark ? "dark" : "light";
  const tasks = [
    [
      "MacBook Pro · " + copy("开发", "Implementation"),
      copy(
        "已加上方向键选择和回车打开。请检查键盘焦点，并在 Windows 上验证这份补丁。",
        "Added arrow keys and Enter. Please check keyboard focus and test this patch on Windows.",
      ),
      "src/search.tsx  +28 −4",
      copy("查看审查结果", "See review"),
    ],
    [
      "MacBook Pro · " + copy("审查", "Code review"),
      copy(
        "焦点留在搜索框内，按 Esc 可以收起列表。没有结果时，回车键不会触发跳转。",
        "Focus stays in the field. Escape closes the list, and Enter does nothing when there are no results.",
      ),
      "✓ src/search.tsx",
      copy("查看测试结果", "See test results"),
    ],
    [
      "Windows 11 · " + copy("测试", "Tests"),
      copy(
        "已在 Windows 上应用补丁并跑完测试。方向键、回车和空列表都通过了，结果已发回原会话。",
        "Applied the patch on Windows. Arrow keys, Enter and empty results all passed. Results sent to the original thread.",
      ),
      "✓ search.test.tsx  ·  8 passed",
      copy("回到开发任务", "Back to implementation"),
    ],
  ];
  const [device, message, result, next] = tasks[step];

  return (
    <div id="top" className="swarm-landing" lang={locale} data-theme={theme}>
      <a className="skip" href="#main">
        {en ? "Skip to content" : <>跳到正文</>}
      </a>
      <div className="sky">
        <header className="wrap">
          <a className="swarm-brand" href="#top">
            <img src="/swarm/art/bee.png" alt="" />
            Goswarm
          </a>
          <nav
            id="navigation"
            aria-label={en ? "Main navigation" : "主导航"}
            className={open ? "open" : ""}
            onClick={() => setOpen(false)}
          >
            <a href="#swarm">{en ? "Agent Swarm" : <>Agent 协同</>}</a>
            <a href="#devices">{en ? "Devices" : <>设备互联</>}</a>
            <a href="#hosting">{en ? "Self-host" : <>自建服务</>}</a>
            <a href={path("/pricing")}>{en ? "Pricing" : <>价格</>}</a>
            <a href={path("/docs/quick-start")}>
              <span>{en ? "Docs" : <>文档</>}</span>
              <svg>
                <use href="/swarm/symbols.svg#ArrowUpRight" />
              </svg>
            </a>
            <a
              className="swarm-mobile-only"
              href="https://github.com/monkeyWie/goswarm"
            >
              GitHub{" "}
              <svg>
                <use href="/swarm/symbols.svg#ArrowUpRight" />
              </svg>
            </a>
          </nav>
          <div className="tools">
            <a
              className="swarm-icon repo"
              aria-label="GitHub"
              title="GitHub"
              href="https://github.com/monkeyWie/goswarm"
            >
              <svg>
                <use href="/swarm/symbols.svg#github" />
              </svg>
            </a>
            <button
              className="swarm-icon language"
              title={en ? "简体中文" : "English"}
              aria-label={en ? "简体中文" : "English"}
              onClick={() =>
                location.assign(en ? "/zh-CN?lang=zh-CN" : "/?lang=en")
              }
            >
              <svg>
                <use href="/swarm/symbols.svg#Languages" />
              </svg>
            </button>
            <button
              className="swarm-icon theme"
              aria-label={en ? "Switch theme" : "切换主题"}
              onClick={() => {
                const next = dark ? "light" : "dark";
                setDark(!dark);
                localStorage.setItem("theme", next);
                document.documentElement.classList.remove("dark", "light");
                document.documentElement.classList.add(next);
                document.documentElement.style.colorScheme = next;
              }}
            >
              <svg>
                <use href={"/swarm/symbols.svg#" + (dark ? "Sun" : "Moon")} />
              </svg>
            </button>
            <a className="btn swarm-small" href="#download">
              {en ? "Get Goswarm" : <>立即下载</>}
            </a>
            <button
              className="swarm-icon menu swarm-mobile-only"
              aria-label={en ? "Menu" : "菜单"}
              onClick={() => setOpen(!open)}
              aria-expanded={open}
              aria-controls="navigation"
            >
              <svg>
                <use href={"/swarm/symbols.svg#" + (open ? "X" : "Menu")} />
              </svg>
            </button>
          </div>
        </header>
        <main id="main">
          <section className="swarm-hero" aria-labelledby="headline">
            <div className="pitch">
              <h1 lang="en" id="headline">
                Go <em>swarm.</em>
              </h1>
              <p>
                {en ? (
                  "One prompt puts AI agents to work across your devices."
                ) : (
                  <>
                    一句话，让多台设备上的 <span>AI Agent 分工协作。</span>
                  </>
                )}
              </p>
              <div className="swarm-actions">
                <a className="btn" href={path("/download")}>
                  <svg>
                    <use href="/swarm/symbols.svg#Download" />
                  </svg>
                  <span>{en ? "Get Goswarm" : <>下载 Goswarm</>}</span>
                </a>
                <a
                  className="btn clear"
                  href="#swarm"
                  id="demo"
                  onClick={() => setStep(0)}
                >
                  <svg>
                    <use href="/swarm/symbols.svg#CirclePlay" />
                  </svg>
                  <span>{en ? "See it in action" : <>查看协作演示</>}</span>
                </a>
              </div>
            </div>
            <div className="flight">
              <svg
                className="trail"
                aria-hidden="true"
                viewBox="0 0 1440 220"
                preserveAspectRatio="none"
              >
                <path d="M-10 161C35 157 90 48 162 66C227 84 171 127 162 92C150 42 244 15 289 65 M367 83C446 167 552 78 598 144C622 188 559 185 575 151Q605 100 674 167 M766 164Q847 96 902 140C934 167 878 194 886 143C900 67 986 159 1065 80 M1153 66Q1237 12 1293 56C1348 104 1273 113 1281 70Q1301 7 1452 63" />
              </svg>
              <a
                className="actor left"
                href="#swarm"
                onClick={() => setStep(0)}
              >
                <span>
                  <img
                    className="mono"
                    src="/swarm/icons/codex-app.svg"
                    alt=""
                  />
                  Codex
                </span>
                <img className="bee" src="/swarm/art/scout.png" alt="" />
              </a>
              <a
                className="actor center"
                href="#swarm"
                onClick={() => setStep(1)}
              >
                <span>
                  <img src="/swarm/icons/claude-code.svg" alt="" />
                  Claude Code
                </span>
                <img className="bee" src="/swarm/art/bee.png" alt="" />
              </a>
              <a
                className="actor right"
                href="#swarm"
                onClick={() => setStep(2)}
              >
                <span>
                  <img src="/swarm/icons/gemini.svg" alt="" />
                  Gemini CLI
                </span>
                <img className="bee" src="/swarm/art/pilot.png" alt="" />
              </a>
            </div>
          </section>
        </main>
      </div>
      <section id="agents" className="wrap agents">
        <div className="logos">
          {providers.slice(0, 6).map(([id, name]) => (
            <a
              key={id}
              href={path("/docs/agents/" + (id === "codex-app" ? "codex" : id))}
            >
              <img
                className={
                  [
                    "codex-app",
                    "cursor",
                    "opencode",
                    "grok-build",
                    "pi",
                    "zcode",
                  ].includes(id)
                    ? "mono"
                    : ""
                }
                src={"/swarm/icons/" + id + ".svg"}
                alt=""
              />
              {name}
            </a>
          ))}
        </div>
        <button
          className="more"
          aria-controls="catalog"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          <span>
            {expanded
              ? copy("收起", "Show less")
              : copy("全部 12 个 Agent", "All 12 agents")}
          </span>
          <svg>
            <use href="/swarm/symbols.svg#ChevronDown" />
          </svg>
        </button>
        <div id="catalog" hidden={!expanded}>
          <div className="logos">
            {providers.slice(6, 12).map(([id, name]) => (
              <a
                key={id}
                href={path(
                  "/docs/agents/" + (id === "codex-app" ? "codex" : id),
                )}
              >
                <img
                  className={
                    [
                      "codex-app",
                      "cursor",
                      "opencode",
                      "grok-build",
                      "pi",
                      "zcode",
                    ].includes(id)
                      ? "mono"
                      : ""
                  }
                  src={"/swarm/icons/" + id + ".svg"}
                  alt=""
                />
                {name}
              </a>
            ))}
          </div>
          <a className="inline" href={path("/docs/agents/acp")}>
            <span>
              {en ? "Connect a custom ACP agent" : <>添加自定义 ACP Agent</>}
            </span>
            <svg>
              <use href="/swarm/symbols.svg#ArrowUpRight" />
            </svg>
          </a>
        </div>
      </section>
      <div className="wrap content">
        <section className="demo" id="swarm">
          <div>
            <div className="swarm-eyebrow">
              <img className="bee" src="/swarm/art/bee.png" alt="" />
              Agent Swarm
            </div>
            <h2>
              {en ? (
                "One brief. Three agents. One thread."
              ) : (
                <>
                  任务分头做，
                  <br />
                  结果一起看。
                </>
              )}
            </h2>
            <p>
              {en ? (
                "Ask Codex to add a feature. Have Claude Code review the patch while Gemini CLI runs tests on another computer. Both report back to the same conversation."
              ) : (
                <>
                  让 Codex 开发功能，再请 Claude Code
                  审查改动，同时让另一台电脑上的 Gemini CLI
                  跑测试。两份结果都回到原来的对话。
                </>
              )}
            </p>
            <a className="inline" href={path("/docs/guides/sessions")}>
              <span>{en ? "Explore project sessions" : <>了解项目会话</>}</span>
              <svg>
                <use href="/swarm/symbols.svg#ArrowUpRight" />
              </svg>
            </a>
          </div>
          <div className="stage">
            <div className="window">
              <div className="swarm-bar">
                <i></i>
                <i></i>
                <i></i>
                <span>atlas / search</span>
                <small>{en ? "Demo" : <>协作示例</>}</small>
              </div>
              <div className="thread">
                <p className="prompt">
                  {en ? (
                    "Add keyboard navigation to search, then review and test the patch."
                  ) : (
                    <>
                      给搜索结果加上键盘导航，改完请帮我审查代码、跑一遍测试。
                    </>
                  )}
                </p>
                <div className="roles" role="group">
                  <button aria-pressed={step === 0} onClick={() => setStep(0)}>
                    <img
                      className="mono"
                      src="/swarm/icons/codex-app.svg"
                      alt=""
                    />
                    Codex
                  </button>
                  <button aria-pressed={step === 1} onClick={() => setStep(1)}>
                    <img src="/swarm/icons/claude-code.svg" alt="" />
                    Claude Code
                  </button>
                  <button aria-pressed={step === 2} onClick={() => setStep(2)}>
                    <img src="/swarm/icons/gemini.svg" alt="" />
                    Gemini CLI
                  </button>
                </div>
                <div className="output" aria-live="polite">
                  <div className="device">
                    <svg>
                      <use href="/swarm/symbols.svg#Laptop" />
                    </svg>
                    <span>{device}</span>
                  </div>
                  <p>{message}</p>
                  <code>{result}</code>
                </div>
                <button
                  className="inline next"
                  onClick={() => setStep((step + 1) % 3)}
                >
                  <span>{next}</span>
                  <svg>
                    <use href="/swarm/symbols.svg#ArrowRight" />
                  </svg>
                </button>
              </div>
            </div>
          </div>
        </section>
        <section className="screens" id="devices">
          <div className="stage">
            <div className="phone">
              <img
                src={`/swarm/shots/phone-${locale}-${theme}.webp`}
                alt={copy("手机端对话", "Mobile session")}
                loading="lazy"
              />
            </div>
            <img
              className="terminal"
              loading="lazy"
              src={`/swarm/shots/terminal-${theme}.webp`}
              alt={copy("项目终端", "Project terminal")}
            />
          </div>
          <div>
            <div className="swarm-eyebrow">
              <img className="bee" src="/swarm/art/scout.png" alt="" />
              Device Link
            </div>
            <h2>
              {en ? (
                "Step away from your desk. Stay in the loop."
              ) : (
                <>
                  离开电脑，
                  <br />
                  照样接着聊。
                </>
              )}
            </h2>
            <p>
              {en ? (
                "Pair by QR code. Check live output on your phone, follow up in your browser, or open a terminal in the project. With Device Link enabled, ask an agent to send a build to a paired computer and run the installer."
              ) : (
                <>
                  扫码配对，拿起手机就能看实时输出，在浏览器里继续追问，或打开项目终端。开启设备互联后，还能让
                  Agent 把安装包传到另一台电脑上执行安装。
                </>
              )}
            </p>
            <details className="gos-device" id="device-link" open>
              <summary>
                <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
                  <path d="M0,0H11.377V11.372H0ZM12.623,0H24V11.372H12.623ZM0,12.623H11.377V24H0Zm12.623,0H24V24H12.623" />
                </svg>
                <span className="g-data">
                  <span className="g-zh">Windows 测试机</span>
                  <span className="g-en">Windows test PC</span>
                  <small>
                    <span className="g-zh">上传 1 个文件 · 运行 1 条命令</span>
                    <span className="g-en">1 upload · 1 command</span>
                  </small>
                </span>
                <span className="g-state" aria-hidden="true">
                  ✓
                </span>
                <span className="g-caret"></span>
              </summary>
              <div className="gos-row">
                <svg
                  aria-hidden="true"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="1.8"
                >
                  <path d="M12 17V3m-6 6 6-6 6 6M4 21h16" />
                </svg>
                <span className="g-data">
                  atlas-setup.exe
                  <small>
                    10.4 MB · <span className="g-zh">SHA-256 已校验</span>
                    <span className="g-en">SHA-256 verified</span>
                  </small>
                </span>
                <span className="g-state" aria-hidden="true">
                  ✓
                </span>
              </div>
              <div className="gos-row">
                <svg
                  aria-hidden="true"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="1.8"
                >
                  <path d="m5 6 6 6-6 6m8 0h7" />
                </svg>
                <span className="g-data">
                  <span className="g-zh">运行安装程序</span>
                  <span className="g-en">Run installer</span>
                  <small>
                    <span className="g-zh">退出码 0 · 2.4 秒</span>
                    <span className="g-en">Exit code 0 · 2.4 s</span>
                  </small>
                </span>
                <span className="g-state" aria-hidden="true">
                  ✓
                </span>
              </div>
            </details>
            <a className="inline" href={path("/docs/guides/devices")}>
              <span>{en ? "Pair a device" : <>连接第一台设备</>}</span>
              <svg>
                <use href="/swarm/symbols.svg#ArrowUpRight" />
              </svg>
            </a>
          </div>
        </section>
        <section className="trust" id="hosting">
          <div className="swarm-eyebrow">
            <img className="bee" src="/swarm/art/pilot.png" alt="" />
            Self-hosting
          </div>
          <h2>
            {en ? "Your devices. Your rules." : <>你的设备，由你掌控。</>}
          </h2>
          <div className="trust-list">
            <article>
              <svg>
                <use href="/swarm/symbols.svg#LockKeyhole" />
              </svg>
              <h3>{en ? "End-to-end encryption" : <>端到端加密</>}</h3>
              <p>
                {en ? (
                  "Paired devices try a direct link first. Even over a relay, only those devices can read messages and attachments."
                ) : (
                  <>
                    配对设备优先直连。即使通过中继转发，也只有配对设备能解密消息和附件。
                  </>
                )}
              </p>
              <a className="inline" href={path("/docs/guides/connections")}>
                <span>{en ? "How connections work" : <>连接原理</>}</span>
                <svg>
                  <use href="/swarm/symbols.svg#ArrowUpRight" />
                </svg>
              </a>
            </article>
            <article>
              <svg>
                <use href="/swarm/symbols.svg#Server" />
              </svg>
              <h3>{en ? "Run your own server" : <>独立服务端</>}</h3>
              <p>
                {en ? (
                  "Host the Go service and web console with SQLite on your own machine. Pair devices without an account."
                ) : (
                  <>
                    在自己的机器上运行 Go 服务和 Web 控制台，数据保存在本机
                    SQLite，手动配对无需账号。
                  </>
                )}
              </p>
              <a className="inline" href={path("/docs/self-hosting/go")}>
                <span>{en ? "Install the Go server" : <>部署 Go 服务</>}</span>
                <svg>
                  <use href="/swarm/symbols.svg#ArrowUpRight" />
                </svg>
              </a>
            </article>
            <article>
              <svg>
                <use href="/swarm/symbols.svg#Cloud" />
              </svg>
              <h3>Cloudflare Workers</h3>
              <p>
                {en ? (
                  "Deploy the same open-source core to your Cloudflare account, with your own pairing service and encrypted relay."
                ) : (
                  <>
                    用自己的 Cloudflare
                    账号部署同一套开源核心，管理设备配对和加密中继。
                  </>
                )}
              </p>
              <a
                className="inline"
                href={path("/docs/self-hosting/cloudflare")}
              >
                <span>
                  {en ? "Deploy on Cloudflare" : <>部署到 Cloudflare</>}
                </span>
                <svg>
                  <use href="/swarm/symbols.svg#ArrowUpRight" />
                </svg>
              </a>
            </article>
          </div>
        </section>
      </div>
      <section id="download">
        <h2>{en ? "Ready to swarm?" : <>让你的 Agent 一起开工。</>}</h2>
        <p>macOS · Windows · Linux · iOS · Android · Web</p>
        <div className="swarm-actions">
          <a className="btn" href={path("/download")}>
            <svg>
              <use href="/swarm/symbols.svg#Download" />
            </svg>
            <span>{en ? "Choose a download" : <>选择下载版本</>}</span>
          </a>
          <a className="btn clear" href="/web">
            <svg>
              <use href="/swarm/symbols.svg#Globe" />
            </svg>
            <span>{en ? "Open web app" : <>打开网页版</>}</span>
          </a>
        </div>
      </section>
      <footer className="wrap">
        <a className="swarm-brand" href="#top">
          <img src="/swarm/art/bee.png" alt="" />
          Goswarm
        </a>
        <a href={path("/docs/quick-start")}>
          {en ? "Quick start" : <>快速开始</>}
        </a>
        <a href={path("/pricing")}>{en ? "Pricing" : <>价格</>}</a>
        <a href={path("/docs/guides/terminal")}>
          {en ? "Terminal" : <>终端</>}
        </a>
        <a href={path("/terms")}>{en ? "Terms" : <>条款</>}</a>
        <a href={path("/privacy")}>{en ? "Privacy" : <>隐私</>}</a>
        <a href="https://github.com/monkeyWie/goswarm">GitHub ↗</a>
        <small>© 2026 Goswarm</small>
      </footer>
    </div>
  );
}
