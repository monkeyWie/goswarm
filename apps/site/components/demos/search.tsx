import { useRef, useState, useLayoutEffect, type CSSProperties } from "react";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ArrowUpDown,
  Bot,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Folder,
  Funnel,
  List,
  Menu,
  Monitor,
  PanelLeftClose,
  PanelLeftOpen,
  RotateCcw,
  Search,
  SquarePen,
  X,
} from "lucide-react";
import type { DemoProps } from "./shared";
import "./search.css";

export const delays = [1450, 1850, 1750, 1300, 1450, 1550, 2050];

const mac = "MacBook Pro",
  windows = "Windows";
function catalogue(en: boolean) {
  return [
    {
      project: "storefront",
      device: mac,
      agent: "Codex",
      title: en ? "Checkout button states" : "结算按钮状态",
      turns: [
        [
          en
            ? "Keep the total visible on mobile."
            : "手机上也要一直能看到订单金额。",
          en
            ? "The total now sits beside the checkout button."
            : "已把金额移到结算按钮旁边，窄屏也能完整显示。",
        ],
        [
          en
            ? "Can a double tap create two orders?"
            : "快速点两次会重复下单吗？",
          en
            ? "The button locks on the first tap. I’ll check what happens if the request times out."
            : "首次点击就会锁定按钮。我再检查请求超时后重试的情况。",
        ],
        [
          en ? "Show a spinner while we wait." : "等待时在按钮里显示加载图标。",
          en
            ? "The spinner replaces the label without changing the button width."
            : "加载图标会替换按钮文字，按钮宽度保持不变。",
        ],
      ],
    },
    {
      project: "checkout",
      device: windows,
      agent: "Claude Code",
      title: en ? "Order regression tests" : "下单回归测试",
      turns: [
        [
          en
            ? "Run the checkout tests on Windows."
            : "在 Windows 上跑一下结算测试。",
          en
            ? "All 18 tests passed. They cover payment failures and retries."
            : "18 项测试全部通过，已覆盖支付失败和重试。",
        ],
        [
          en ? "Test a double tap on checkout." : "补上重复下单的测试。",
          en
            ? "I sent two taps 80 ms apart. The test found two orders with the same cart ID."
            : "两次点击间隔 80 毫秒，测试发现同一个购物车生成了两笔订单。",
        ],
        [
          en ? "Reuse the same key on retry." : "重试时复用同一个请求标识。",
          en
            ? "Both requests now return the same order ID."
            : "已修改，两次请求现在返回相同的订单号。",
        ],
        [
          en
            ? "Does a double tap still create two orders?"
            : "现在连点还会重复下单吗？",
          en
            ? "No. All 19 tests passed, including the new case."
            : "不会了。新增用例和原来的测试都已通过，共 19 项。",
        ],
      ],
    },
    {
      project: "storefront",
      device: mac,
      agent: "Claude Code",
      title: en ? "Double tap to zoom" : "商品图片缩放",
      turns: [
        [
          en
            ? "Support double tap to zoom in the gallery."
            : "商品图支持双击放大。",
          en
            ? "A second double tap restores the original size."
            : "已支持双击放大，再次双击恢复原图。",
        ],
      ],
    },
    {
      project: "checkout",
      device: windows,
      agent: "Codex",
      title: en ? "Payment receipts" : "支付回执",
      turns: [
        [
          en
            ? "Check the receipt after a double tap."
            : "检查重复下单时的支付回执。",
          en
            ? "Both requests point to a single receipt."
            : "两次请求关联的是同一张回执。",
        ],
        [
          en ? "Show the order ID on the receipt." : "在回执里显示订单号。",
          en
            ? "The order ID is now below the payment amount."
            : "订单号已放在支付金额下方。",
        ],
      ],
    },
  ];
}
type Session = ReturnType<typeof catalogue>[number];
type Field = "device" | "agent" | "project";
type Panel = Field | "filters" | "sort" | "view" | "info" | null;

