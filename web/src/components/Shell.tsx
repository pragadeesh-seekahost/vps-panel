import { ReactNode, RefObject, useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  ArchiveRestore,
  BellRing,
  FileText,
  Globe,
  LayoutGrid,
  LifeBuoy,
  LogOut,
  Menu,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  ScrollText,
  Search,
  Settings,
  ShieldCheck,
  SquareTerminal,
  Sun,
  UsersRound,
  X,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { api, Me } from "../api";
import { navigate, usePath } from "../router";
import { useHelp } from "../help/Help";
import { GuideSearch } from "../help/GuideSearch";
import { Theme, useStoredFlag, useTheme } from "../theme";
import { Brand, BrandMark } from "./ui";

type Item = { path: string; label: string; icon: LucideIcon; count?: number; alert?: boolean };

function isCurrent(item: Item, path: string) {
  return item.path === "/" ? path === "/" : path === item.path || path.startsWith(item.path + "/");
}

/** The menu, in groups by what the owner is looking after. The first group has no heading. */
function useMenu(isAdmin: boolean) {
  const sites = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const alerts = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, refetchInterval: 30_000, enabled: isAdmin });
  const siteCount = sites.data?.sites.length;
  const alertCount = alerts.data?.active.length ?? 0;
  const websites: Item = { path: "/sites", label: "Websites", icon: Globe, count: siteCount };
  const groups: { heading?: string; items: Item[] }[] = isAdmin
    ? [
        { items: [{ path: "/", label: "Overview", icon: LayoutGrid }, websites] },
        {
          heading: "Server",
          items: [
            { path: "/monitoring", label: "Monitoring", icon: Activity },
            { path: "/logs", label: "Logs", icon: FileText },
            {
              path: "/alerts",
              label: "Alerts",
              icon: BellRing,
              count: alertCount || undefined,
              alert: alertCount > 0,
            },
            { path: "/updates", label: "Updates", icon: RefreshCw },
          ],
        },
        {
          heading: "Protection",
          items: [
            { path: "/security", label: "Security", icon: ShieldCheck },
            { path: "/backups", label: "Backups", icon: ArchiveRestore },
          ],
        },
        {
          heading: "Team",
          items: [
            { path: "/users", label: "Users", icon: UsersRound },
            { path: "/activity", label: "Activity log", icon: ScrollText },
          ],
        },
      ]
    : [{ items: [websites] }];
  const tools: Item[] = [
    ...(isAdmin ? [{ path: "/terminal", label: "Terminal", icon: SquareTerminal }] : []),
    { path: "/help", label: "Help", icon: LifeBuoy },
    { path: "/settings/security", label: "Account security", icon: Settings },
  ];
  return { groups, tools, alertCount };
}

/** One menu line. Closed, it is just the icon, with its name as a tooltip and its count as a dot. */
function NavItem({ item, current, open, onGo }: { item: Item; current: boolean; open: boolean; onGo: () => void }) {
  const Icon = item.icon;
  return (
    <a
      href={item.path}
      onClick={(e) => {
        e.preventDefault();
        navigate(item.path);
        onGo();
      }}
      title={open ? undefined : item.label}
      aria-label={open ? undefined : item.label}
      aria-current={current ? "page" : undefined}
      className={`group relative flex h-10 items-center rounded-full text-sm transition-colors ${open ? "gap-3 px-3.5" : "w-10 justify-center"} ${
        current ? "bg-brand font-medium text-white" : "text-ink-muted hover:bg-surface-muted hover:text-ink"
      }`}
    >
      <Icon
        size={18}
        strokeWidth={1.75}
        aria-hidden
        className={`shrink-0 ${current ? "" : "text-ink-faint group-hover:text-ink"}`}
      />
      {open && <span className="flex-1 truncate">{item.label}</span>}
      {item.count !== undefined &&
        (open ? (
          <span
            className={`rounded-full px-1.5 text-2xs font-medium ${
              current
                ? "bg-white/25 text-white"
                : item.alert
                  ? "bg-red text-white"
                  : "bg-surface-muted text-ink-muted ring-1 ring-inset ring-line"
            }`}
          >
            {item.count}
          </span>
        ) : (
          item.alert && (
            <span className="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-red ring-2 ring-surface" aria-hidden />
          )
        ))}
    </a>
  );
}

