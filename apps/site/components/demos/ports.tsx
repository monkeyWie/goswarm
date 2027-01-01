import { useRef, useState } from "react";
import {
  ArrowRight,
  ArrowRightLeft,
  ArrowUp,
  Cable,
  Camera,
  Check,
  ChevronDown,
  Cpu,
  Ellipsis,
  EllipsisVertical,
  ExternalLink,
  Eye,
  EyeOff,
  Folder,
  Globe,
  LoaderCircle,
  LockKeyhole,
  Mail,
  Menu,
  Monitor,
  PanelsTopLeft,
  Plus,
  Power,
  RotateCw,
  Square,
  Terminal,
  X,
} from "lucide-react";
import { Agent, type DemoProps } from "./shared";
import "./ports.css";

export const delays = [
  2600, 1100, 1700, 1450, 1800, 1350, 2600, 2300, 2100, 950, 1450, 2100,
];
const address = "localhost:5173";
const split = 58;
type Panel =
  | "sessions"
  | "info"
  | "actions"
  | "ports"
  | "address"
  | "model"
  | "attach"
  | "forward";
type Page = "login" | "reset" | "account" | "sent";

function Stream({ text }: { text: string }) {
  return (
    <span className="pt-stream" aria-label={text}>
      {Array.from(text, (letter, i) => (
        <span
          aria-hidden="true"
          key={i}
          style={{
            animationDelay: `calc(var(--step-time) * ${(0.7 * i) / text.length})`,
          }}
        >
          {letter}
        </span>
      ))}
    </span>
  );
}

