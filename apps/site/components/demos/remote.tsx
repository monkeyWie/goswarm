"use client";

import { useState, type ReactNode } from "react";
import {
  ArrowUp,
  BatteryFull,
  Bot,
  ChartNoAxesColumn,
  ChevronDown,
  CircleCheck,
  CircleSlash,
  Ellipsis,
  FolderClosed,
  Funnel,
  Keyboard,
  Laptop,
  Link2,
  LoaderCircle,
  Menu,
  MonitorSmartphone,
  PanelLeftClose,
  Plus,
  RotateCcw,
  ScanLine,
  Search,
  Settings,
  ShieldQuestion,
  Signal,
  Smartphone,
  SquarePen,
  SquareTerminal,
  Terminal,
  Wifi,
  X,
} from "lucide-react";
import type { DemoProps } from "./shared";
import "./remote.css";

export const approvalStep = 3;
export const delays = [2900, 2400, 3400, 3200, 2700];

type Task = "login" | "build";

// Decorative modules only. Never encode a device address or pairing payload.
function modulePath() {
  let seed = 123456;
  let path = "";
  for (let y = 0; y < 45; y++) {
    for (let x = 0; x < 45; x++) {
      if ((x < 8 && (y < 8 || y >= 37)) || (x >= 37 && y < 8)) continue;
      seed = (seed * 16807) % 2147483647;
      const radius = Math.max(Math.abs(x - 38), Math.abs(y - 38));
      const dark =
        radius <= 2
          ? radius !== 1
          : x === 6 || y === 6
            ? (x + y) % 2 === 0
            : seed % 2 === 0;
      if (dark) path += "M" + x + " " + y + "h1v1h-1z";
    }
  }
  return path;
}
const modules = modulePath();
function PairCode() {
  return (
    <svg
      className="pair-code"
      viewBox="-4 -4 53 53"
      shapeRendering="crispEdges"
      aria-hidden="true"
    >
      <path d={modules} />
      {["0 0", "38 0", "0 38"].map((offset) => (
        <path
          key={offset}
          transform={`translate(${offset})`}
          fillRule="evenodd"
          d="M0 0h7v7H0zM1 1h5v5H1zM2 2h3v3H2z"
        />
      ))}
    </svg>
  );
}

// Shared brand artwork, inline so both device views render offline.
const paths = {
  apple:
    "M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.559-1.701",
  goswarm:
    "M6.98 6.32L1.4 8.75L3.63 9.21V11.25ZM13.35 5.27L7.18 7.9L9.67 8.42V10.65ZM22.6 2.91L5.21 16.43L13.18 13.48L13.94 21.09Z",
  codex:
    "M9.205 8.658v-2.26c0-.19.072-.333.238-.428l4.543-2.616c.619-.357 1.356-.523 2.117-.523 2.854 0 4.662 2.212 4.662 4.566 0 .167 0 .357-.024.547l-4.71-2.759a.797.797 0 00-.856 0l-5.97 3.473zm10.609 8.8V12.06c0-.333-.143-.57-.429-.737l-5.97-3.473 1.95-1.118a.433.433 0 01.476 0l4.543 2.617c1.309.76 2.189 2.378 2.189 3.948 0 1.808-1.07 3.473-2.76 4.163zM7.802 12.703l-1.95-1.142c-.167-.095-.239-.238-.239-.428V5.899c0-2.545 1.95-4.472 4.591-4.472 1 0 1.927.333 2.712.928L8.23 5.067c-.285.166-.428.404-.428.737v6.898zM12 15.128l-2.795-1.57v-3.33L12 8.658l2.795 1.57v3.33L12 15.128zm1.796 7.23c-1 0-1.927-.332-2.712-.927l4.686-2.712c.285-.166.428-.404.428-.737v-6.898l1.974 1.142c.167.095.238.238.238.428v5.233c0 2.545-1.974 4.472-4.614 4.472zm-5.637-5.303l-4.544-2.617c-1.308-.761-2.188-2.378-2.188-3.948A4.482 4.482 0 014.21 6.327v5.423c0 .333.143.571.428.738l5.947 3.449-1.95 1.118a.432.432 0 01-.476 0zm-.262 3.9c-2.688 0-4.662-2.021-4.662-4.519 0-.19.024-.38.047-.57l4.686 2.71c.286.167.571.167.856 0l5.97-3.448v2.26c0 .19-.07.333-.237.428l-4.543 2.616c-.619.357-1.356.523-2.117.523zm5.899 2.83a5.947 5.947 0 005.827-4.756C22.287 18.339 24 15.84 24 13.296c0-1.665-.713-3.282-1.998-4.448.119-.5.19-.999.19-1.498 0-3.401-2.759-5.947-5.946-5.947-.642 0-1.26.095-1.88.31A5.962 5.962 0 0010.205 0a5.947 5.947 0 00-5.827 4.757C1.713 5.447 0 7.945 0 10.49c0 1.666.713 3.283 1.998 4.448-.119.5-.19 1-.19 1.499 0 3.401 2.759 5.946 5.946 5.946.642 0 1.26-.095 1.88-.309a5.96 5.96 0 004.162 1.713z",
};
function Mark({ name }: { name: keyof typeof paths }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
      <path fillRule="evenodd" d={paths[name]} />
    </svg>
  );
}

