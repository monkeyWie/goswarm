import { useId, useRef, useState, type ReactNode } from "react";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  Cable,
  ChartNoAxesColumn,
  Check,
  ChevronDown,
  ChevronRight,
  CircleCheck,
  Download,
  Ellipsis,
  Eye,
  FileCode2,
  FilePenLine,
  FolderClosed,
  Funnel,
  Globe,
  LoaderCircle,
  Menu,
  MonitorSmartphone,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Search,
  Settings,
  ShieldCheck,
  Square,
  SquarePen,
  Smartphone,
  TriangleAlert,
  X,
} from "lucide-react";
import type { DemoProps } from "./shared";
import { Acceptance, Bubble, Chip, Picker, Team } from "./local-activity";
import {
  approvalStep,
  delays,
  empty,
  machines,
  members,
  scene,
  suggestions,
  type Message,
  type Target,
} from "./local-story";
import { PlatformIcon } from "../platform-icon";
import "./local.css";
import "./local-activity.css";

export { approvalStep, delays };

function Stream({ text }: { text: string }) {
  return (
    <>
      {Array.from(text, (char, i) => (
        <span
          className="ls-letter"
          key={i}
          style={{
            animationDelay: `calc(var(--step-time) * ${((i + 0.5) * 0.86) / text.length})`,
          }}
        >
          {char}
        </span>
      ))}
    </>
  );
}

const sessions = [
  {
    project: "swarm-web",
    agent: "codex-app",
    file: "SignIn.tsx",
    title: ["Password reset", "找回密码"],
    prompt: [
      "How can we add “Forgot password?” without slowing down sign-in?",
      "登录页想加个「忘记密码」，怎么做才不会拖慢加载？",
    ],
    answer: [
      "Put a link below the password field. Load the reset form only when someone clicks it.",
      "在密码框下方加一个「忘记密码」入口。用户点开时再加载重置表单，这样就不会拖慢登录页。",
    ],
    patch: ` export function SignIn() {
-  return <form />
+  return (
+    <form onSubmit={signIn}>
+      <input name="email" type="email" required />
+      <input name="password" type="password" required />
+      <button>Sign in</button>
+    </form>
+  )
 }`,
  },
  {
    project: "swarm-api",
    device: machines[0],
    agent: "claude-code",
    file: "auth.ts",
    title: ["Review the auth API", "审查登录接口"],
    prompt: [
      "Check how expired sessions are handled.",
      "检查会话过期时的返回值。",
    ],
    answer: [
      "Expired sessions now return 401 so the client can request a fresh sign-in.",
      "会话过期时改为返回 401，客户端可以据此提示重新登录。",
    ],
    patch: ` if (expired) {
-  return status(500)
+  return status(401)
 }`,
  },
  {
    project: "swarm-web",
    device: machines[1],
    agent: "codex-app",
    file: "Profile.tsx",
    title: ["Add a sign-out button", "添加退出登录按钮"],
    prompt: [
      "Put sign-out under the profile.",
      "在个人资料下加个退出登录按钮。",
    ],
    answer: [
      "Added a sign-out button below the profile.",
      "已在个人资料下方添加退出登录按钮。",
    ],
    patch: ` <Profile />
+<button onClick={signOut}>Sign out</button>`,
  },
  {
    project: "design-system",
    agent: "pi",
    file: "theme.css",
    title: ["Update dark mode colors", "调整深色主题配色"],
    prompt: ["Increase contrast for form hints.", "提高表单提示的文字对比度。"],
    answer: [
      "Updated the hint color in dark mode.",
      "已调亮深色模式下的提示文字。",
    ],
    patch: ` .dark {
-  --hint: #71717a;
+  --hint: #a1a1aa;
 }`,
  },
  {
    project: "swarm-api",
    device: machines[0],
    agent: "claude-code",
    file: "README.md",
    title: ["Document local setup", "整理本地开发文档"],
    prompt: [
      "Add the test command to the README.",
      "在 README 里补充测试命令。",
    ],
    answer: [
      "Documented the test command after installation.",
      "已在安装步骤后补充测试命令。",
    ],
    patch: ` npm install
+npm test`,
  },
];
const reset = {
  file: "SignIn.tsx",
  patch: `+const ResetForm = lazy(() => import("./ResetForm"))
+
 export function SignIn() {
+  const [reset, setReset] = useState(false)
+  if (reset) return <Suspense><ResetForm /></Suspense>
   return (
     <form onSubmit={signIn}>
       <input name="email" type="email" required />
       <input name="password" type="password" required />
+      <button type="button" onClick={() => setReset(true)}>
+        Forgot password?
+      </button>
       <button>Sign in</button>
     </form>
   )
 }`,
};

