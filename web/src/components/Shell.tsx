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
  ServerCog,
  ShieldCheck,
  SlidersHorizontal,
  UsersRound,
  LifeBuoy,
  SquareTerminal,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { api, Me } from "../api";
import { navigate, usePath } from "../router";
import { HelpDock, useHelp } from "../help/Help";

export interface NavItem {
  path?: string;
  label: string;
  icon: LucideIcon;
  phase?: number; // planned delivery phase for items not built yet
  adminOnly?: boolean;
}

export const navItems: NavItem[] = [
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

function RailButton({ item, current }: { item: NavItem; current: boolean }) {
  const disabled = !item.path;
  const Icon = item.icon;
  const label = disabled ? `${item.label} — coming in phase ${item.phase}` : item.label;
  return (
    <button
      type="button"
      disabled={disabled}
      aria-label={label}
      title={label}
      aria-current={current ? "page" : undefined}
      onClick={() => item.path && navigate(item.path)}
      className={[
        "relative flex h-11 w-11 shrink-0 items-center justify-center rounded-control border transition-colors",
        current ? "border-accent/40 bg-accent/15 text-accent" : "border-line bg-surface text-ink-muted hover:border-line-strong hover:text-ink",
        disabled ? "cursor-not-allowed opacity-35 hover:border-line hover:text-ink-muted" : "",
      ].join(" ")}
    >
      {current && <span className="absolute -left-[17px] hidden h-6 w-1 rounded-r-pill bg-accent md:block" aria-hidden />}
      <Icon size={19} strokeWidth={1.75} aria-hidden />
    </button>
  );
}

function initials(email: string): string {
  const name = email.split("@")[0] ?? "";
  const parts = name.split(/[._-]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? "") + (parts[1]?.[0] ?? parts[0]?.[1] ?? "")).toUpperCase() || "?";
}

function AccountMenu({ me, onSignOut }: { me: Me; onSignOut: () => void }) {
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
  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label="Account menu"
        onClick={() => setOpen(!open)}
        className="flex h-10 w-10 items-center justify-center rounded-control border border-line bg-surface text-xs font-semibold text-ink hover:border-line-strong"
      >
        {initials(me.user.email)}
      </button>
      {open && (
        <div role="menu" className="absolute right-0 z-20 mt-2 w-64 rounded-card border border-line bg-surface-raised p-2 shadow-card">
          <div className="px-3 py-2">
            <div className="truncate text-sm font-medium">{me.user.email}</div>
            <div className="text-xs capitalize text-ink-muted">{me.user.role.replace("_", " ")}</div>
          </div>
          <div className="my-1 h-px bg-line" />
          <button
            role="menuitem"
            className="flex w-full items-center gap-2 rounded-control px-3 py-2 text-left text-sm text-ink-muted hover:bg-surface hover:text-ink"
            onClick={() => {
              setOpen(false);
              navigate("/settings/security");
            }}
          >
            <SlidersHorizontal size={16} aria-hidden /> Account security
          </button>
          <button role="menuitem" className="flex w-full items-center gap-2 rounded-control px-3 py-2 text-left text-sm text-ink-muted hover:bg-surface hover:text-ink" onClick={onSignOut}>
            <LogOut size={16} aria-hidden /> Sign out
          </button>
        </div>
      )}
    </div>
  );
}

/** TerminalButton opens the root terminal (owners and admins). */
function TerminalButton({ current }: { current: boolean }) {
  return (
    <button
      type="button"
      className={`flex h-10 w-10 items-center justify-center rounded-control border bg-surface hover:text-ink ${current ? "border-accent/60 text-accent" : "border-line text-ink-muted"}`}
      aria-label="Server terminal"
      title="Server terminal (root)"
      aria-current={current ? "page" : undefined}
      onClick={() => navigate("/terminal")}
    >
      <SquareTerminal size={18} aria-hidden />
    </button>
  );
}

function AlertBell() {
  const q = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, refetchInterval: 30_000 });
  const active = q.data?.active ?? [];
  const critical = active.some((a) => a.severity === "critical");
  const label = active.length ? `${active.length} active alert${active.length === 1 ? "" : "s"}` : "Alerts: nothing needs attention";
  return (
    <button
      type="button"
      className="relative flex h-10 w-10 items-center justify-center rounded-control border border-line bg-surface text-ink-muted hover:text-ink"
      aria-label={label}
      title={label}
      onClick={() => navigate("/alerts")}
    >
      <Bell size={18} aria-hidden />
      {active.length > 0 && (
        <span className={`absolute -right-1 -top-1 flex h-5 min-w-5 items-center justify-center rounded-pill px-1 text-xs font-semibold text-white ${critical ? "bg-bad" : "bg-warn"}`}>
          {active.length}
        </span>
      )}
    </button>
  );
}

export default function Shell({
  me,
  onSignOut,
  title,
  subtitle,
  banner,
  children,
}: {
  me: Me;
  onSignOut: () => void;
  title: string;
  subtitle?: ReactNode;
  banner?: ReactNode;
  children: ReactNode;
}) {
  const path = usePath();
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";
  const items = navItems.filter((n) => !n.adminOnly || isAdmin);
  const settingsCurrent = path === "/settings/security";
  const help = useHelp();

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <aside className="sticky top-0 z-10 flex items-center gap-3 border-b border-line bg-canvas/80 px-4 py-3 backdrop-blur md:h-screen md:w-[84px] md:flex-col md:border-b-0 md:border-r md:px-0 md:py-5">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-control bg-accent text-accent-ink shadow-glow" aria-label="Server Panel" role="img">
          <ServerCog size={20} aria-hidden />
        </div>
        <nav aria-label="Main" className="flex flex-1 items-center gap-2 overflow-x-auto md:mt-6 md:flex-col md:overflow-visible">
          {items.map((item) => (
            <RailButton key={item.label} item={item} current={!!item.path && (item.path === path || (item.path !== "/" && path.startsWith(item.path + "/")))} />
          ))}
        </nav>
        <RailButton item={{ path: "/settings/security", label: "Account security", icon: SlidersHorizontal }} current={settingsCurrent} />
      </aside>
      {/* With an article open on a wide screen, the page makes room for it so both stay usable. */}
      <div className={`min-w-0 flex-1 ${help.article ? "lg:pr-[440px]" : ""}`}>
        <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-4 px-4 pb-6 pt-6 md:px-8">
          <div className="min-w-0">
            <h1 className="text-xl font-semibold text-ink">{title}</h1>
            {subtitle && <p className="mt-1 text-sm text-ink-muted">{subtitle}</p>}
          </div>
          <div className="flex items-center gap-2">
          {isAdmin && <TerminalButton current={path === "/terminal"} />}
          {isAdmin && <AlertBell />}
          <AccountMenu me={me} onSignOut={onSignOut} />
          </div>
        </div>
        <main className="mx-auto max-w-[1400px] px-4 pb-28 md:px-8">
          {banner && <div className="mb-6">{banner}</div>}
          {children}
        </main>
      </div>
      <HelpDock />
    </div>
  );
}
