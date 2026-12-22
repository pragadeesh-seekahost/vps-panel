import { ReactNode } from "react";
import {
  Activity,
  ArchiveRestore,
  BellRing,
  FileText,
  Globe,
  LayoutGrid,
  LifeBuoy,
  LogOut,
  Moon,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  ScrollText,
  Search,
  Settings,
  Sun,
  ShieldCheck,
  SquareTerminal,
  UsersRound,
} from "lucide-react";
import Wordmark from "./Wordmark";

/** The SeekaDock mark: three docked bars. `inverse` draws it white, for blue backgrounds. */
export function BrandMark({ size = 30, inverse = false }: { size?: number; inverse?: boolean }) {
  const tile = inverse ? "#fff" : "rgb(var(--brand))";
  const bar = inverse ? "rgb(var(--brand))" : "#fff";
  return (
    <svg width={size} height={size} viewBox="0 0 36 36" aria-hidden>
      <rect width="36" height="36" rx="10" fill={tile} />
      <rect x="9" y="10" width="13" height="4.5" rx="2.25" fill={bar} fillOpacity="0.55" />
      <rect x="12" y="16" width="15" height="4.5" rx="2.25" fill={bar} />
      <rect x="9" y="22" width="18" height="4.5" rx="2.25" fill={bar} fillOpacity="0.8" />
    </svg>
  );
}

export function Brand() {
  return (
    <span className="flex items-center gap-2.5" role="img" aria-label="SeekaDock">
      <BrandMark />
      <Wordmark height={14} />
    </span>
  );
}

type Item = { id: string; label: string; icon: typeof Globe; count?: number; alert?: boolean };

/** The menu, in groups by what the owner is looking after. The first group has no heading. */
const groups: { heading?: string; items: Item[] }[] = [
  {
    items: [
      { id: "overview", label: "Overview", icon: LayoutGrid },
      { id: "websites", label: "Websites", icon: Globe, count: 8 },
    ],
  },
  {
    heading: "Server",
    items: [
      { id: "monitoring", label: "Monitoring", icon: Activity },
      { id: "logs", label: "Logs", icon: FileText },
      { id: "alerts", label: "Alerts", icon: BellRing, count: 2, alert: true },
      { id: "updates", label: "Updates", icon: RefreshCw },
    ],
  },
  {
    heading: "Protection",
    items: [
      { id: "security", label: "Security", icon: ShieldCheck },
      { id: "backups", label: "Backups", icon: ArchiveRestore },
    ],
  },
  {
    heading: "Team",
    items: [
      { id: "users", label: "Users", icon: UsersRound },
      { id: "activity", label: "Activity log", icon: ScrollText },
    ],
  },
];
const tools: Item[] = [
  { id: "terminal", label: "Terminal", icon: SquareTerminal },
  { id: "help", label: "Help", icon: LifeBuoy },
  { id: "account", label: "Account security", icon: Settings },
];

/** One menu line. Closed, it is just the icon, with its name as a tooltip and its count as a dot. */
function NavItem({ item, current, open }: { item: Item; current: boolean; open: boolean }) {
  const Icon = item.icon;
  return (
    <a
      href={`#${item.id}`}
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
          item.alert && <span className="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-red ring-2 ring-surface" />
        ))}
    </a>
  );
}

export type Theme = "light" | "dark";

/** Light or dark. Open: both, side by side. Closed: one button that swaps them. */
function ThemeSwitch({ theme, onChange, open }: { theme: Theme; onChange: (t: Theme) => void; open: boolean }) {
  if (!open) {
    const Next = theme === "light" ? Moon : Sun;
    return (
      <button
        onClick={() => onChange(theme === "light" ? "dark" : "light")}
        title={theme === "light" ? "Dark theme" : "Light theme"}
        aria-label={theme === "light" ? "Dark theme" : "Light theme"}
        className="mt-3 flex h-10 w-10 items-center justify-center rounded-full text-ink-muted ring-1 ring-inset ring-line hover:text-ink"
      >
        <Next size={17} />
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
          role="radio"
          aria-checked={theme === id}
          onClick={() => onChange(id)}
          className={`flex h-8 items-center justify-center gap-1.5 rounded-full text-xs font-medium ${
            theme === id ? "bg-raised text-ink shadow-card ring-1 ring-line" : "text-ink-muted hover:text-ink"
          }`}
        >
          <Icon size={14} />
          {label}
        </button>
      ))}
    </div>
  );
}