// Inline the studio marks so a search never needs to load an asset.
function Brand({ agent }: { agent: string }) {
  return (
    <svg
      role="img"
      aria-label={agent}
      viewBox="0 0 24 24"
      fill="currentColor"
      fillRule="evenodd"
    >
      <path
        d={
          agent === "Codex"
            ? "M9.205 8.658v-2.26c0-.19.072-.333.238-.428l4.543-2.616c.619-.357 1.356-.523 2.117-.523 2.854 0 4.662 2.212 4.662 4.566 0 .167 0 .357-.024.547l-4.71-2.759a.797.797 0 00-.856 0l-5.97 3.473zm10.609 8.8V12.06c0-.333-.143-.57-.429-.737l-5.97-3.473 1.95-1.118a.433.433 0 01.476 0l4.543 2.617c1.309.76 2.189 2.378 2.189 3.948 0 1.808-1.07 3.473-2.76 4.163zM7.802 12.703l-1.95-1.142c-.167-.095-.239-.238-.239-.428V5.899c0-2.545 1.95-4.472 4.591-4.472 1 0 1.927.333 2.712.928L8.23 5.067c-.285.166-.428.404-.428.737v6.898zM12 15.128l-2.795-1.57v-3.33L12 8.658l2.795 1.57v3.33L12 15.128zm1.796 7.23c-1 0-1.927-.332-2.712-.927l4.686-2.712c.285-.166.428-.404.428-.737v-6.898l1.974 1.142c.167.095.238.238.238.428v5.233c0 2.545-1.974 4.472-4.614 4.472zm-5.637-5.303l-4.544-2.617c-1.308-.761-2.188-2.378-2.188-3.948A4.482 4.482 0 014.21 6.327v5.423c0 .333.143.571.428.738l5.947 3.449-1.95 1.118a.432.432 0 01-.476 0zm-.262 3.9c-2.688 0-4.662-2.021-4.662-4.519 0-.19.024-.38.047-.57l4.686 2.71c.286.167.571.167.856 0l5.97-3.448v2.26c0 .19-.07.333-.237.428l-4.543 2.616c-.619.357-1.356.523-2.117.523zm5.899 2.83a5.947 5.947 0 005.827-4.756C22.287 18.339 24 15.84 24 13.296c0-1.665-.713-3.282-1.998-4.448.119-.5.19-.999.19-1.498 0-3.401-2.759-5.947-5.946-5.947-.642 0-1.26.095-1.88.31A5.962 5.962 0 0010.205 0a5.947 5.947 0 00-5.827 4.757C1.713 5.447 0 7.945 0 10.49c0 1.666.713 3.283 1.998 4.448-.119.5-.19 1-.19 1.499 0 3.401 2.759 5.946 5.946 5.946.642 0 1.26-.095 1.88-.309a5.96 5.96 0 004.162 1.713z"
            : "M20.998 10.949H24v3.102h-3v3.028h-1.487V20H18v-2.921h-1.487V20H15v-2.921H9V20H7.488v-2.921H6V20H4.487v-2.921H3V14.05H0V10.95h3V5h17.998v5.949zM6 10.949h1.488V8.102H6v2.847zm10.51 0H18V8.102h-1.49v2.847z"
        }
      />
    </svg>
  );
}

function Device({ name }: { name: string }) {
  return name === mac ? (
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
      <path d="M17.4 1c0 2.6-2.1 5-4.8 5 .1-2.6 2.2-4.7 4.8-5ZM20 7.9c-4 2.6-3.1 8 1 9.5-1.1 2.8-3 5.6-5 5.6-1.4 0-2.2-1-4-1s-2.6 1-4 1C4 23-1 11.3 4.4 7.4 7.7 5 10 7.2 12 7.2c1.9 0 4.8-2.8 8 .7Z" />
    </svg>
  ) : (
    <Monitor />
  );
}

function excerpt(text: string, query: string) {
  const pos = text.toLowerCase().indexOf(query);
  if (pos < 0 || !query) return text;
  return (
    <>
      {text.slice(0, pos)}
      <mark>{text.slice(pos, pos + query.length)}</mark>
      {text.slice(pos + query.length)}
    </>
  );
}

