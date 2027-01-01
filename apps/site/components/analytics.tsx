import { useEffect, useState } from "react";
import { publicPage } from "../lib/site-integrations";
import { legalLinks } from "../lib/legal";
import type { Locale } from "../lib/i18n";

const key = "goswarm.analytics";
const id = import.meta.env.VITE_GA_MEASUREMENT_ID;
type Choice = "yes" | "no" | null;
type TagWindow = Window & {
  dataLayer?: unknown[];
  gtag?: (...args: unknown[]) => void;
};

function track(path: string) {
  const w = window as TagWindow;
  const location = window.location.origin + path;
  if (!w.gtag) {
    w.dataLayer = [];
    w.gtag = function () {
      w.dataLayer!.push(arguments);
    };
    w.gtag("consent", "default", {
      analytics_storage: "granted",
      ad_storage: "denied",
      ad_user_data: "denied",
      ad_personalization: "denied",
    });
    w.gtag("js", new Date());
    w.gtag("config", id, {
      send_page_view: false,
      allow_google_signals: false,
      allow_ad_personalization_signals: false,
      page_location: location,
      page_referrer: "",
      cookie_domain: window.location.hostname,
    });
    const tag = document.createElement("script");
    tag.async = true;
    tag.referrerPolicy = "no-referrer";
    tag.src = "https://www.googletagmanager.com/gtag/js?id=" + id;
    document.head.appendChild(tag);
  }
  w.gtag("event", "page_view", {
    page_location: location,
    page_title: document.title,
  });
}

export function Analytics({ path, lang }: { path: string; lang: Locale }) {
  const [choice, setChoice] = useState<Choice>(null);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    function read() {
      try {
        const value = localStorage.getItem(key);
        setChoice(value === "yes" ? "yes" : "no");
        setOpen(value === null);
      } catch {
        setChoice("no");
      }
    }
    read();
    const settings = () => setOpen(true);
    const sync = (event: StorageEvent) => {
      if (event.key === key || event.key === null) read();
    };
    window.addEventListener("goswarm:analytics-settings", settings);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener("goswarm:analytics-settings", settings);
      window.removeEventListener("storage", sync);
    };
  }, []);
  const eligible = publicPage(path);
  useEffect(() => {
    if (!eligible || choice !== "yes") {
      if ((window as TagWindow).gtag) {
        Reflect.set(window, "ga-disable-" + id, true);
        window.location.reload();
      }
      return;
    }
    track(path);
  }, [choice, eligible, path]);

  function save(value: Choice) {
    if (!value) return;
    try {
      localStorage.setItem(key, value);
    } catch {
      value = "no";
    }
    setChoice(value);
    setOpen(false);
  }
  if (!eligible || !open) return null;
  const zh = lang === "zh-CN";
  const legal = legalLinks(lang);
  return (
    <aside
      className="analytics-choice"
      aria-label={zh ? "Cookie 设置" : "Cookie settings"}
    >
      <div>
        {zh
          ? "允许 Google Analytics 使用 Cookie 统计官网访问量吗？"
          : "Allow Google Analytics cookies to measure visits to this site?"}{" "}
        {legal && (
          <a href={legal.privacy}>{zh ? "隐私政策" : "Privacy policy"}</a>
        )}
      </div>
      <button type="button" onClick={() => save("no")}>
        {zh ? "拒绝" : "Decline"}
      </button>
      <button type="button" onClick={() => save("yes")}>
        {zh ? "允许" : "Allow"}
      </button>
    </aside>
  );
}