/** Who is signed in. A plain bordered card: a coloured initials disc, the email, the role, and sign out. */
function Account({ open }: { open: boolean }) {
  const disc = (
    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-gradient-to-br from-brand to-violet text-xs font-medium text-white">
      PR
    </span>
  );
  if (!open)
    return (
      <button className="mt-3" title="priya@seekahost.example, Owner" aria-label="Account">
        {disc}
      </button>
    );
  return (
    <div className="mt-3 flex items-center gap-3 rounded-2xl border border-edge px-3 py-2.5">
      {disc}
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium">priya@seekahost.example</div>
        <div className="text-xs text-ink-muted">Owner</div>
      </div>
      <button
        className="rounded-full p-1.5 text-ink-faint hover:bg-surface-muted hover:text-ink"
        aria-label="Sign out"
        title="Sign out"
      >
        <LogOut size={16} />
      </button>
    </div>
  );
}

export default function Shell({
  page,
  theme,
  onTheme,
  open,
  onOpen,
  children,
}: {
  page: string;
  theme: Theme;
  onTheme: (t: Theme) => void;
  open: boolean;
  onOpen: (open: boolean) => void;
  children: ReactNode;
}) {
  const Toggle = open ? PanelLeftClose : PanelLeftOpen;
  const toggle = (
    <button
      onClick={() => onOpen(!open)}
      title={open ? "Close the menu" : "Open the menu"}
      aria-label={open ? "Close the menu" : "Open the menu"}
      aria-expanded={open}
      className="flex h-9 w-9 items-center justify-center rounded-full text-ink-faint hover:bg-surface-muted hover:text-ink"
    >
      <Toggle size={18} />
    </button>
  );
  return (
    <div className="min-h-screen lg:flex">
      <aside
        className={`hidden shrink-0 border-r border-edge bg-surface transition-[width] duration-200 lg:block ${open ? "w-[256px]" : "w-[76px]"}`}
      >
        <div className={`sticky top-0 flex h-screen flex-col py-6 ${open ? "px-4" : "items-center px-3"}`}>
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
            <label className="mt-6 flex h-10 items-center gap-2 rounded-full bg-surface-muted px-3.5 text-sm text-ink-faint ring-1 ring-inset ring-line">
              <Search size={16} />
              <span className="flex-1">Search the guides</span>
              <kbd className="rounded-md bg-surface px-1.5 text-2xs text-ink-muted ring-1 ring-line">/</kbd>
            </label>
          ) : (
            <button
              title="Search the guides"
              aria-label="Search the guides"
              className="mt-4 flex h-10 w-10 items-center justify-center rounded-full text-ink-muted ring-1 ring-inset ring-line hover:text-ink"
            >
              <Search size={17} />
            </button>
          )}
          <nav
            className={`mt-5 min-h-0 flex-1 overflow-y-auto ${open ? "-mx-1 px-1" : "flex flex-col items-center"}`}
            aria-label="Menu"
          >
            {groups.map((g, i) => (
              <div key={i} className={i ? (open ? "mt-5" : "mt-3 border-t border-line pt-3") : ""}>
                {open && g.heading && (
                  <div className="mb-1.5 px-3.5 text-xs font-medium text-ink-faint">{g.heading}</div>
                )}
                <div className="flex flex-col gap-0.5">
                  {g.items.map((m) => (
                    <NavItem key={m.id} item={m} current={m.id === page} open={open} />
                  ))}
                </div>
              </div>
            ))}
          </nav>
          <nav className={`mt-4 flex flex-col gap-0.5 border-t border-line pt-4 ${open ? "" : "items-center"}`}>
            {tools.map((m) => (
              <NavItem key={m.id} item={m} current={m.id === page} open={open} />
            ))}
          </nav>
          <ThemeSwitch theme={theme} onChange={onTheme} open={open} />
          <Account open={open} />
        </div>
      </aside>
      <header className="sticky top-0 z-20 flex h-14 items-center justify-between border-b border-edge bg-surface px-4 lg:hidden">
        <Brand />
        <div className="flex items-center gap-1 text-ink-muted">
          <span className="relative p-2">
            <BellRing size={20} />
            <span className="absolute right-1 top-1 h-2 w-2 rounded-full bg-red ring-2 ring-surface" />
          </span>
          <span className="p-2">
            <Menu size={22} />
          </span>
        </div>
      </header>
      <main className="min-w-0 flex-1 px-4 py-6 sm:px-6 lg:px-10 lg:py-9">
        <div className="mx-auto max-w-[1360px]">{children}</div>
      </main>
    </div>
  );
}
