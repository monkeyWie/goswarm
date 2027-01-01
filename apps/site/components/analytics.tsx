import { useEffect } from "react";
import { publicPage } from "../lib/site-integrations";

const id = import.meta.env.VITE_GA_MEASUREMENT_ID;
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

export function Analytics({ path }: { path: string }) {
  useEffect(() => {
    const eligible = publicPage(path);
    Reflect.set(window, "ga-disable-" + id, !eligible);
    if (!eligible) return;
    track(path);
  }, [path]);
  return null;
}
