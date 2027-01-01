import { useState } from "react";
import {
  ArrowRight,
  Check,
  ChevronDown,
  ChevronRight,
  CircleCheck,
  CircleSlash,
  Clock,
  FileCode2,
  LoaderCircle,
  MonitorSmartphone,
  RotateCcw,
  ShieldQuestion,
  SquareTerminal,
  Wifi,
  X,
} from "lucide-react";
import { PlatformIcon } from "../platform-icon";
import { SwarmIcon } from "../swarm-icon";
import { Phone } from "./remote";
import {
  files,
  machines,
  members,
  type Message,
  type Scene,
  type Target,
} from "./local-story";

function Mark({ name }: { name: Target | "Codex" }) {
  if (name === machines[0]) return <PlatformIcon platform="macos" />;
  if (name === machines[1]) return <PlatformIcon platform="windows" />;
  if (name === "Codex" || name === members[0] || name === members[1]) {
    const icon =
      name === "Codex"
        ? "codex-app"
        : name === members[0]
          ? "claude-code"
          : "antigravity";
    return <img src={"/studio/" + icon + ".svg"} alt="" />;
  }
  return <FileCode2 />;
}

export function Chip({ name }: { name: Target }) {
  return (
    <span className="ls-chip">
      <Mark name={name} />
      {files.some((f) => f === name) ? "@" : "#"}
      {name}
    </span>
  );
}

export function Picker({
  options,
  selected,
  accept,
  en,
  trigger,
  id,
}: {
  options: Target[];
  selected: number;
  accept: (name: Target) => void;
  en: boolean;
  trigger: string;
  id: string;
}) {
  return (
    <div
      className="ls-picker"
      id={id}
      role="listbox"
      aria-label={
        trigger === "@"
          ? en
            ? "Files"
            : "文件"
          : en
            ? "Agents and devices"
            : "Agent 和设备"
      }
    >
      {options.map((name, i) => {
        const agent = members.some((m) => m === name);
        return (
          <button
            type="button"
            key={name}
            id={id + i}
            role="option"
            aria-selected={i === selected}
            data-cue={i === selected}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => accept(name)}
          >
            <Mark name={name} />
            <span>
              {name}
              {agent && (
                <small>
                  <PlatformIcon platform="macos" />
                  {en ? "Local" : "本机"}
                </small>
              )}
            </span>
            <small>
              {agent
                ? name === members[0]
                  ? "Sonnet 4.6"
                  : en
                    ? "Default model"
                    : "默认模型"
                : trigger === "@"
                  ? name === "auth.ts"
                    ? "src/api"
                    : "src/pages"
                  : en
                    ? "Remote control"
                    : "远程控制"}
            </small>
          </button>
        );
      })}
      {!options.length && <span>{en ? "No matches" : "无匹配结果"}</span>}
    </div>
  );
}

export function Bubble({ message }: { message: Message }) {
  return (
    <div className="ls-msg ls-arrive">
      {message.refs.map((name) => (
        <Chip key={name} name={name} />
      ))}
      {message.text}
    </div>
  );
}

export function Team({
  scene,
  en,
  task,
  inspect,
  resume,
}: {
  scene: Scene;
  en: boolean;
  task: Message;
  inspect: () => void;
  resume: () => void;
}) {
  const nodes = [
    {
      name: "Codex",
      title: en ? "Plan the flow" : "设计找回流程",
      status: "done",
    },
    {
      name: members[0],
      title: en ? "Add reset link" : "添加找回入口",
      status: scene.phase === "implement" ? "active" : "done",
    },
    {
      name: members[1],
      title: en ? "Lazy-load form" : "按需加载表单",
      status: scene.reviewed
        ? "done"
        : scene.phase === "implement"
          ? "waiting"
          : "active",
    },
  ] as const;
  const visible = nodes.filter(
    (n) => n.name === "Codex" || task.refs.includes(n.name),
  );
  const [open, expand] = useState(true);
  const [detail, inspectNode] = useState("");
  const descriptions = [
    en
      ? "Place “Forgot password?” under the password field."
      : "把「忘记密码」放在密码框下方。",
    en
      ? "Open the email form when the link is clicked."
      : "点击入口后，打开填写邮箱的表单。",
    en
      ? "Load the reset form on demand with React.lazy."
      : "用 React.lazy 按需加载重置表单。",
  ];
  return (
    <>
      <Bubble message={task} />
      <div className="ls-team ls-arrive">
        <button
          type="button"
          className="ls-team-title"
          aria-expanded={open}
          onClick={() => {
            expand(!open);
            resume();
          }}
        >
          <SwarmIcon />
          {en ? "Agent Swarm" : "Agent 协同"}
          <small>
            {visible.filter((n) => n.status === "done").length}/{visible.length}
          </small>
          {open ? <ChevronDown /> : <ChevronRight />}
        </button>
        {open && (
          <div className="ls-nodes">
            {visible.map(({ name, title, status }, i) => (
              <div key={name}>
                {i > 0 && <ArrowRight />}
                <button
                  type="button"
                  aria-expanded={detail === name}
                  onClick={() => {
                    inspectNode(detail === name ? "" : name);
                    resume();
                  }}
                >
                  <Mark name={name} />
                  <strong>{name}</strong>
                  {status === "done" ? (
                    <Check
                      className="ls-pass"
                      aria-label={en ? "Done" : "已完成"}
                    />
                  ) : status === "waiting" ? (
                    <Clock aria-label={en ? "Waiting" : "等待中"} />
                  ) : (
                    <LoaderCircle
                      className="ls-spin"
                      aria-label={en ? "Working" : "工作中"}
                    />
                  )}
                  <small>{title}</small>
                </button>
              </div>
            ))}
          </div>
        )}
        {open && detail && (
          <button type="button" className="ls-task-detail" onClick={inspect}>
            <FileCode2 />
            {descriptions[nodes.findIndex((n) => n.name === detail)]}
            <ChevronRight />
          </button>
        )}
      </div>
    </>
  );
}

