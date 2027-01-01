import { useState } from "react";
import {
  Archive,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  Bot,
  Cable,
  ChartNoAxesColumn,
  ChevronDown,
  ChevronRight,
  CircleCheck,
  Copy,
  Download,
  Ellipsis,
  FolderClosed,
  FolderOpen,
  Funnel,
  GitBranch,
  LoaderCircle,
  Menu,
  Monitor,
  MonitorSmartphone,
  PanelLeftClose,
  Pencil,
  Pin,
  PinOff,
  Plus,
  Search,
  Settings,
  SquarePen,
  SquareTerminal,
  X,
} from "lucide-react";
import type { DemoProps } from "./shared";
import "./switch.css";

export const delays = [1800, 1550, 1700, 1850, 1500, 2600, 1150];
// Inline paths from public/studio keep the scene self-contained.
const marks = {
  Codex:
    "M9.205 8.658v-2.26c0-.19.072-.333.238-.428l4.543-2.616c.619-.357 1.356-.523 2.117-.523 2.854 0 4.662 2.212 4.662 4.566 0 .167 0 .357-.024.547l-4.71-2.759a.797.797 0 00-.856 0l-5.97 3.473zm10.609 8.8V12.06c0-.333-.143-.57-.429-.737l-5.97-3.473 1.95-1.118a.433.433 0 01.476 0l4.543 2.617c1.309.76 2.189 2.378 2.189 3.948 0 1.808-1.07 3.473-2.76 4.163zM7.802 12.703l-1.95-1.142c-.167-.095-.239-.238-.239-.428V5.899c0-2.545 1.95-4.472 4.591-4.472 1 0 1.927.333 2.712.928L8.23 5.067c-.285.166-.428.404-.428.737v6.898zM12 15.128l-2.795-1.57v-3.33L12 8.658l2.795 1.57v3.33L12 15.128zm1.796 7.23c-1 0-1.927-.332-2.712-.927l4.686-2.712c.285-.166.428-.404.428-.737v-6.898l1.974 1.142c.167.095.238.238.238.428v5.233c0 2.545-1.974 4.472-4.614 4.472zm-5.637-5.303l-4.544-2.617c-1.308-.761-2.188-2.378-2.188-3.948A4.482 4.482 0 014.21 6.327v5.423c0 .333.143.571.428.738l5.947 3.449-1.95 1.118a.432.432 0 01-.476 0zm-.262 3.9c-2.688 0-4.662-2.021-4.662-4.519 0-.19.024-.38.047-.57l4.686 2.71c.286.167.571.167.856 0l5.97-3.448v2.26c0 .19-.07.333-.237.428l-4.543 2.616c-.619.357-1.356.523-2.117.523zm5.899 2.83a5.947 5.947 0 005.827-4.756C22.287 18.339 24 15.84 24 13.296c0-1.665-.713-3.282-1.998-4.448.119-.5.19-.999.19-1.498 0-3.401-2.759-5.947-5.946-5.947-.642 0-1.26.095-1.88.31A5.962 5.962 0 0010.205 0a5.947 5.947 0 00-5.827 4.757C1.713 5.447 0 7.945 0 10.49c0 1.666.713 3.283 1.998 4.448-.119.5-.19 1-.19 1.499 0 3.401 2.759 5.946 5.946 5.946.642 0 1.26-.095 1.88-.309a5.96 5.96 0 004.162 1.713z",
  Pi: "M0 0v24h6v-6h6v-6H6V6h6v6h6V0Zm18 12v12h6V12Z",
  "Claude Code":
    "M20.998 10.949H24v3.102h-3v3.028h-1.487V20H18v-2.921h-1.487V20H15v-2.921H9V20H7.488v-2.921H6V20H4.487v-2.921H3V14.05H0V10.95h3V5h17.998v5.949zM6 10.949h1.488V8.102H6v2.847zm10.51 0H18V8.102h-1.49v2.847z",
};
type Provider = keyof typeof marks;
function Brand({ name }: { name: Provider }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill={name === "Claude Code" ? "#d97757" : "currentColor"}
      fillRule="evenodd"
      aria-label={name}
      role="img"
    >
      <path d={marks[name]} />
    </svg>
  );
}

