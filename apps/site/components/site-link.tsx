import { Link, useRouter } from "@tanstack/react-router";
import type { ComponentProps } from "react";

// The console, legal documents and external sites own their own navigation.
export function SiteLink({
  href,
  ...props
}: ComponentProps<"a"> & { href: string }) {
  const router = useRouter({ warn: false });
  if (
    !router ||
    !/^\/(?!\/)/.test(href) ||
    /^\/(?:zh-CN\/)?(?:web|chat|terms|privacy)(?:[/?#]|$)/.test(href)
  )
    return <a href={href} {...props} />;
  const [target, hash] = href.split("#", 2);
  const [pathname, query] = target.split("?", 2);
  return (
    <Link
      {...props}
      activeOptions={{ exact: true, includeHash: true }}
      to={pathname}
      hash={hash}
      search={query ? router.options.parseSearch!("?" + query) : undefined}
    />
  );
}
