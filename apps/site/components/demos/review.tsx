import { useState, useRef, useEffect } from "react";
import {
  ArrowLeft,
  ArrowUp,
  ChevronDown,
  ChevronRight,
  FilePenLine,
  LoaderCircle,
  MessageSquarePlus,
  Plus,
  TextCursorInput,
  X,
} from "lucide-react";
import type { DemoProps } from "./shared";
import "./review.css";

export const delays = [2400, 2300, 1500, 950, 2600, 950, 2650];

const file = "attachments.go";
const header = "@@ -41,5 +41,8 @@";
const start = [
  "func downloadButton(row Row) Button {",
  "  btn := iconButton(Download)",
];
const end = ["  return btn", "}"];
const edits = [
  "  btn.Visible = true",
  "  show := row.Hovered || row.Focused",
  "  btn.Visible = show || row.Touch",
  "  btn.Highlight = btn.Hovered",
  '  btn.Tooltip = "Download"',
];
function lineNumber(index: number) {
  return 43 + Math.max(0, index - 1);
}

const counts = (
  <>
    <span className="added">+4</span>
    <span className="deleted">−1</span>
  </>
);

function discussion(en: boolean) {
  return en
    ? [
        [
          "Why remove this line?",
          "It kept every download button on screen. Now only the active row shows it, except on touch screens.",
        ],
        [
          "Does the keyboard work too?",
          "Yes. Tabbing to the row sets Focused, so the download button appears without a mouse.",
        ],
        [
          "What about touch screens?",
          "On touch screens row.Touch keeps the button visible. You can tap it directly without hovering first.",
        ],
        [
          "When does it highlight?",
          "Hovering over the row reveals the button. Only hovering over the button itself highlights it.",
        ],
        [
          "What does the tooltip say?",
          "It says “Download” when the pointer rests on the button.",
        ],
      ]
    : [
        [
          "为什么删掉这一行？",
          "原来每个附件都常驻下载按钮。现在只有悬停或聚焦的行显示按钮，触屏上仍然常驻。",
        ],
        [
          "用键盘也能操作吗？",
          "可以。用 Tab 键把焦点移到附件行时，Focused 为真，下载按钮就会出现。",
        ],
        [
          "触屏上没有悬停怎么办？",
          "触屏上 row.Touch 为真，下载按钮会一直显示。无需悬停，直接点按就能下载。",
        ],
        [
          "什么时候会高亮？",
          "悬停在附件行上会显示下载按钮。只有指针移到按钮上时，按钮才会高亮。",
        ],
        [
          "悬停时会提示什么？",
          "指针停在按钮上时会显示 “Download”，提示这个图标用于下载附件。",
        ],
      ];
}

function Code({ text }: { text: string }) {
  return (
    <code>
      {text.split(/("[^"]*"|\b\w+\b|:=|\|\||=)/g).map((token, i, parts) => {
        const kind = /^(func|return|:=|\|\||=)$/.test(token)
          ? "keyword"
          : token.startsWith('"')
            ? "literal"
            : parts[i + 1]?.startsWith("(")
              ? "call"
              : /^(true|[A-Z]\w*)$/.test(token)
                ? "symbol"
                : "";
        return kind ? (
          <span key={i} className={kind}>
            {token}
          </span>
        ) : (
          token
        );
      })}
    </code>
  );
}

function Reveal({ text }: { text: string }) {
  return (
    <span className="reveal" role="group" aria-label={text}>
      {Array.from(text, (char, i) => (
        <span
          aria-hidden
          key={i}
          style={{
            animationDelay: `calc(var(--step-time) * ${(0.78 * i) / text.length})`,
          }}
        >
          {char}
        </span>
      ))}
    </span>
  );
}

type PatchProps = Pick<DemoProps, "step" | "go" | "en"> & {
  title: string;
  selected: number;
  choose: (index: number) => void;
  close: () => void;
  ask: () => void;
};

