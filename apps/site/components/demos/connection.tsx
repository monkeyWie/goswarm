import {
  Activity,
  ArrowDown,
  ArrowUp,
  ChevronDown,
  FolderClosed,
  Laptop,
  LockKeyhole,
  Monitor,
  RefreshCw,
  Server,
  Smartphone,
  Wifi,
  X,
} from "lucide-react";
import { useState } from "react";
import type { DemoProps } from "./shared";
import "./connection.css";

export const delays = [2950, 2400, 1450, 3400, 2700, 1550, 2600, 1750];

function Mac() {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <path d="M17 1c.1 2.5-2.1 5.3-4.8 5.2C12 3.8 14.5 1.2 17 1ZM21 16.8c-.6 2.1-3 6.3-5.1 6.2-1.4 0-2-1-3.9-1s-2.7 1-4 1C5.6 23 2 17.2 2 12.6 2 8.9 4.3 6.4 7.4 6.4c1.7 0 3.1 1.1 4.3 1.1s3-1.3 4.9-1.2c1.4 0 3 .6 4.1 2.1-3.7 2.2-3.4 6.6.3 8.4Z" />
    </svg>
  );
}

function Route({ relay, searching }: { relay: boolean; searching: boolean }) {
  return (
    <div className="net-route" aria-hidden="true">
      <Laptop />
      <Smartphone />
      {searching ? (
        <svg viewBox="0 0 156 62">
          <path d="M0 31 C46 31 36 -12 80 17 S121 31 156 31" />
          <path d="M0 31 Q32 7 76 34 T156 31" />
          <path d="M0 31 C31 31 48 71 86 42 S118 31 156 31" />
        </svg>
      ) : (
        <div className="track">
          <i />
          {relay && (
            <span>
              <Server />
            </span>
          )}
        </div>
      )}
      <Monitor />
    </div>
  );
}

function Metrics({
  en,
  relay,
  local,
}: {
  en: boolean;
  relay: boolean;
  local: boolean;
}) {
  const samples = relay
    ? [
        ["68 ms", "19 KB/s", "825 KB/s"],
        ["63 ms", "21 KB/s", "902 KB/s"],
        ["59 ms", "24 KB/s", "1.0 MB/s"],
      ]
    : local
      ? [
          ["8 ms", "37 KB/s", "2.8 MB/s"],
          ["5 ms", "43 KB/s", "3.1 MB/s"],
          ["4 ms", "48 KB/s", "3.4 MB/s"],
        ]
      : [
          ["24 ms", "25 KB/s", "1.2 MB/s"],
          ["26 ms", "29 KB/s", "1.4 MB/s"],
          ["23 ms", "26 KB/s", "1.3 MB/s"],
        ];
  const labels = en
    ? ["Latency", "Upload", "Download"]
    : ["延迟", "上传", "下载"];
  return (
    <div className="net-metrics">
      {[Activity, ArrowUp, ArrowDown].map((Icon, i) => (
        <div key={labels[i]}>
          <span>
            <Icon />
            {labels[i]}
          </span>
          <strong>
            {samples.map((row, k) => (
              <span key={k} aria-hidden={k !== 2}>
                {row[i]}
              </span>
            ))}
          </strong>
        </div>
      ))}
    </div>
  );
}

