import type { ReactNode } from "react";
import { cn, safeHref } from "@/lib/utils";

export interface FooterLink {
  label: string;
  href: string;
  onClick?: (event: { preventDefault(): void }) => void;
}

export interface FooterSimpleProps {
  logo?: ReactNode;
  links?: FooterLink[];
  copyright?: string;
  className?: string;
}

export function FooterSimple({ logo, links, copyright = `© ${new Date().getFullYear()} food4agent`, className }: FooterSimpleProps) {
  return (
    <footer className={cn("border-t-3 border-foreground py-12", className)}>
      <div className="site-container space-y-6 text-center">
        {logo && <div className="text-2xl font-black uppercase">{logo}</div>}
        {links && (
          <nav className="flex flex-wrap justify-center gap-6">
            {links.map((link) => (
              <a key={link.label} href={safeHref(link.href)} onClick={link.onClick} className={cn("text-base font-black text-muted-foreground transition-colors hover:text-foreground", link.href !== "/skills" && "uppercase")}>
                {link.label}
              </a>
            ))}
          </nav>
        )}
        <p className="text-sm text-muted-foreground">
          {copyright}
          <span aria-hidden="true"> · </span>
          <a
            href="https://beian.miit.gov.cn/#/Integrated/index"
            target="_blank"
            rel="noopener noreferrer"
            className="transition-colors hover:text-foreground"
          >
            闽ICP备2025088449号-11
          </a>
        </p>
      </div>
    </footer>
  );
}