export default function Demo({ step, go, en, hero }: DemoProps) {
  const copy = (zh: string, english: string) => (en ? english : zh);
  const title = copy("开发登录页", "Build a sign-in page");
  const request = copy(
    "加一个「忘记密码」入口。",
    "Add a forgot password link.",
  );
  const reply = copy(
    "已在密码框下方加上「忘记密码」，点击即可重置密码。",
    "Added a “Forgot password?” link below the password field. It opens the reset page.",
  );
  const [panel, setPanel] = useState<Panel>();
  const [size, setSize] = useState<number>();
  const [route, setRoute] = useState<Page>();
  const [visible, setVisible] = useState<boolean>();
  const [draft, setDraft] = useState<string>();
  const [messages, setMessages] = useState<string[]>([]);
  const [stopped, setStopped] = useState(false);
  const [model, setModel] = useState("");
  const [mapping, setMapping] = useState<boolean>();
  const [logs, setLogs] = useState(false);
  const [attached, setAttached] = useState(false);
  const [dragging, setDragging] = useState(false);
  const drag = useRef({ y: 0, start: 0, moved: false });
  const root = useRef<HTMLDivElement>(null);
  const editor = useRef<HTMLInputElement>(null);
  const updated = step >= 7;
  const preview = (step >= 1 && step <= 4) || step >= 9;
  const loading = step === 1 || step === 9;
  const height = preview
    ? (size ?? (step === 3 || step === 4 || step >= 11 ? 100 : split))
    : 0;
  const page = route ?? (step === 12 ? "reset" : "login");
  const show = visible ?? step === 4;
  const active = mapping ?? step > 0;
  const input = draft ?? (step === 6 ? request : "");
  const typing = step === 6 && draft === undefined;
  const cue = (n: number) => !panel && step === n && (!preview || height > 0);
  function menu(p?: Panel) {
    go(loading ? step + 1 : step);
    setPanel(p);
  }
  function open(reload = false) {
    setPanel(undefined);
    setMapping(true);
    if (reload) {
      setSize(height);
      setRoute(page);
      setVisible(show);
    } else {
      setSize(undefined);
      setRoute("login");
      setVisible(false);
    }
    go(updated ? 9 : 1, "once");
  }
  function close() {
    setPanel(undefined);
    setSize(undefined);
    go(updated ? 8 : 5);
  }
  function resize(value: number) {
    menu();
    setSize(value);
  }
  function send() {
    if (!input.trim()) return;
    const previous = updated && !messages.length ? [request] : messages;
    setMessages([...previous, (attached ? "login.png · " : "") + input.trim()]);
    setStopped(false);
    setDraft("");
    setAttached(false);
    setSize(undefined);
    editor.current?.blur();
    go(7, "once");
  }
  function navigate(next: Page) {
    menu();
    setRoute(next);
  }
  function link(latest: boolean) {
    return (
      <button
        type="button"
        className="pt-link"
        data-cue={cue(latest ? 8 : 0)}
        onClick={() => open()}
      >
        http://{address}
      </button>
    );
  }
  const back = copy("返回登录", "Back to sign in");
  const ports = copy("端口", "Ports");
  const email = "alex@example.com";
  const modelName = model || copy("Agent 默认", "Agent default");
  return (
    <div
      className="demo-ports"
      data-hero={hero}
      ref={root}
      data-drag={dragging}
      onKeyDown={(e) => {
        if (e.key === "Escape" && panel) {
          e.preventDefault();
          menu();
        }
      }}
    >
      <div
        className="pt-preview"
        style={{ height: height + "%" }}
        inert={!height || !!panel}
      >
        {(preview || step === 5 || step === 8) && (
          <>
            <div className="pt-web">
              {loading ? (
                <div
                  className="pt-loading"
                  role="status"
                  aria-label={copy("正在加载预览", "Loading preview")}
                >
                  <LoaderCircle />
                </div>
              ) : (
                <div className="pt-site" key={page}>
                  <div className="pt-form">
                    <strong>
                      <span className="pt-logo" aria-hidden="true">
                        <i />
                        <i />
                        <i />
                      </span>
                      {page === "login"
                        ? copy("欢迎回来", "Welcome back")
                        : page === "account"
                          ? copy("你好，Alex", "Hello, Alex")
                          : page === "sent"
                            ? copy("查看邮箱", "Check your inbox")
                            : copy("重置密码", "Reset password")}
                    </strong>
                    <div className="pt-field">
                      <Mail />
                      {email}
                    </div>
                    {page === "login" && (
                      <>
                        <div className="pt-field">
                          <LockKeyhole />
                          {show ? "studio2026" : "••••••••••"}
                          <button
                            type="button"
                            data-cue={cue(3)}
                            aria-label={
                              show
                                ? copy("隐藏密码", "Hide password")
                                : copy("显示密码", "Show password")
                            }
                            onClick={() => {
                              menu();
                              setVisible(!show);
                            }}
                          >
                            {show ? <EyeOff /> : <Eye />}
                          </button>
                        </div>
                        {updated && (
                          <button
                            type="button"
                            className="pt-forgot"
                            data-cue={cue(11)}
                            onClick={() => navigate("reset")}
                          >
                            {copy("忘记密码？", "Forgot password?")}
                          </button>
                        )}
                      </>
                    )}
                    {page === "reset" && (
                      <button
                        type="button"
                        className="pt-forgot"
                        onClick={() => navigate("login")}
                      >
                        {back}
                      </button>
                    )}
                    <button
                      className="pt-primary"
                      type="button"
                      onClick={() =>
                        navigate(
                          page === "login"
                            ? "account"
                            : page === "reset"
                              ? "sent"
                              : "login",
                        )
                      }
                    >
                      {page === "login"
                        ? copy("登录", "Sign in")
                        : page === "reset"
                          ? copy("发送重置链接", "Send reset link")
                          : page === "account"
                            ? copy("退出登录", "Sign out")
                            : back}
                      <ArrowRight />
                    </button>
                  </div>
                </div>
              )}
            </div>
            <div className="pt-tools">
              <button
                type="button"
                data-cue={cue(4)}
                aria-label={copy("关闭预览", "Close preview")}
                onClick={close}
              >
                <X />
              </button>
              <button
                type="button"
                aria-expanded={panel === "address"}
                onClick={() => menu("address")}
              >
                <span>{address}</span>
                <EllipsisVertical />
              </button>
              <button
                type="button"
                aria-label={copy("重新加载", "Reload")}
                disabled={loading}
                onClick={() => open(true)}
              >
                <RotateCw />
              </button>
            </div>
            <button
              className="pt-grip"
              type="button"
              aria-label={copy("调整预览大小", "Resize preview")}
              data-cue={cue(2) || cue(10)}
              onPointerDown={(e) => {
                drag.current = { y: e.clientY, start: height, moved: false };
                e.currentTarget.setPointerCapture(e.pointerId);
                menu();
              }}
              onPointerMove={(e) => {
                if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
                const d = drag.current;
                const delta = e.clientY - d.y;
                if (Math.abs(delta) < 4 && !d.moved) return;
                d.moved = true;
                setDragging(true);
                setSize(
                  Math.max(
                    12,
                    Math.min(
                      100,
                      d.start +
                        (delta * 100) / (root.current?.clientHeight || 1),
                    ),
                  ),
                );
              }}
              onPointerUp={() => {
                setDragging(false);
                if (drag.current.moved)
                  resize(height < 25 ? 0 : height > 86 ? 100 : height);
              }}
              onPointerCancel={() => {
                setDragging(false);
                resize(drag.current.start);
              }}
              onClick={(e) => {
                if (!e.detail || !drag.current.moved)
                  resize(height === 100 ? split : 100);
              }}
            >
              <span />
            </button>
          </>
        )}
      </div>
      <div className="pt-chat" inert={height === 100 || !!panel}>
        <div className="pt-head">
          <button
            type="button"
            aria-label={copy("显示侧边栏", "Show sidebar")}
            onClick={() => menu("sessions")}
          >
            <Menu />
          </button>
          <button
            type="button"
            className="pt-title"
            onClick={() => menu("info")}
          >
            <span>{title}</span>
            <small>
              design <Agent name="Codex" />
            </small>
          </button>
          <div>
            {preview && !height && (
              <button
                type="button"
                aria-label={copy("恢复预览", "Restore preview")}
                onClick={() => resize(split)}
              >
                <PanelsTopLeft />
              </button>
            )}
            <button
              type="button"
              aria-label={copy("更多", "More")}
              onClick={() => menu("actions")}
            >
              <Ellipsis />
            </button>
          </div>
        </div>
        <div className="pt-history">
          <div className="pt-messages">
            <div className="pt-user">
              {copy(
                "做个邮箱和密码登录页。",
                "Build a sign-in page with email and password.",
              )}
            </div>
            <div className="pt-answer">
              {copy(
                "登录页做好了。密码默认隐藏，点击眼睛图标可以查看。",
                "The sign-in page is ready. The eye icon toggles password visibility.",
              )}
            </div>
            <div className="pt-user">
              {copy(
                "启动服务，我想在手机上试试。",
                "Start the server so I can try it on my phone.",
              )}
            </div>
            <div className="pt-answer">
              <button
                className="pt-run"
                type="button"
                aria-expanded={logs}
                onClick={() => {
                  menu();
                  setLogs(!logs);
                }}
              >
                <Terminal />
                npm run dev <ChevronDown />
              </button>
              {logs && (
                <code>
                  VITE · {copy("启动耗时", "ready in")} 148 ms
                  <br />
                  Local → http://{address}/
                </code>
              )}
              <div>
                {copy(
                  "登录页已在 Mac mini 上启动。",
                  "The sign-in page is running on Mac mini.",
                )}
              </div>
              {link(false)}
            </div>
            {updated && (
              <>
                {messages.slice(0, -1).map((m, i) => (
                  <div key={i} className="pt-past">
                    <div className="pt-user">{m}</div>
                    {reply}
                  </div>
                ))}
                <div className="pt-user">{messages.at(-1) || request}</div>
                <div className="pt-answer" role="status">
                  {stopped ? (
                    copy("已停止", "Stopped")
                  ) : step === 7 ? (
                    <Stream text={reply} />
                  ) : (
                    <>
                      {reply}
                      <br />
                      {link(true)}
                    </>
                  )}
                </div>
              </>
            )}
          </div>
        </div>
        <div className="pt-composer" data-writing={typing || !!input}>
          <button
            type="button"
            aria-label={copy("添加附件", "Add attachment")}
            onClick={() => menu("attach")}
          >
            <Plus />
          </button>
          <div className="pt-editor">
            {attached && (
              <button type="button" onClick={() => setAttached(false)}>
                login.png <X />
              </button>
            )}
            {typing && <Stream text={request} />}
            <input
              ref={editor}
              data-cue={cue(5)}
              aria-label={copy("发送消息", "Send a message")}
              placeholder={copy("发送消息…", "Send a message…")}
              value={input}
              autoComplete="off"
              onFocus={() => {
                menu();
                setDraft(input);
              }}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.nativeEvent.isComposing) send();
              }}
            />
          </div>
          <button
            className="pt-model"
            type="button"
            onClick={() => menu("model")}
          >
            <Agent name="Codex" />
            {modelName}
            <ChevronDown />
          </button>
          <button
            type="button"
            className="pt-send"
            aria-label={
              step === 7 ? copy("停止", "Stop") : copy("发送", "Send")
            }
            disabled={!input.trim() && step !== 7}
            data-cue={cue(6)}
            onClick={() => {
              if (step !== 7) return send();
              setStopped(true);
              go(8);
            }}
          >
            {step === 7 ? <Square /> : <ArrowUp />}
          </button>
        </div>
      </div>
      {panel && (
        <div className="pt-shade" data-panel={panel} onClick={() => menu()}>
          <div
            className="pt-popup"
            role="dialog"
            onClick={(e) => e.stopPropagation()}
          >
            {panel === "address" && (
              <>
                <button type="button" disabled>
                  <ExternalLink />
                  {copy("在浏览器中打开", "Open in browser")}
                </button>
                <button type="button" disabled>
                  <Camera />
                  {copy("保存截图", "Save screenshot")}
                </button>
                <button type="button" onClick={() => resize(0)}>
                  <ChevronDown />
                  {copy("隐藏预览", "Hide preview")}
                </button>
              </>
            )}
            {panel === "sessions" && (
              <button
                className="pt-session"
                type="button"
                onClick={() => menu()}
              >
                <small>
                  <Folder />
                  design
                </small>
                {title}
                <small>
                  <Monitor />
                  Mac mini
                </small>
              </button>
            )}
            {panel === "info" && (
              <>
                <strong>{title}</strong>
                <div>
                  <Monitor />
                  Mac mini
                </div>
                <div>
                  <Agent name="Codex" />
                </div>
                <div>
                  <Cpu />
                  {modelName}
                </div>
                <div>
                  <Folder />
                  ~/design
                </div>
              </>
            )}
            {panel === "actions" && (
              <button type="button" onClick={() => menu("ports")}>
                <Cable />
                {ports}
                {active && <small>1</small>}
              </button>
            )}
            {panel === "ports" && (
              <>
                <div>
                  <strong>{ports}</strong>
                  <button
                    type="button"
                    aria-label={copy("关闭", "Close")}
                    onClick={() => menu()}
                  >
                    <X />
                  </button>
                </div>
                <small>
                  {active
                    ? copy("正在转发", "Forwarding")
                    : copy("可用端口", "Available ports")}
                </small>
                <div className="pt-port">
                  <button type="button" onClick={() => open()}>
                    {active ? <ArrowRightLeft /> : <Globe />}
                    <span>{address}</span>
                    {active && (
                      <>
                        <ArrowRight />
                        <small>:49152</small>
                      </>
                    )}
                  </button>
                  <button
                    type="button"
                    aria-label={copy("打开", "Open")}
                    onClick={() => open()}
                  >
                    <ExternalLink />
                  </button>
                  {active && (
                    <button
                      type="button"
                      aria-label={copy("更多", "More")}
                      onClick={() => menu("forward")}
                    >
                      <Ellipsis />
                    </button>
                  )}
                </div>
              </>
            )}
            {panel === "forward" && (
              <>
                <div>127.0.0.1:49152</div>
                <button
                  type="button"
                  onClick={() => {
                    close();
                    setMapping(false);
                    setPanel("ports");
                  }}
                >
                  <Power />
                  {copy("停止转发", "Stop forwarding")}
                </button>
              </>
            )}
            {panel === "model" &&
              ["", "GPT-5.4", "GPT-5.4 mini"].map((m) => (
                <button
                  type="button"
                  key={m}
                  onClick={() => {
                    setModel(m);
                    menu();
                  }}
                >
                  {m || copy("Agent 默认", "Agent default")}
                  {model === m && <Check />}
                </button>
              ))}
            {panel === "attach" && (
              <button
                type="button"
                onClick={() => {
                  setAttached(true);
                  menu();
                  editor.current?.focus();
                }}
              >
                <Camera />
                login.png
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
