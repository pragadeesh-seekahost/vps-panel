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
  path?: string;
  label: string;
  icon: LucideIcon;
  phase?: number; // planned delivery phase for items not built yet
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
        "flex h-11 w-11 shrink-0 items-center justify-center rounded-pill transition-colors duration-200",
        current ? "bg-ink text-white shadow-glow" : "text-ink-muted hover:bg-white hover:text-ink",
        disabled ? "cursor-not-allowed opacity-35 hover:bg-transparent hover:text-ink-muted" : "",
      ].join(" ")}
    >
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
        className="flex h-11 w-11 items-center justify-center rounded-pill bg-ink text-xs font-semibold text-white shadow-card ring-2 ring-white transition-transform hover:scale-[1.04]"
      >
        {initials(me.user.email)}
      </button>
      {open && (
        <div
          role="menu"
          className="page-enter absolute right-0 z-40 mt-2 w-64 rounded-tile border border-white bg-white p-2 shadow-pop"
        >
          <div className="px-3 py-2">
            <div className="truncate text-sm font-medium">{me.user.email}</div>
            <div className="text-xs capitalize text-ink-muted">{me.user.role.replace("_", " ")}</div>
          </div>
          <div className="my-1 h-px bg-line" />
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

/** TerminalButton opens the root terminal (owners and admins). */
function TerminalButton({ current }: { current: boolean }) {
  return (
    <button
      type="button"
      className={`flex h-11 w-11 items-center justify-center rounded-pill shadow-card ring-1 transition-colors ${current ? "bg-ink text-white ring-ink" : "bg-white/80 text-ink-muted ring-white hover:text-ink"}`}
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
  const label = active.length
    ? `${active.length} active alert${active.length === 1 ? "" : "s"}`
    : "Alerts: nothing needs attention";
  return (
    <button
      type="button"
      className="relative flex h-11 w-11 items-center justify-center rounded-pill bg-white/80 text-ink-muted shadow-card ring-1 ring-white transition-colors hover:text-ink"
      aria-label={label}
      title={label}
      onClick={() => navigate("/alerts")}
    >
      <Bell size={18} aria-hidden />
      {active.length > 0 && (
        <span
          className={`absolute -right-0.5 -top-0.5 flex h-5 min-w-5 items-center justify-center rounded-pill px-1 text-[11px] font-semibold text-white ring-2 ring-white ${critical ? "bg-bad" : "bg-warn"}`}
        >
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
  action,
  banner,
  children,
}: {
  me: Me;
  onSignOut: () => void;
  title: string;
  subtitle?: ReactNode;
  /** Shown on the right of the title, on the same line (a back button). */
  action?: ReactNode;
  banner?: ReactNode;
  children: ReactNode;
}) {
  const path = usePath();
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";
  const items = navItems.filter((n) => !n.adminOnly || isAdmin);
  const settingsCurrent = path === "/settings/security";
  const help = useHelp();

  return (
    <div className="min-h-screen">
      {/* The brand and the account controls, on every page. It stays at the
          top, so the menu below it never moves and always ends where the
          page ends (just above the search pill). */}
      <header className="sticky top-0 z-30 flex h-[68px] items-center justify-between gap-3 bg-canvas/70 px-4 backdrop-blur-md md:h-[76px] md:px-5">
        <Brand />
        <div className="flex items-center gap-2">
          {isAdmin && <TerminalButton current={path === "/terminal"} />}
          {isAdmin && <AlertBell />}
          <AccountMenu me={me} onSignOut={onSignOut} />
        </div>
      </header>
      <div className="flex flex-col md:flex-row">
        {/* The menu: the same items and icons, in a floating glass column. */}
        <aside className="sticky top-[68px] z-20 px-4 pt-1 md:top-[76px] md:ml-5 md:self-start md:px-0 md:pt-4">
          <nav
            aria-label="Main"
            className="glass flex items-center gap-1.5 overflow-x-auto rounded-card p-2 md:h-[calc(100vh-172px)] md:min-h-[320px] md:flex-col md:overflow-y-auto md:overflow-x-hidden"
          >
            {items.map((item) => (
              <RailButton
                key={item.label}
                item={item}
                current={!!item.path && (item.path === path || (item.path !== "/" && path.startsWith(item.path + "/")))}
              />
            ))}
            <span className="mx-1 h-6 w-px shrink-0 bg-line md:mx-0 md:my-1 md:mt-auto md:h-px md:w-6" aria-hidden />
            <RailButton
              item={{ path: "/settings/security", label: "Account security", icon: SlidersHorizontal }}
              current={settingsCurrent}
            />
          </nav>
        </aside>
        {/* With an article open on a wide screen, the page makes room for it so both stay usable. */}
        <div className={`min-w-0 flex-1 ${help.article ? "lg:pr-[440px]" : ""}`}>
          {/* Keyed by menu page: opening one plays its entrance again. */}
          <div key={section(path)}>
            <div className="page-enter mx-auto max-w-[1400px] px-4 pb-7 pt-6 md:px-8 md:pt-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h1 className="text-4xl font-light text-ink">{title}</h1>
                {action}
              </div>
              {subtitle && <p className="mt-2 max-w-[75ch] text-sm text-ink-muted">{subtitle}</p>}
            </div>
            {/* Ends 80px above the window's bottom: the menu ends there too. */}
            <main className="page-enter-late mx-auto max-w-[1400px] px-4 pb-20 md:px-8">
              {banner && <div className="mb-6">{banner}</div>}
              {children}
            </main>
          </div>
        </div>
      </div>
      <HelpDock />
    </div>
  );
}