export function Phone({ children }: { children: ReactNode }) {
  return (
    <div className="phone" role="group" aria-label="iPhone">
      <div className="line status-bar" aria-hidden="true">
        9:41
        <Signal />
        <Wifi />
        <BatteryFull />
      </div>
      {children}
    </div>
  );
}

function Scanner({ en, go }: Pick<DemoProps, "en" | "go">) {
  const [manual, setManual] = useState(false);
  const [code, setCode] = useState("");
  const invalid = code.length === 6 && code !== "123456";
  return (
    <div className="scan-pane">
      <strong>{en ? "Pair a device" : "配对设备"}</strong>
      {manual ? (
        <label>
          {en ? "Pairing code" : "配对码"}
          <input
            inputMode="numeric"
            autoComplete="off"
            value={code}
            onChange={(event) =>
              setCode(event.target.value.replace(/\D/g, "").slice(0, 6))
            }
            aria-invalid={invalid}
            placeholder="000 000"
          />
          {invalid && (
            <span role="alert">
              {en ? "Pairing code doesn’t match" : "配对码不匹配"}
            </span>
          )}
        </label>
      ) : (
        <div className="viewfinder">
          <div>
            <PairCode />
          </div>
        </div>
      )}
      <button
        type="button"
        className="primary"
        data-pair-start=""
        data-cue={!manual}
        disabled={manual && code !== "123456"}
        onClick={() => go(1)}
      >
        {manual ? (
          <>
            <Link2 />
            {en ? "Connect device" : "连接设备"}
          </>
        ) : (
          <>
            <ScanLine />
            {en ? "Scan QR code" : "扫码连接"}
          </>
        )}
      </button>
      <button
        type="button"
        onClick={() => {
          go(0);
          setManual(!manual);
        }}
      >
        {manual ? (
          <>
            <ScanLine />
            {en ? "Scan QR code" : "扫码连接"}
          </>
        ) : (
          <>
            <Keyboard />
            {en ? "Enter pairing code" : "输入配对码"}
          </>
        )}
      </button>
    </div>
  );
}

function Sidebar({ en }: { en: boolean }) {
  return (
    <div className="sessions" aria-hidden="true">
      <div className="line">
        <i className="traffic" />
        <Mark name="goswarm" />
        <PanelLeftClose />
      </div>
      <div className="line">
        <Search />
        {en ? "Search chats" : "搜索会话和消息"}
        <SquarePen />
        <Funnel />
      </div>
      {[
        en ? "Check release build" : "检查发布构建",
        en ? "Review device sync" : "审查多设备同步",
        en ? "Refine sidebar" : "完善侧边栏交互设计",
      ].map((title, index) => (
        <div className="session" key={title}>
          <div className="line">
            <FolderClosed />
            {index === 2 ? "design" : "goswarm"}
          </div>
          <div>{title}</div>
          <div className="line">
            <Mark name="apple" />
            {en ? "Local" : "本机"}
            <Mark name="codex" />
          </div>
        </div>
      ))}
      <div className="line">
        <Settings />
        <ChartNoAxesColumn />
        <MonitorSmartphone />
      </div>
    </div>
  );
}

