import { useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  ChartNoAxesColumn,
  Check,
  ChevronLeft,
  ChevronDown,
  CircleAlert,
  CirclePause,
  Clock,
  FolderClosed,
  Funnel,
  Info,
  LoaderCircle,
  Monitor,
  MonitorSmartphone,
  Pin,
  ChevronRight,
  Search,
  Settings,
  SquarePen,
  X,
} from "lucide-react";
import codex from "../../../../internal/brandicons/agents/codex-app.svg?inline";
import claude from "../../../../internal/brandicons/agents/claude-code.svg?inline";
import gravity from "../../../../internal/brandicons/agents/antigravity.svg?inline";
import zcode from "../../../../internal/brandicons/agents/zcode.svg?inline";
import type { DemoProps } from "./shared";
import { PlatformIcon } from "../platform-icon";
import {
  tokenReport,
  ranges,
  devices,
  todayCount,
  compact,
  percent,
  reportDay,
  peakDay,
} from "./token-report";
import "./usage.css";

export const delays = [1000, 1800, 1900, 2200, 2150, 2250, 2100, 2100];

const brands = {
  Codex: codex,
  "Claude Code": claude,
  Antigravity: gravity,
  ZCode: zcode,
};
type Brand = keyof typeof brands;
type Plan = {
  name: Brand;
  account: string;
  tier?: string;
  groups: {
    model?: string;
    limits: [remaining: number | null, minutes?: number][];
  }[];
};
const plans: Plan[] = [
  {
    name: "Codex",
    account: "l•••@gmail.com",
    tier: "Pro",
    groups: [
      {
        limits: [
          [82, 120],
          [53, 4500],
        ],
      },
    ],
  },
  {
    name: "Claude Code",
    account: "a•••@example.com",
    tier: "Max 20x",
    groups: [
      {
        limits: [
          [16, 120],
          [76, 4500],
        ],
      },
    ],
  },
  {
    name: "Antigravity",
    account: "m•••@gmail.com",
    groups: [
      {
        model: "Gemini",
        limits: [
          [95.9, 60],
          [78.7, 2880],
        ],
      },
      { model: "Claude / GPT", limits: [[15, 120], [71]] },
    ],
  },
  {
    name: "ZCode",
    account: "z•••@example.com",
    tier: "Pro",
    groups: [{ limits: [[100], [85, 5760], [99, 17280]] }],
  },
];
const accounts: Plan[] = [
  {
    name: "Codex",
    account: "p•••@example.org",
    groups: [{ limits: [[90], [95]] }],
  },
  {
    name: "Codex",
    account: "w•••@example.net",
    groups: [{ limits: [[null], [null]] }],
  },
];

function stamp(seconds: number) {
  return new Date(reportDay + (18 * 3600 + 50 * 60 + 26 + seconds) * 1000)
    .toISOString()
    .slice(0, 19)
    .replaceAll("-", "/")
    .replace("T", " ");
}

function countdown(minutes: number, en: boolean) {
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor(minutes / 60) % 24;
  const mins = minutes % 60;
  return [
    days && days + (en ? "d" : "天"),
    hours && hours + (en ? "h" : "小时"),
    !days && mins && mins + (en ? "m" : "分"),
  ]
    .filter(Boolean)
    .join(" ");
}

function BrandIcon({ name }: { name: Brand }) {
  return name === "Codex" || name === "ZCode" ? (
    <span
      className="usage-mark"
      style={{ maskImage: `url("${brands[name]}")` }}
    />
  ) : (
    <img src={brands[name]} alt="" />
  );
}

function Reading({ value }: { value: number | null }) {
  return (
    <span className="usage-reading" data-low={value !== null && value <= 20}>
      {value !== null && Math.round(value) + "%"}
      <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" strokeWidth="2">
        {value === null ? (
          <circle
            cx="8"
            cy="8"
            r="6.7"
            stroke="var(--muted)"
            strokeDasharray="2 3"
            strokeLinecap="round"
            strokeWidth="1.4"
          />
        ) : (
          <>
            <circle cx="8" cy="8" r="7" stroke="var(--border)" />
            <circle
              cx="8"
              cy="8"
              r="7"
              stroke="var(--ring)"
              pathLength="100"
              strokeDasharray="100"
              strokeDashoffset={100 - value}
              transform="rotate(-90 8 8)"
            />
          </>
        )}
      </svg>
    </span>
  );
}

