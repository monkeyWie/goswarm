import { useState } from "react";
import {
  ArrowLeft,
  Bot,
  ChartNoAxesColumn,
  ChevronRight,
  CircleCheck,
  Globe,
  Info,
  Keyboard,
  LoaderCircle,
  LockKeyhole,
  Monitor,
  Network,
  Search,
  Settings,
  SlidersHorizontal,
  Terminal,
  X,
} from "lucide-react";
import { SwarmIcon } from "../swarm-icon";
import type { DemoProps } from "./shared";
import "./hosting.css";

export const delays = [1700, 1200, 1650, 1050, 1250];

const initial = { address: "https://goswarm.ai", name: "MacBook Pro" };
const example = "https://go.example";

function serviceAddress(value: string) {
  const text = value.trim();
  if (!/^https?:\/\/[^/\s]/i.test(text) || !URL.canParse(text)) return "";
  const url = new URL(text);
  if (url.username || url.password || url.search || url.hash) return "";
  return text.replace(/\/+$/, "");
}

export default function Demo({ step, go, en }: DemoProps) {
  const [previous, setSaved] = useState<typeof initial>();
  const saved = previous ?? initial;
  const [draft, setDraft] = useState<typeof initial>();
  const [error, setError] = useState(false);
  const [menu, setMenu] = useState(false);
  const [closed, setClosed] = useState(false);
  const [query, setQuery] = useState("");
  const [permissions, setPermissions] = useState([false, false, true, false]);
  const editing = step >= 1 && step <= 3;
  const pending = step === 4;
  const ready = step === 5;
  const current =
    step >= 4 && draft && serviceAddress(draft.address)
      ? {
          address: serviceAddress(draft.address),
          name: draft.name.trim() || saved.name,
        }
      : step >= 4 && !previous
        ? { ...initial, address: example }
        : saved;
  const fields = draft ?? (step >= 2 ? { ...saved, address: example } : saved);
  const settings = en ? "Settings" : "设置";
  const search = en ? "Search settings" : "搜索设置";
  const connection = en ? "Connection" : "连接";
  const configure = en ? "Configure service" : "配置服务";
  const service = en ? "Service URL" : "服务地址";
  const device = en ? "Device name" : "设备名称";
  const title = en ? "Local service settings" : "本机服务设置";
  const close = en ? "Close" : "关闭";
  const categories = [
    [SlidersHorizontal, en ? "General" : "通用"],
    [Bot, en ? "Agent Management" : "Agent 管理"],
    [SwarmIcon, en ? "Agent Swarm" : "Agent 协同"],
    [Network, connection],
    [Keyboard, en ? "Keyboard shortcuts" : "快捷键"],
    [Info, en ? "About" : "关于"],
  ] as const;
  const access = [
    [
      Monitor,
      en ? "Device Link" : "设备互联",
      en
        ? "Allow paired devices to run commands and transfer files on this computer."
        : "允许已配对设备在这台电脑上执行命令、收发文件。",
    ],
    [
      Terminal,
      en ? "Allow remote terminals" : "允许远程终端",
      en
        ? "Allow paired devices to open and use interactive terminals on this computer."
        : "允许已配对设备打开并操作这台电脑上的交互式终端。",
    ],
    [
      Globe,
      en ? "Automatically forward web services" : "自动转发网页端口",
      en
        ? "Allow paired devices to open web services on this device’s loopback interface"
        : "允许已配对设备打开本机的 localhost 网页服务",
    ],
    [
      ChartNoAxesColumn,
      en ? "Share token usage" : "共享 Token 用量",
      en
        ? "Allow manually paired devices to see usage across this computer’s Agents."
        : "允许手动配对的设备查看这台电脑上各个 Agent 的用量。",
    ],
  ] as const;
  const results = categories.filter(([icon, label]) => {
    const keywords =
      icon === Network
        ? [label, configure, service, device, ...access.map(([, name]) => name)]
        : [label];
    return keywords
      .join(" ")
      .toLowerCase()
      .includes(query.trim().toLowerCase());
  });

  function open() {
    if (ready || pending) setSaved(current);
    setDraft(current);
    setError(false);
    go(1);
  }
  function cancel() {
    setDraft(undefined);
    setError(false);
    go(previous ? 5 : 0);
  }
  function save() {
    const address = serviceAddress(fields.address);
    if (!address) {
      setError(true);
      go(1);
      return;
    }
    setSaved({ address, name: fields.name.trim() || saved.name });
    setDraft(undefined);
    go(4, "once");
  }

  if (closed)
    return (
      <div className="demo-hosting">
        <button
          type="button"
          className="hs-reopen"
          onClick={() => setClosed(false)}
        >
          <Settings />
          {settings}
        </button>
      </div>
    );

  return (
    <div className="demo-hosting" data-menu={menu}>
      <div className="hs-window" inert={editing}>
        <div className="hs-nav">
          <div className="hs-head">{settings}</div>
          <label className="hs-search">
            <Search />
            <input
              aria-label={search}
              placeholder={search}
              value={query}
              autoComplete="off"
              onChange={(e) => setQuery(e.target.value)}
            />
          </label>
          <div className="hs-list">
            {results.map(([Icon, label]) => (
              <button
                type="button"
                key={label}
                disabled={Icon !== Network}
                aria-current={Icon === Network ? "page" : undefined}
                onClick={() => {
                  setMenu(false);
                  go(step);
                }}
              >
                <Icon />
                {label}
              </button>
            ))}
            {!results.length && (
              <p role="status">{en ? "No results" : "无搜索结果"}</p>
            )}
          </div>
        </div>
        <div className="hs-page">
          <div className="hs-head">
            <button
              type="button"
              className="hs-back"
              aria-label={en ? "Back" : "返回"}
              onClick={() => {
                setMenu(true);
                go(step);
              }}
            >
              <ArrowLeft />
            </button>
            {connection}
            <button
              type="button"
              className="hs-close"
              aria-label={close}
              onClick={() => {
                setClosed(true);
                go(step);
              }}
            >
              <X />
            </button>
          </div>
          <div className="hs-body">
            <div className="hs-group">
              <span>{current.name}</span>
              {(pending || ready) && (
                <span role="status" data-ready={ready}>
                  {pending ? <LoaderCircle /> : <CircleCheck />}
                  {pending
                    ? en
                      ? "Connecting…"
                      : "连接中…"
                    : en
                      ? "Connection ready"
                      : "连接就绪"}
                </span>
              )}
            </div>
            <button
              type="button"
              className="hs-line"
              data-cue={step === 0 && !menu}
              onClick={open}
            >
              <Network />
              <span>
                {configure}
                {current.address !== initial.address && (
                  <em>{en ? "Self-hosted" : "自托管"}</em>
                )}
                <small>{current.address}</small>
              </span>
              <ChevronRight />
            </button>
            <button type="button" className="hs-line" disabled>
              <LockKeyhole />
              <span>{en ? "Access password" : "访问密码"}</span>
              <ChevronRight />
            </button>
            <div className="hs-rule" />
            <div className="hs-group">{en ? "Remote access" : "远程访问"}</div>
            {access.map(([Icon, label, hint], i) => (
              <button
                type="button"
                key={label}
                className="hs-line"
                role="switch"
                aria-checked={permissions[i]}
                aria-label={label}
                onClick={() => {
                  go(step);
                  setPermissions((values) =>
                    values.map((v, index) => (index === i ? !v : v)),
                  );
                }}
              >
                <Icon />
                <span>
                  {label}
                  <small>{hint}</small>
                </span>
                <i />
              </button>
            ))}
          </div>
        </div>
      </div>
      {editing && (
        <div
          className="hs-shade"
          onClick={(event) => {
            if (event.target === event.currentTarget) cancel();
          }}
        >
          <div
            className="hs-modal"
            role="dialog"
            aria-label={title}
            onKeyDown={(event) => {
              if (event.nativeEvent.isComposing) return;
              if (event.key === "Escape") {
                event.preventDefault();
                event.stopPropagation();
                cancel();
              }
              if (
                event.key === "Enter" &&
                event.target instanceof HTMLInputElement
              ) {
                event.preventDefault();
                save();
              }
            }}
          >
            <div className="hs-head">
              {title}
              <button
                type="button"
                className="hs-close"
                aria-label={close}
                onClick={cancel}
              >
                <X />
              </button>
            </div>
            <div className="hs-fields">
              <div className="hs-address" data-typing={step === 2 && !draft}>
                <input
                  type="url"
                  inputMode="url"
                  autoComplete="off"
                  spellCheck={false}
                  autoCapitalize="none"
                  aria-label={service}
                  placeholder={service}
                  aria-invalid={error}
                  data-cue={step === 1 && !draft}
                  value={fields.address}
                  onFocus={(event) => {
                    event.target.select();
                    setDraft(fields);
                    go(1);
                  }}
                  onChange={(event) => {
                    setDraft({ ...fields, address: event.target.value });
                    setError(false);
                    go(1);
                  }}
                />
                {step === 2 && !draft && (
                  <span aria-hidden="true">
                    {Array.from(example, (letter, i) => (
                      <b
                        key={i}
                        style={{
                          animationDelay: `calc(var(--step-time) * ${(i + 1) / (example.length + 2)})`,
                        }}
                      >
                        {letter}
                      </b>
                    ))}
                  </span>
                )}
              </div>
              <input
                aria-label={device}
                placeholder={device}
                autoComplete="off"
                value={fields.name}
                onFocus={() => {
                  setDraft(fields);
                  go(1);
                }}
                onChange={(event) => {
                  setDraft({ ...fields, name: event.target.value });
                  go(1);
                }}
              />
              <p>
                {en
                  ? "Use a local network connection first. Otherwise, choose the faster direct or encrypted relay path."
                  : "优先局域网直连，否则选择延迟更低的直连或加密中继。"}
              </p>
              {error && (
                <p role="alert">
                  {en
                    ? "Enter an HTTP or HTTPS service URL"
                    : "请输入 HTTP 或 HTTPS 服务地址"}
                </p>
              )}
            </div>
            <div className="hs-footer">
              <button type="button" onClick={cancel}>
                {en ? "Cancel" : "取消"}
              </button>
              <button type="button" data-cue={step === 3} onClick={save}>
                {en ? "Save" : "保存"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
