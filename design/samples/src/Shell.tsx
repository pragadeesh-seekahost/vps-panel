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

function NavItem({ item, current }: { item: Item; current: boolean }) {
  const Icon = item.icon;
  return (
    <a
      href={`#${item.id}`}
      aria-current={current ? "page" : undefined}
      className={`group flex h-9 items-center gap-3 rounded-full px-3.5 text-sm transition-colors ${
        current ? "bg-brand font-medium text-white" : "text-ink-muted hover:bg-surface-muted hover:text-ink"
      }`}
    >
      <Icon size={18} strokeWidth={1.75} className={current ? "" : "text-ink-faint group-hover:text-ink"} />
      <span className="flex-1">{item.label}</span>
      {item.count !== undefined && (
        <span
          className={`rounded-full px-1.5 text-2xs font-semibold ${
            current ? "bg-white/25 text-white" : item.alert ? "bg-red text-white" : "bg-surface-muted text-ink-muted ring-1 ring-inset ring-line"
          }`}
        >
          {item.count}
        </span>
      )}
    </a>
  );
}

export type Theme = "light" | "dark";

/** Light or dark, side by side; the chosen one is a raised white (or lifted grey) pill. */
function ThemeSwitch({ theme, onChange }: { theme: Theme; onChange: (t: Theme) => void }) {
  return (
    <div className="mt-4 grid grid-cols-2 gap-1 rounded-full bg-surface-muted p-1 ring-1 ring-inset ring-line" role="radiogroup" aria-label="Theme">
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
            theme === id ? "bg-surface text-ink shadow-card ring-1 ring-line" : "text-ink-muted hover:text-ink"
          }`}
        >
          <Icon size={14} />
          {label}
        </button>
      ))}
    </div>
  );
}

export default function Shell({ page, theme, onTheme, children }: { page: string; theme: Theme; onTheme: (t: Theme) => void; children: ReactNode }) {
  return (
    <div className="min-h-screen lg:flex">
      <aside className="hidden w-[256px] shrink-0 border-r border-line bg-surface lg:block">
        <div className="sticky top-0 flex h-screen flex-col px-4 py-6">
          <div className="px-2">
            <Brand />
          </div>
          <label className="mt-7 flex h-10 items-center gap-2 rounded-full bg-surface-muted px-3.5 text-sm text-ink-faint ring-1 ring-inset ring-line">
            <Search size={16} />
            <span className="flex-1">Search the guides</span>
            <kbd className="rounded-md bg-surface px-1.5 text-2xs text-ink-muted ring-1 ring-line">/</kbd>
          </label>
          <nav className="-mx-1 mt-5 min-h-0 flex-1 overflow-y-auto px-1" aria-label="Menu">
            {groups.map((g, i) => (
              <div key={i} className={i ? "mt-5" : ""}>
                {g.heading && <div className="mb-1.5 px-3.5 text-xs font-medium text-ink-faint">{g.heading}</div>}
                <div className="flex flex-col gap-0.5">
                  {g.items.map((m) => (
                    <NavItem key={m.id} item={m} current={m.id === page} />
                  ))}
                </div>
              </div>
            ))}
          </nav>
          <nav className="mt-4 flex flex-col gap-0.5 border-t border-line pt-4">
            {tools.map((m) => (
              <NavItem key={m.id} item={m} current={m.id === page} />
            ))}
          </nav>
          <ThemeSwitch theme={theme} onChange={onTheme} />
          <div className="mt-3 flex items-center gap-3 rounded-2xl bg-brand-tint px-3 py-3 ring-1 ring-inset ring-brand-soft">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-brand text-xs font-semibold text-white">PR</span>
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-medium">priya@seekahost.example</div>
              <div className="text-xs font-medium text-brand-strong">Owner</div>
            </div>
            <button className="rounded-full p-1.5 text-ink-faint hover:bg-surface hover:text-ink" aria-label="Sign out" title="Sign out">
              <LogOut size={16} />
            </button>
          </div>
        </div>
      </aside>
      <header className="sticky top-0 z-20 flex h-14 items-center justify-between border-b border-line bg-surface px-4 lg:hidden">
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
