import type { Metadata } from "next";
import { NavigationProgress } from "../../components/navigation-progress";
import "../globals.css";
export const metadata: Metadata = {
  title: "Goswarm",
  robots: { index: false, follow: false },
};
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN" suppressHydrationWarning>
      <head>
        <script
          dangerouslySetInnerHTML={{
            __html:
              "try{const theme=localStorage.getItem('theme')==='light'?'light':'dark';document.documentElement.classList.add(theme);document.documentElement.style.colorScheme=theme}catch{}",
          }}
        />
      </head>
      <body>
        <NavigationProgress />
        {children}
      </body>
    </html>
  );
}