/** Light or dark. Open: both, side by side. Closed: one button that swaps them. */
function ThemeSwitch({ theme, onChange, open }: { theme: Theme; onChange: (t: Theme) => void; open: boolean }) {
  if (!open) {
    const Next = theme === "light" ? Moon : Sun;
    const label = theme === "light" ? "Dark theme" : "Light theme";
    return (
      <button
        type="button"
        onClick={() => onChange(theme === "light" ? "dark" : "light")}
        title={label}
        aria-label={label}
        className="mt-3 flex h-10 w-10 items-center justify-center rounded-full text-ink-muted ring-1 ring-inset ring-line hover:text-ink"
      >
        <Next size={17} aria-hidden />
      </button>
    );
  }
  return (
    <div
      className="mt-4 grid grid-cols-2 gap-1 rounded-full bg-surface-muted p-1 ring-1 ring-inset ring-line"
      role="radiogroup"
      aria-label="Theme"
    >
      {(
        [
          ["light", "Light", Sun],
          ["dark", "Dark", Moon],
        ] as const
      ).map(([id, label, Icon]) => (
        <button
          key={id}
          type="button"
          role="radio"
          aria-checked={theme === id}
          onClick={() => onChange(id)}
          className={`flex h-8 items-center justify-center gap-1.5 rounded-full text-xs font-medium ${
            theme === id ? "bg-raised text-ink shadow-card ring-1 ring-line" : "text-ink-muted hover:text-ink"
          }`}
        >
          <Icon size={14} aria-hidden />
          {label}
        </button>
      ))}
    </div>
  );
}

function initials(email: string): string {
  const name = email.split("@")[0] ?? "";
  const parts = name.split(/[._-]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? "") + (parts[1]?.[0] ?? parts[0]?.[1] ?? "")).toUpperCase() || "?";
}

const roleNames: Record<string, string> = {
  owner: "Owner",
  admin: "Admin",
  site_manager: "Site manager",
  viewer: "Viewer",
};

/** Who is signed in: a coloured initials disc, the email, the role, and sign out. */
function Account({ me, open, onSignOut }: { me: Me; open: boolean; onSignOut: () => void }) {
  const role = roleNames[me.user.role] ?? me.user.role;
  const disc = (
    <span
      className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-gradient-to-br from-brand to-violet text-xs font-medium text-white"
      aria-hidden
    >
      {initials(me.user.email)}
    </span>
  );
  if (!open)
    return (
      <button
        type="button"
        className="mt-3 rounded-full"
        title={`Sign out ${me.user.email} (${role})`}
        aria-label={`Sign out ${me.user.email}`}
        onClick={onSignOut}
      >
        {disc}
      </button>
    );
  return (
    <div className="mt-3 flex items-center gap-3 rounded-2xl border border-edge px-3 py-2.5">
      {disc}
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium" title={me.user.email}>
          {me.user.email}
        </div>
        <div className="text-xs text-ink-muted">{role}</div>
      </div>
      <button
        type="button"
        className="rounded-full p-1.5 text-ink-faint hover:bg-surface-muted hover:text-ink"
        aria-label="Sign out"
        title="Sign out"
        onClick={onSignOut}
      >
        <LogOut size={16} aria-hidden />
      </button>
    </div>
  );
}

function Sidebar({
  me,
  open,
  onToggle,
  onSignOut,
  onGo,
  theme,
  onTheme,
  menu,
  search,
}: {
  me: Me;
  open: boolean;
  onToggle?: () => void;
  onSignOut: () => void;
  onGo: () => void;
  theme: Theme;
  onTheme: (t: Theme) => void;
  menu: ReturnType<typeof useMenu>;
  search: RefObject<HTMLInputElement>;
}) {
  const path = usePath();
  const Toggle = open ? PanelLeftClose : PanelLeftOpen;
  const toggle = onToggle && (
    <button
      type="button"
      onClick={onToggle}
      title={open ? "Close the menu" : "Open the menu"}
      aria-label={open ? "Close the menu" : "Open the menu"}
      aria-expanded={open}
      className="flex h-9 w-9 items-center justify-center rounded-full text-ink-faint hover:bg-surface-muted hover:text-ink"
    >
      <Toggle size={18} aria-hidden />
    </button>
  );
  return (
    <div className={`flex h-full flex-col py-6 ${open ? "px-4" : "items-center px-3"}`}>
      {open ? (
        <div className="flex items-center justify-between pl-2">
          <Brand />
          {toggle}
        </div>
      ) : (
        <>
          <BrandMark />
          <div className="mt-4">{toggle}</div>
        </>
      )}
      {open ? (
        <div className="mt-6">
          <GuideSearch ref={search} onChosen={onGo} />
        </div>
      ) : (
        <button
          type="button"
          title="Search the guides"
          aria-label="Search the guides"
          onClick={onToggle}
          className="mt-4 flex h-10 w-10 items-center justify-center rounded-full text-ink-muted ring-1 ring-inset ring-line hover:text-ink"
        >
          <Search size={17} aria-hidden />
        </button>
      )}
      <nav
        className={`mt-5 min-h-0 flex-1 overflow-y-auto ${open ? "-mx-1 px-1" : "flex flex-col items-center"}`}
        aria-label="Main"
      >
        {menu.groups.map((g, i) => (
          <div key={i} className={i ? (open ? "mt-5" : "mt-3 border-t border-line pt-3") : ""}>
            {open && g.heading && <div className="mb-1.5 px-3.5 text-xs font-medium text-ink-faint">{g.heading}</div>}
            <div className="flex flex-col gap-0.5">
              {g.items.map((m) => (
                <NavItem key={m.path} item={m} current={isCurrent(m, path)} open={open} onGo={onGo} />
              ))}
            </div>
          </div>
        ))}
      </nav>
      <nav
        className={`mt-4 flex flex-col gap-0.5 border-t border-line pt-4 ${open ? "" : "items-center"}`}
        aria-label="Tools"
      >
        {menu.tools.map((m) => (
          <NavItem key={m.path} item={m} current={isCurrent(m, path)} open={open} onGo={onGo} />
        ))}
      </nav>
      <ThemeSwitch theme={theme} onChange={onTheme} open={open} />
      <Account me={me} open={open} onSignOut={onSignOut} />
    </div>
  );
}

