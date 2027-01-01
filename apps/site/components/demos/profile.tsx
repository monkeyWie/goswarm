import { useRef, useState, useLayoutEffect } from "react";
import {
  ArrowLeft,
  ArrowUp,
  Check,
  ChevronDown,
  ChevronRight,
  CircleCheck,
  FolderClosed,
  LoaderCircle,
  Plus,
  SquareTerminal,
} from "lucide-react";
import { PlatformIcon, type PlatformIconName } from "../platform-icon";
import { SwarmIcon } from "../swarm-icon";
import type { DemoProps } from "./shared";
import "./profile.css";

export const delays = [1600, 2300, 2000, 1050, 2100, 2200, 2900, 2600];

function profiles(en: boolean) {
  return [
    {
      name: en ? "Windows QA" : "Windows 回归测试",
      platform: "windows",
      device: "Windows 11",
      agent: "Claude Code",
      icon: "claude-code",
      model: "Sonnet 4.6",
      effort: en ? "High" : "高",
      summary: en
        ? "Edge passed all 12 sign-in tests. No regressions found."
        : "Edge 登录回归测试 12 项全部通过，未发现异常。",
      task: en
        ? "Run the sign-in tests in Edge."
        : "在 Edge 上跑一下登录测试。",
      command: "pnpm playwright test login --project=edge",
      output: "12 passed (8.4s)",
      result: en
        ? "All 12 Edge tests passed, including expired codes and session recovery."
        : "Edge 上 12 项测试全部通过，包括验证码过期和会话恢复。",
    },
    {
      name: en ? "UI designer" : "界面设计",
      platform: "macos",
      device: "Mac mini",
      agent: "Antigravity",
      icon: "antigravity",
      model: "Gemini 3 Pro",
      effort: en ? "High" : "高",
      summary: en
        ? "Updated login.css. The form fits a 320 px screen without horizontal scrolling."
        : "已更新 login.css，320 px 宽的屏幕也能完整显示表单，无需横向滚动。",
      task: en
        ? "Fix the form layout on small screens."
        : "调整小屏上的表单布局。",
      command: "git diff --stat",
      output: "login.css   +8   −3",
      result: en
        ? "The code field now wraps above the submit button. Both fit at 320 px."
        : "验证码输入框和提交按钮已改为上下排列，320 px 宽度下都能完整显示。",
    },
    {
      name: en ? "Code reviewer" : "代码审查",
      platform: "macos",
      device: "MacBook Pro",
      agent: "Codex",
      icon: "codex-app",
      model: "GPT-5.4",
      effort: en ? "Medium" : "中",
      summary: en
        ? "One issue in auth.ts at line 48. Revoke the previous code before sending another."
        : "发现 1 处问题。需要在 auth.ts 第 48 行重发前撤销旧验证码。",
      task: en ? "Review the retry logic." : "审查验证码重试逻辑。",
      command: "git diff -- src/auth.ts",
      output: "src/auth.ts:48   retry()",
      result: en
        ? "Resending leaves the old code active for 60 seconds. Invalidate it when issuing a new one."
        : "重新发送后，旧验证码仍可使用 60 秒。建议发新码时立即让旧码失效。",
    },
  ] satisfies { platform: PlatformIconName; [key: string]: string }[];
}

function Stream({ value }: { value: string }) {
  return (
    <span aria-label={value}>
      {Array.from(value, (char, i) => (
        <span
          aria-hidden="true"
          className="pf-letter"
          key={i}
          style={{
            animationDelay: `calc(var(--step-time) * ${(0.72 * i) / value.length})`,
          }}
        >
          {char}
        </span>
      ))}
    </span>
  );
}

