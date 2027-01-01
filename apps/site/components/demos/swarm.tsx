import { useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  Cable,
  ChartNoAxesColumn,
  Check,
  ChevronDown,
  CircleAlert,
  Clock,
  CornerUpLeft,
  Download,
  Ellipsis,
  FolderClosed,
  Funnel,
  Menu,
  Monitor,
  MonitorSmartphone,
  PanelLeft,
  Pin,
  Plus,
  Search,
  Settings,
  SquarePen,
  SquareTerminal,
  X,
} from "lucide-react";
import paths from "../../../../internal/brandicons/paths.json";
import codex from "../../../../internal/brandicons/agents/codex-app.svg?inline";
import claude from "../../../../internal/brandicons/agents/claude-code.svg?inline";
import zcode from "../../../../internal/brandicons/agents/zcode.svg?inline";
import pi from "../../../../internal/brandicons/agents/pi.svg?inline";
import { SwarmIcon } from "../swarm-icon";
import type { DemoProps } from "./shared";
import "./swarm.css";

export const delays = [2600, 2300, 2200, 2600, 1800, 1900, 2900, 2600];

function Mark({ src }: { src: string }) {
  return (
    <span
      aria-hidden="true"
      className="sw-mark"
      style={{
        maskImage: 'url("' + src + '")',
        backgroundColor: src === claude ? "#df7755" : undefined,
      }}
    />
  );
}
function Brand({ apple = false }: { apple?: boolean }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
      <path d={apple ? paths.apple : paths.goswarm} />
    </svg>
  );
}

type Status = "done" | "approval" | "running" | "waiting";
function statusLabel(state: Status, en: boolean) {
  return {
    done: en ? "Completed" : "已完成",
    approval: en ? "Approval required" : "等待审批",
    running: en ? "Running" : "运行中",
    waiting: en ? "Queued" : "排队中",
  }[state];
}
function Badge({ state, en }: { state: Status; en: boolean }) {
  const label = statusLabel(state, en);
  return (
    <span
      className="sw-status"
      data-state={state}
      role="img"
      aria-label={label}
      title={label}
    >
      {state === "done" ? (
        <Check />
      ) : state === "approval" ? (
        <CircleAlert />
      ) : state === "waiting" ? (
        <Clock />
      ) : (
        <i />
      )}
    </span>
  );
}

function Stream({ text }: { text: string }) {
  return (
    <span aria-label={text}>
      {Array.from(text).map((char, i) => (
        <span
          aria-hidden="true"
          key={i}
          style={{
            animationDelay:
              "calc(var(--step-time) * " + (i * 0.65) / text.length + ")",
          }}
        >
          {char}
        </span>
      ))}
    </span>
  );
}

function Edges() {
  return (
    <>
      <svg
        className="sw-wide"
        viewBox="0 0 100 168"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path d="M29.6 84H32.25V39H34.4 M32.25 84V129H34.4 M33.8 36L34.5 39L33.8 42 M33.8 126L34.5 129L33.8 132 M64.8 39H68.15V129H64.8 M68.15 84H70 M69.4 81L70.1 84L69.4 87" />
      </svg>
      <svg
        className="sw-tall"
        viewBox="0 0 300 311"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path d="M150 78V95 M72 109V95H228V109 M68 105L72 110L76 105 M224 105L228 110L232 105 M72 190V211H228V190 M150 211V230 M146 226L150 231L154 226" />
      </svg>
    </>
  );
}

