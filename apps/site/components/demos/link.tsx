import { useLayoutEffect, useRef, useState } from "react";
import {
  ArrowUp,
  ArrowUpFromLine,
  Check,
  ChevronRight,
  CircleCheck,
  Ellipsis,
  FileBox,
  Folder,
  LoaderCircle,
  Maximize2,
  Minimize2,
  Play,
  Plus,
  Square,
  SquareTerminal,
  Wifi,
  X,
} from "lucide-react";
import { PlatformIcon } from "../platform-icon";
import type { DemoProps } from "./shared";
import "./link.css";

export const delays = [3300, 1800, 2000, 2500, 2200, 2000];

const targets = [
  {
    platform: "windows",
    name: "Windows 11",
    build: {
      name: "atlas.exe",
      path: "dist/windows/atlas.exe",
      size: 8.4,
      content: "Atlas 1.8.2\nPE32+ executable\nWindows / x86-64",
    },
    command: {
      name: "cmd.exe",
      path: "Windows 11 · C:\\Temp\\atlas-182",
      content: "atlas.exe --self-test",
    },
    duration: 2.1,
  },
  {
    platform: "linux",
    name: "Linux",
    build: {
      name: "atlas",
      path: "dist/linux/atlas",
      size: 8.1,
      content: "Atlas 1.8.2\nELF executable\nLinux / x86-64",
    },
    command: {
      name: "sh",
      path: "Linux · /tmp/atlas-182",
      content: "chmod +x ./atlas && ./atlas --self-test",
    },
    duration: 2.8,
  },
] as const;
type Target = (typeof targets)[number];
type Panel =
  | "files"
  | "connection"
  | "session"
  | { target: Target; operation: "build" | "command" };

function Stream({ text }: { text: string }) {
  return (
    <span aria-label={text}>
      {Array.from(text, (letter, i) => (
        <span
          aria-hidden="true"
          className="dl-letter"
          key={i}
          style={{
            animationDelay: `calc(var(--step-time) * ${(0.72 * i) / text.length})`,
          }}
        >
          {letter}
        </span>
      ))}
    </span>
  );
}

function Meter({ step, size }: { step: number; size?: number }) {
  const start = step === 2 ? 42 : 0;
  const end = step === 1 ? 42 : 100;
  return (
    <span className="dl-meter" aria-hidden="true">
      <span>
        {Array.from({ length: 11 }, (_, i) => {
          const fraction = (start + ((end - start) * i) / 10) / 100;
          return (
            <span key={i}>
              {size &&
                (fraction * size).toFixed(1) + " MB / " + size + " MB · "}
              {Math.floor(fraction * 100)}%
            </span>
          );
        })}
      </span>
    </span>
  );
}