export function Acceptance({
  scene,
  en,
  check,
  denied,
  decide,
  phone,
  close,
  previous,
  resume,
}: {
  scene: Scene;
  en: boolean;
  check: Message;
  denied: boolean;
  decide: (choice: "allow" | "deny" | "retry") => void;
  phone?: boolean;
  previous?: Message;
  resume: () => void;
  close?: () => void;
}) {
  const [log, expand] = useState("");
  const pending = scene.phase === "approval";
  const finished = scene.phase === "done";
  const targets = machines.filter((name) => check.refs.includes(name));
  const copy = (english: string, chinese: string) => (en ? english : chinese);
  const result = denied
    ? copy("Test run cancelled.", "已取消验收。")
    : copy(
        "Reset email received. The new password works.",
        "重置邮件已收到，新密码登录成功。",
      );
  const command = "pnpm test:e2e reset";
  const transcript = (
    <>
      <Bubble message={check} />
      <div className="ls-devices ls-arrive">
        <div>
          <MonitorSmartphone />
          {en ? "Device Link" : "设备互联"}
        </div>
        {targets.map((name) => {
          const passed =
            !denied &&
            (finished ||
              (name === machines[0] && scene.phase === "safariDone"));
          const running = !pending && !finished;
          const status = denied
            ? copy("Cancelled", "已取消")
            : passed
              ? copy("Passed", "通过")
              : pending
                ? copy("Pending", "等待审批")
                : scene.phase === "sync"
                  ? copy("Syncing build", "同步构建中")
                  : copy("Testing", "验收中");
          const browser = name === machines[0] ? "Safari" : "Edge";
          return (
            <div key={name}>
              <button
                type="button"
                aria-expanded={log === name}
                onClick={() => {
                  expand(log === name ? "" : name);
                  resume();
                }}
              >
                <Mark name={name} />
                <strong>{name}</strong>
                <small>{browser}</small>
                <span className={passed ? "ls-pass" : ""}>
                  {passed ? (
                    <CircleCheck />
                  ) : running ? (
                    <LoaderCircle className="ls-spin" />
                  ) : denied ? (
                    <CircleSlash />
                  ) : (
                    <Clock />
                  )}
                  {status}
                </span>
                {log === name ? <ChevronDown /> : <ChevronRight />}
              </button>
              {log === name && (
                <div className="ls-output">
                  {name} · {browser}
                  <br />
                  {scene.phase === "sync" ? "swarm-web.zip" : command}
                  <br />
                  {passed ? result : status}
                </div>
              )}
            </div>
          );
        })}
      </div>
      {finished && (
        <div role="status" className="ls-arrive">
          {result}
        </div>
      )}
    </>
  );
  const actions = pending ? (
    <div className="ls-approval ls-arrive">
      <strong>
        <ShieldQuestion />
        {en ? "Run password reset tests?" : "运行找回密码测试？"}
      </strong>
      <div>
        <SquareTerminal />
        {command}
      </div>
      <div>
        <button type="button" data-cue={phone} onClick={() => decide("allow")}>
          {en ? "Allow once" : "允许一次"}
        </button>
        <button type="button" onClick={() => decide("deny")}>
          {en ? "Deny" : "拒绝"}
        </button>
      </div>
    </div>
  ) : (
    finished && (
      <button
        type="button"
        className="ls-retry"
        onClick={() => decide("retry")}
      >
        <RotateCcw />
        {en ? "Run again" : "重新验收"}
      </button>
    )
  );
  if (!phone)
    return (
      <>
        {transcript}
        {actions}
      </>
    );
  return (
    <div className="demo-remote ls-handoff">
      <Phone>
        <div className="line mobile-nav">
          <div>
            <strong>{en ? "Password reset" : "找回密码"}</strong>
            <div className="line">
              <Mark name="Codex" />
              MacBook Pro
              <Wifi />
            </div>
          </div>
          <button
            type="button"
            onClick={close}
            aria-label={en ? "Return to desktop" : "返回桌面"}
          >
            <X />
          </button>
        </div>
        <div className="history">
          <div className="turn">
            {previous && (
              <>
                <div className="ls-team-summary">
                  <SwarmIcon />
                  {en ? "Agent Swarm" : "Agent 协同"}
                  {members
                    .filter((name) => previous.refs.includes(name))
                    .map((name) => (
                      <Mark key={name} name={name} />
                    ))}
                  <Check className="ls-pass" />
                </div>
                <div>
                  {en
                    ? "The reset link is ready. The form loads on demand."
                    : "已添加「忘记密码」入口，点开时才加载表单。"}
                </div>
              </>
            )}
            {transcript}
          </div>
        </div>
        {actions}
      </Phone>
    </div>
  );
}