export default function Demo({ step, go, en }: DemoProps) {
  const members = profiles(en);
  const [index, select] = useState(0);
  const [active, highlight] = useState(0);
  const [draft, edit] = useState<string>();
  const [previous, remember] = useState(0);
  const [query, search] = useState("#");
  const [models, showModels] = useState(false);
  const [model, changeModel] = useState("GPT-5.4");
  const [details, expand] = useState(false);
  const [inspect, open] = useState(false);
  const input = useRef<HTMLTextAreaElement>(null);
  const feed = useRef<HTMLDivElement>(null);
  const member = members[index];
  const picking = step === 1;
  const selected = step === 2 || step === 3;
  const sent = step >= 4;
  const child = step === 5 || step === 6 || inspect;
  const complete = step >= 6;
  const task = draft ?? member.task;
  const value = sent ? "" : picking ? query : selected ? task : (draft ?? "");
  const matches = members.filter((m) =>
    [m.name, m.agent, m.device, m.platform, m.model]
      .join(" ")
      .toLowerCase()
      .includes(query.slice(1).trim().toLowerCase()),
  );
  const target = matches[active] ?? matches[0];
  const title = en ? "Build the sign-in page" : "开发登录页面";
  const placeholder = en ? "Send a message…" : "发送消息…";
  const glyph = <img src={`/studio/${member.icon}.svg`} alt={member.agent} />;
  const chip = (
    <>
      <SwarmIcon />
      {member.name}
    </>
  );
  const level = (m: typeof member) => (
    <span className="pf-level">
      {m.model} · {m.effort}
    </span>
  );
  useLayoutEffect(() => {
    const el = feed.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [step, child, details]);

  function pick(q = "#") {
    if (!picking) remember(selected ? 3 : step);

    search(q);
    highlight(0);
    showModels(false);
    open(false);
    input.current?.focus({ preventScroll: true });
    go(1);
  }
  function dismiss() {
    go(previous, previous >= 4 && previous < 8);
  }
  function accept(m: typeof member) {
    if (previous >= 4) edit(undefined);
    select(members.indexOf(m));
    search("#");
    input.current?.focus({ preventScroll: true });
    go(3);
  }
  function send() {
    if (picking) {
      if (target) accept(target);
      return;
    } else if (selected && task.trim()) {
      showModels(false);
      expand(false);
      input.current?.blur();
      go(4, true);
    } else if (!sent) pick();
  }
  function back() {
    open(false);
    go(inspect ? 8 : complete ? 7 : 4, !inspect);
  }
  function handleEdit(text: string) {
    const hash = text.lastIndexOf("#");
    if (hash >= 0) {
      const before = text.slice(0, hash).trim();
      if (!picking && !sent) edit(before || undefined);
      pick(text.slice(hash));
      return;
    }
    showModels(false);
    open(false);
    if (picking && !text) {
      dismiss();
      return;
    }
    edit(text);
    go(selected ? 3 : 0);
  }

  return (
    <div
      className="demo-profile"
      onKeyDown={(e) => {
        if (e.nativeEvent.isComposing) return;
        if (e.key === "Escape" && (models || picking || child)) {
          e.preventDefault();
          e.stopPropagation();
          if (models) showModels(false);
          else if (picking) dismiss();
          else back();
        } else if (e.key === "#" && e.target !== input.current) {
          e.preventDefault();
          pick();
        }
      }}
    >
      <div className="pf-heading">
        {child && (
          <button
            type="button"
            data-cue={step === 6}
            aria-label={en ? "Back to conversation" : "返回主会话"}
            onClick={back}
          >
            <ArrowLeft />
          </button>
        )}
        <FolderClosed />
        {child ? member.name : title}
      </div>
      <div
        ref={feed}
        className="pf-feed"
        onPointerDown={() => {
          showModels(false);
          if (picking) dismiss();
        }}
      >
        {child ? (
          <div className="pf-thread" key="child">
            <div className="pf-message">{task}</div>
            <div className="pf-meta">
              {glyph}
              {member.agent}
              <PlatformIcon platform={member.platform} />
              {member.device}
            </div>
            <div className="pf-command">
              <SquareTerminal />
              {member.command}
            </div>
            {complete ? (
              <>
                <code>{member.output}</code>
                <div role="status">
                  {step === 6 ? (
                    <Stream value={member.result} />
                  ) : (
                    member.result
                  )}
                </div>
              </>
            ) : (
              <div className="pf-meta">
                <LoaderCircle className="pf-spin" />
                {en ? "Working…" : "工作中…"}
              </div>
            )}
          </div>
        ) : (
          <div className="pf-thread" key="main">
            <div className="pf-message">
              {en
                ? "Add email sign-in with a one-time code."
                : "给登录页加上邮箱验证码登录。"}
            </div>
            <button
              type="button"
              className="pf-work"
              aria-expanded={details}
              onClick={() => {
                expand(!details);
                if (!picking) go(step, step === 4 || step === 7);
              }}
            >
              {en ? "Worked for 2m 15s" : "已处理 2 分 15 秒"}
              {details ? <ChevronDown /> : <ChevronRight />}
            </button>
            {details && (
              <code>
                LoginForm.tsx +42 −6
                <br />
                auth.ts +18 −2
              </code>
            )}
            <div>
              {en
                ? "Email sign-in is ready. The form checks the code and lets you resend it after 60 seconds."
                : "邮箱验证码登录已完成。表单会校验验证码，60 秒后可以重新发送。"}
            </div>
            {sent && (
              <>
                <div className="pf-message">
                  <span className="pf-chip">{chip}</span> {task}
                </div>
                <button
                  type="button"
                  className="pf-child"
                  title={member.agent + " · " + member.device}
                  data-cue={step === 4}
                  onClick={() => {
                    if (complete) {
                      open(true);
                      go(8);
                    } else go(5, true);
                  }}
                >
                  {glyph}
                  <span className="pf-lines">
                    <span>
                      <PlatformIcon platform={member.platform} />
                      {member.name}
                    </span>
                    {level(member)}
                  </span>
                  {complete ? (
                    <CircleCheck
                      className="pf-check"
                      aria-label={en ? "Completed" : "已完成"}
                    />
                  ) : (
                    <span className="pf-meta">
                      <LoaderCircle className="pf-spin" />
                      {en ? "Working" : "工作中"}
                    </span>
                  )}
                </button>
                {step >= 7 && (
                  <div role="status">
                    {step === 7 ? (
                      <Stream value={member.summary} />
                    ) : (
                      member.summary
                    )}
                  </div>
                )}
              </>
            )}
          </div>
        )}
      </div>
      <div
        className="pf-compose"
        data-expanded={picking || selected || !!value || models}
      >
        {picking && (
          <div
            className="pf-popup"
            aria-label={en ? "Members" : "成员"}
            role="listbox"
          >
            {matches.map((m, i) => (
              <button
                type="button"
                key={m.name}
                role="option"
                aria-selected={target === m}
                data-cue={target === m}
                onMouseMove={() => {
                  highlight(i);
                  go(1);
                }}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => accept(m)}
              >
                <img src={`/studio/${m.icon}.svg`} alt={m.agent} />
                <span className="pf-lines">
                  <span>
                    {m.name}
                    <span className="pf-route">
                      <PlatformIcon platform={m.platform} />
                      {m.device}
                    </span>
                  </span>
                  {level(m)}
                </span>
              </button>
            ))}
            {!target && (
              <div className="pf-empty">
                {en ? "No matching members" : "没有匹配的成员"}
              </div>
            )}
          </div>
        )}
        <div className="pf-field">
          {selected && (
            <button type="button" className="pf-chip" onClick={() => pick()}>
              {chip}
            </button>
          )}
          <div className="pf-text">
            <textarea
              rows={1}
              ref={input}
              aria-label={placeholder}
              data-cue={step === 0 || step === 2}
              value={value}
              placeholder={selected ? "" : placeholder}
              onPointerDown={() => go(step)}
              onFocus={() => {
                showModels(false);
                if (step === 2) go(3);
                else if (!sent) go(step);
              }}
              onChange={(e) => handleEdit(e.target.value)}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing) return;
                if (
                  picking &&
                  ["ArrowDown", "ArrowUp"].includes(e.key) &&
                  matches.length
                ) {
                  e.preventDefault();
                  highlight(
                    (active +
                      (e.key === "ArrowDown" ? 1 : -1) +
                      matches.length) %
                      matches.length,
                  );
                } else if (
                  (e.key === "Enter" && !e.shiftKey) ||
                  (picking && target && e.key === "Tab")
                ) {
                  e.preventDefault();
                  send();
                } else if (
                  selected &&
                  e.key === "Backspace" &&
                  e.currentTarget.selectionEnd === 0
                ) {
                  e.preventDefault();
                  edit(task);
                  go(0);
                }
              }}
            />
            {step === 2 && (
              <span className="pf-type">
                <Stream value={task} />
              </span>
            )}
          </div>
        </div>
        <button
          type="button"
          className="pf-add"
          aria-expanded={picking}
          aria-label={en ? "Mention a member" : "引用成员"}
          onClick={() => (picking ? dismiss() : pick())}
        >
          <Plus />
        </button>
        <button
          type="button"
          className="pf-model"
          aria-expanded={models}
          disabled={child}
          onClick={() => {
            if (picking) dismiss();
            showModels(!models);
          }}
        >
          <img
            src={child ? `/studio/${member.icon}.svg` : "/studio/codex-app.svg"}
            alt=""
          />
          {models
            ? en
              ? "Choose model"
              : "选择模型"
            : child
              ? member.model
              : model}
          <ChevronDown />
        </button>
        {models && (
          <div className="pf-popup pf-models">
            {["GPT-5.4", "GPT-5.4 mini", "GPT-5.3 Codex"].map((name) => (
              <button
                type="button"
                key={name}
                onClick={() => {
                  changeModel(name);
                  showModels(false);
                }}
              >
                {name}
                {name === model && <Check />}
              </button>
            ))}
          </div>
        )}
        <button
          type="button"
          className="pf-send"
          aria-label={
            sent && !complete ? (en ? "Stop" : "停止") : en ? "Send" : "发送"
          }
          data-cue={step === 3}
          disabled={sent ? complete : !value.trim() || (picking && !target)}
          onClick={() => {
            if (sent) {
              open(false);
              go(3);
            } else send();
          }}
        >
          {sent && !complete ? <span /> : <ArrowUp />}
        </button>
      </div>
    </div>
  );
}