function Sidebar({
  en,
  multiple,
  setMultiple,
  open,
  toggle,
}: {
  en: boolean;
  multiple: boolean;
  setMultiple: (value: boolean) => void;
  open: boolean;
  toggle: () => void;
}) {
  const [query, search] = useState("");
  const [menu, show] = useState("");
  const [working, expand] = useState(true);
  const [selected, select] = useState("");
  const local = en ? "This Mac" : "本机";
  const sessions = [
    {
      project: "design",
      title: en ? "Finish sidebar interactions" : "完成侧边栏交互设计",
      host: local,
    },
    {
      project: "goswarm",
      title: en
        ? "Review sync and offline recovery"
        : "审查多设备同步与断线恢复",
      host: "Windows 11",
    },
    {
      project: "goswarm",
      title: en ? "Refactor the session list" : "重构会话列表",
      host: local,
    },
  ];
  const placeholder = en ? "Search sessions and messages" : "搜索会话和消息";
  const usage = en ? "Usage" : "用量";
  const filters = en ? "Filter" : "筛选";
  const devices = en ? "Remote access" : "远程访问";
  const settings = en ? "Settings" : "设置";
  const draft = en ? "New session" : "新建会话";
  const matches = sessions.filter(
    (s, i) =>
      (!multiple || i !== 1) &&
      Object.values(s).join(" ").toLowerCase().includes(query.toLowerCase()),
  );
  return (
    <div
      className="usage-sidebar"
      inert={open}
      onKeyDown={(e) => {
        if (e.key === "Escape") {
          show("");
          search("");
        }
      }}
    >
      <div className="usage-tools">
        <label>
          <Search />
          <input
            type="search"
            placeholder={placeholder}
            aria-label={placeholder}
            value={query}
            onChange={(e) => search(e.target.value)}
            onFocus={() => show("")}
          />
        </label>
        <button
          type="button"
          aria-label={draft}
          onClick={() => show(menu === draft ? "" : draft)}
        >
          <SquarePen />
        </button>
        <button
          type="button"
          aria-label={filters}
          aria-expanded={menu === filters}
          onClick={() => show(menu === filters ? "" : filters)}
        >
          <Funnel />
        </button>
      </div>
      <div className="usage-sessions">
        {!matches.length && <span>{en ? "No results" : "无搜索结果"}</span>}
        {matches.map((s) => {
          const i = sessions.indexOf(s);
          return (
            <div
              key={s.title}
              className={i === 2 ? "usage-working" : undefined}
            >
              {i === 2 && (
                <button
                  type="button"
                  aria-expanded={working}
                  onClick={() => expand(!working)}
                >
                  {en ? "Working" : "工作中"}
                  <span>1</span>
                  <ChevronDown />
                </button>
              )}
              {(i !== 2 || working) && (
                <button
                  type="button"
                  className="usage-session"
                  aria-pressed={selected === s.title}
                  onClick={() => {
                    select(s.title);
                    show(s.title);
                  }}
                >
                  <span>
                    <FolderClosed />
                    {s.project}
                    {i === 1 ? (
                      <CirclePause />
                    ) : i === 2 ? (
                      <LoaderCircle />
                    ) : null}
                  </span>
                  <strong>
                    {!i && <Pin />}
                    {s.title}
                  </strong>
                  <span>
                    <Monitor />
                    {s.host}
                    {i === 1 ? (
                      <BrandIcon name="Claude Code" />
                    ) : i === 2 ? (
                      <BrandIcon name="Codex" />
                    ) : null}
                  </span>
                </button>
              )}
            </div>
          );
        })}
      </div>
      <div className="usage-footer">
        <button
          type="button"
          aria-label={settings}
          onClick={() => show(menu === settings ? "" : settings)}
        >
          <Settings />
        </button>
        <button
          type="button"
          aria-label={usage}
          aria-expanded={open}
          onClick={() => {
            show("");
            toggle();
          }}
        >
          <ChartNoAxesColumn />
        </button>
        <button
          type="button"
          aria-label={devices}
          onClick={() => show(menu === devices ? "" : devices)}
        >
          <MonitorSmartphone />
        </button>
      </div>
      {menu && !open && (
        <div
          className="usage-menu"
          data-top={menu === filters || menu === draft}
        >
          <div>
            {menu}
            <button
              type="button"
              aria-label={en ? "Close" : "关闭"}
              onClick={() => show("")}
            >
              <X />
            </button>
          </div>
          {menu === filters ? (
            [en ? "All agents" : "全部 Agent", "Codex"].map((name, i) => (
              <button
                key={name}
                type="button"
                onClick={() => {
                  setMultiple(!!i);
                  show("");
                }}
              >
                {name}
                {multiple === !!i && <Check />}
              </button>
            ))
          ) : menu === devices ? (
            [local, "Windows 11"].map((host) => (
              <div key={host}>
                <Monitor />
                {host}
              </div>
            ))
          ) : menu === settings ? (
            <button
              type="button"
              onClick={() => {
                show("");
                toggle();
              }}
            >
              <ChartNoAxesColumn />
              {usage}
            </button>
          ) : (
            <input
              aria-label={en ? "Message" : "消息"}
              placeholder={en ? "Message Codex" : "给 Codex 发送消息"}
            />
          )}
        </div>
      )}
    </div>
  );
}

