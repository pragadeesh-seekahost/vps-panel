import { ReactNode, useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Activity as ActivityIcon,
  ArchiveRestore,
  Bell,
  BellRing,
  FileText,
  Globe,
  LayoutGrid,
  LogOut,
  RefreshCw,
  ScrollText,
  ShieldCheck,
  SlidersHorizontal,
  UsersRound,
  LifeBuoy,
  SquareTerminal,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { api, Me } from "../api";
import { navigate, section, usePath } from "../router";
import { useHelp } from "../help/Help";
import { HelpDock } from "../help/HelpDock";
import { Brand } from "./ui";

interface NavItem {
  path: string;
  label: string;
  icon: LucideIcon;
  adminOnly?: boolean;
}

const navItems: NavItem[] = [
  { path: "/", label: "Overview", icon: LayoutGrid, adminOnly: true },
  { path: "/sites", label: "Websites", icon: Globe },
  { path: "/monitoring", label: "Monitoring", icon: ActivityIcon, adminOnly: true },
  { path: "/logs", label: "Logs", icon: FileText, adminOnly: true },
  { path: "/alerts", label: "Alerts", icon: BellRing, adminOnly: true },
  { path: "/security", label: "Security", icon: ShieldCheck, adminOnly: true },
  { path: "/backups", label: "Backups", icon: ArchiveRestore, adminOnly: true },
  { path: "/users", label: "Users", icon: UsersRound, adminOnly: true },
  { path: "/activity", label: "Activity log", icon: ScrollText, adminOnly: true },
  { path: "/updates", label: "Updates", icon: RefreshCw, adminOnly: true },
  { path: "/help", label: "Help", icon: LifeBuoy },
];

function NavLink({ item, current, count }: { item: NavItem; current: boolean; count?: ReactNode }) {
  const Icon = item.icon;
  return (
    <button
      type="button"
      aria-current={current ? "page" : undefined}
      onClick={() => navigate(item.path)}
      className={[
        "flex h-9 shrink-0 items-center gap-2.5 rounded-control px-2.5 text-sm transition-colors md:w-full",
        current ? "bg-accent-soft font-medium text-accent-strong" : "text-ink-muted hover:bg-ink/[0.04] hover:text-ink",
      ].join(" ")}
    >
      <Icon size={17} strokeWidth={1.75} className="shrink-0" aria-hidden />
      <span className="whitespace-nowrap">{item.label}</span>
      {count}
    </button>
  );
}

function initials(email: string): string {
  const name = email.split("@")[0] ?? "";
  const parts = name.split(/[._-]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? "") + (parts[1]?.[0] ?? parts[0]?.[1] ?? "")).toUpperCase() || "?";
}

/** The signed-in person: a full row at the foot of the sidebar, or just initials in the phone's top bar. */
function AccountMenu({ me, onSignOut, compact }: { me: Me; onSignOut: () => void; compact?: boolean }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);
  const role = me.user.role.replace("_", " ");
  const avatar = (
    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-accent text-xs font-semibold text-accent-ink">
      {initials(me.user.email)}
    </span>
  );
  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label="Account menu"
        onClick={() => setOpen(!open)}
        className={
          compact
            ? "flex h-10 w-10 items-center justify-center rounded-full"
            : "flex w-full items-center gap-2.5 rounded-control px-2 py-2 text-left transition-colors hover:bg-ink/[0.04]"
        }
      >
        {avatar}
        {!compact && (
          <span className="min-w-0">
            <span className="block truncate text-sm font-medium text-ink">{me.user.email}</span>
            <span className="block text-xs capitalize text-ink-muted">{role}</span>
          </span>
        )}
      </button>
      {open && (
        <div
          role="menu"
          className={`absolute z-40 w-64 rounded-tile border border-line bg-surface p-1.5 shadow-pop ${compact ? "right-0 top-full mt-2" : "bottom-full left-0 mb-2"}`}
        >
          {compact && (
            <>
              <div className="px-3 py-2">
                <div className="truncate text-sm font-medium">{me.user.email}</div>
                <div className="text-xs capitalize text-ink-muted">{role}</div>
              </div>
              <div className="my-1 h-px bg-line" />
            </>
          )}
          <button
            role="menuitem"
            className="flex w-full items-center gap-2 rounded-control px-3 py-2 text-left text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink"
            onClick={() => {
              setOpen(false);
              navigate("/settings/security");
            }}
          >
            <SlidersHorizontal size={16} aria-hidden /> Account security
          </button>
          <button
            role="menuitem"
            className="flex w-full items-center gap-2 rounded-control px-3 py-2 text-left text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink"
            onClick={onSignOut}
          >
            <LogOut size={16} aria-hidden /> Sign out
          </button>
        </div>
      )}
    </div>
  );
}

function useActiveAlerts() {
  const q = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, refetchInterval: 30_000 });
  const active = q.data?.active ?? [];
  return { count: active.length, critical: active.some((a) => a.severity === "critical") };
}