function Patch({
  step,
  go,
  en,
  title,
  selected,
  choose,
  close,
  ask,
}: PatchProps) {
  const [expanded, expand] = useState(true);
  const [source, setSource] = useState<"before" | "after" | null>(null);
  const dismiss = en ? "Close" : "关闭";
  const select = en ? "Select code" : "选择代码";
  const back = en ? "Back to diff" : "返回差异";
  return (
    <div
      className="scrim"
      onClick={(e) => {
        if (e.target === e.currentTarget) close();
      }}
    >
      <section role="dialog" aria-label={title} className="review-panel">
        <div className="review-title">
          {title}
          <button title={dismiss} aria-label={dismiss} onClick={close}>
            <X />
          </button>
        </div>
        {source ? (
          <>
            <div className="file-row">
              <button
                title={back}
                aria-label={back}
                onClick={() => setSource(null)}
              >
                <ArrowLeft />
              </button>
              <span>{file}</span>
              <button
                aria-pressed={source === "before"}
                onClick={() => setSource("before")}
              >
                {en ? "Before" : "修改前"}
              </button>
              <button
                aria-pressed={source === "after"}
                onClick={() => {
                  go(step);
                  setSource("after");
                }}
              >
                {en ? "After" : "修改后"}
              </button>
            </div>
            <div className="excerpt">
              <small>{header}</small>
              <pre>
                {[
                  ...start,
                  ...(source === "after" ? edits.slice(1) : edits.slice(0, 1)),
                  ...end,
                ].join("\n")}
              </pre>
            </div>
          </>
        ) : (
          <>
            <div className="file-row">
              <button
                className="file-path"
                aria-expanded={expanded}
                onClick={() => {
                  expand(!expanded);
                  go(1);
                }}
              >
                {expanded ? <ChevronDown /> : <ChevronRight />}
                <span>{file}</span>
                {counts}
              </button>
              <button
                title={select}
                aria-label={select}
                onClick={() => {
                  go(step);
                  setSource("after");
                }}
              >
                <TextCursorInput />
              </button>
            </div>
            {expanded && (
              <div className="hunk">
                <div className="hunk-title">{header}</div>
                {[...start, ...edits, ...end].map((text, index) => {
                  const i = index - start.length;
                  const changed = i >= 0 && i < edits.length;
                  const old =
                    i <= 0
                      ? 41 + index
                      : changed
                        ? null
                        : 41 + index - (edits.length - 1);
                  const next =
                    i === 0 ? null : index < 2 ? 41 + index : 40 + index;
                  const cells = (
                    <>
                      <span>{old}</span>
                      <span>{next}</span>
                      <span>{changed ? (i === 0 ? "−" : "+") : ""}</span>
                      <Code text={text} />
                    </>
                  );
                  if (!changed)
                    return (
                      <div key={index} className="code-line">
                        {cells}
                      </div>
                    );
                  const active = step === 2 && selected === i;
                  return (
                    <button
                      key={index}
                      className={"code-line " + (i === 0 ? "deleted" : "added")}
                      aria-pressed={active}
                      data-cue={step === 1 && selected === i}
                      onClick={() => {
                        if (window.getSelection()?.type === "Range") return;
                        choose(i);
                        go(active ? 1 : 2);
                      }}
                    >
                      {cells}
                    </button>
                  );
                })}
              </div>
            )}
            {expanded && step === 2 && (
              <div className="ask-row">
                <span>
                  {file}:{lineNumber(selected)}
                </span>
                <button data-cue={step === 2} onClick={ask}>
                  <MessageSquarePlus />
                  {en ? "Ask about line" : "追问此行"}
                </button>
              </div>
            )}
          </>
        )}
      </section>
    </div>
  );
}

