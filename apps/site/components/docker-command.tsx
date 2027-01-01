"use client";

import { Check, Copy } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { Locale } from "../lib/i18n";

const command =
  "docker run -d --name goswarm-server --restart unless-stopped -p 26330-26332:26330-26332/tcp -p 26331-26332:26331-26332/udp -v goswarm-data:/data liwei2633/goswarm-server:latest";

export function DockerCommand({ lang }: { lang: Locale }) {
  const en = lang === "en";
  const code = useRef<HTMLElement>(null);
  const [result, setResult] = useState<"copied" | "select">();
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  async function copy() {
    try {
      await navigator.clipboard.writeText(command);
      if (!code.current) return;
      setResult("copied");
    } catch {
      if (!code.current) return;
      window.getSelection()?.selectAllChildren(code.current);
      setResult("select");
    }
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setResult(undefined), 3000);
  }
  return (
    <div className="docker-command">
      <code ref={code}>{command}</code>
      <button type="button" onClick={copy}>
        {result === "copied" ? <Check size={16} /> : <Copy size={16} />}
        <span aria-live="polite">
          {result === "copied"
            ? en
              ? "Copied"
              : "已复制"
            : result === "select"
              ? en
                ? "Copy manually"
                : "请手动复制"
              : en
                ? "Copy command"
                : "复制命令"}
        </span>
      </button>
    </div>
  );
}