function Delta({ patch }: { patch: string }) {
  const lines = patch.split("\n");
  return (
    <>
      <span className="ls-pass">
        +{lines.filter((l) => l.startsWith("+")).length}
      </span>
      <span className="ls-minus">
        −{lines.filter((l) => l.startsWith("-")).length}
      </span>
    </>
  );
}
function Diff({ file, patch }: { file: string; patch: string }) {
  let before = 0,
    after = 0;
  return (
    <details open>
      <summary>
        <ChevronRight />
        <FileCode2 />
        {file}
        <Delta patch={patch} />
      </summary>
      {patch.split("\n").map((line, i) => (
        <code key={i} data-mark={line[0]}>
          <i>{line[0] !== "+" && ++before}</i>
          <i>{line[0] !== "-" && ++after}</i>
          <span>
            {line
              .split(
                /(\b(?:return|import|export|function|const|expect)\b|"[^"]*")/g,
              )
              .map((part, j) => (j % 2 ? <b key={j}>{part}</b> : part))}
          </span>
        </code>
      ))}
    </details>
  );
}

export default function Demo({ step, go, en, hero }: DemoProps) {
  const copy = (english: string, chinese: string) => (en ? english : chinese);
  const lang = en ? 0 : 1;
  const [index, select] = useState(0);
  const [drawer, setDrawer] = useState(false);
  const [hidden, hide] = useState(false);
  const [search, filter] = useState("");
  const [project, group] = useState("");
  const [panel, setPanel] = useState<keyof typeof titles | "">("");
  const [draft, setDraft] = useState<Message>();
  const [sent, setSent] = useState<Message>();
  const [verification, setVerification] = useState<Message>();
  const [selected, highlight] = useState(0);
  const [dismissed, dismiss] = useState(false);
  const [denied, deny] = useState(false);
  const [mobile, setMobile] = useState(true);
  const [resetting, setResetting] = useState(false);
  const pickerId = useId();
  const [model, pick] = useState(0);
  const [query, find] = useState("");
  const [effort, tune] = useState(2);
  const [permission, permit] = useState(0);
  const [email, editEmail] = useState("alex@");
  const [result, validate] = useState("");
  const [expanded, expand] = useState(true);
  const [fresh, start] = useState(false);

  const field = useRef<HTMLTextAreaElement>(null);
  const item = sessions[index];
  const story = scene(step, en);
  const { busy, phase } = story;
  const task = sent ?? story.task;
  const check = verification ?? story.check;
  const message = draft ?? story.message;
  const { text: value, refs } = message;
  const picker = !panel && !drawer && !dismissed && suggestions(message);
  const typing = story.typing && !draft;
  const hasPhone = mobile && story.phone;
  const team =
    story.team &&
    (!verification || !!sent) &&
    members.some((name) => task.refs.includes(name));
  const main = !fresh && index === 0;
  const plain = sent && !team;
  const models =
    item.agent === "claude-code"
      ? ["Claude Sonnet 4.6", "Claude Opus 4.6"]
      : ["GPT-5.4", "GPT-5.4 mini", "GPT-5.3-Codex"];
  const levels = en
    ? ["Low", "Medium", "High", "Extra high"]
    : ["低", "中", "高", "极高"];
  const modes = en
    ? ["Default permissions", "Read only", "Full access"]
    : ["默认权限", "只读", "完全访问"];
  const shields = [ShieldCheck, Eye, TriangleAlert];
  const Shield = shields[permission];
  const editing = main && team && permission !== 1;
  const active = editing ? reset : item;
  const local = copy("Local", "本机");
  function deviceLabel(device?: (typeof machines)[number]) {
    return (
      <>
        <PlatformIcon platform={device === machines[1] ? "windows" : "macos"} />
        {device ?? local}
      </>
    );
  }
  const close = copy("Close", "关闭");
  const modelTitle = copy("Choose model", "选择模型");
  const preview = copy("Preview", "预览");
  const diff = copy("View changes", "查看改动");
  const settings = copy("Settings", "设置");
  const searchLabel = copy("Search sessions", "搜索会话和消息");
  const action = busy ? copy("Stop", "停止") : copy("Send", "发送");
  const logo = (
    <img
      alt={
        item.agent === "codex-app"
          ? "Codex"
          : item.agent === "pi"
            ? "Pi"
            : "Claude Code"
      }
      src={`/studio/${item.agent}.svg`}
    />
  );
  function show(name: typeof panel = "") {
    go(step, !name && busy && !drawer && !draft);
    setPanel(name);
    find("");
  }
  function switchTo(i: number) {
    start(false);
    select(i);
    setDrawer(false);
    setDraft(undefined);
    setSent(undefined);
    setVerification(undefined);
    setMobile(true);
    deny(false);
    highlight(0);
    dismiss(false);
    setResetting(false);
    validate("");
    setPanel("");
    expand(true);
    pick(0);
    permit(0);
    go(0);
  }
  function edit(next: Message) {
    go(step);
    highlight(0);
    dismiss(false);
    setDraft(next);
  }
  function accept(name: Target) {
    if (!picker) return;
    if (!draft && name === picker.options[0]) {
      go(step + 1, true);
      return;
    }
    field.current?.focus({ preventScroll: true });
    edit({ refs: [...refs, name], text: picker.before });
  }
  function send() {
    if (busy) {
      edit(draft ?? (story.devices ? check : task));
      go(story.devices && team ? story.startDevices - 1 : 0);
      return;
    }
    if (!value.trim() && !refs.length) return;
    field.current?.blur();
    setDraft(undefined);
    highlight(0);
    dismiss(false);
    setMobile(true);
    deny(false);
    if (machines.some((name) => refs.includes(name))) {
      setSent(team ? task : undefined);
      setVerification(message);
      go(story.startDevices, true);
    } else {
      setVerification(undefined);
      setSent(message);
      const delegated =
        members.some((name) => refs.includes(name)) && permission !== 1;
      go(delegated ? story.startTeam : 0, delegated);
    }
  }
  function decide(choice: "allow" | "deny" | "retry") {
    deny(choice === "deny");
    if (choice === "retry") {
      setMobile(true);
      go(approvalStep);
    } else if (choice === "deny") go(delays.length);
    else go(approvalStep + 1, true);
  }
  // Looking at a working task must not leave its spinner paused forever.
  function resumeWork() {
    go(step, busy && !draft);
  }
  const acceptance = {
    resume: resumeWork,
    scene: story,
    en,
    check,
    denied,
    decide,
    previous: team ? task : undefined,
  };
  function icon(label: string, child: ReactNode, click: () => void, cls = "") {
    return (
      <button
        type="button"
        className={"ls-icon " + cls}
        title={label}
        aria-label={label}
        onClick={click}
      >
        {child}
      </button>
    );
  }
  const titles = {
    model: modelTitle,
    access: copy("Permissions", "权限"),
    diff,
    source: diff,
    preview,
    settings,
    filter: copy("Filter by project", "按项目筛选"),
    info: copy("Session information", "会话信息"),
    more: copy("More", "更多"),
    ports: copy("Ports", "端口"),
    downloads: copy("Downloads", "下载"),
    usage: copy("Usage", "用量"),
    devices: copy("Devices", "设备"),
    attach: copy("Reference file", "引用文件"),
    new: copy("New session", "新建会话"),
  };
  const tool = (name: keyof typeof titles, child: ReactNode, cls = "") =>
    icon(titles[name], child, () => show(name), cls);
  const visible = sessions
    .map((s, i) => ({ ...s, i }))
    .filter(
      (s) =>
        (!project || s.project === project) &&
        [
          s.device ?? local,
          s.project,
          s.title[lang],
          s.prompt[lang],
          s.answer[lang],
          s.file,
        ]
          .join(" ")
          .toLowerCase()
          .includes(search.trim().toLowerCase()),
    );
  const review = (
    <button type="button" className="ls-file" onClick={() => show("diff")}>
      <FilePenLine />
      {active.file}
      <Delta patch={active.patch} />
      <ChevronRight />
    </button>
  );
  return (
    <div
      className="demo-local"
      data-hero={hero}
      data-phase={phase}
      data-phone={hasPhone}
      data-drawer={drawer}
      data-hidden={hidden}
      onKeyDown={(e) => {
        if (e.key === "Escape" && (panel || drawer)) {
          e.preventDefault();
          e.stopPropagation();
          if (panel) show();
          else setDrawer(false);
        }
      }}
    >
      {drawer && (
        <button
          type="button"
          aria-label={close}
          className="ls-shade ls-mobile"
          onClick={() => setDrawer(false)}
        />
      )}
      <div className="ls-side">
        <div className="ls-bar">
          <i className="ls-lamps" />
          <img src="/studio/mark.svg" alt="Goswarm" />
          {icon(copy("Hide sidebar", "隐藏侧栏"), <PanelLeftClose />, () => {
            go(step);
            hide(!drawer);
            setDrawer(false);
          })}
          {icon(copy("Previous session", "上一个会话"), <ArrowLeft />, () =>
            switchTo((index + sessions.length - 1) % sessions.length),
          )}
          {icon(copy("Next session", "下一个会话"), <ArrowRight />, () =>
            switchTo((index + 1) % sessions.length),
          )}
        </div>
        <div className="ls-find">
          <Search />
          <input
            aria-label={searchLabel}
            placeholder={searchLabel}
            type="search"
            value={search}
            onFocus={() => go(step)}
            onChange={(e) => filter(e.target.value)}
          />
          {icon(titles.new, <SquarePen />, () => {
            switchTo(index);
            start(true);
            setDraft(empty);
          })}
          {tool("filter", <Funnel />, project ? "ls-pass" : "")}
        </div>
        <div className="ls-list">
          {visible.map((s) => (
            <button
              type="button"
              key={s.file}
              aria-current={!fresh && s.i === index}
              onClick={() => switchTo(s.i)}
            >
              <span>
                <FolderClosed />
                {s.project}
              </span>
              <strong>{s.title[lang]}</strong>
              <span>
                {deviceLabel(s.device)}
                {busy && s.i === index && <LoaderCircle className="ls-spin" />}
                <img src={`/studio/${s.agent}.svg`} alt="" />
              </span>
            </button>
          ))}
          {!visible.length && (
            <button
              type="button"
              onClick={() => {
                filter("");
                group("");
              }}
            >
              {copy("Clear filters", "清除筛选")}
            </button>
          )}
        </div>
        <div className="ls-foot">
          {tool("settings", <Settings />)}
          <span />
          {tool("usage", <ChartNoAxesColumn />)}
          {tool("devices", <MonitorSmartphone />)}
        </div>
      </div>
      <div className="ls-main">
        <div className="ls-header">
          {icon(
            copy("Show sidebar", "显示侧栏"),
            <PanelLeftOpen />,
            () => {
              hide(false);
              go(step);
            },
            "ls-reopen",
          )}
          {icon(
            copy("Sessions", "会话"),
            <Menu />,
            () => {
              setDrawer(true);
              go(step);
            },
            "ls-mobile",
          )}
          <button
            type="button"
            className="ls-title"
            onClick={() => show("info")}
          >
            <span>{fresh ? sent?.text || titles.new : item.title[lang]}</span>
            <span>
              <FolderClosed />
              {item.project}
              <ChevronDown />
            </span>
            {logo}
          </button>
          {story.phone &&
            !mobile &&
            icon(
              copy("Control from iPhone", "用 iPhone 远程控制"),
              <Smartphone />,
              () => setMobile(true),
            )}
          {index === 0 && tool("preview", <Globe />, "ls-wide")}
          {tool("ports", <Cable />, "ls-wide")}
          {tool("downloads", <Download />, "ls-wide")}
          {tool("more", <Ellipsis />, "ls-mobile")}
        </div>
        <div className="ls-scroll" key={index} tabIndex={0}>
          <div className="ls-thread">
            {main && (
              <>
                <div className="ls-msg">{item.prompt[lang]}</div>
                <div className="ls-author">{logo}Codex</div>
                <button
                  type="button"
                  className="ls-read"
                  onClick={() => show("source")}
                >
                  <FileCode2 />
                  {copy("Read", "读取")} {item.file}
                  <ChevronRight />
                </button>
                <div>
                  {phase === "plan" && !sent && !draft ? (
                    <Stream text={item.answer[lang]} />
                  ) : (
                    item.answer[lang]
                  )}
                </div>
              </>
            )}
            {!fresh && !main && (
              <>
                <div className="ls-msg">{item.prompt[lang]}</div>
                <button
                  type="button"
                  className="ls-work"
                  aria-expanded={expanded}
                  onClick={() => {
                    go(step);
                    expand(!expanded);
                  }}
                >
                  {copy("Worked for 2m 16s", "已处理 2 分 16 秒")}
                  {expanded ? <ChevronDown /> : <ChevronRight />}
                </button>
                {expanded && (
                  <div className="ls-events">
                    <span>
                      <Search />
                      {copy("Read", "读取")} {item.project}/package.json
                    </span>
                    <span>
                      <FilePenLine />
                      {copy("Edited", "编辑")} {item.file}
                    </span>
                  </div>
                )}
                <div>{item.answer[lang]}</div>
                <button
                  type="button"
                  className="ls-file"
                  onClick={() => show("source")}
                >
                  <FilePenLine />
                  {item.file}
                  <Delta patch={item.patch} />
                  <ChevronRight />
                </button>
              </>
            )}
            {plain && !story.devices && (
              <>
                <Bubble message={sent} />
                <div className="ls-arrive">
                  {permission === 1
                    ? copy(
                        "I can review the files in read-only mode.",
                        "只读模式下可以查看文件。",
                      )
                    : item.answer[lang]}
                </div>
              </>
            )}
            {team && (
              <>
                <Team
                  scene={story}
                  en={en}
                  task={task}
                  resume={resumeWork}
                  inspect={() => show("diff")}
                />
                <div className="ls-activity">
                  {story.reviewed ? (
                    <button
                      type="button"
                      className="ls-file ls-arrive"
                      onClick={() => show(editing ? "preview" : "diff")}
                    >
                      <Globe />
                      {editing
                        ? copy("Preview password reset", "预览找回密码")
                        : diff}
                      <ChevronRight />
                    </button>
                  ) : (
                    <span className="ls-working ls-arrive" key={phase}>
                      <LoaderCircle className="ls-spin" />
                      {!task.refs.includes(members[0]) ||
                      !task.refs.includes(members[1])
                        ? copy(
                            "Working on the sign-in page…",
                            "正在更新登录页…",
                          )
                        : phase === "implement"
                          ? copy(
                              "Claude Code is adding the reset link…",
                              "Claude Code 正在添加找回密码入口…",
                            )
                          : copy(
                              "Antigravity is lazy-loading the reset form…",
                              "Antigravity 正在将重置表单改成按需加载…",
                            )}
                    </span>
                  )}
                </div>
              </>
            )}
            {story.devices && <Acceptance {...acceptance} />}
          </div>
        </div>
        {!busy &&
          !story.devices &&
          !picker &&
          ((!main && !fresh) || editing) && (
            <button
              className="ls-pill"
              type="button"
              title={diff}
              onClick={() => show("diff")}
            >
              {copy("1 file changed", "1 个文件已更改")}
              <Delta patch={active.patch} />
              <ChevronRight />
            </button>
          )}
        <div
          className="ls-compose"
          data-expanded={
            !!value || !!refs.length || panel === "model" || panel === "access"
          }
        >
          {picker && (
            <Picker
              {...picker}
              selected={selected}
              accept={accept}
              en={en}
              id={pickerId}
            />
          )}
          {refs.length > 0 && (
            <div className="ls-refs">
              {refs.map((name) => (
                <button
                  type="button"
                  key={name}
                  title={copy("Remove ", "移除 ") + name}
                  onClick={() => {
                    field.current?.focus({ preventScroll: true });
                    edit({ text: value, refs: refs.filter((n) => n !== name) });
                  }}
                >
                  <Chip name={name} />
                </button>
              ))}
            </div>
          )}
          <div className="ls-editor">
            <textarea
              ref={field}
              data-cue={
                (phase === "plan" || phase === "review") &&
                !panel &&
                !drawer &&
                !draft
              }
              rows={2}
              aria-label={copy("Message", "消息")}
              aria-controls={picker ? pickerId : undefined}
              aria-activedescendant={
                picker && picker.options.length
                  ? pickerId + selected
                  : undefined
              }
              aria-autocomplete="list"
              placeholder={copy("Send a message…", "发送消息…")}
              value={value}
              onFocus={() => edit(message)}
              onChange={(e) => edit({ refs, text: e.target.value })}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing) return;
                if (picker && e.key === "Escape") {
                  e.preventDefault();
                  e.stopPropagation();
                  dismiss(true);
                  return;
                }
                if (picker && picker.options.length && !e.shiftKey) {
                  const n = picker.options.length;
                  if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                    e.preventDefault();
                    highlight(
                      (selected + (e.key === "ArrowUp" ? -1 : 1) + n) % n,
                    );
                    return;
                  }
                  if (e.key === "Enter" || e.key === "Tab") {
                    e.preventDefault();
                    accept(picker.options[selected]);
                    return;
                  }
                }
                if (e.key === "Backspace" && !value && refs.length) {
                  e.preventDefault();
                  edit({ text: "", refs: refs.slice(0, -1) });
                }
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  if (!busy) send();
                }
              }}
            />
            {typing && (
              <div aria-hidden="true">
                <Stream text={value} />
              </div>
            )}
          </div>
          {tool("attach", <Plus />, "ls-add")}
          <button
            type="button"
            className="ls-access"
            title={modes[permission]}
            aria-label={modes[permission]}
            onClick={() => show("access")}
          >
            <Shield />
            <span>{modes[permission]}</span>
            <ChevronDown />
          </button>
          <button
            type="button"
            className="ls-model"
            title={modelTitle}
            onClick={() => show("model")}
          >
            {logo}
            <span>{panel === "model" ? modelTitle : models[model]}</span>
            {panel !== "model" && <small>{levels[effort]}</small>}
            <ChevronDown />
          </button>
          <button
            type="button"
            className="ls-send"
            disabled={!busy && !value.trim() && !refs.length}
            data-cue={story.sending && !panel && !drawer && !draft}
            aria-label={action}
            title={action}
            onClick={send}
          >
            {busy ? <Square fill="currentColor" /> : <ArrowUp />}
          </button>
        </div>
      </div>
      {hasPhone && (
        <Acceptance
          {...acceptance}
          phone
          close={() => {
            setMobile(false);
            resumeWork();
          }}
        />
      )}
      {panel && (
        <div
          className="ls-layer"
          data-panel={panel}
          onClick={(e) => {
            if (e.target === e.currentTarget) show();
          }}
        >
          <div
            className="ls-popup"
            role="dialog"
            aria-label={titles[panel]}
            key={panel}
          >
            <div className="ls-heading">
              {titles[panel]}
              {icon(close, <X />, () => show())}
            </div>
            {(panel === "diff" || panel === "source") && (
              <Diff {...(panel === "source" ? item : active)} />
            )}
            {panel === "model" && (
              <>
                <input
                  type="search"
                  placeholder={copy("Search models", "搜索模型")}
                  aria-label={copy("Search models", "搜索模型")}
                  value={query}
                  onChange={(e) => find(e.target.value)}
                />
                {models.map(
                  (m, i) =>
                    m.toLowerCase().includes(query.toLowerCase()) && (
                      <button type="button" key={m} onClick={() => pick(i)}>
                        {logo}
                        {m}
                        {model === i && <Check />}
                      </button>
                    ),
                )}
                {!models.some((m) =>
                  m.toLowerCase().includes(query.toLowerCase()),
                ) && copy("No matching models", "未找到模型")}
                <label>
                  {copy("Reasoning effort", "思考强度")} · {levels[effort]}
                  <input
                    type="range"
                    min={0}
                    max={3}
                    value={effort}
                    onChange={(e) => tune(Number(e.target.value))}
                  />
                </label>
              </>
            )}
            {panel === "access" &&
              modes.map((m, i) => {
                const Icon = shields[i];
                return (
                  <button
                    type="button"
                    key={m}
                    onClick={() => {
                      permit(i);
                      show();
                    }}
                  >
                    <Icon />
                    {m}
                    {permission === i && <Check />}
                  </button>
                );
              })}
            {panel === "filter" &&
              ["", ...new Set(sessions.map((s) => s.project))].map((p) => (
                <button
                  type="button"
                  key={p}
                  onClick={() => {
                    group(p);
                    show();
                  }}
                >
                  <FolderClosed />
                  {p || copy("All projects", "全部项目")}
                  {project === p && <Check />}
                </button>
              ))}
            {panel === "preview" && (
              <>
                <strong>
                  {resetting
                    ? copy("Reset password", "重置密码")
                    : copy("Welcome back", "欢迎回来")}
                </strong>
                <input
                  type="email"
                  autoComplete="off"
                  aria-label={copy("Email", "邮箱")}
                  value={email}
                  onChange={(e) => {
                    editEmail(e.target.value);
                    validate("");
                  }}
                />
                {!resetting && (
                  <div aria-label={copy("Password", "密码")}>••••••••••</div>
                )}
                {editing && (
                  <button
                    type="button"
                    onClick={() => {
                      setResetting(!resetting);
                      validate("");
                    }}
                  >
                    {resetting
                      ? copy("Back to sign in", "返回登录")
                      : copy("Forgot password?", "忘记密码？")}
                  </button>
                )}
                <button
                  type="button"
                  className="ls-login"
                  onClick={() =>
                    validate(
                      /^[^\s@]+@[^\s@]+$/.test(email)
                        ? resetting
                          ? copy("Check your inbox", "请查收重置邮件")
                          : copy("Signed in", "登录成功")
                        : copy("Enter a valid email", "请输入有效邮箱"),
                    )
                  }
                >
                  {resetting
                    ? copy("Send reset link", "发送重置链接")
                    : copy("Sign in", "登录")}
                </button>
                <span role="status">{result}</span>
              </>
            )}
            {panel === "info" && (
              <>
                <strong>
                  {fresh ? sent?.text || titles.new : item.title[lang]}
                </strong>
                <span>
                  {deviceLabel(item.device)} · {item.project}
                </span>
                <span>
                  {logo}
                  {models[model]} · {levels[effort]}
                </span>
                {review}
              </>
            )}
            {(panel === "settings" || panel === "more") && (
              <>
                <button type="button" onClick={() => show("model")}>
                  {logo}
                  {models[model]}
                  <ChevronRight />
                </button>
                <button type="button" onClick={() => show("access")}>
                  <Shield />
                  {modes[permission]}
                  <ChevronRight />
                </button>
                {panel === "more" && (
                  <>
                    {index === 0 && (
                      <button type="button" onClick={() => show("preview")}>
                        <Globe />
                        {preview}
                      </button>
                    )}
                    <button type="button" onClick={() => show("ports")}>
                      <Cable />
                      {titles.ports}
                    </button>
                    <button type="button" onClick={() => show("downloads")}>
                      <Download />
                      {titles.downloads}
                    </button>
                  </>
                )}
              </>
            )}
            {panel === "ports" && (
              <button type="button" onClick={() => show("preview")}>
                <Globe />
                swarm-web · localhost:5173
                <ChevronRight />
              </button>
            )}
            {panel === "downloads" && copy("No downloads", "暂无下载")}
            {panel === "devices" && (
              <>
                <span>
                  <PlatformIcon platform="macos" />
                  MacBook Pro · {local}
                  <CircleCheck className="ls-pass" />
                </span>
                {machines.map((name) => (
                  <button
                    type="button"
                    key={name}
                    onClick={() => {
                      show();
                      field.current?.focus({ preventScroll: true });
                      edit({
                        refs: [...new Set([...refs, name])],
                        text: value,
                      });
                    }}
                  >
                    {deviceLabel(name)}
                    <CircleCheck className="ls-pass" />
                  </button>
                ))}
              </>
            )}
            {panel === "usage" && (
              <>
                <span>{copy("Context used", "上下文已用")} · 24%</span>
                <meter value={24} max={100} />
              </>
            )}
            {panel === "attach" && (
              <button
                type="button"
                onClick={() => {
                  show();
                  field.current?.focus();
                  if (main)
                    edit({
                      refs: [...new Set<Target>([...refs, "SignIn.tsx"])],
                      text: value,
                    });
                  else edit({ refs, text: value + "@" + active.file + " " });
                }}
              >
                <FileCode2 />
                {active.file}
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