export default function Demo({ step, go, en }: DemoProps) {
  const [closedFrom, setClosedFrom] = useState(6);
  const [beforeSwitch, setBeforeSwitch] = useState(0);
  const [info, setInfo] = useState(false);
  const open = step !== 7;
  const confirming = step === 1 || step === 4;
  const searching = step === 2 || step === 5;
  const relay = step >= 2 && step <= 4;
  const status = en ? "Connection status" : "连接状态";
  const close = en ? "Close" : "关闭";
  const cancel = en ? "Cancel" : "取消";
  const force = en ? "Force relay" : "强制中继";
  const restore = en ? "Switch to automatic" : "恢复自动选择";
  const title = relay
    ? en
      ? "Restore automatic selection?"
      : "恢复自动选择？"
    : en
      ? "Force relay for this device?"
      : "开启强制中继？";
  const hint = relay
    ? en
      ? "Prefer a local network connection. Otherwise, use the lower-latency direct or relay path. Switching modes may briefly interrupt the connection."
      : "优先局域网直连，其他情况下自动选择延迟更低的直连或中继。切换模式时连接可能短暂中断。"
    : en
      ? "This device will only connect through a relay. If no relay is available, the connection will fail. Switching may briefly interrupt the connection."
      : "这台设备将只通过中继连接。如果没有可用的中继，将无法连接。切换时连接可能短暂中断。";
  const route = relay
    ? en
      ? "Encrypted relay · TCP"
      : "加密中继 · TCP"
    : en
      ? "P2P · UDP"
      : "P2P 直连 · UDP";
  function dismiss() {
    if (confirming) {
      go(relay ? 3 : beforeSwitch);
      return;
    }
    setClosedFrom(relay ? 3 : step === 0 ? 0 : 6);
    setInfo(false);
    go(7);
  }
  function reconnect() {
    go(relay ? 2 : 5, "once");
  }
  return (
    <div
      className="demo-connection"
      onKeyDown={(event) => {
        if (event.key === "Escape" && open) {
          event.preventDefault();
          event.stopPropagation();
          dismiss();
        }
      }}
    >
      <div className="conversation" inert={open}>
        <div className="toolbar">
          <button
            type="button"
            aria-expanded={info}
            onClick={() => {
              setInfo(!info);
              go(7);
            }}
          >
            <FolderClosed />
            <span>
              {en ? "Finish sidebar interactions" : "完成侧边栏交互设计"}
            </span>
            <ChevronDown />
          </button>
          <button
            type="button"
            aria-label={status}
            title={status}
            data-cue={!open}
            onClick={() => go(closedFrom)}
          >
            <Wifi />
          </button>
        </div>
        {info && !open && (
          <div className="metadata">
            <Mac />
            MacBook Pro <FolderClosed />
            design
          </div>
        )}
        <div className="history">
          <div className="question">
            {en
              ? "Keep the current session open when I collapse the sidebar."
              : "收起侧边栏时，保留当前打开的会话。"}
          </div>
          <details
            onToggle={(event) => {
              if (event.currentTarget.open && !open) go(7);
            }}
          >
            <summary>{en ? "Edited 2 files" : "已编辑 2 个文件"}</summary>
            <code>
              sidebar.go
              <br />
              conversation_toolbar.go
            </code>
          </details>
          <div>
            {en
              ? "The current session stays open when the sidebar collapses."
              : "侧边栏收起后，当前会话保持不变。"}
          </div>
        </div>
      </div>
      {open && (
        <div
          className="shade"
          onClick={(e) => {
            if (e.target === e.currentTarget) dismiss();
          }}
        >
          <div
            role="dialog"
            aria-label={status}
            className="sheet"
            inert={confirming}
          >
            <div className="device">
              <div className="platform">
                <Mac />
              </div>
              <div>
                <strong>MacBook Pro</strong>
                <div className="state" role="status">
                  <span>
                    <i data-ready={!searching} />
                    {searching
                      ? en
                        ? "Connecting"
                        : "连接中"
                      : en
                        ? "Connected"
                        : "已连接"}
                  </span>
                  {!searching && (
                    <span>
                      <LockKeyhole />
                      {en ? "End-to-end encrypted" : "端到端加密"}
                    </span>
                  )}
                </div>
              </div>
              <button
                className="dismiss"
                type="button"
                aria-label={close}
                onClick={dismiss}
                data-cue={step === 6}
              >
                <X />
              </button>
            </div>
            <div className="channel" key={searching ? "search" : route}>
              <Route relay={relay} searching={searching} />
              {searching ? (
                <div className="selecting">
                  {en ? "Selecting route: " : "正在分配线路："}
                  {route}
                </div>
              ) : (
                <>
                  <strong>{route}</strong>
                  <Metrics
                    en={en}
                    relay={relay}
                    local={step >= 5 || (step === 1 && beforeSwitch >= 5)}
                  />
                </>
              )}
            </div>
            <div className="controls">
              <button
                type="button"
                role="switch"
                aria-checked={relay}
                data-cue={step === 0 || step === 3}
                onClick={() => {
                  if (!relay) setBeforeSwitch(step);
                  go(relay ? 4 : 1);
                }}
              >
                {force}
                <span />
              </button>
              <button type="button" onClick={searching ? dismiss : reconnect}>
                {searching ? (
                  cancel
                ) : (
                  <>
                    <RefreshCw />
                    {en ? "Reconnect" : "重新连接"}
                  </>
                )}
              </button>
            </div>
          </div>
          {confirming && (
            <div
              className="shade"
              onClick={(e) => {
                if (e.target === e.currentTarget) dismiss();
              }}
            >
              <div className="confirm" role="alertdialog" aria-label={title}>
                <strong>{title}</strong>
                <div>{hint}</div>
                <div>
                  <button type="button" onClick={dismiss}>
                    {cancel}
                  </button>
                  <button
                    type="button"
                    data-cue={confirming}
                    onClick={() => go(step + 1, "once")}
                  >
                    {relay ? restore : force}
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