function workflow(en: boolean, step: number) {
  const report = en
    ? "Review complete. All 12 sync tests passed, including reconnect and duplicate delivery."
    : "代码审查完成，12 项同步测试全部通过，覆盖断线重连与重复投递。";
  return [
    {
      title: en ? "Plan validation" : "制定验证方案",
      agent: codex,
      device: "Studio MacBook Pro",
      state: "done",
      prompt: en
        ? "Plan how to verify the sync changes."
        : "为同步逻辑变更制定验证方案。",
      reply: en
        ? "Check cursor updates in review and run reconnect and deduplication tests in parallel."
        : "审查同步游标的更新时机，同时验证断线重连和消息去重。",
    },
    {
      title: en ? "Review code" : "审查代码",
      agent: claude,
      device: "Mac mini",
      state: step >= 4 ? "done" : "running",
      prompt: en
        ? "Review cursor updates after reconnect."
        : "检查重连后的同步游标更新逻辑。",
      reply:
        step >= 4
          ? en
            ? "The cursor advances only after the batch is saved. Retries preserve the last confirmed position."
            : "游标只在整批消息保存后推进。重试会保留上次确认的位置。"
          : en
            ? "Checking when the cursor advances in the retry path…"
            : "正在检查重试分支中更新游标的时机…",
    },
    {
      title: en ? "Integration tests" : "运行集成测试",
      agent: zcode,
      device: en ? "Regression" : "回归测试",
      state: step < 3 ? "approval" : step < 5 ? "running" : "done",
      prompt: en
        ? "Run the sync integration tests."
        : "运行同步模块的集成测试。",
      reply:
        step < 3
          ? en
            ? "The test suite is ready to run."
            : "已准备好同步模块的测试用例。"
          : step < 5
            ? en
              ? "Reconnection passed. Checking duplicate delivery after a retry…"
              : "断线重连测试通过。正在验证重试后是否会重复投递…"
            : en
              ? "All 12 tests passed. No duplicate messages after reconnect."
              : "12 项测试全部通过，重连后没有重复消息。",
    },
    {
      title: en ? "Write report" : "汇总报告",
      agent: codex,
      device: "Studio MacBook Pro",
      state: step < 5 ? "waiting" : step < 7 ? "running" : "done",
      prompt: en
        ? "Summarize the review and test results."
        : "汇总代码审查和集成测试结果。",
      reply:
        step < 5
          ? en
            ? "Waiting for code review and integration tests."
            : "等待代码审查和集成测试完成。"
          : report,
    },
  ] as const;
}

type Panel =
  | "models"
  | "add"
  | "devices"
  | "terminal"
  | "sessions"
  | "settings"
  | "progress";
// Nonnegative session IDs follow the node order in the workflow.
const main = -1,
  design = -2,
  draft = -3;