export default function Shell({
  me,
  onSignOut,
  banner,
  children,
}: {
  me: Me;
  onSignOut: () => void;
  banner?: ReactNode;
  children: ReactNode;
}) {
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";
  const menu = useMenu(isAdmin);
  const [theme, setTheme] = useTheme();
  const [open, setOpen] = useStoredFlag("skp-menu-open", true);
  const [drawer, setDrawer] = useState(false);
  const help = useHelp();
  const path = usePath();
  const wideSearch = useRef<HTMLInputElement>(null);
  const drawerSearch = useRef<HTMLInputElement>(null);
  const [focusSearch, setFocusSearch] = useState(false);

  useEffect(() => setDrawer(false), [path]);

  // Press / anywhere outside a text field to search the guides.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      const typing = t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable);
      if (e.key !== "/" || typing || e.metaKey || e.ctrlKey || e.altKey) return;
      e.preventDefault();
      if (window.matchMedia("(min-width: 1024px)").matches) setOpen(true);
      else setDrawer(true);
      setFocusSearch(true);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [setOpen]);
  useEffect(() => {
    if (!focusSearch) return;
    (drawer ? drawerSearch : wideSearch).current?.focus();
    setFocusSearch(false);
  }, [focusSearch, drawer, open]);

  const openWide = () => {
    setOpen(!open);
    if (!open) setFocusSearch(true);
  };

  return (
    <div className="min-h-screen lg:flex">
      <aside
        className={`hidden shrink-0 border-r border-edge bg-surface transition-[width] duration-200 lg:block ${open ? "w-[256px]" : "w-[76px]"}`}
      >
        <div className="sticky top-0 h-screen">
          <Sidebar
            me={me}
            open={open}
            onToggle={openWide}
            onSignOut={onSignOut}
            onGo={() => undefined}
            theme={theme}
            onTheme={setTheme}
            menu={menu}
            search={wideSearch}
          />
        </div>
      </aside>

      <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-edge bg-surface px-4 lg:hidden">
        <Brand />
        <div className="flex items-center gap-1 text-ink-muted">
          {isAdmin && (
            <a
              href="/alerts"
              onClick={(e) => {
                e.preventDefault();
                navigate("/alerts");
              }}
              className="relative rounded-full p-2 hover:text-ink"
              aria-label={menu.alertCount ? `${menu.alertCount} active alerts` : "Alerts"}
            >
              <BellRing size={20} aria-hidden />
              {menu.alertCount > 0 && (
                <span className="absolute right-1 top-1 h-2 w-2 rounded-full bg-red ring-2 ring-surface" aria-hidden />
              )}
            </a>
          )}
          <button
            type="button"
            className="rounded-full p-2 hover:text-ink"
            aria-label="Open the menu"
            aria-expanded={drawer}
            onClick={() => setDrawer(true)}
          >
            <Menu size={22} aria-hidden />
          </button>
        </div>
      </header>

      {drawer && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="Menu">
          <div className="absolute inset-0 bg-ink/30" onMouseDown={() => setDrawer(false)} />
          <div className="absolute inset-y-0 left-0 w-[280px] max-w-[85vw] border-r border-edge bg-surface">
            <button
              type="button"
              className="absolute right-3 top-6 z-10 rounded-full p-2 text-ink-faint hover:bg-surface-muted hover:text-ink"
              aria-label="Close the menu"
              onClick={() => setDrawer(false)}
            >
              <X size={18} aria-hidden />
            </button>
            <Sidebar
              me={me}
              open
              onSignOut={onSignOut}
              onGo={() => setDrawer(false)}
              theme={theme}
              onTheme={setTheme}
              menu={menu}
              search={drawerSearch}
            />
          </div>
        </div>
      )}

      <main className={`min-w-0 flex-1 px-4 py-6 sm:px-6 lg:px-10 lg:py-9 ${help.article ? "lg:mr-[440px]" : ""}`}>
        <div className="mx-auto max-w-[1360px]">
          {banner && <div className="mb-6">{banner}</div>}
          {children}
        </div>
      </main>
    </div>
  );
}