function AlertCount() {
  const { count, critical } = useActiveAlerts();
  if (!count) return null;
  return (
    <span
      className={`ml-auto flex h-5 min-w-5 items-center justify-center rounded-pill px-1.5 text-[11px] font-semibold text-white ${critical ? "bg-bad-ink" : "bg-warn-ink"}`}
    >
      <span className="sr-only">Active alerts: </span>
      {count}
    </span>
  );
}

/** The phone's top bar has no room for the sidebar's labels, so alerts get a bell there. */
function AlertBell() {
  const { count, critical } = useActiveAlerts();
  const label = count ? `${count} active alert${count === 1 ? "" : "s"}` : "Alerts: nothing needs attention";
  return (
    <button
      type="button"
      className="relative flex h-10 w-10 items-center justify-center rounded-control text-ink-muted transition-colors hover:bg-ink/[0.05] hover:text-ink"
      aria-label={label}
      title={label}
      onClick={() => navigate("/alerts")}
    >
      <Bell size={18} aria-hidden />
      {count > 0 && (
        <span
          className={`absolute right-0.5 top-0.5 flex h-[18px] min-w-[18px] items-center justify-center rounded-pill px-1 text-[11px] font-semibold text-white ring-2 ring-canvas ${critical ? "bg-bad-ink" : "bg-warn-ink"}`}
        >
          {count}
        </span>
      )}
    </button>
  );
}

function TerminalButton({ current }: { current: boolean }) {
  return (
    <button
      type="button"
      className={`flex h-10 w-10 items-center justify-center rounded-control transition-colors ${current ? "bg-accent-soft text-accent-strong" : "text-ink-muted hover:bg-ink/[0.05] hover:text-ink"}`}
      aria-label="Server terminal"
      title="Server terminal (root)"
      aria-current={current ? "page" : undefined}
      onClick={() => navigate("/terminal")}
    >
      <SquareTerminal size={18} aria-hidden />
    </button>
  );
}

export default function Shell({
  me,
  onSignOut,
  title,
  subtitle,
  action,
  banner,
  children,
}: {
  me: Me;
  onSignOut: () => void;
  title: string;
  subtitle?: ReactNode;
  action?: ReactNode;
  banner?: ReactNode;
  children: ReactNode;
}) {
  const path = usePath();
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";
  const items = navItems.filter((n) => !n.adminOnly || isAdmin);
  const isCurrent = (p: string) => p === path || (p !== "/" && path.startsWith(p + "/"));
  const help = useHelp();

  return (
    <div className="min-h-screen md:flex">
      {/* One navigation for every width: a bar across the top of a phone, a sidebar from tablets up. */}
      <aside className="sticky top-0 z-30 border-b border-line bg-canvas md:static md:w-60 md:shrink-0 md:border-b-0 md:border-r md:bg-surface-sunken">
        <div className="md:sticky md:top-0 md:flex md:h-screen md:flex-col md:px-3 md:py-4">
          <div className="flex h-14 items-center justify-between gap-3 px-4 md:h-auto md:px-2.5 md:pb-6 md:pt-1">
            <Brand />
            <div className="flex items-center gap-1 md:hidden">
              {isAdmin && <TerminalButton current={path === "/terminal"} />}
              {isAdmin && <AlertBell />}
              <AccountMenu me={me} onSignOut={onSignOut} compact />
            </div>
          </div>
          <nav
            aria-label="Main"
            className="flex gap-1 overflow-x-auto px-3 pb-2 md:min-h-0 md:flex-1 md:flex-col md:gap-0.5 md:overflow-y-auto md:overflow-x-visible md:p-0"
          >
            {items.map((item) => (
              <NavLink
                key={item.path}
                item={item}
                current={isCurrent(item.path)}
                count={item.path === "/alerts" ? <AlertCount /> : undefined}
              />
            ))}
            {isAdmin && (
              <div className="hidden md:mt-auto md:block md:pt-3">
                <NavLink
                  item={{ path: "/terminal", label: "Terminal", icon: SquareTerminal }}
                  current={path === "/terminal"}
                />
              </div>
            )}
          </nav>
          <div className="hidden border-t border-line pt-3 md:mt-3 md:block">
            <AccountMenu me={me} onSignOut={onSignOut} />
          </div>
        </div>
      </aside>
      <div className={`min-w-0 flex-1 ${help.article ? "lg:pr-[440px]" : ""}`}>
        <div key={section(path)} className="page-enter mx-auto max-w-[1240px] px-4 pb-20 pt-7 md:px-10 md:pt-10">
          <header className="mb-7">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h1 className="font-serif text-4xl text-ink">{title}</h1>
              {action}
            </div>
            {subtitle && <p className="mt-2 max-w-[75ch] text-sm text-ink-muted">{subtitle}</p>}
          </header>
          <main>
            {banner && <div className="mb-6">{banner}</div>}
            {children}
          </main>
        </div>
      </div>
      <HelpDock />
    </div>
  );
}