export default function Demo({ step, go, en, hero }: DemoProps) {
  const [selected, choose] = useState(2);
  const [expanded, expand] = useState(true);
  const [draft, edit] = useState<string | null>(null);
  const [origin, setOrigin] = useState({ step: 0, line: 2 });
  const [model, setModel] = useState("");
  const [menu, showMenu] = useState(false);
  const timeline = useRef<HTMLDivElement>(null);
  const replies = discussion(en);
  const [question, answer] = replies[selected];
  const reviewing = step === 1 || step === 2;
  const attached = step === 3 || step === 4;
  const sent = step >= 5;
  const busy = step === 5 || step === 6;
  const typing = step === 4 && draft === null;
  const value = draft ?? (step >= 4 ? question : "");
  const title = en ? "1 changed file" : "已更改 1 个文件";
  const placeholder = en ? "Send a message…" : "发送消息…";
  const send = en ? "Send" : "发送";
  const remove = en ? "Remove reference" : "移除引用";
  const context = (
    <span className="reference">
      <FilePenLine />
      {file}:{lineNumber(selected)}
      <code>{edits[selected].trim()}</code>
    </span>
  );
  function open() {
    setOrigin({ step, line: selected });
    go(1);
  }
  function close() {
    choose(origin.line);
    go(origin.step, origin.step === 5 || origin.step === 6);
  }
  function submit() {
    if (!sent && value.trim()) {
      edit(value.trim());
      go(5, true);
    }
  }
  useEffect(() => {
    const el = timeline.current;
    if (el)
      el.scrollTo({
        top: el.scrollHeight,
        behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
          ? "instant"
          : "smooth",
      });
  }, [attached, sent, busy, expanded, step]);

  return (
    <div
      className="demo-review"
      data-hero={hero}
      onKeyDown={(e) => {
        if (reviewing && e.key === "Escape") {
          e.preventDefault();
          e.stopPropagation();
          close();
        }
      }}
    >
      <div className="conversation" inert={reviewing}>
        <div className="history" ref={timeline}>
          <div className="turn">
            <div className="request">
              {en ? "Improve attachment downloads" : "调整附件下载交互"}
            </div>
            <button
              className="duration"
              aria-expanded={expanded}
              onClick={() => {
                expand(!expanded);
                go(step);
              }}
            >
              {en ? "Worked for 2m 16s" : "已处理 2 分 16 秒"}
              {expanded ? <ChevronDown /> : <ChevronRight />}
            </button>
            {expanded && (
              <div className="work">
                <p>
                  {en
                    ? "I’m adjusting the download controls."
                    : "正在调整附件下载交互。"}
                </p>
                <button onClick={open}>
                  <FilePenLine />
                  {en ? "Edited 1 file" : "编辑文件 1"}
                </button>
                <p>
                  {en
                    ? "Checks passed. Finishing the update."
                    : "检查已通过，正在完成更新。"}
                </p>
              </div>
            )}
            <p>
              {en
                ? "Done. The download button now appears on hover, with a highlight and tooltip."
                : "已完成。附件下载支持悬停显示、高亮和提示。"}
            </p>
            {sent && (
              <>
                <div className="request followup">
                  {context}
                  {value}
                </div>
                <div role="status" className="response">
                  {step === 5 ? (
                    <span className="thinking">
                      <LoaderCircle />
                      {en ? "Thinking…" : "思考中…"}
                    </span>
                  ) : step === 6 ? (
                    <Reveal text={answer} />
                  ) : (
                    answer
                  )}
                </div>
              </>
            )}
          </div>
        </div>
        {!sent && (
          <button className="changes" data-cue={step === 0} onClick={open}>
            {title}
            {counts}
          </button>
        )}
        <div className="composer">
          {attached && (
            <div className="attachment">
              <button onClick={open}>{context}</button>
              <button
                title={remove}
                aria-label={remove}
                onClick={() => {
                  edit(null);
                  go(0);
                }}
              >
                <X />
              </button>
            </div>
          )}
          <button
            className="add"
            title={title}
            aria-label={title}
            disabled={busy}
            onClick={open}
          >
            <Plus />
          </button>
          <div className="entry">
            <input
              aria-label={placeholder}
              data-cue={step === 3}
              placeholder={placeholder}
              value={sent || reviewing ? "" : value}
              maxLength={240}
              readOnly={busy}
              onFocus={() => {
                if (!busy) {
                  if (attached) edit(value);
                  go(attached ? 4 : step);
                }
              }}
              onChange={(e) => {
                edit(e.target.value);
                go(4);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  submit();
                }
              }}
            />
            {typing && <Reveal text={question} />}
          </div>
          <div
            className="model"
            onBlur={(event) => {
              if (!event.currentTarget.contains(event.relatedTarget))
                showMenu(false);
            }}
            onKeyDown={(event) => {
              if (event.key === "Escape") {
                event.preventDefault();
                showMenu(false);
              }
            }}
          >
            <button
              aria-expanded={menu}
              disabled={busy}
              onClick={() => {
                go(step);
                showMenu(!menu);
              }}
            >
              <svg viewBox="0 0 16 16" fill="currentColor" aria-hidden>
                <path d="M0 0h12v8H8V4H4v4h4v4H4v4H0zM12 8h4v8h-4z" />
              </svg>
              {model || (en ? "Select model" : "选择模型")}
              <ChevronDown />
            </button>
            {menu && (
              <div className="models">
                {["GPT-5.4", "GPT-5.3 Codex"].map((name) => (
                  <button
                    key={name}
                    aria-pressed={name === model}
                    onClick={() => {
                      setModel(name);
                      showMenu(false);
                    }}
                  >
                    {name}
                  </button>
                ))}
              </div>
            )}
          </div>
          <button
            className="send"
            title={send}
            aria-label={send}
            disabled={sent || !value.trim()}
            data-cue={step === 4 && !!value.trim()}
            onClick={submit}
          >
            <ArrowUp />
          </button>
        </div>
      </div>
      {reviewing && (
        <Patch
          {...{ step, go, en, title, selected, choose, close }}
          ask={() => {
            if (
              origin.step >= 5 ||
              draft === "" ||
              draft === replies[origin.line][0]
            )
              edit(null);
            go(3, "once");
          }}
        />
      )}
    </div>
  );
}