export default function Demo({ step, go, en }: DemoProps) {
  const copy = (english: string, chinese: string) => (en ? english : chinese);
  const prompt = copy(
    "Run the acceptance tests on Windows and Linux.",
    "在 Windows 和 Linux 上都跑一遍验收测试。",
  );
  const [draft, setDraft] = useState(prompt);
  const [message, setMessage] = useState(prompt);
  const [editing, setEditing] = useState(false);
  const [stopped, setStopped] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [override, setOverride] = useState<{
    step: number;
    open: Target | null;
    panel: Panel | null;
  }>();
  const local = override?.step === step ? override : undefined;
  const open = local
    ? local.open
    : step === 2 || step === 3
      ? targets[0]
      : step === 4
        ? targets[1]
        : null;
  const panel = local?.panel ?? null;
  const transcript = useRef<HTMLDivElement>(null);
  const details = useRef<HTMLDivElement>(null);

  const editor = useRef<HTMLTextAreaElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const trigger = useRef<HTMLElement | null>(null);
  const done = step >= 5;
  const active = step > 0 && !done;
  const aim = (n: number) => step === n && !local && !stopped;
  const running = copy("Running", "运行中");
  const paused = copy("Stopped", "已停止");
  const uploading = step < 3;
  const passed = (target: Target) =>
    done || (step === 4 && target.platform === "windows");
  const exitStatus = (target: Target) =>
    passed(target)
      ? copy("Exit code 0 · ", "退出码 0 · ") +
        target.duration +
        copy(" s", " 秒")
      : stopped
        ? paused
        : running;
  const reply = uploading
    ? copy(
        "Sending each build to its test machine.",
        "正在把两个版本分别发到对应的测试机。",
      )
    : step === 3
      ? copy(
          "Testing startup, import and export on both machines.",
          "正在两台电脑上测试启动、导入和导出。",
        )
      : step === 4
        ? copy(
            "Windows passed. Linux is still running.",
            "Windows 测试通过。Linux 还在测试中。",
          )
        : copy(
            "All three tests passed on both Windows and Linux.",
            "Windows 测试通过，Linux 测试通过。",
          );

  useLayoutEffect(() => {
    for (const box of [transcript.current, details.current])
      if (box) box.scrollTop = box.scrollHeight;
  }, [step, open]);

  useLayoutEffect(() => {
    if (panel !== null && local)
      closeButton.current?.focus({ preventScroll: true });
    else if (panel === null && trigger.current) {
      trigger.current.focus({ preventScroll: true });
      trigger.current = null;
    }
  }, [panel, local]);

  function show(next: Panel | null) {
    go(step);
    if (panel === null)
      trigger.current =
        document.activeElement instanceof HTMLElement
          ? document.activeElement
          : null;
    setExpanded(false);
    setOverride({ step, open, panel: next });
    if (active) setStopped(true);
  }
  function submit() {
    if (active) {
      setStopped(!stopped);
      go(step, stopped);
      return;
    }
    const value = draft.trim();
    if (!value) return;
    setMessage(value);
    editor.current?.blur();
    setDraft("");
    setEditing(false);
    setOverride(undefined);
    go(1, true);
  }
  function deviceCard(target: Target) {
    const { name, platform, build, command } = target;
    const complete = passed(target);
    const expanded = open === target;
    const summary = uploading
      ? copy("Uploading ", "正在上传 ") +
        build.name +
        " · " +
        build.size +
        " MB"
      : complete
        ? copy("3 of 3 tests passed", "3 项测试全部通过")
        : copy("Startup, import and export", "启动、导入和导出");
    const cue =
      (aim(1) && platform === "windows") || (aim(3) && platform === "linux");
    return (
      <div className="dl-card" key={platform}>
        <button
          type="button"
          className="dl-toggle"
          aria-expanded={expanded}
          aria-label={[
            name,
            summary,
            complete ? copy("Completed", "已完成") : stopped ? paused : running,
          ].join(" · ")}
          data-cue={cue}
          onClick={() => {
            if (cue) {
              go(step + 1, true);
              return;
            }
            go(step);
            setOverride({ step, open: expanded ? null : target, panel: null });
            if (active) setStopped(true);
          }}
        >
          <PlatformIcon platform={platform} />
          <span>
            {name}
            <small title={summary}>{summary}</small>
          </span>
          <span className="dl-status" key={step}>
            {complete ? (
              <Check aria-label={copy("Completed", "已完成")} />
            ) : stopped ? (
              <Square />
            ) : (
              <>
                <LoaderCircle className="dl-spin" />
                {uploading ? <Meter step={step} /> : running}
              </>
            )}
          </span>
        </button>
        {expanded && (
          <div className="dl-rows" ref={details}>
            <div className="dl-op">
              <button
                type="button"
                title={build.path}
                onClick={() => show({ target, operation: "build" })}
              >
                <ArrowUpFromLine />
                <span>
                  {build.name}
                  <small>
                    {uploading ? (
                      stopped ? (
                        paused
                      ) : (
                        <Meter key={step} step={step} size={build.size} />
                      )
                    ) : (
                      build.size +
                      copy(" MB · SHA-256 verified", " MB · SHA-256 已校验")
                    )}
                  </small>
                  {uploading && !stopped && (
                    <span className="dl-track">
                      <i key={step} data-transfer={step} />
                    </span>
                  )}
                </span>
              </button>
              <i className="dl-dot" data-busy={uploading && !stopped} />
            </div>
            {!uploading && (
              <div className="dl-op">
                <button
                  type="button"
                  title={command.path}
                  onClick={() => show({ target, operation: "command" })}
                >
                  <SquareTerminal />
                  <span>
                    {command.name}
                    <small>{exitStatus(target)}</small>
                  </span>
                </button>
                <i className="dl-dot" data-busy={!complete && !stopped} />
              </div>
            )}
          </div>
        )}
      </div>
    );
  }
  const action = active
    ? stopped
      ? copy("Resume", "继续")
      : copy("Stop", "停止")
    : copy("Send", "发送");
  const preview =
    panel && typeof panel === "object" ? panel.target[panel.operation] : null;
  const title =
    preview?.name ??
    (panel === "session"
      ? copy("Session details", "会话详情")
      : panel === "files"
        ? copy("Files", "文件")
        : copy("Connection", "连接"));
  const close = copy("Close", "关闭");
  return (
    <div
      className="demo-link"
      onKeyDown={(event) => {
        if (event.key === "Escape" && panel !== null) {
          event.preventDefault();
          event.stopPropagation();
          show(null);
        }
      }}
    >
      <div className="dl-session" inert={panel !== null}>
        <div className="dl-toolbar">
          <button
            type="button"
            title={copy("Files", "文件")}
            onClick={() => show("files")}
          >
            <Folder />
            atlas
          </button>
          <span className="dl-title">
            {copy("Release tests", "发布验收")}
            <small>MacBook Pro</small>
          </span>
          <button
            type="button"
            title={copy("Connection", "连接")}
            onClick={() => show("connection")}
          >
            <Wifi />
          </button>
          <button
            type="button"
            title={copy("Session details", "会话详情")}
            onClick={() => show("session")}
          >
            <Ellipsis />
          </button>
        </div>
        <div className="dl-history" ref={transcript}>
          <div className="dl-thread">
            <div className="dl-bubble">
              {copy(
                "Build Atlas for Windows and Linux.",
                "帮我打包 Atlas 的 Windows 和 Linux 版。",
              )}
            </div>
            <div className="dl-meta">14:31</div>
            <div className="dl-reply">
              {copy(
                "Both builds are ready on your Mac.",
                "两个版本都已在 Mac 上构建完成。",
              )}
            </div>
            <div className="dl-files">
              {targets.map((target) => (
                <button
                  key={target.platform}
                  type="button"
                  className="dl-file"
                  onClick={() => show({ target, operation: "build" })}
                >
                  <FileBox />
                  <span>
                    {target.build.name}
                    <small>{target.name}</small>
                  </span>
                  <CircleCheck />
                </button>
              ))}
            </div>
            <div className="dl-meta">14:32</div>
            {step > 0 && (
              <>
                <div className="dl-bubble">{message}</div>
                <div className="dl-meta">14:33</div>
                {targets.map(deviceCard)}
                <div className="dl-reply">
                  {step === 1 || (step >= 3 && step <= 5) ? (
                    <Stream key={step} text={reply} />
                  ) : (
                    reply
                  )}
                </div>
                <div className="dl-meta">14:33</div>
              </>
            )}
          </div>
        </div>
        <div className="dl-compose">
          <button
            type="button"
            title={copy("Files", "文件")}
            onClick={() => show("files")}
          >
            <Plus />
          </button>
          <div className="dl-input">
            {step === 0 && !editing && (
              <div className="dl-typing">
                <Stream text={prompt} />
              </div>
            )}
            <textarea
              ref={editor}
              rows={1}
              aria-label={copy("Message", "消息")}
              placeholder={
                step === 0 ? "" : copy("Send a message…", "发送消息…")
              }
              value={step === 0 || editing ? draft : ""}
              onFocus={() => {
                go(step);
                if (active) setStopped(true);
                if (step !== 0 && !editing) setDraft("");
                setEditing(true);
              }}
              onChange={(e) => {
                setEditing(true);
                setDraft(e.target.value);
              }}
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing &&
                  !active
                ) {
                  e.preventDefault();
                  submit();
                }
              }}
            />
          </div>
          <button
            type="button"
            className="dl-send"
            data-cue={aim(0)}
            title={action}
            aria-label={action}
            disabled={!active && ((!editing && done) || !draft.trim())}
            onClick={submit}
          >
            {active ? (
              stopped ? (
                <Play />
              ) : (
                <Square fill="currentColor" />
              )
            ) : (
              <ArrowUp />
            )}
          </button>
        </div>
      </div>
      {panel !== null && (
        <div
          className="dl-overlay"
          onClick={(e) => {
            if (e.target === e.currentTarget) show(null);
          }}
        >
          <div
            className="dl-reader"
            role="dialog"
            aria-label={title}
            aria-modal="true"
            data-full={expanded}
          >
            <div className="dl-toolbar">
              <strong>{title}</strong>
              {preview && (
                <button
                  type="button"
                  title={
                    expanded ? copy("Restore", "还原") : copy("Expand", "放大")
                  }
                  onClick={() => {
                    go(step);
                    setExpanded(!expanded);
                  }}
                >
                  {expanded ? <Minimize2 /> : <Maximize2 />}
                </button>
              )}
              <button
                ref={closeButton}
                type="button"
                title={close}
                aria-label={close}
                onClick={() => show(null)}
              >
                <X />
              </button>
            </div>
            <div className="dl-body">
              {panel === "session" ? (
                <>
                  <div>atlas · MacBook Pro</div>
                  <button type="button" onClick={() => show("connection")}>
                    <Wifi />
                    {copy("Connection", "连接")}
                    <ChevronRight />
                  </button>
                  <button type="button" onClick={() => show("files")}>
                    <Folder />
                    {copy("Files", "文件")}
                    <ChevronRight />
                  </button>
                </>
              ) : panel === "files" ? (
                targets.map((target) => (
                  <button
                    type="button"
                    key={target.platform}
                    onClick={() => show({ target, operation: "build" })}
                  >
                    <FileBox />
                    <span>
                      {target.build.name}
                      <small>{target.build.path}</small>
                    </span>
                    <ChevronRight />
                  </button>
                ))
              ) : panel === "connection" ? (
                <>
                  <div>
                    <Wifi />
                    MacBook Pro · {copy("Local", "本机")}
                  </div>
                  {targets.map((target) => (
                    <div key={target.platform}>
                      <PlatformIcon platform={target.platform} />
                      {target.name}
                      <small>{copy("P2P direct", "P2P 直连")} · QUIC</small>
                    </div>
                  ))}
                </>
              ) : (
                <>
                  <small>
                    {preview?.path}{" "}
                    {panel.operation === "build" &&
                      " · " + panel.target.build.size + " MB"}
                  </small>
                  <pre>
                    {preview?.content}
                    {panel.operation === "command" &&
                      "\n" + exitStatus(panel.target)}
                  </pre>
                </>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
