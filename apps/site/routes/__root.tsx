import { RootProvider } from "fumadocs-ui/provider/base";
import {
  createRootRoute,
  HeadContent,
  Outlet,
  Scripts,
  useLocation,
} from "@tanstack/react-router";
import { LocaleProvider } from "../components/locale";
import { NavigationProgress } from "../components/navigation-progress";
import { Analytics } from "../components/analytics";
import "../app/globals.css";

export const Route = createRootRoute({
  head: () => ({
    meta: [
      { charSet: "utf-8" },
      { name: "viewport", content: "width=device-width, initial-scale=1" },
    ],
    links: [{ rel: "icon", type: "image/png", href: "/icon.png" }],
  }),
  component: Root,
  notFoundComponent: Missing,
});
function Missing() {
  const chinese = useLocation({
    select: (l) => l.pathname.startsWith("/zh-CN/"),
  });
  return (
    <main
      style={{
        minHeight: "100dvh",
        display: "grid",
        placeContent: "center",
        textAlign: "center",
      }}
    >
      <h1>404</h1>
      <p>{chinese ? "找不到此页面。" : "This page could not be found."}</p>
    </main>
  );
}
function Root() {
  const path = useLocation({ select: (l) => l.pathname });
  const google = import.meta.env.VITE_GOOGLE_SITE_VERIFICATION;
  const bing = import.meta.env.VITE_BING_SITE_VERIFICATION;
  const docs = useLocation({
    select: (l) => /^\/(zh-CN\/)?docs(?:\/|$)/.test(l.pathname),
  });
  const lang = useLocation({
    select: (l) =>
      /^\/(zh-CN|account|admin)(\/|$)/.test(l.pathname) ? "zh-CN" : "en",
  });
  return (
    <html lang={lang} suppressHydrationWarning>
      <head>
        <HeadContent />
        {path === "/" && google && (
          <meta name="google-site-verification" content={google} />
        )}
        {path === "/" && bing && <meta name="msvalidate.01" content={bing} />}
      </head>
      <body>
        <NavigationProgress />
        {import.meta.env.VITE_GA_MEASUREMENT_ID && (
          <Analytics path={path} lang={lang} />
        )}
        {/* Keep one theme provider mounted across document and marketing routes. */}
        <RootProvider
          search={{ enabled: false }}
          theme={{ defaultTheme: docs ? "system" : "dark", hotKey: false }}
        >
          <LocaleProvider locale={lang}>
            <Outlet />
          </LocaleProvider>
        </RootProvider>
        <Scripts />
      </body>
    </html>
  );
}
