"use client";

import { useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import {
  ArrowUp,
  Cable,
  ChevronDown,
  ChevronRight,
  Download,
  Ellipsis,
  FolderClosed,
  Plus,
  SquareTerminal,
  Trash,
  Triangle,
  X,
  type LucideIcon,
} from "lucide-react";
import type { DemoProps } from "./shared";
import "./terminal.css";

export const delays = [3200, 1150, 1850, 3000, 1200];

const test = "npm test";
const tail = "tail -f server.log";
const tests = [
  "> swarm-web@1.0.0 test",
  "> vitest run",
  " RUN  v3.2.4  ~/swarm-web",
  " ✓ checkout.test.ts (8) 38ms",
  " ✓ cart.test.ts (4) 12ms",
  " Test Files  2 passed (2)",
  "      Tests  12 passed (12)",
  "   Duration  641ms",
];
const logs = [
  "14:02:11 GET  /cart      200 14ms",
  "14:02:12 POST /checkout  201 32ms",
  "14:02:12 POST /checkout  200  2ms",
  "14:02:12 INFO replay order #1042",
  "14:02:13 GET  /orders    200  8ms",
  "14:02:14 GET  /cart      200  5ms",
];

type Entry = { command: string; lines: string[] };
type Shell = {
  id: number;
  name: string;
  draft: string;
  entries: Entry[];
  following: boolean;
};
function shell(id: number, name = "zsh"): Shell {
  return { id, name, draft: "", entries: [], following: false };
}

function scene(step: number) {
  const first = shell(1);
  const tabs = [first];
  // The first frame also serves as the static, reduced-motion example.
  first.entries.push({ command: test, lines: tests });
  if (step >= 2) {
    const second = shell(2);
    if (step === 2) second.draft = tail;
    else {
      second.entries.push({ command: tail, lines: logs });
      second.following = true;
    }
    tabs.push(second);
  }
  return {
    tabs,
    active: step >= 2 && step < delays.length ? 2 : 1,
    open: true,
  };
}

function output(cmd: string, name: string) {
  if (/^(npm (run )?test|pnpm test|npx vitest|yarn test)( |$)/.test(cmd))
    return tests;
  if (/^(tail|cat) .*server\.log$/.test(cmd) || cmd === "logs") return logs;
  if (cmd === "pwd") return ["/Users/dev/swarm-web"];
  if (cmd === "ls") return ["package.json  server.log  src  tests"];
  if (cmd === "git status")
    return [
      "On branch main",
      "modified: src/checkout.ts",
      "modified: tests/checkout.test.ts",
    ];
  if (cmd === "help") return [test, tail, "ls  pwd  git status  clear  exit"];
  if (cmd.startsWith("echo ")) return [cmd.slice(5)];
  return cmd ? [name + ": command not found: " + cmd.split(" ")[0]] : [];
}

function Tool({
  icon: Icon,
  label,
  action,
  cue = false,
  disabled = false,
}: {
  icon: LucideIcon;
  label: string;
  action: () => void;
  cue?: boolean;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      data-cue={cue}
      onClick={action}
      disabled={disabled}
    >
      <Icon />
    </button>
  );
}

export default function Demo({
  step,
  go,
  en,
  phone,
}: DemoProps & { phone: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const composer = useRef<HTMLInputElement>(null);
  const grid = useRef<HTMLDivElement>(null);
  const tab = useRef<HTMLDivElement>(null);
  const chat = useRef<HTMLDivElement>(null);
  const drag = useRef<{ y: number; height: number } | null>(null);
  const next = useRef(3);
  const [manual, setManual] = useState<ReturnType<typeof scene>>();
  const [menu, setMenu] = useState("");
  const [height, setHeight] = useState(phone ? 288 : 260);
  const [printing, setPrinting] = useState<Entry>();
  const [ctrl, setCtrl] = useState(false);
  const [messages, setMessages] = useState<string[]>([]);
  const [draft, setDraft] = useState("");
  const [expanded, setExpanded] = useState(false);
  const state = manual ?? scene(step);
  const { tabs, active, open } = state;
  const current = tabs.find((t) => t.id === active) ?? tabs[0];
  const cue = (n: number) => !manual && step === n;
  const typing = cue(2);
  const stream = cue(0) || cue(3);
  const live = stream || (!!printing && printing === current?.entries.at(-1));
  const title = en ? "Prevent duplicate orders" : "防止重复下单";
  const terminal = en ? "Terminal" : "终端";
  const more = en ? "More" : "更多";
  const ports = en ? "Ports" : "端口";
  const downloads = en ? "Downloads" : "下载";
  const send = en ? "Send a message…" : "发送消息…";
  const focus = useRef<"shell" | "chat" | null>(null);
  function take(
    patch: Partial<typeof state> = {},
    target: typeof focus.current = null,
  ) {
    if (target === "chat" || patch.active !== undefined) setPrinting(undefined);
    go(step);
    setManual({ ...state, ...patch });
    setMenu("");
    focus.current = target;
  }
  function show(name: string) {
    take();
    setMenu(menu === name ? "" : name);
  }
  function toggle() {
    take(
      {
        open: !open,
        tabs: tabs.length ? tabs : [shell(active)],
      },
      open ? "chat" : "shell",
    );
  }
  function select(id: number) {
    take({ active: id }, "shell");
    setCtrl(false);
  }
  function add(name = "zsh") {
    const t = shell(next.current++, name);
    take({ tabs: [...tabs, t], active: t.id }, "shell");
    setCtrl(false);
  }
  function close(id: number) {
    const rest = tabs.filter((t) => t.id !== id);
    const index = Math.min(
      tabs.findIndex((t) => t.id === id),
      rest.length - 1,
    );
    take(
      {
        tabs: rest,
        active: active === id ? (rest[index]?.id ?? next.current++) : active,
        open: !!rest.length,
      },
      rest.length ? "shell" : "chat",
    );
  }
  function edit(patch: Partial<Shell>) {
    take(
      { tabs: tabs.map((t) => (t === current ? { ...t, ...patch } : t)) },
      "shell",
    );
  }
  function run(command: string) {
    const cmd = command.trim();
    if (cmd === "exit") return close(active);
    if (cmd === "clear")
      return edit({ entries: [], draft: "", following: false });
    const lines = output(cmd, current.name);
    const entry = { command: cmd, lines };
    setPrinting(lines.length ? entry : undefined);
    edit({
      draft: "",
      entries: [...current.entries.slice(-39), entry],
      following: lines === logs && (cmd.includes("-f") || cmd === "logs"),
    });
  }
  function key(k: string) {
    setCtrl(false);
    if (k === "^C") {
      edit({
        entries: [
          ...current.entries.slice(-39),
          { command: current.draft + "^C", lines: [] },
        ],
        following: false,
        draft: "",
      });
    } else if (current.following && k !== "Ctrl") {
      take({}, "shell");
    } else if (k === "Enter") run(current.draft);
    else if (k === "ArrowUp")
      edit({ draft: current.entries.at(-1)?.command ?? test });
    else if (k === "Tab")
      edit({
        draft:
          [test, tail, "git status", "clear"].find((s) =>
            s.startsWith(current.draft),
          ) ?? current.draft,
      });
    else if (k === "Ctrl") {
      take({}, "shell");
      setCtrl(!ctrl);
    } else edit({ draft: "" });
  }
  useLayoutEffect(() => {
    if (focus.current)
      (focus.current === "shell" ? input : composer).current?.focus({
        preventScroll: true,
      });
    focus.current = null;
  });
  useLayoutEffect(() => {
    const el = tab.current;
    if (el?.parentElement) {
      const bar = el.parentElement;
      if (el.offsetLeft < bar.scrollLeft) bar.scrollLeft = el.offsetLeft;
      else if (
        el.offsetLeft + el.offsetWidth >
        bar.scrollLeft + bar.clientWidth
      )
        bar.scrollLeft = el.offsetLeft + el.offsetWidth - bar.clientWidth;
    }
  }, [active, open, tabs.length]);
  useLayoutEffect(() => {
    const el = grid.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [open, active, step, current?.entries.length]);
  useLayoutEffect(() => {
    const el = chat.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [open, messages, expanded, height, phone]);

  const badge = tabs.length || null;
  return (
    <div
      className="demo-terminal"
      ref={root}
      data-phone={phone}
      data-manual={!!manual || undefined}
      onKeyDown={(e) => {
        if (e.ctrlKey && e.code === "Backquote") {
          e.preventDefault();
          toggle();
        }
        if (e.key === "Escape" && menu) {
          e.preventDefault();
          show(menu);
        }
      }}
      onPointerDown={(e) => {
        if (menu && !(e.target as Element).closest(".term-popup,button"))
          show(menu);
      }}
    >
      <div className="term-head">
        {!phone && (
          <span className="term-lights" aria-hidden>
            <i />
            <i />
            <i />
          </span>
        )}
        <button
          type="button"
          className="term-title"
          aria-expanded={menu === "project"}
          onClick={() => show("project")}
        >
          <FolderClosed />
          swarm-web
          <ChevronDown />
        </button>
        <span className="term-device">
          <i />
          MacBook Pro
        </span>
        {phone ? (
          <button
            type="button"
            title={more}
            aria-label={more}
            aria-expanded={menu === "more"}
            onClick={() => show("more")}
          >
            <Ellipsis />
            {badge && <sup>{badge}</sup>}
          </button>
        ) : (
          <>
            <Tool
              icon={SquareTerminal}
              label={terminal + " (Ctrl + `)"}
              action={toggle}
            />
            <Tool icon={Cable} label={ports} action={() => show(ports)} />
            <Tool
              icon={Download}
              label={downloads}
              action={() => show(downloads)}
            />
          </>
        )}
      </div>
      {menu && menu !== "profiles" && (
        <div className="term-popup" data-project={menu === "project"}>
          <div>
            <strong>
              {menu === "more"
                ? title
                : menu === "project"
                  ? "swarm-web"
                  : menu}
            </strong>
            <Tool
              icon={X}
              label={en ? "Close" : "关闭"}
              action={() => show(menu)}
            />
          </div>
          {menu === "more" ? (
            <>
              <button type="button" onClick={toggle}>
                <SquareTerminal />
                {terminal}
                <span>{badge}</span>
              </button>
              <button type="button" onClick={() => show(ports)}>
                <Cable />
                {ports}
              </button>
              <button type="button" onClick={() => show(downloads)}>
                <Download />
                {downloads}
              </button>
            </>
          ) : menu === "project" ? (
            <p>
              MacBook Pro
              <br />
              /Users/dev/swarm-web
            </p>
          ) : (
            <p>
              {menu === ports
                ? en
                  ? "No forwarded ports"
                  : "暂无转发端口"
                : en
                  ? "No downloads"
                  : "暂无下载"}
            </p>
          )}
        </div>
      )}
      <div className="term-chat" ref={chat}>
        <div className="term-message">
          {en
            ? "Fix duplicate orders on double tap."
            : "修复连点结账时重复下单的问题。"}
        </div>
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => {
            take();
            setExpanded(!expanded);
          }}
        >
          {en ? "Worked for 2m 15s" : "已处理 2 分 15 秒"}
          <ChevronRight />
        </button>
        {expanded && (
          <div className="term-files">
            src/checkout.ts　+6
            <br />
            tests/checkout.test.ts　+18
          </div>
        )}
        <p>
          {en
            ? "Fixed. Added a regression test in "
            : "已修复。回归测试已加到 "}
          <code>checkout.test.ts</code>
          {en ? "." : "。"}
        </p>
        {messages.map((m, i) => (
          <div key={i} className="term-message">
            {m}
          </div>
        ))}
      </div>
      <form
        className="term-compose"
        onSubmit={(e) => {
          e.preventDefault();
          if (draft.trim()) {
            take();
            setMessages([...messages.slice(-9), draft]);
            setDraft("");
          }
        }}
      >
        <input
          ref={composer}
          placeholder={send}
          aria-label={send}
          value={draft}
          maxLength={500}
          onFocus={() => {
            if (!manual || menu) take();
          }}
          onChange={(e) => setDraft(e.target.value)}
        />
        <button
          type="submit"
          disabled={!draft.trim()}
          aria-label={en ? "Send" : "发送"}
        >
          <ArrowUp />
        </button>
      </form>
      {open && (
        <div
          className="term-pane"
          style={{ height }}
          onAnimationEnd={(e) => {
            if (e.target === e.currentTarget && chat.current)
              chat.current.scrollTop = chat.current.scrollHeight;
          }}
        >
          <div
            className="term-divider"
            role="separator"
            tabIndex={0}
            aria-label={en ? "Resize terminal" : "调整终端高度"}
            aria-valuemin={120}
            aria-valuemax={600}
            aria-valuenow={height}
            onKeyDown={(e) => {
              if (["ArrowUp", "ArrowDown"].includes(e.key)) {
                e.preventDefault();
                take();
                setHeight(
                  Math.max(
                    120,
                    Math.min(600, height + (e.key === "ArrowUp" ? 16 : -16)),
                  ),
                );
              }
            }}
            onPointerDown={(e) => {
              take();
              e.currentTarget.setPointerCapture(e.pointerId);
              drag.current = {
                y: e.clientY,
                height: e.currentTarget.parentElement!.offsetHeight,
              };
            }}
            onLostPointerCapture={() => {
              drag.current = null;
            }}
            onPointerMove={(e) => {
              if (drag.current)
                setHeight(
                  Math.max(
                    120,
                    Math.min(
                      600,
                      root.current!.clientHeight - 180,
                      drag.current.height + drag.current.y - e.clientY,
                    ),
                  ),
                );
            }}
          />
          <div className="term-bar">
            <div className="term-tabs">
              {tabs.map((t) => (
                <div
                  className="term-tab"
                  key={t.id}
                  ref={active === t.id ? tab : null}
                  data-active={active === t.id}
                >
                  <button
                    type="button"
                    data-cue={cue(4) && t.id === 1}
                    aria-pressed={active === t.id}
                    onClick={() => select(t.id)}
                    title={t.name + " · ~/swarm-web"}
                  >
                    <SquareTerminal />
                    {t.following ? "tail" : t.name}
                  </button>
                  <Tool
                    icon={X}
                    label={(en ? "Close terminal " : "关闭终端 ") + t.id}
                    action={() => close(t.id)}
                  />
                </div>
              ))}
            </div>
            <Tool
              icon={Plus}
              label={en ? "New terminal" : "新建终端"}
              disabled={tabs.length >= 16}
              cue={cue(1)}
              action={() => add()}
            />
            {tabs.length < 16 && (
              <Tool
                icon={ChevronDown}
                label={en ? "Choose shell" : "选择终端"}
                action={() => show("profiles")}
              />
            )}
            <span />
            <Tool
              icon={Trash}
              label={en ? "Terminate terminal" : "终止终端"}
              action={() => close(active)}
            />
            <Tool
              icon={Triangle}
              label={en ? "Hide terminal" : "隐藏终端"}
              action={toggle}
            />
          </div>
          {menu === "profiles" && (
            <div className="term-popup">
              {["zsh", "bash"].map((n) => (
                <button key={n} type="button" onClick={() => add(n)}>
                  <SquareTerminal />
                  {n}
                </button>
              ))}
            </div>
          )}
          <div
            className="term-grid"
            ref={grid}
            key={current.id}
            onClick={() => {
              if (!window.getSelection()?.toString()) input.current?.focus();
            }}
          >
            {current.entries.map(({ command, lines }, i) => (
              <div key={i + ":" + command}>
                <Prompt name={current.name} />
                {command}
                {lines.map((line, j) => (
                  <div
                    key={j}
                    className="term-line"
                    data-live={live && i === current.entries.length - 1}
                    data-pass={/✓|passed|20[01] /.test(line)}
                    style={{ "--line": j } as CSSProperties}
                    onAnimationEnd={() => {
                      if (j === lines.length - 1) setPrinting(undefined);
                      const el = grid.current;
                      if (
                        el &&
                        el.scrollHeight - el.scrollTop - el.clientHeight < 48
                      )
                        el.scrollTop = el.scrollHeight;
                    }}
                  >
                    {line}
                  </div>
                ))}
              </div>
            ))}
            <div className="term-input" data-stream={live} data-cue={typing}>
              {!current.following && <Prompt name={current.name} />}
              {typing && (
                <span
                  className="term-typing"
                  style={{
                    width: current.draft.length + "ch",
                    animationTimingFunction:
                      "steps(" + current.draft.length + ")",
                  }}
                >
                  {current.draft}
                </span>
              )}
              <input
                ref={input}
                aria-label={en ? "Terminal command" : "终端命令"}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                enterKeyHint="go"
                maxLength={150}
                value={typing ? "" : current.draft}
                onFocus={() => {
                  if (!manual || menu) take();
                }}
                onChange={(e) => {
                  if (ctrl && e.target.value.endsWith("c")) key("^C");
                  else if (!current.following) edit({ draft: e.target.value });
                }}
                onKeyDown={(e) => {
                  if (e.nativeEvent.isComposing) return;
                  const k = (e.ctrlKey || ctrl) && e.key === "c" ? "^C" : e.key;
                  if (
                    ["Enter", "ArrowUp", "ArrowDown", "^C", "Escape"].includes(
                      k,
                    ) ||
                    (k === "Tab" && current.draft && !e.shiftKey)
                  ) {
                    e.preventDefault();
                    key(k);
                  }
                }}
              />
            </div>
          </div>
          {phone && (
            <div className="term-keys">
              {[
                "Esc",
                "Tab",
                "Ctrl",
                "^C",
                "ArrowUp",
                "ArrowDown",
                "Enter",
              ].map((k, i) => (
                <button
                  type="button"
                  key={k}
                  aria-pressed={k === "Ctrl" ? ctrl : undefined}
                  onPointerDown={(e) => e.preventDefault()}
                  onClick={() => key(k)}
                >
                  {["Esc", "Tab", "Ctrl", "⌃C", "↑", "↓", "↵"][i]}
                </button>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function Prompt({ name }: { name: string }) {
  return (
    <span className="term-prompt">
      swarm-web <b>{name === "bash" ? "$" : "%"}</b>{" "}
    </span>
  );
}