export default function Demo({ step, go, en, hero }: DemoProps) {
  const tasks = workflow(en, step);
  const title = en
    ? "Session directory and device links"
    : "重构会话目录与设备连接";
  const summary = en ? "Verify sync changes" : "验证同步逻辑的变更";
  const pinned = en ? "Finish sidebar interactions" : "完成侧边栏交互设计";
  const local = en ? "Local" : "本机";
  const [manual, setManual] = useState<{
    step: number;
    session: number;
    open: boolean;
  }>();
  const [sidebar, setSidebar] = useState<boolean>();
  const [panel, setPanel] = useState<Panel>();
  const [query, setQuery] = useState("");
  const [working, setWorking] = useState(true);
  const [filter, setFilter] = useState(false);
  const [models, setModels] = useState<Record<number, string>>({});
  const [drafts, setDrafts] = useState<Record<number, string>>({});
  const [messages, setMessages] = useState<Record<number, string[]>>({});
  // Manual navigation keeps the workflow frozen at the current frame.
  const override = manual?.step === step ? manual : undefined;
  const session =
    override?.session ?? (step === 2 || step === 3 ? 2 : step === 6 ? 3 : main);
  const open = override?.open ?? (step > 0 && step < delays.length);
  const child = tasks[session];
  const current =
    child?.title ??
    (session === design
      ? pinned
      : session === draft
        ? en
          ? "New chat"
          : "新会话"
        : title);
  const icon = child?.agent ?? (session === design ? pi : codex);
  const complete = tasks.filter((t) => t.state === "done").length;
  const status =
    tasks[2].state === "approval"
      ? "approval"
      : complete === tasks.length
        ? "done"
        : "running";
  const cue = (n: number) => !override && !panel && step === n;
  const back = en ? "Back to parent session" : "返回主会话";
  const text = drafts[session] ?? "";
  const modelLabel = en ? "Choose model" : "选择模型";
  const model =
    models[session] ??
    (session === 1
      ? en
        ? "Sonnet 4.6 · High"
        : "Sonnet 4.6 · 高"
      : modelLabel);
  const entries = [
    [main, title],
    ...tasks.map((task, i) => [i, task.title] as const),
    [design, pinned],
  ] as const;
  function visit(id: number, expanded = open) {
    go(step);
    setManual({ step, session: id, open: expanded });
    setPanel(undefined);
    if (sidebar === true) setSidebar(undefined);
  }
  function toggle(next: Panel) {
    go(step);
    setPanel(panel === next ? undefined : next);
  }
  function send() {
    if (!text.trim()) return;
    go(step);
    setMessages({
      ...messages,
      [session]: [...(messages[session] ?? []), text.trim()].slice(-10),
    });
    setDrafts({ ...drafts, [session]: "" });
    setPanel(undefined);
  }
  const searchLabel = en
    ? "Search chats, projects and messages"
    : "搜索会话、项目和消息";
  const match = (name: string) =>
    name.toLowerCase().includes(query.trim().toLowerCase());
  const sidebarLabel = en ? "Toggle sidebar" : "切换侧边栏";
  const devices = en ? "Devices" : "设备";
  const terminal = en ? "Terminal" : "终端";
  const parentRequest = en
    ? "Check the sync changes, run the tests and send me a report."
    : "检查这次同步逻辑的变更，测试后给我一份报告。";
  const parentReply = en
    ? "The plan is ready. Code review and integration tests are running in parallel."
    : "验证方案已就绪，代码审查和集成测试正在并行推进。";
  return (
    <div
      className="demo-swarm"
      data-hero={hero}
      data-sidebar={sidebar}
      onKeyDown={(e) => {
        if (e.key === "Escape" && (panel || sidebar || child)) {
          e.stopPropagation();
          if (panel) setPanel(undefined);
          else if (sidebar) setSidebar(false);
          else visit(main);
        }
      }}
    >
      {sidebar && (
        <button
          type="button"
          className="sw-shade"
          aria-label={sidebarLabel}
          onClick={() => setSidebar(false)}
        />
      )}
      <aside>
        <div className="sw-window">
          <i />
          <Brand />
          <button
            type="button"
            title={sidebarLabel}
            onClick={() => setSidebar(false)}
          >
            <PanelLeft />
          </button>
          <button
            type="button"
            disabled={!child && session === main}
            title={back}
            onClick={() => visit(main)}
          >
            <ArrowLeft />
          </button>
          <button
            type="button"
            title={en ? "Child sessions" : "子会话"}
            onClick={() => toggle("sessions")}
          >
            <ArrowRight />
          </button>
        </div>
        <div className="sw-search">
          <Search />
          <input
            aria-label={searchLabel}
            placeholder={searchLabel}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <button
            type="button"
            title={en ? "New chat" : "新会话"}
            onClick={() => visit(draft)}
          >
            <SquarePen />
          </button>
          <button
            type="button"
            aria-pressed={filter}
            title={en ? "Active only" : "只看工作中"}
            onClick={() => setFilter(!filter)}
          >
            <Funnel />
          </button>
        </div>
        {!filter && match("design " + pinned) && (
          <button
            type="button"
            className="sw-row"
            aria-current={session === design}
            onClick={() => visit(design)}
          >
            <small>
              <FolderClosed />
              design
            </small>
            <b>
              <Pin />
              {pinned}
            </b>
            <small>
              <Brand apple />
              {local}
              <Mark src={pi} />
            </small>
          </button>
        )}
        <div className="sw-bottom">
          <button
            type="button"
            className="sw-group"
            aria-expanded={working}
            onClick={() => setWorking(!working)}
          >
            {complete === 4
              ? en
                ? "Recent"
                : "最近"
              : en
                ? "Working"
                : "工作中"}
            <span>1</span>
            <ChevronDown />
          </button>
          {working && match("goswarm " + title + " " + parentRequest) && (
            <button
              type="button"
              className="sw-row"
              aria-current={session === main || !!child}
              onClick={() => visit(main)}
            >
              <small>
                <FolderClosed />
                goswarm
                <Badge en={en} state={complete === 4 ? "done" : "running"} />
              </small>
              <b>{title}</b>
              <small>
                <Brand apple />
                {local}
                <Mark src={codex} />
              </small>
            </button>
          )}
        </div>
        <div className="sw-tools">
          <button
            type="button"
            title={en ? "Settings" : "设置"}
            onClick={() => toggle("settings")}
          >
            <Settings />
          </button>
          <button
            type="button"
            title={summary}
            onClick={() => toggle("progress")}
          >
            <ChartNoAxesColumn />
          </button>
          <button
            type="button"
            title={devices}
            onClick={() => toggle("devices")}
          >
            <MonitorSmartphone />
          </button>
        </div>
      </aside>
      <div className="sw-chat">
        <div className="sw-head">
          <button
            type="button"
            className="sw-menu"
            title={sidebarLabel}
            onClick={() => {
              setSidebar(true);
              setPanel(undefined);
            }}
          >
            <Menu />
          </button>
          <button
            type="button"
            className="sw-title"
            aria-expanded={panel === "sessions"}
            onClick={() => toggle("sessions")}
          >
            <FolderClosed />
            <span>
              {current}
              <small>
                {session === design ? "design" : "goswarm"}
                <Mark src={icon} />
              </small>
            </span>
            <ChevronDown />
          </button>
          <button
            type="button"
            title={terminal}
            onClick={() => toggle("terminal")}
          >
            <SquareTerminal />
          </button>
          <button
            type="button"
            title={devices}
            onClick={() => toggle("devices")}
          >
            <Cable />
          </button>
          <button
            type="button"
            title={en ? "Session details" : "会话详情"}
            onClick={() => toggle("progress")}
          >
            <Download />
            <Ellipsis />
          </button>
        </div>
        <div className="sw-scroll" key={session}>
          <div className="sw-thread">
            {session !== draft && (
              <>
                <div className="sw-question">
                  {child?.prompt ??
                    (session === design ? pinned : parentRequest)}
                </div>
                <div className="sw-answer">
                  {child ? (
                    <Stream key={child.reply} text={child.reply} />
                  ) : session === design ? (
                    en ? (
                      "Pinned chats stay at the top. Active chats are grouped above the toolbar."
                    ) : (
                      "置顶会话保留在顶部，工作中的会话集中显示在底部工具栏上方。"
                    )
                  ) : step >= 7 ? (
                    <Stream text={tasks[3].reply} />
                  ) : step >= 5 ? (
                    en ? (
                      "Review and integration tests finished. Preparing the report…"
                    ) : (
                      "代码审查和集成测试已完成，正在汇总报告…"
                    )
                  ) : step === 4 ? (
                    en ? (
                      "Review complete. The integration tests are still running."
                    ) : (
                      "代码审查已完成，集成测试仍在运行。"
                    )
                  ) : step === 0 ? (
                    <Stream text={parentReply} />
                  ) : (
                    parentReply
                  )}
                </div>
              </>
            )}
            {session === 2 && (
              <div className="sw-approval">
                <div>
                  <SquareTerminal />
                  {step < 3
                    ? en
                      ? "Allow this command?"
                      : "允许运行此命令？"
                    : en
                      ? "Integration tests"
                      : "集成测试"}
                  <Badge en={en} state={tasks[2].state} />
                </div>
                <code>go test ./sync/...</code>
                {step < 3 ? (
                  <div>
                    <button type="button" onClick={() => visit(main)}>
                      {en ? "Back" : "返回"}
                    </button>
                    <button
                      type="button"
                      data-cue={cue(2)}
                      onClick={() => {
                        setManual(undefined);
                        go(3, true);
                      }}
                    >
                      {en ? "Allow once" : "允许一次"}
                    </button>
                  </div>
                ) : (
                  <code>
                    {step < 5
                      ? "PASS TestReconnect\nRUN  TestDeduplicate"
                      : "PASS   ok   sync   1.28s"}
                  </code>
                )}
              </div>
            )}
            {child && (
              <button
                type="button"
                className="sw-parent"
                title={back}
                data-cue={cue(3) || cue(6)}
                onClick={() => visit(main)}
              >
                <Mark src={codex} />
                <span>
                  {back}
                  <small>
                    <Brand apple />
                    Studio MacBook Pro
                  </small>
                </span>
                <CornerUpLeft />
              </button>
            )}
            {session === main && (
              <div className="sw-flow" data-open={open}>
                <button
                  type="button"
                  className="sw-summary"
                  aria-label={
                    summary +
                    " · " +
                    complete +
                    "/4 · " +
                    statusLabel(status, en)
                  }
                  title={summary}
                  aria-expanded={open}
                  data-cue={cue(0) || cue(7)}
                  onClick={() => visit(main, !open)}
                >
                  <SwarmIcon />
                  <span>
                    {summary}
                    <small>
                      {[codex, claude, zcode].map((src) => (
                        <Mark key={src} src={src} />
                      ))}
                    </small>
                  </span>
                  <span aria-live="polite">{complete}/4</span>
                  <Badge en={en} state={status} />
                </button>
                {open && (
                  <div className="sw-diagram">
                    <div className="sw-grid">
                      <Edges />
                      {tasks.map((task, i) => {
                        const prereq =
                          i === 0
                            ? ""
                            : (en ? " · After " : " · 依赖 ") +
                              (i === 3
                                ? tasks[1].title +
                                  (en ? " and " : "、") +
                                  tasks[2].title
                                : tasks[0].title);
                        const label = task.title + " · " + task.device + prereq;
                        return (
                          <button
                            type="button"
                            key={i}
                            title={label}
                            aria-label={
                              label + " · " + statusLabel(task.state, en)
                            }
                            data-state={task.state}
                            data-cue={
                              (cue(1) && i === 2) || (cue(5) && i === 3)
                            }
                            onClick={() => visit(i)}
                          >
                            <Mark src={task.agent} />
                            <span>
                              {task.title}
                              <small>
                                {task.agent !== zcode ? (
                                  <Brand apple />
                                ) : (
                                  <Monitor />
                                )}
                                <span>{task.device}</span>
                              </small>
                              {i === 1 && (
                                <small>
                                  <span>Sonnet 4.6</span> · {en ? "High" : "高"}
                                </small>
                              )}
                            </span>
                            <Badge en={en} state={task.state} />
                          </button>
                        );
                      })}
                    </div>
                  </div>
                )}
              </div>
            )}
            {(messages[session] ?? []).map((message, i) => (
              <div key={i} className="sw-question">
                {message}
              </div>
            ))}
          </div>
        </div>
        <div className="sw-composer">
          <textarea
            rows={1}
            maxLength={600}
            aria-label={en ? "Message" : "消息"}
            placeholder={en ? "Send a message…" : "发送消息…"}
            value={text}
            onFocus={() => go(step)}
            onChange={(e) =>
              setDrafts({ ...drafts, [session]: e.target.value })
            }
            onKeyDown={(e) => {
              if (
                e.key === "Enter" &&
                !e.shiftKey &&
                !e.nativeEvent.isComposing
              ) {
                e.preventDefault();
                send();
              }
            }}
          />
          <button
            type="button"
            title={en ? "Add" : "添加"}
            onClick={() => toggle("add")}
          >
            <Plus />
          </button>
          <button
            type="button"
            className="sw-model"
            onClick={() => toggle("models")}
          >
            <Mark src={icon} />
            {model}
            <ChevronDown />
          </button>
          <button
            type="button"
            className="sw-send"
            disabled={!text.trim()}
            title={en ? "Send" : "发送"}
            onClick={send}
          >
            <ArrowUp />
          </button>
        </div>
      </div>
      {panel && (
        <>
          <button
            type="button"
            aria-label={en ? "Close" : "关闭"}
            className="sw-dismiss"
            onClick={() => setPanel(undefined)}
          />
          <div
            className="sw-pop"
            data-bottom={["add", "models", "settings"].includes(panel)}
          >
            {panel === "sessions" &&
              entries.map(([id, name]) => (
                <button
                  type="button"
                  key={id}
                  onClick={() => visit(id, id >= 0 || open)}
                >
                  <Mark
                    src={tasks[id]?.agent ?? (id === design ? pi : codex)}
                  />
                  {name}
                  {session === id && <Check />}
                </button>
              ))}
            {panel === "devices" &&
              tasks.slice(0, 3).map((t, i) => (
                <button type="button" key={i} onClick={() => visit(i, true)}>
                  {t.agent === zcode ? <Monitor /> : <Brand apple />}
                  {t.device}
                  <Mark src={t.agent} />
                </button>
              ))}
            {panel === "terminal" && (
              <>
                <b>{terminal}</b>
                <code>
                  $ go test ./sync/...
                  {step >= 5
                    ? "\nPASS   ok   sync   1.28s"
                    : step >= 3
                      ? "\nRUN  TestDeduplicate"
                      : ""}
                </code>
              </>
            )}
            {panel === "progress" && (
              <>
                <b>
                  {summary} · {complete}/4
                </b>
                {tasks.map((t, i) => (
                  <button type="button" key={i} onClick={() => visit(i, true)}>
                    <Mark src={t.agent} />
                    {t.title}
                    <Badge en={en} state={t.state} />
                  </button>
                ))}
              </>
            )}
            {panel === "add" && (
              <>
                <button type="button" onClick={() => toggle("models")}>
                  <Mark src={icon} />
                  {modelLabel}
                </button>
                {tasks.slice(0, 3).map((t) => (
                  <button
                    type="button"
                    key={t.title}
                    onClick={() => {
                      setDrafts({
                        ...drafts,
                        [session]: text + "#" + t.device + " ",
                      });
                      setPanel(undefined);
                    }}
                  >
                    <Mark src={t.agent} />
                    {t.device}
                  </button>
                ))}
              </>
            )}
            {panel === "settings" && (
              <>
                <b>{en ? "Sidebar" : "侧边栏"}</b>
                <button
                  type="button"
                  onClick={() => setFilter(!filter)}
                  aria-pressed={filter}
                >
                  <Funnel />
                  {en ? "Active only" : "只看工作中"}
                  {filter && <Check />}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setSidebar(false);
                    setPanel(undefined);
                  }}
                >
                  <PanelLeft />
                  {en ? "Hide sidebar" : "隐藏侧边栏"}
                </button>
              </>
            )}
            {panel === "models" &&
              [
                modelLabel,
                ...(icon === claude
                  ? ["Sonnet 4.6", "Opus 4.6"]
                  : icon === zcode
                    ? ["GLM-5", "GLM-4.7"]
                    : ["GPT-5.4", "GPT-5.3-Codex"]),
              ].map((name) => (
                <button
                  type="button"
                  key={name}
                  onClick={() => {
                    setModels({ ...models, [session]: name });
                    setPanel(undefined);
                  }}
                >
                  <Mark src={icon} />
                  {name}
                  {model === name && <Check />}
                </button>
              ))}
            <button
              type="button"
              className="sw-close"
              title={en ? "Close" : "关闭"}
              onClick={() => setPanel(undefined)}
            >
              <X />
            </button>
          </div>
        </>
      )}
    </div>
  );
}