function Transcript({
  session,
  target,
  messages,
}: {
  session?: Session;
  target: number;
  messages: string[];
}) {
  const list = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = list.current!;
    const hit = el.querySelector<HTMLElement>("[data-target=true]");
    el.scrollTop = hit
      ? hit.offsetTop + (hit.offsetHeight - el.clientHeight) / 2
      : el.scrollHeight;
  }, [target, session?.title]);
  return (
    <div ref={list} className="s-log">
      {session?.turns.map(([question, answer], i) => (
        <div className="s-turn" key={question}>
          <div className="s-question" data-target={i === target}>
            {question}
          </div>
          <div className="s-answer">{answer}</div>
        </div>
      ))}
      {messages.map((message, i) => (
        <div className="s-turn" key={i}>
          <div className="s-question">{message}</div>
        </div>
      ))}
    </div>
  );
}

export default function Demo({ step, en, go }: DemoProps) {
  const sessions = catalogue(en);
  const preset = en ? "double tap" : "重复下单";
  const input = useRef<HTMLInputElement>(null);
  const [letters, setLetters] = useState(0);
  const [group, setGroup] = useState<Field | null>(null);
  const [order, setOrder] = useState(0);
  const [projectQuery, setProjectQuery] = useState("");
  const [revision, setRevision] = useState(0);
  const [drafts, setDrafts] = useState<Record<number, string>>({});
  const [messages, setMessages] = useState<Record<number, string[]>>({});
  const compose = useRef<HTMLTextAreaElement>(null);
  const finished = step === delays.length;
  const frame = {
    text: step === 0 ? "" : step === 1 ? preset.slice(0, letters) : preset,
    panel: (step === 3 ? "filters" : step === 4 ? "device" : null) as Panel,
    filters: {
      device: step >= 5 ? [windows] : [],
      agent: [] as string[],
      project: [] as string[],
    },
    expanded: step >= 6 ? [1] : [],
    history: finished ? [0, 1] : [0],
    cursor: finished ? 1 : 0,
    target: finished ? 1 : -1,
    side: (finished ? "auto" : "open") as "auto" | "open" | "closed",
  };
  // Keep the exact partial query on takeover until the parent remounts this round.
  const [manual, setManual] = useState<typeof frame | null>(null);
  const view = manual ?? frame;
  const { text, panel, filters, expanded, history, cursor, side, target } =
    view;
  const selected = history[cursor];
  const draft = drafts[selected] ?? "";
  const session = sessions[selected];
  function setDraft(value: string) {
    setDrafts({ ...drafts, [selected]: value });
  }
  function send() {
    if (!draft.trim()) return;
    setMessages({
      ...messages,
      [selected]: [...(messages[selected] ?? []), draft.trim()],
    });
    setDraft("");
    setRevision((v) => v + 1);
    compose.current?.focus();
    change({ target: -1, panel: null });
  }
  const query = text.trim().toLowerCase();
  const cue = (n: number) => !manual && step === n;
  function change(patch: Partial<typeof frame>) {
    go(step);
    setManual({ ...view, ...patch });
  }
  function edit(value: string) {
    change({ text: value, expanded: [], panel: null });
  }
  function open(index: number, turn = -1) {
    const visits = history.slice(0, cursor + 1);
    if (visits.at(-1) !== index) visits.push(index);

    setRevision((v) => v + 1);
    change({
      history: visits,
      cursor: visits.length - 1,
      target: turn,
      side: "auto",
      panel: null,
    });
  }
  const fields: Field[] = ["device", "project", "agent"];
  const filtered = fields.some((f) => filters[f].length);
  const accepts = (s: Session, f: Field) =>
    !filters[f].length || filters[f].includes(s[f]);
  const available = sessions
    .map((_, i) => i)
    .filter((i) => fields.every((f) => accepts(sessions[i], f)));
  const rows = available.filter((i) =>
    [sessions[i].project, sessions[i].title].some((t) =>
      t.toLowerCase().includes(query),
    ),
  );
  if (order === 1) rows.sort((a, b) => [1, 0, 3, 2][a] - [1, 0, 3, 2][b]);
  if (order === 2) rows.sort((a, b) => [1, 0, 3, 2][b] - [1, 0, 3, 2][a]);
  const hits = query
    ? available
        .map((i) => ({
          i,
          turns: sessions[i].turns
            .map((_, j) => j)
            .filter((j) =>
              sessions[i].turns[j][0].toLowerCase().includes(query),
            )
            .reverse(),
        }))
        .filter((h) => h.turns.length)
    : [];
  const labels = {
    device: en ? "Devices" : "设备",
    project: en ? "Projects" : "项目",
    agent: en ? "Agents" : "Agent",
    view: en ? "List view" : "列表视图",
    sort: en ? "Sort" : "排序",
  };
  const find = en
    ? "Search sessions, projects and messages"
    : "搜索会话、项目和消息";
  const back = en ? "Back" : "返回";
  const close = en ? "Close" : "关闭";
  const clear = en ? "Clear search" : "清除搜索";
  const filter = en ? "Session filters" : "会话筛选";
  const sections = [...fields, "view", "sort"] as const;
  const submenu =
    panel && panel !== "filters" && panel !== "info" ? panel : null;
  const menuOpen = !!panel && panel !== "info";
  const filterTrigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const wasOpen = useRef(false);
  const controlled = !!manual;
  useLayoutEffect(() => {
    // Only move keyboard focus for menus opened by the visitor.
    if (!controlled) return;
    if (menuOpen) {
      menu.current
        ?.querySelector<HTMLElement>("input, button:not(.s-back)")
        ?.focus({ preventScroll: true });
    } else if (wasOpen.current) {
      filterTrigger.current?.focus({ preventScroll: true });
    }
    wasOpen.current = menuOpen;
  }, [controlled, menuOpen, submenu]);
  const choices =
    submenu === "sort"
      ? en
        ? ["Recent activity", "Newest first", "Oldest first"]
        : ["最近更新", "最新创建", "最早创建"]
      : submenu === "view"
        ? en
          ? ["Flat", "By device", "By project", "By agent"]
          : ["平铺", "按设备", "按项目", "按 Agent"]
        : submenu
          ? [
              ...new Set(
                sessions
                  .filter((s) => submenu !== "project" || accepts(s, "device"))
                  .map((s) => s[submenu]),
              ),
            ]
          : [];

  function result(i: number, turns: number[] = []) {
    const s = sessions[i],
      many = turns.length > 1,
      expandedRow = expanded.includes(i);
    const visible = expandedRow ? turns : turns.slice(0, 1);
    const disclosure = expandedRow
      ? en
        ? "Collapse matches"
        : "收起匹配消息"
      : en
        ? "Expand matches"
        : "展开匹配消息";
    return (
      <div className="s-result" key={(turns.length ? "hit" : "title") + i}>
        {(visible.length ? visible : [-1]).map((j, k) => (
          <button
            type="button"
            key={j}
            className="s-entry"
            data-detail={k > 0}
            data-cue={cue(6) && i === 1 && j === 1}
            aria-current={selected === i && (j < 0 || target === j)}
            onClick={() => open(i, j)}
          >
            {k === 0 && (
              <>
                <span className="s-project">
                  <Folder />
                  {s.project}
                </span>
                <span className="s-title">{excerpt(s.title, query)}</span>
              </>
            )}
            {j >= 0 && (
              <span className="s-preview">{excerpt(s.turns[j][0], query)}</span>
            )}
            {k === Math.max(0, visible.length - 1) && (
              <span className="s-meta">
                <Device name={s.device} />
                {s.device}
                <Brand agent={s.agent} />
              </span>
            )}
          </button>
        ))}
        {many && (
          <button
            type="button"
            className="s-disclose"
            title={disclosure}
            aria-label={disclosure + " · " + turns.length}
            aria-expanded={expandedRow}
            data-cue={cue(5) && i === 1}
            onClick={() =>
              change({
                expanded: expandedRow
                  ? expanded.filter((id) => id !== i)
                  : [...expanded, i],
              })
            }
          >
            {turns.length}
            <ChevronRight />
          </button>
        )}
      </div>
    );
  }
  function dismiss() {
    change({ panel: submenu ? "filters" : null });
  }
  return (
    <div
      className="demo-search"
      data-side={side}
      onKeyDown={(e) => {
        if (
          e.key === "Escape" &&
          !e.nativeEvent.isComposing &&
          (panel || side === "open")
        ) {
          e.preventDefault();
          e.stopPropagation();
          if (panel) dismiss();
          else change({ side: "closed" });
        }
      }}
    >
      <aside inert={menuOpen}>
        <div className="s-bar">
          <span className="s-lights" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <svg
            className="s-logo"
            viewBox="0 0 24 24"
            fill="currentColor"
            aria-label="Goswarm"
          >
            <path d="M6.98 6.32L1.4 8.75L3.63 9.21V11.25ZM13.35 5.27L7.18 7.9L9.67 8.42V10.65ZM22.6 2.91L5.21 16.43L13.18 13.48L13.94 21.09Z" />
          </svg>
          <button
            type="button"
            title={en ? "Hide sidebar" : "收起侧栏"}
            onClick={() => change({ side: "closed" })}
          >
            <PanelLeftClose />
          </button>
          {[-1, 1].map((dir) => (
            <button
              type="button"
              key={dir}
              title={dir < 0 ? back : en ? "Forward" : "前进"}
              disabled={history[cursor + dir] === undefined}
              onClick={() => {
                change({
                  cursor: cursor + dir,
                  target: -1,
                  side: "auto",
                });
              }}
            >
              {dir < 0 ? <ArrowLeft /> : <ArrowRight />}
            </button>
          ))}
        </div>
        <div className="s-tools">
          <div className="s-field">
            <Search />
            <input
              role="searchbox"
              aria-label={find}
              placeholder={find}
              ref={input}
              value={text}
              data-cue={cue(0) || cue(1)}
              autoComplete="off"
              onFocus={() => change({ panel: null })}
              onChange={(e) => edit(e.currentTarget.value)}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing) return;
                if (e.key === "Enter" && query) {
                  if (rows.length) open(rows[0]);
                  else if (hits.length) open(hits[0].i, hits[0].turns[0]);
                }
                if (e.key === "Escape" && text) {
                  e.stopPropagation();
                  e.preventDefault();
                  edit("");
                }
              }}
            />
            {cue(1) && (
              <span
                aria-hidden="true"
                className="s-type"
                style={{ "--letters": preset.length } as CSSProperties}
                onAnimationIteration={() =>
                  setLetters((v) => Math.min(v + 1, preset.length))
                }
                onAnimationEnd={() => setLetters(preset.length)}
              >
                {text}
              </span>
            )}
            {text && (
              <button
                type="button"
                title={clear}
                onClick={() => {
                  input.current?.focus();
                  edit("");
                }}
              >
                <X />
              </button>
            )}
          </div>
          <button
            type="button"
            title={en ? "New session" : "新建会话"}
            onClick={() => open(-1)}
          >
            <SquarePen />
          </button>
          <button
            type="button"
            ref={filterTrigger}
            title={filter}
            aria-expanded={menuOpen}
            data-filtered={filtered}
            data-cue={cue(2)}
            onClick={() => change({ panel: menuOpen ? null : "filters" })}
          >
            <Funnel />
          </button>
        </div>
        <div className="s-results" key={query}>
          {group
            ? [...new Set(rows.map((i) => sessions[i][group]))].map((value) => (
                <div key={value}>
                  <div className="s-heading">{value}</div>
                  {rows
                    .filter((i) => sessions[i][group] === value)
                    .map((i) => result(i))}
                </div>
              ))
            : rows.map((i) => result(i))}
          {!!hits.length && (
            <div className="s-heading">{en ? "My messages" : "我的消息"}</div>
          )}
          {hits.map(({ i, turns }) => result(i, turns))}
          {!rows.length && !hits.length && (
            <div role="status">
              {en ? "No matching sessions" : "没有匹配的会话"}
            </div>
          )}
        </div>
      </aside>
      <div className="s-chat" inert={menuOpen}>
        <div className="s-bar">
          <button
            type="button"
            className="s-restore"
            title={en ? "Show sidebar" : "展开侧栏"}
            onClick={() => change({ side: "open" })}
          >
            <PanelLeftOpen />
            <Menu />
          </button>
          {session ? (
            <button
              type="button"
              className="s-details"
              aria-expanded={panel === "info"}
              onClick={() => change({ panel: panel ? null : "info" })}
            >
              <Folder />
              <span>{session.title}</span>
              <ChevronDown />
            </button>
          ) : (
            <strong>{en ? "New session" : "新建会话"}</strong>
          )}
        </div>
        {panel === "info" && session && (
          <div className="s-info">
            <strong>{session.title}</strong>
            <span>
              <Folder />
              {session.project}
            </span>
            <span>
              <Device name={session.device} />
              {session.device}
            </span>
            <span>
              <Brand agent={session.agent} />
              {session.agent}
            </span>
          </div>
        )}
        <Transcript
          key={selected + "-" + revision + "-" + target}
          session={session}
          target={target}
          messages={messages[selected] ?? []}
        />
        <div className="s-compose">
          <textarea
            ref={compose}
            aria-label={en ? "Message" : "消息"}
            placeholder={en ? "Send a message…" : "发送消息…"}
            value={draft}
            onFocus={() => change({ panel: null })}
            onChange={(e) => setDraft(e.target.value)}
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
          <div>
            <Brand agent={session?.agent ?? "Codex"} />
            {session?.agent ?? "Codex"}
            <button
              type="button"
              title={en ? "Send" : "发送"}
              disabled={!draft.trim()}
              onClick={send}
            >
              <ArrowUp />
            </button>
          </div>
        </div>
      </div>
      {side === "open" && (
        <button
          type="button"
          title={close}
          className="s-shade"
          tabIndex={-1}
          onClick={() => change({ side: "closed" })}
        />
      )}
      {menuOpen && (
        <>
          <button
            type="button"
            className="s-backdrop"
            tabIndex={-1}
            aria-label={close}
            onClick={() => change({ panel: null })}
          />
          <div
            ref={submenu ? null : menu}
            className="s-menu"
            data-child={!!submenu}
          >
            {sections.map((field, i) => {
              const Icon = [Monitor, Folder, Bot, List, ArrowUpDown][i];
              return (
                <button
                  type="button"
                  key={field}
                  data-cue={cue(3) && field === "device"}
                  aria-expanded={panel === field}
                  onClick={() => {
                    setProjectQuery("");
                    change({ panel: field });
                  }}
                >
                  <Icon />
                  {labels[field]}
                  <ChevronRight />
                </button>
              );
            })}
            {filtered && (
              <button
                type="button"
                onClick={() =>
                  change({
                    filters: { device: [], project: [], agent: [] },
                    panel: null,
                  })
                }
              >
                <RotateCcw />
                {en ? "Clear filters" : "清除筛选"}
              </button>
            )}
          </div>
          {submenu && (
            <div ref={menu} className="s-menu s-sub" key={submenu}>
              <button type="button" className="s-back" onClick={dismiss}>
                <ChevronLeft />
                {back}
              </button>
              {submenu === "project" && (
                <input
                  aria-label={labels.project}
                  placeholder={en ? "Search projects" : "搜索项目"}
                  value={projectQuery}
                  onFocus={() => change({})}
                  onChange={(e) => setProjectQuery(e.target.value)}
                />
              )}
              {choices.map((value, i) => {
                if (
                  submenu === "project" &&
                  !value
                    .toLowerCase()
                    .includes(projectQuery.trim().toLowerCase())
                )
                  return null;
                const checked =
                  submenu === "view"
                    ? group === (fields[i - 1] ?? null)
                    : submenu === "sort"
                      ? i === order
                      : filters[submenu].includes(value);
                return (
                  <button
                    type="button"
                    key={value}
                    aria-pressed={checked}
                    data-cue={cue(4) && value === windows}
                    onClick={() => {
                      if (submenu === "view") {
                        setGroup(fields[i - 1] ?? null);
                        change({ panel: null });
                      } else if (submenu === "sort") {
                        setOrder(i);
                        change({ panel: null });
                      } else {
                        const prior = filters[submenu];
                        change({
                          filters: {
                            ...filters,
                            [submenu]: checked
                              ? prior.filter((v) => v !== value)
                              : [...prior, value],
                          },
                        });
                      }
                    }}
                  >
                    {submenu === "device" ? (
                      <Device name={value} />
                    ) : submenu === "agent" ? (
                      <Brand agent={value} />
                    ) : submenu === "project" ? (
                      <Folder />
                    ) : null}
                    {value}
                    {checked && <Check />}
                  </button>
                );
              })}
            </div>
          )}
        </>
      )}
    </div>
  );
}