function PairPanel({ step, en, go }: DemoProps) {
  const [large, zoom] = useState(false);
  const local = en ? "Local" : "本机";
  return (
    <div className="veil">
      {step === 0 ? (
        <div className="pair-panel">
          <div className="line panel-title">
            {en ? "Remote access" : "远程访问"}
            <MonitorSmartphone />
          </div>
          <div className="local-host">
            {local}
            <div className="line">
              <Mark name="apple" />
              {local}
              <Bot />
            </div>
          </div>
          <div className="line digits">
            <div>
              {en ? "Pairing code" : "配对码"}
              <b>123 456</b>
            </div>
            <button
              type="button"
              aria-label={en ? "Enlarge QR code" : "放大二维码"}
              aria-expanded={large}
              onClick={() => {
                go(0);
                zoom(!large);
              }}
            >
              <PairCode />
              {large && (
                <span className="zoom">
                  <PairCode />
                  <X />
                </span>
              )}
            </button>
          </div>
          <div className="directory">
            {en ? "Control list" : "控制列表"}
            <div>{en ? "No devices" : "暂无设备"}</div>
          </div>
        </div>
      ) : (
        <div className="pair-panel confirm">
          <div className="line">
            <Smartphone />
            <strong>iPhone</strong>
            <button
              type="button"
              aria-label={en ? "Cancel" : "取消"}
              onClick={() => go(0)}
            >
              <X />
            </button>
          </div>
          <div className="line route">
            <Smartphone />
            <i />
            <Link2 />
            <i />
            <Laptop />
          </div>
          <div>
            {en
              ? "Allow this iPhone to control your Mac?"
              : "允许这台 iPhone 控制 Mac 吗？"}
          </div>
          <div className="line">
            <button type="button" onClick={() => go(0)}>
              {en ? "Deny" : "拒绝"}
            </button>
            <button
              type="button"
              className="primary"
              data-cue={step === 1}
              onClick={() => go(2)}
            >
              {en ? "Confirm" : "确认连接"}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

export default function Demo(props: DemoProps) {
  const { step, en, go, hero } = props;
  const [task, select] = useState<Task>("login");
  const [denied, deny] = useState(false);
  const tasks = {
    login: en ? "Test sign-in" : "运行登录测试",
    build: en ? "Build project" : "构建项目",
  };
  const testing = task === "login";
  const command = testing ? "npm test -- login" : "npm run build";
  const result = denied
    ? en
      ? "Command denied"
      : "已拒绝执行"
    : testing
      ? en
        ? "12 tests passed"
        : "12 项测试通过"
      : en
        ? "Build succeeded"
        : "构建成功";
  const title = en ? "Check release build" : "检查发布构建";
  const placeholder = en ? "Message…" : "发送消息…";
  const pending = step === approvalStep;
  const running = step === 4;
  const finished = step === delays.length;
  function send(key: Task) {
    select(key);
    deny(false);
    go(approvalStep);
  }
  const conversation = (
    <div className="history">
      <div className="turn">
        <div className="prior">
          <Mark name="codex" />
          {en ? "The sign-in page is ready." : "登录页面已完成。"}
        </div>
        {step >= approvalStep && (
          <>
            <div className="prompt">{tasks[task]}</div>
            <div className="stamp">9:41</div>
            {pending ? (
              <div className="permission">
                <strong>{en ? "Run command" : "运行命令"}</strong>
                <code>{command}</code>
                <div className="line waiting">
                  <ShieldQuestion />
                  {en ? "Waiting for approval" : "等待手机批准"}
                </div>
              </div>
            ) : (
              <div className="execution">
                <div className="line">
                  <Terminal />
                  <code>{command}</code>
                </div>
                {running && (
                  <>
                    <div className="line">
                      <LoaderCircle className="spinner" />
                      {en ? "Running on Mac…" : "正在 Mac 上执行…"}
                    </div>
                    <code className="stream">
                      {testing ? "login.test.ts" : "vite build"}
                      <br />
                      {testing ? "✓ sign in" : "transforming…"}
                      <br />
                      {testing ? "✓ sign out" : "rendering chunks…"}
                    </code>
                  </>
                )}
                {finished && (
                  <div className="line outcome" data-denied={denied}>
                    {denied ? <CircleSlash /> : <CircleCheck />}
                    <span>{result}</span>
                  </div>
                )}
              </div>
            )}
          </>
        )}
      </div>
    </div>
  );

  return (
    <div className="demo-remote" data-hero={hero} data-phase={step}>
      <Phone>
        {step === 0 ? (
          <Scanner en={en} go={go} />
        ) : step === 1 ? (
          <div className="offer">
            <div className="line">
              <Laptop />
              <strong>MacBook Pro</strong>
            </div>
            <div className="line route">
              <Smartphone />
              <i />
              <Link2 />
              <i />
              <Laptop />
            </div>
            <div className="line">
              <LoaderCircle className="spinner" />
              {en ? "Confirm on Mac" : "请在 Mac 上确认"}
            </div>
            <button type="button" onClick={() => go(0)}>
              {en ? "Cancel" : "取消"}
            </button>
          </div>
        ) : (
          <>
            <div className="line mobile-nav">
              <Menu />
              <div>
                <strong>goswarm</strong>
                <div className="line">
                  MacBook Pro
                  <Mark name="codex" />
                </div>
              </div>
              <div className="line">
                <Wifi />
                <Ellipsis />
              </div>
            </div>
            {conversation}
            {pending && (
              <div className="permission">
                <strong>{en ? "Run command" : "运行命令"}</strong>
                <code>{command}</code>
                <div className="line">
                  <button
                    type="button"
                    className="primary"
                    data-cue={pending}
                    onClick={() => {
                      deny(false);
                      go(4, true);
                    }}
                  >
                    {en ? "Allow once" : "允许一次"}
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      deny(true);
                      go(delays.length);
                    }}
                  >
                    {en ? "Deny" : "拒绝"}
                  </button>
                </div>
              </div>
            )}
            {(step === 2 || finished) && (
              <div className="choices">
                {(["login", "build"] as const).map((key) => (
                  <button type="button" key={key} onClick={() => send(key)}>
                    {tasks[key]}
                    <ArrowUp />
                  </button>
                ))}
              </div>
            )}
            <div className="line composer">
              <Plus />
              {step === 2 ? (
                <>
                  <span className="typing">{tasks[task]}</span>
                  <button
                    type="button"
                    className="primary"
                    aria-label={tasks[task]}
                    data-cue={step === 2}
                    onClick={() => send(task)}
                  >
                    <ArrowUp />
                  </button>
                </>
              ) : (
                <>
                  {placeholder}
                  {finished ? (
                    <button
                      type="button"
                      aria-label={en ? "Try again" : "再试一次"}
                      onClick={() => go(2)}
                    >
                      <RotateCcw />
                    </button>
                  ) : (
                    <ArrowUp />
                  )}
                </>
              )}
            </div>
          </>
        )}
      </Phone>
      <div className="desktop" role="group" aria-label="MacBook Pro">
        <Sidebar en={en} />
        <div className="workspace">
          <div className="line mac-title">
            <i className="traffic" />
            <FolderClosed />
            <strong>{title}</strong>
            <ChevronDown />
            <SquareTerminal />
          </div>
          {conversation}
          <div className="composer">
            {placeholder}
            <div className="line">
              <Plus />
              <Mark name="codex" />
              GPT-5.4
              <ChevronDown />
              <ArrowUp />
            </div>
          </div>
        </div>
        {step < 2 && <PairPanel key={step} {...props} />}
      </div>
    </div>
  );
}