function TokenUsage({
  en,
  step,
  close,
}: {
  en: boolean;
  step: number;
  close: () => void;
}) {
  const [period, setPeriod] = useState<number>();
  const [device, setDevice] = useState("");
  const [selected, setSelected] = useState<number | null | undefined>();
  const [tab, setTab] = useState<number>();
  const [expanded, expand] = useState("");
  const [hover, preview] = useState<number>();
  const day = selected === undefined ? (step >= 6 ? peakDay : null) : selected;
  const group = tab ?? (step >= 8 ? 3 : step === 7 ? 2 : 0);
  const range = period ?? (step === 4 ? 1 : 7);
  const report = useMemo(
    () => tokenReport(device, range, day, group, en),
    [device, range, day, group, en],
  );
  const { daily, rows, total, input, output, read, write } = report;
  const last = daily.length - 1;
  const high = Math.max(...daily.map((d) => d.total));
  const current = day ?? (range === 1 ? last : null);
  const highlighted = hover ?? day;
  const title = en ? "Token usage" : "Token 用量";
  const periods = en
    ? ["Today", "Last 7 days", "Last 30 days"]
    : ["今日", "近 7 天", "近 30 天"];
  const groups = en
    ? ["Agent", "Model", "Device", "Session"]
    : ["Agent", "模型", "设备", "会话"];
  const hit = en ? "Cache hit rate" : "缓存命中率";
  const scope = day === null ? periods[ranges.indexOf(range)] : daily[day].date;
  const number = (n: number) => n.toLocaleString(en ? "en-US" : "zh-CN");
  function pick(i: number | null) {
    setSelected(i);
    expand("");
  }
  const dayText = (i: number) =>
    daily[i].date + " · " + compact(daily[i].total) + " tokens";
  return (
    <div className="usage-panel usage-stats" role="dialog" aria-label={title}>
      <div className="usage-header">
        {title}
        <select
          aria-label={groups[2]}
          value={device}
          onChange={(e) => {
            setDevice(e.target.value);
            expand("");
          }}
        >
          <option value="">{en ? "All devices" : "全部设备"}</option>
          {devices.map((d) => (
            <option key={d}>{d}</option>
          ))}
        </select>
        <button
          type="button"
          aria-label={en ? "Close" : "关闭"}
          onClick={close}
        >
          <X />
        </button>
      </div>
      <div className="usage-stat-body">
        <div className="usage-segment">
          {periods.map((name, i) => (
            <button
              type="button"
              key={name}
              aria-pressed={range === ranges[i] && day === null}
              data-cue={step === 4 && i === 1}
              onClick={() => {
                setPeriod(ranges[i]);
                pick(null);
              }}
            >
              {name}
              <strong>{compact(report.totals[i])}</strong>
            </button>
          ))}
        </div>
        <div className="usage-caption">
          {en ? "Daily usage" : "每日用量"}
          <span>
            {highlighted === null
              ? en
                ? "Last 52 weeks"
                : "近 52 周"
              : dayText(highlighted)}
          </span>
        </div>
        <div className="usage-days" onMouseLeave={() => preview(undefined)}>
          {[0, 182].map((start) => (
            <div key={start}>
              {daily.slice(start, start + 182).map(({ total: n }, j) => {
                const i = start + j;
                const level =
                  n === 0
                    ? 0
                    : n / high > 0.62
                      ? 4
                      : n / high > 0.36
                        ? 3
                        : n / high > 0.16
                          ? 2
                          : 1;
                return (
                  <button
                    key={i}
                    type="button"
                    data-level={level}
                    aria-label={dayText(i)}
                    aria-pressed={day === i}
                    data-cue={step === 5 && i === peakDay}
                    tabIndex={i === (day ?? last) ? 0 : -1}
                    onMouseEnter={() => preview(i)}
                    onFocus={() => preview(i)}
                    onBlur={() => preview(undefined)}
                    onKeyDown={(e) => {
                      const shift: Record<string, number> = {
                        ArrowLeft: -7,
                        ArrowRight: 7,
                        ArrowUp: -1,
                        ArrowDown: 1,
                      };
                      if (!shift[e.key]) return;
                      e.preventDefault();
                      e.currentTarget
                        .closest(".usage-days")
                        ?.querySelectorAll("button")
                        [i + shift[e.key]]?.focus();
                    }}
                    onClick={() => pick(day === i ? null : i)}
                  />
                );
              })}
            </div>
          ))}
        </div>
        <div className="usage-dates">
          <span>{daily[0].date}</span>
          <span>{daily[last].date}</span>
        </div>
        <div className="usage-heading">
          {scope}
          {en ? " · Details" : "明细"}
          {[-1, 1].map((delta) => (
            <button
              key={delta}
              type="button"
              aria-label={
                delta < 0
                  ? en
                    ? "Previous day"
                    : "前一天"
                  : en
                    ? "Next day"
                    : "后一天"
              }
              disabled={
                current === null ||
                current + delta < 0 ||
                current + delta > last
              }
              onClick={() => current !== null && pick(current + delta)}
            >
              {delta < 0 ? <ChevronLeft /> : <ChevronRight />}
            </button>
          ))}
        </div>
        <div className="usage-totals">
          <strong>{number(total)} tokens</strong>
          <span>
            {en
              ? report.active +
                " active day" +
                (report.active === 1 ? "" : "s") +
                " · " +
                report.count +
                " session" +
                (report.count === 1 ? "" : "s")
              : "活跃 " + report.active + " 天 · " + report.count + " 个会话"}
          </span>
        </div>
        <div className="usage-breakdown">
          {[input, output, read + write].map((n, i) => (
            <i key={i} style={{ flexGrow: n }} />
          ))}
        </div>
        <div className="usage-legend">
          {(en
            ? ["Input", "Output", "Cache", "Hit rate"]
            : ["普通输入", "输出", "缓存读写", "命中率"]
          ).map((label, i) => (
            <span key={label} title={i === 3 ? hit : undefined}>
              {label}
              <b>
                {
                  [
                    compact(input),
                    compact(output),
                    compact(read + write),
                    percent(read, input + read + write),
                  ][i]
                }
              </b>
            </span>
          ))}
        </div>
        <div className="usage-segment">
          {groups.map((name, i) => (
            <button
              key={name}
              type="button"
              aria-pressed={group === i}
              data-cue={(step === 6 && i === 2) || (step === 7 && i === 3)}
              onClick={() => {
                setTab(i);
                expand("");
              }}
            >
              {name}
            </button>
          ))}
        </div>
        <div className="usage-rows">
          {!rows.length && (
            <div className="usage-empty">
              {en ? "No usage on this day" : "当天暂无用量"}
            </div>
          )}
          {rows.map((row) => (
            <div key={row.name}>
              <button
                type="button"
                aria-expanded={expanded === row.name}
                onClick={() => expand(expanded === row.name ? "" : row.name)}
              >
                {group === 0 && (
                  <BrandIcon
                    name={row.name === "Codex" ? "Codex" : "Claude Code"}
                  />
                )}
                {group === 2 && (
                  <PlatformIcon
                    platform={row.name === "Windows 11" ? "windows" : "macos"}
                  />
                )}
                <span>{row.name}</span>
                {compact(row.total)}
                <small>{percent(row.total, total)}</small>
                {expanded === row.name ? <ChevronDown /> : <ChevronRight />}
              </button>
              {expanded === row.name && (
                <div className="usage-detail">
                  {group === 3 &&
                    (en
                      ? ["Input", "Output", "Cache reads", "Cache writes"]
                      : ["普通输入", "输出", "缓存读取", "缓存写入"]
                    ).map((label, i) => (
                      <div key={label}>
                        {label}
                        <span>
                          {number(
                            [row.input, row.output, row.read, row.write][i],
                          )}
                        </span>
                      </div>
                    ))}
                  <div>
                    {hit}
                    <span>{percent(row.read, row.total - row.output)}</span>
                  </div>
                  {row.children.map((child) => (
                    <div key={child.label}>
                      {child.label}
                      <span>{compact(child.amount)}</span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

export default function Demo({ step, go, en, hero }: DemoProps) {
  const [multiple, setMultiple] = useState(false);
  const [reads, setReads] = useState({ all: 0, codex: 0 });
  const [pinned, pin] = useState<string>();
  const [preview, peek] = useState("");
  const panel = useRef<HTMLDivElement>(null);
  const tip = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(true);
  const stats = open && step >= 4;
  const source = multiple ? "codex" : "all";
  const revision = reads[source] + Number(step >= 5);
  const title = en ? "Remaining quota" : "剩余额度";
  const close = en ? "Close" : "关闭";
  const periods = en
    ? ["5h", "Weekly", "MCP · Monthly"]
    : ["5 小时", "每周", "MCP · 每月"];
  const tourDetail = step === 2 ? "1" : step === 3 ? "1-0-0" : "";
  const active = stats ? "" : preview || (pinned ?? tourDetail);
  const details = new Map<string, string[]>();
  function change(n: number) {
    setOpen(n !== 0);
    pin(undefined);
    peek("");
    if (step >= 5 && n < 5) setReads({ ...reads, [source]: revision });
    go(n);
  }
  function trigger(id: string, lines: string[]) {
    details.set(id, lines);
    return {
      "data-detail": id,
      "aria-expanded": active === id,
      onMouseEnter: () => peek(id),
      onMouseLeave: () => peek(""),
      onFocus: (e: React.FocusEvent<HTMLButtonElement>) => {
        if (e.currentTarget.matches(":focus-visible")) peek(id);
      },
      onBlur: () => peek(""),
      onClick: () => {
        peek("");
        pin((pinned ?? tourDetail) === id ? "" : id);
        go(step);
      },
    };
  }
  useLayoutEffect(() => {
    const box = panel.current;
    const popup = tip.current;
    const anchor = box?.querySelector<HTMLElement>(`[data-detail="${active}"]`);
    if (!box || !popup || !anchor) return;
    function position() {
      if (!box || !popup || !anchor) return;
      const x = anchor.offsetLeft + anchor.offsetWidth / 2;
      const y = anchor.offsetTop - anchor.closest(".usage-plans")!.scrollTop;
      const above = y - popup.offsetHeight - 4;
      popup.style.top =
        (above >= 0 ? above : y + anchor.offsetHeight + 4) + "px";
      popup.style.left =
        Math.max(
          4,
          Math.min(
            x - popup.offsetWidth / 2,
            box.parentElement!.clientWidth -
              box.offsetLeft -
              popup.offsetWidth -
              6,
          ),
        ) + "px";
    }
    position();
    const observer = new ResizeObserver(position);
    observer.observe(box);
    observer.observe(box.parentElement!);
    return () => observer.disconnect();
  }, [active, en, multiple, revision, open]);
  const list = (multiple ? accounts : plans).map(
    ({ name, tier, account, groups }, i) => {
      const failed = groups[0].limits[0][0] === null && !revision;
      const Icon = failed ? CircleAlert : Info;
      const info = [
        ...(failed ? [en ? "Unable to refresh usage" : "无法刷新用量"] : []),
        [account, tier].filter(Boolean).join(" "),
        (en ? "Updated " : "更新于 ") + stamp(failed ? 0 : revision * 10),
      ];
      return (
        <div className="usage-plan" key={account}>
          <div className="usage-name">
            <BrandIcon name={name} />
            {name}
            {tier && <small>{tier}</small>}
            <button
              type="button"
              aria-label={[name, ...info].join(" ")}
              data-warning={failed}
              data-cue={step === 1 && i === 1}
              {...trigger(String(i), info)}
            >
              <Icon />
            </button>
          </div>
          {groups.map(({ model, limits }, j) => (
            <div className="usage-group" key={model ?? name}>
              {model && <strong>{model}</strong>}
              {limits.map(([initial, minutes], k) => {
                const value =
                  initial === null
                    ? revision
                      ? [82, 53][k]
                      : null
                    : initial === 100
                      ? 100
                      : Math.max(1, initial - Math.min(5, revision));
                const id = [i, j, k].join("-");
                const time = minutes
                  ? countdown(
                      Math.max(
                        1,
                        minutes + 1 - Math.ceil((revision * 10 - 1) / 60),
                      ),
                      en,
                    )
                  : "";
                const label =
                  periods[k] +
                  " " +
                  (value === null
                    ? en
                      ? "Unavailable"
                      : "暂无数据"
                    : en
                      ? `${Math.round(value)}% remaining`
                      : `剩余 ${Math.round(value)}%`);
                const row = (
                  <>
                    <span>{periods[k]}</span>
                    <span>
                      {time && (
                        <>
                          <Clock />
                          {time}
                        </>
                      )}
                    </span>
                    <Reading value={value} />
                  </>
                );
                if (!minutes)
                  return (
                    <div className="usage-limit" key={id} aria-label={label}>
                      {row}
                    </div>
                  );
                const at =
                  (en ? "Resets at " : "重置于 ") + stamp(minutes * 60 + 1);
                return (
                  <button
                    type="button"
                    key={id}
                    className="usage-limit"
                    aria-label={label + " " + time + " " + at}
                    data-cue={step === 2 && id === "1-0-0"}
                    {...trigger(id, [at])}
                  >
                    {row}
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      );
    },
  );
  return (
    <div
      className="demo-usage"
      data-hero={hero}
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          e.preventDefault();
          e.stopPropagation();
          if (active) {
            pin("");
            peek("");
            go(step);
          } else change(stats ? 1 : 0);
        }
      }}
    >
      <Sidebar
        {...{ en, multiple, setMultiple, open }}
        toggle={() => change(open ? 0 : 1)}
      />
      {open && (
        <>
          <button
            className="usage-backdrop"
            type="button"
            aria-label={close}
            tabIndex={-1}
            onClick={() => change(stats ? 1 : 0)}
          />
          {stats ? (
            <TokenUsage en={en} step={step} close={() => change(1)} />
          ) : (
            <div
              className="usage-panel"
              role="dialog"
              aria-label={title}
              ref={panel}
            >
              <div className="usage-header">
                {title}
                <button
                  type="button"
                  aria-label={close}
                  onClick={() => change(0)}
                >
                  <X />
                </button>
              </div>
              <div
                className="usage-plans"
                onScroll={() => {
                  go(step);
                  peek("");
                  pin("");
                }}
              >
                {list}
              </div>
              <button
                className="usage-open-stats"
                type="button"
                data-cue={step === 3}
                onClick={() => change(4)}
              >
                <ChartNoAxesColumn />
                {en ? "Token usage" : "Token 用量"}
                <span>{(en ? "Today " : "今日 ") + todayCount}</span>
                <ChevronRight />
              </button>
              {active && (
                <div
                  key={active}
                  className="usage-tip"
                  ref={tip}
                  role="tooltip"
                >
                  {details.get(active)?.map((line) => (
                    <div key={line}>{line}</div>
                  ))}
                </div>
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}
