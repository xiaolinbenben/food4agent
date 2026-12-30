import type { ReactNode } from "react";
import { accountHomeHref, useSession } from "@/console/session";
import { cn } from "@/lib/utils";

export function BrandLogo({ className }: { className?: string }) {
  return (
    <a href="/" className={cn("inline-flex items-center gap-2 text-lg font-black uppercase tracking-tight", className)}>
      <img src="/food4agent-mark.svg" alt="" width={40} height={40} className="size-10 shrink-0" />
      food4agent
    </a>
  );
}

export const siteNavLinks = [
  { href: "/skills", label: "Skills" },
  { href: "/geo", label: "GEO" },
  { href: "/wiki", label: "Wiki" },
  { href: "/api", label: "API" },
  { href: "/login", label: "我的主页" },
] as const;

export function SiteHeader() {
  const session = useSession();
  return (
    <SiteHeaderBar>
      {siteNavLinks
        .filter((item) => item.label !== "我的主页")
        .map((item) => <a key={item.label} href={item.href}>{item.label}</a>)}
      {session.status === "in" && session.account ? (
        <a href={accountHomeHref(session)}>主页</a>
      ) : session.status === "guest" ? (
        <>
          <a href="/login">登录</a>
          <a href="/register">注册</a>
        </>
      ) : null}
    </SiteHeaderBar>
  );
}

export function SiteHeaderBar({ children }: { children: ReactNode }) {
  return (
    <header className="sticky top-0 z-20 border-b-3 border-foreground bg-primary">
      <div className="site-container flex items-center justify-between gap-2 py-3 max-[440px]:flex-col">
        <BrandLogo className="max-[360px]:text-xs max-[360px]:[&_img]:size-6 max-sm:text-sm max-sm:gap-1 max-sm:[&_img]:size-8" />
        <nav className="flex items-center gap-2 text-sm font-black whitespace-nowrap max-[360px]:text-xs sm:gap-4 sm:text-base">{children}</nav>
      </div>
    </header>
  );
}