function Reveal({ text }: { text: string }) {
  const chars = Array.from(text);
  return (
    <span>
      {chars.map((char, i) => (
        <span
          className="sw-char"
          key={i}
          style={{
            animationDelay: `calc(var(--step-time) * ${(0.7 * i) / chars.length})`,
          }}
        >
          {char}
        </span>
      ))}
    </span>
  );
}

export default function Demo({ step, go, en }: DemoProps) {
  const [agent, setAgent] = useState<Provider>("Pi");
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("");
  const [pinned, setPinned] = useState(false);
  const [title, setTitle] = useState(
    en ? "Build a login page" : "帮我开发一个登录页面",
  );
  const [panel, setPanel] = useState<
    "rename" | "details" | "models" | "attach" | null
  >(null);
  const [sidebar, setSidebar] = useState<boolean>();
  const [collapsed, setCollapsed] = useState(false);
  const [sourceDraft, setSourceDraft] = useState("");
  const [sourceMessage, setSourceMessage] = useState("");
  const [rename, setRename] = useState("");
  const [draft, setDraft] = useState<string>();
  const [sent, setSent] = useState<string>();
  const [expanded, setExpanded] = useState(false);
  const [model, setModel] = useState("");
  const [file, setFile] = useState(false);
  const [sentFile, setSentFile] = useState(false);
  const [oldSession, setOldSession] = useState(false);
  const [working, setWorking] = useState(true);
  const branched = step >= 4;
  const active = branched && !oldSession;
  const delivered = step >= 6;
  const menu = step === 1 || step === 2;
  const picker = step === 3;
  const visible = menu || picker || (sidebar ?? !branched);
  const provider = active ? agent : "Codex";
  const request = en ? "Build a login page." : "帮我开发一个登录页面";
  const reply = en ? "The login page is ready." : "登录页面已完成";
  const prompt = en ? "Add a forgot password link." : "再加个忘记密码入口";
  const result =
    sent && sent !== prompt
      ? en
        ? "I’ve reviewed the login page and the earlier conversation."
        : "已查看登录页面和之前的对话。"
      : en
        ? "Added “Forgot password?” below the password field. It opens the password reset page."
        : "已在密码框下方添加「忘记密码？」入口，点击即可打开密码重置页面。";
  const question = sent ?? prompt;
  const newTitle = delivered ? question : en ? "New session" : "新会话";
  const message = active ? (draft ?? (step === 5 ? prompt : "")) : sourceDraft;
  const edit = active ? setDraft : setSourceDraft;
  const search = en ? "Search Agents" : "搜索 Agent";
  const close = en ? "Close" : "关闭";
  const send = en ? "Send" : "发送";
  const hint = en ? "Send a message…" : "发送消息…";
  const options = (["Pi", "Claude Code"] as const).filter((name) =>
    name
      .toLowerCase()
      .includes(query.trim().toLowerCase().replaceAll("-", " ")),
  );
  const matches = (value: string) =>
    value.toLowerCase().includes(filter.trim().toLowerCase());
  function openMenu() {
    setPanel(null);
    setQuery("");
    setFilter("");
    setCollapsed(false);
    setSidebar(true);
    go(1);
  }
  function dismiss() {
    if (panel) setPanel(null);
    else if (menu || picker) go(step === 2 ? 1 : 0);
    else setSidebar(false);
  }
  function choose(name: Provider) {
    setAgent(name);
    setDraft(undefined);
    setSent(undefined);
    setSentFile(false);
    setModel("");
    setFile(false);
    setExpanded(false);
    setSidebar(undefined);
    setOldSession(false);
    go(4, "once");
  }
  function select(original: boolean) {
    setOldSession(original);
    setFile(false);
    setSidebar(false);
    setPanel(null);
    go(step);
  }
  function submit() {
    if (!message.trim()) return;
    if (!active) {
      setSourceMessage(message.trim());
      setSourceDraft("");
      setPanel(null);
      go(step);
      return;
    }
    setSentFile(file);
    setFile(false);
    setSent(message.trim());
    setDraft("");
    setExpanded(false);
    setPanel(null);
    go(6, "once");
  }
  const history = (
    <>
      <div className="sw-bubble">{request}</div>
      <div className="sw-answer">
        <Brand name="Codex" />
        {reply}
      </div>
      {sourceMessage && <div className="sw-bubble">{sourceMessage}</div>}
    </>
  );
  return (
    <div
      className="demo-switch"
      data-directory={visible}
      data-collapsed={collapsed}
      onKeyDown={(e) => {
        if (e.key === "Escape" && (panel || menu || picker || visible)) {
          e.preventDefault();
          e.stopPropagation();
          dismiss();
        }
      }}
    >
      <div className="sw-sidebar" inert={menu || picker || panel === "rename"}>
        <div className="sw-top">
          <i />
          <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden>
            <path d="M6.98 6.32L1.4 8.75L3.63 9.21V11.25ZM13.35 5.27L7.18 7.9L9.67 8.42V10.65ZM22.6 2.91L5.21 16.43L13.18 13.48L13.94 21.09Z" />
          </svg>
          <button
            aria-label={en ? "Hide sidebar" : "收起侧边栏"}
            onClick={() => {
              go(step);
              setCollapsed(true);
              setSidebar(false);
            }}
          >
            <PanelLeftClose />
          </button>
          <button
            disabled={!active}
            aria-label={en ? "Back" : "后退"}
            onClick={() => select(true)}
          >
            <ArrowLeft />
          </button>
          <button
            disabled={!branched || active}
            aria-label={en ? "Forward" : "前进"}
            onClick={() => select(false)}
          >
            <ArrowRight />
          </button>
        </div>
        <div className="sw-search">
          <Search />
          <input
            value={filter}
            placeholder={en ? "Search sessions and messages" : "搜索会话和消息"}
            aria-label={en ? "Search sessions" : "搜索会话"}
            onChange={(e) => setFilter(e.target.value)}
          />
          {filter ? (
            <button aria-label={close} onClick={() => setFilter("")}>
              <X />
            </button>
          ) : (
            <>
              <SquarePen />
              <Funnel />
            </>
          )}
        </div>
        <div className="sw-list">
          {matches(title + reply + " Codex goswarm") && (
            <div
              className="sw-session"
              data-selected={!active}
              onContextMenu={(e) => {
                e.preventDefault();
                openMenu();
              }}
            >
              <button onClick={() => select(true)}>
                <span>
                  <FolderClosed />
                  goswarm
                </span>
                <strong>
                  {pinned && <Pin />}
                  {title}
                </strong>
                <span>
                  <Monitor />
                  Windows 11
                  <Brand name="Codex" />
                </span>
              </button>
              <button
                className="sw-more"
                aria-label={en ? "Session actions" : "会话操作"}
                data-cue={step === 0 && !panel && visible && !collapsed}
                onClick={openMenu}
              >
                <Ellipsis />
              </button>
            </div>
          )}
          {branched && matches(newTitle + agent + " goswarm") && (
            <div className="sw-session" data-selected={active}>
              <button onClick={() => select(false)}>
                <span>
                  <FolderClosed />
                  goswarm
                </span>
                <strong>{newTitle}</strong>
                <span>
                  <Monitor />
                  Windows 11
                  <Brand name={agent} />
                </span>
              </button>
            </div>
          )}
          {matches("design") && !branched && (
            <div className="sw-session">
              <span>
                <FolderClosed />
                design
              </span>
              <strong>
                <Pin />
                {en ? "Finish sidebar interactions" : "完成侧边栏交互设计"}
              </strong>
              <span>
                <Monitor />
                {en ? "This Mac" : "本机"}
                <Brand name="Pi" />
              </span>
            </div>
          )}
          {!filter && (
            <div className="sw-working">
              <button
                aria-expanded={working}
                onClick={() => setWorking(!working)}
              >
                {en ? "Working" : "工作中"}
                <span>1</span>
                {working ? <ChevronDown /> : <ChevronRight />}
              </button>
              {working && (
                <div className="sw-session">
                  <span>
                    <FolderClosed />
                    goswarm
                    <LoaderCircle className="sw-spin" />
                  </span>
                  <strong>
                    {en
                      ? "Refactor session directory"
                      : "重构会话目录与设备连接"}
                  </strong>
                  <span>
                    <Monitor />
                    {en ? "This Mac" : "本机"}
                    <Brand name="Codex" />
                  </span>
                </div>
              )}
            </div>
          )}
        </div>
        <div className="sw-bottom">
          <Settings />
          <ChartNoAxesColumn />
          <MonitorSmartphone />
        </div>
      </div>
      <div className="sw-main" inert={menu || picker || panel === "rename"}>
        <div className="sw-header">
          <button
            className="sw-nav"
            aria-label={en ? "Show sessions" : "显示会话"}
            onClick={() => {
              go(step);
              setCollapsed(false);
              setSidebar(true);
            }}
          >
            <Menu />
          </button>
          <button
            className="sw-title"
            aria-expanded={panel === "details"}
            onClick={() => {
              go(step);
              setPanel(panel === "details" ? null : "details");
            }}
          >
            <FolderClosed />
            <span>
              {active ? newTitle : title}
              <small>
                goswarm <Brand name={provider} />
              </small>
            </span>
            <ChevronDown />
          </button>
          <div>
            <SquareTerminal />
            <Cable />
            <Download />
          </div>
          <button
            className="sw-compact"
            aria-label={en ? "More" : "更多"}
            onClick={() => setPanel(panel === "details" ? null : "details")}
          >
            <Ellipsis />
          </button>
          {panel === "details" && (
            <div className="sw-popup sw-details">
              <strong>{active ? newTitle : title}</strong>
              <span>
                <Monitor />
                Windows 11
              </span>
              <span>
                <Brand name={provider} />
                {provider}
              </span>
              <span>
                <FolderClosed />
                /srv/goswarm
              </span>
            </div>
          )}
        </div>
        <div className="sw-log" onClick={() => setPanel(null)}>
          <div
            className="sw-messages"
            key={active ? (step >= 6 ? "sent" : "draft") : "original"}
          >
            {(!active || !delivered || agent === "Codex") && history}
            {active && delivered && (
              <>
                {agent !== "Codex" && (
                  <div className="sw-history">
                    <button
                      aria-expanded={expanded}
                      onClick={() => {
                        go(step);
                        setExpanded(!expanded);
                      }}
                    >
                      <ChevronDown />
                      {en ? "Earlier conversation" : "之前的对话"}
                    </button>
                    {expanded && (
                      <>
                        <small>{en ? "User" : "用户"}</small>
                        {request}
                        <small>{en ? "Assistant" : "助手"}</small>
                        {reply}
                        {sourceMessage && (
                          <>
                            <small>{en ? "User" : "用户"}</small>
                            {sourceMessage}
                          </>
                        )}
                      </>
                    )}
                  </div>
                )}
                <div className="sw-sent">
                  {step === 6 && (
                    <span>
                      <CircleCheck />
                      {en ? "Sent" : "已发送"}
                    </span>
                  )}
                  <div className="sw-bubble">
                    {sentFile && <small>Login.tsx</small>}
                    {question}
                  </div>
                </div>
                <div className="sw-answer" role="status">
                  <Brand name={agent} />
                  {step === 6 ? (
                    <LoaderCircle className="sw-spin" />
                  ) : (
                    <Reveal text={result} />
                  )}
                </div>
              </>
            )}
          </div>
        </div>
        <div className="sw-composer">
          {file && (
            <button onClick={() => setFile(false)}>
              Login.tsx
              <X />
            </button>
          )}
          <div className="sw-input">
            <textarea
              aria-label={hint}
              placeholder={hint}
              rows={2}
              value={message}
              data-cue={active && step === 4 && !panel && !visible}
              onFocus={() => {
                setPanel(null);
                go(step);
                edit(message);
              }}
              onChange={(e) => edit(e.target.value)}
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing
                ) {
                  e.preventDefault();
                  submit();
                }
              }}
            />
            {active && step === 5 && draft === undefined && (
              <div aria-hidden>
                <Reveal text={prompt} />
              </div>
            )}
          </div>
          <div className="sw-tools">
            <button
              aria-label={en ? "Add file" : "添加文件"}
              onClick={() => setPanel(panel === "attach" ? null : "attach")}
            >
              <Plus />
            </button>
            <button
              onClick={() => setPanel(panel === "models" ? null : "models")}
            >
              <Brand name={provider} />
              {model || (en ? "Choose model" : "选择模型")}
              <ChevronDown />
            </button>
            <button
              className="sw-send"
              aria-label={send}
              data-cue={
                active && step === 5 && !!message.trim() && !panel && !visible
              }
              disabled={!message.trim()}
              onClick={submit}
            >
              <ArrowUp />
            </button>
          </div>
          {panel === "models" && (
            <div className="sw-popup sw-models">
              {[en ? "Agent default" : "Agent 默认", "GPT-5"].map((m) => (
                <button
                  key={m}
                  onClick={() => {
                    setModel(m);
                    setPanel(null);
                  }}
                >
                  <Brand name={provider} />
                  {m}
                </button>
              ))}
            </div>
          )}
          {panel === "attach" && (
            <div className="sw-popup sw-files">
              <button
                onClick={() => {
                  setFile(true);
                  setPanel(null);
                }}
              >
                <FolderOpen />
                Login.tsx
              </button>
            </div>
          )}
        </div>
      </div>
      {visible && (
        <div
          className="sw-shade"
          onClick={() => {
            go(step);
            setSidebar(false);
          }}
        />
      )}
      {(menu || picker || panel === "rename") && (
        <div
          className="sw-layer"
          data-menu={menu}
          onClick={(e) => {
            if (e.target === e.currentTarget) dismiss();
          }}
        >
          {menu && (
            <>
              <div className="sw-popup sw-context" data-sub={step === 2}>
                <button
                  onClick={() => {
                    setPinned(!pinned);
                    go(0);
                  }}
                >
                  {pinned ? <PinOff /> : <Pin />}
                  {pinned ? (en ? "Unpin" : "取消置顶") : en ? "Pin" : "置顶"}
                </button>
                <button
                  onClick={() => {
                    go(0);
                    setRename(title);
                    setPanel("rename");
                  }}
                >
                  <Pencil />
                  {en ? "Rename" : "重命名"}
                </button>
                <button
                  data-cue={step === 1}
                  aria-expanded={step === 2}
                  onClick={() => go(step === 1 ? 2 : 1)}
                >
                  <GitBranch />
                  {en ? "Create fork" : "创建分叉"}
                  <ChevronRight />
                </button>
                <button disabled>
                  <Archive />
                  {en ? "Remove" : "移除"}
                </button>
                <hr />
                <button disabled>
                  <FolderOpen />
                  {en ? "Show in Finder" : "在访达中打开"}
                </button>
                <button disabled>
                  <Copy />
                  {en ? "Copy" : "复制"}
                  <ChevronRight />
                </button>
              </div>
              {step === 2 && (
                <div className="sw-popup sw-sub">
                  <button className="sw-compact" onClick={() => go(1)}>
                    <ArrowLeft />
                    {en ? "Back" : "返回"}
                  </button>
                  <button onClick={() => choose("Codex")}>
                    <FolderOpen />
                    {en ? "Fork in current directory" : "在当前目录创建分叉"}
                  </button>
                  <button data-cue={step === 2} onClick={() => go(3)}>
                    <Bot />
                    {en ? "Fork with another Agent" : "在其他 Agent 创建分叉"}
                  </button>
                </div>
              )}
            </>
          )}
          {picker && (
            <div
              className="sw-popup sw-picker"
              role="dialog"
              aria-label={search}
            >
              <div>
                <label>
                  <Search />
                  <input
                    aria-label={search}
                    placeholder={search}
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" && options.includes("Pi"))
                        choose("Pi");
                    }}
                  />
                  {query && (
                    <button
                      aria-label={en ? "Clear" : "清空"}
                      onClick={() => setQuery("")}
                    >
                      <X />
                    </button>
                  )}
                </label>
                <button aria-label={close} onClick={dismiss}>
                  <X />
                </button>
              </div>
              {options.map((name) => (
                <button
                  key={name}
                  disabled={name !== "Pi"}
                  data-cue={step === 3 && name === "Pi"}
                  onClick={() => choose(name)}
                >
                  <Brand name={name} />
                  {name}
                </button>
              ))}
              {!options.length && (
                <small>{en ? "No matching Agents" : "没有匹配的 Agent"}</small>
              )}
            </div>
          )}
          {panel === "rename" && (
            <div className="sw-popup sw-picker">
              <strong>{en ? "Rename session" : "重命名会话"}</strong>
              <label>
                <Pencil />
                <input
                  aria-label={en ? "Session name" : "会话名称"}
                  value={rename}
                  onChange={(e) => setRename(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && e.currentTarget.value.trim()) {
                      setTitle(e.currentTarget.value.trim());
                      dismiss();
                    }
                  }}
                />
              </label>
              <button
                disabled={!rename.trim()}
                onClick={() => {
                  setTitle(rename.trim());
                  dismiss();
                }}
              >
                {en ? "Save" : "保存"}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
