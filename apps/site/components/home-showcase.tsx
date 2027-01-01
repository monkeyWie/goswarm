"use client";

import {
  type CSSProperties,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import { useLocale } from "./locale";
import type { DemoProps } from "./demos/shared";
import * as local from "./demos/local";
import * as swarm from "./demos/swarm";
import * as remote from "./demos/remote";
import * as link from "./demos/link";
import * as ports from "./demos/ports";
import * as review from "./demos/review";
import * as profile from "./demos/profile";
import * as usage from "./demos/usage";
import * as switching from "./demos/switch";
import * as terminal from "./demos/terminal";
import * as search from "./demos/search";
import * as connection from "./demos/connection";
import * as hosting from "./demos/hosting";

const demos = {
  local,
  swarm,
  remote,
  link,
  ports,
  review,
  profile,
  usage,
  switch: switching,
  terminal,
  search,
  connection,
  hosting,
};
type Scene = keyof typeof demos;

export function Showcase() {
  const en = useLocale() === "en";
  return (
    <div className="showcase">
      <Example
        hero
        kind="local"
        title={
          en
            ? "From a Codex plan to testing on Mac and Windows"
            : "从 Codex 出方案到 Mac 和 Windows 验收"
        }
      />
    </div>
  );
}

const interactive =
  "button:enabled, input:enabled, textarea:enabled, select:enabled, summary, a[href], [role=button]";

// Keep the same pointer between actions. Measure the actual control inside
// the current layout, including moves caused by opening a sheet or scrolling.
function DemoPointer({ step }: { step: number }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const pointer = ref.current!;
    const content = pointer.parentElement!;
    function position() {
      const box = content.getBoundingClientRect();
      const scale = box.width / content.offsetWidth;
      for (const target of content.querySelectorAll<HTMLElement>(
        '[data-cue="true"]',
      )) {
        const rect = target.getBoundingClientRect();
        if (
          !rect.width ||
          !rect.height ||
          getComputedStyle(target).visibility === "hidden"
        )
          continue;
        const x =
          rect.left +
          rect.width * (target.matches("input, textarea") ? 0.18 : 0.52);
        const y = rect.top + rect.height * 0.54;
        if (x < box.left || x > box.right || y < box.top || y > box.bottom)
          continue;
        pointer.style.transform =
          "translate(" +
          (x - box.left) / scale +
          "px," +
          (y - box.top) / scale +
          "px)";
        pointer.dataset.touch = String(
          box.width <= 445 || !!target.closest(".phone"),
        );
        pointer.style.opacity = "1";
        return;
      }
      pointer.style.opacity = "0";
    }
    const observer = new ResizeObserver(position);
    observer.observe(content);
    content.addEventListener("scroll", position, true);
    // Recheck after any entrance animation has settled.
    const settled = window.setTimeout(position, 380);
    position();
    return () => {
      observer.disconnect();
      content.removeEventListener("scroll", position, true);
      clearTimeout(settled);
    };
  }, [step]);

  return (
    <div ref={ref} aria-hidden="true" className="stage-pointer">
      <svg
        key={step}
        viewBox="0 0 20 25"
        fill="#111"
        stroke="white"
        strokeWidth="1.4"
        strokeLinejoin="round"
      >
        <path d="M1 1v19l5-5 3.7 8.2 4-1.8-3.8-8.2H17Z" />
        <circle cx="10" cy="12.5" r="9" fill="#8888" />
      </svg>
    </div>
  );
}

export function Example({
  kind,
  title,
  hero = false,
  phone = false,
  startManually = false,
}: {
  kind: Scene;
  title: string;
  hero?: boolean;
  phone?: boolean;
  startManually?: boolean;
}) {
  const en = useLocale() === "en";
  const { default: Demo, delays } = demos[kind];
  const frame = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  const [playing, play] = useState<boolean | "once">(false);
  const [manual, setManual] = useState(startManually);
  const [step, setStep] = useState(0);
  const [round, restart] = useState(0);
  const [hovering, setHovering] = useState(false);
  const hoverTimer = useRef<number>(undefined);
  const ended = step >= delays.length;
  const waiting =
    manual &&
    ((kind === "remote" && step === remote.approvalStep) ||
      (kind === "local" && step === local.approvalStep));
  const running =
    visible && !!playing && !hovering && !waiting && !(manual && ended);

  useEffect(() => {
    const media = matchMedia("(prefers-reduced-motion: reduce)");
    const el = frame.current!;
    if (startManually) {
      el.scrollIntoView({
        block: "center",
        behavior: media.matches ? "instant" : "smooth",
      });
      el.querySelector<HTMLButtonElement>("[data-pair-start]")?.focus({
        preventScroll: true,
      });
    }
    let inView = false;
    const update = () => setVisible(inView && !document.hidden);
    const observer = new IntersectionObserver(
      ([entry]) => {
        // The terminal is below the chat. Wait until the panel is in view
        // unless the viewport is too short to fit the example.
        const threshold =
          kind === "terminal" &&
          entry.boundingClientRect.height <= (entry.rootBounds?.height ?? 0)
            ? 0.66
            : 0.3;
        inView = entry.isIntersecting && entry.intersectionRatio >= threshold;
        update();
      },
      { threshold: [0, 0.3, 0.66] },
    );
    observer.observe(el);
    document.addEventListener("visibilitychange", update);
    return () => {
      observer.disconnect();
      document.removeEventListener("visibilitychange", update);
      clearTimeout(hoverTimer.current);
    };
  }, [kind, startManually]);

  useEffect(() => {
    if (manual) return;
    const media = matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => play(!media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, [manual]);

  // Only unattended examples loop. Keep the visitor’s selection and result.
  const delay = ended ? 3200 : delays[step];
  useEffect(() => {
    if (!running) return;
    const timer = window.setTimeout(() => {
      if (!ended) {
        setStep(step + 1);
        if (playing === "once") play(false);
      } else {
        setStep(0);
        restart((n) => n + 1);
      }
    }, delay);
    return () => clearTimeout(timer);
  }, [running, playing, step, delay, ended]);

  const go = useCallback<DemoProps["go"]>((n, resume = false) => {
    setManual(true);
    setHovering(false);
    setStep(n);
    play(resume);
  }, []);

  return (
    <div
      ref={frame}
      className={hero ? "stage hero-stage" : "stage"}
      data-scene={kind}
      role="group"
      aria-label={title}
    >
      <div className="stage-inline">
        <div
          className="stage-content"
          data-step={step}
          data-suspended={!visible || hovering || undefined}
          data-playing={running || undefined}
          style={{ "--step-time": delay + "ms" } as CSSProperties}
          onPointerMove={(e) => {
            if (manual || !playing || e.pointerType !== "mouse") return;
            clearTimeout(hoverTimer.current);
            const over = !!(e.target as Element).closest(interactive);
            setHovering(over);
            if (over)
              hoverTimer.current = window.setTimeout(
                () => setHovering(false),
                1400,
              );
          }}
          onPointerLeave={() => setHovering(false)}
          onClickCapture={(e) => {
            if ((e.target as Element).closest(interactive)) go(step);
          }}
          onFocusCapture={(e) => {
            if (e.target.matches(":focus-visible, input, textarea, select"))
              go(step);
          }}
        >
          <Demo
            key={round}
            en={en}
            go={go}
            step={step}
            hero={hero}
            phone={phone}
          />
          {running && !manual && <DemoPointer step={step} />}
        </div>
      </div>
    </div>
  );
}
