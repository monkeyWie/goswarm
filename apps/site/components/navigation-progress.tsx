import { useEffect } from "react";
import { useRouter } from "@tanstack/react-router";
import { startNavigation, finishNavigation } from "../lib/navigation-progress";

export function NavigationProgress() {
  const router = useRouter();
  useEffect(() => {
    const start = router.subscribe("onBeforeNavigate", ({ toLocation }) =>
      startNavigation(toLocation.href),
    );
    const finish = router.subscribe("onResolved", finishNavigation);
    function native(event: MouseEvent) {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        event.shiftKey
      )
        return;
      const link = event
        .composedPath()
        .find((el): el is HTMLAnchorElement => el instanceof HTMLAnchorElement);
      if (
        link?.hasAttribute("href") &&
        !link.hasAttribute("download") &&
        (!link.target || link.target === "_self")
      )
        startNavigation(link.href);
    }
    document.addEventListener("click", native);
    window.addEventListener("pageshow", finishNavigation);
    return () => {
      start();
      finish();
      document.removeEventListener("click", native);
      window.removeEventListener("pageshow", finishNavigation);
      finishNavigation();
    };
  }, [router]);
  return null;
}
