import { ReactNode } from "react";
import {
  Activity,
  ArchiveRestore,
  BellRing,
  FileText,
  Globe,
  LayoutGrid,
  LifeBuoy,
  Menu,
  RefreshCw,
  ScrollText,
  Search,
  Settings,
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

const main = [
  { id: "overview", label: "Overview", icon: LayoutGrid },
  { id: "websites", label: "Websites", icon: Globe, count: 8 },
  { id: "monitoring", label: "Monitoring", icon: Activity },
  { id: "logs", label: "Logs", icon: FileText },
  { id: "alerts", label: "Alerts", icon: BellRing, count: 2, alert: true },
  { id: "security", label: "Security", icon: ShieldCheck },
  { id: "backups", label: "Backups", icon: ArchiveRestore },
  { id: "users", label: "Users", icon: UsersRound },
  { id: "activity", label: "Activity log", icon: ScrollText },
  { id: "updates", label: "Updates", icon: RefreshCw },
];
const tools = [
  { id: "terminal", label: "Terminal", icon: SquareTerminal },
  { id: "help", label: "Help", icon: LifeBuoy },
  { id: "account", label: "Account security", icon: Settings },
];

function NavItem({ item, current }: { item: (typeof main)[number]; current: boolean }) {
  const Icon = item.icon;
  return (
    <a
      href={`#${item.id}`}
      className={`flex h-10 items-center gap-3 rounded-full px-3.5 text-sm transition-colors ${
        current ? "bg-brand font-medium text-white shadow-brand" : "text-ink-muted hover:bg-surface-muted hover:text-ink"
      }`}
    >
      <Icon size={18} strokeWidth={1.75} />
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

export default function Shell({ page, children }: { page: string; children: ReactNode }) {
  return (
    <div className="min-h-screen lg:flex">
      <aside className="hidden w-[248px] shrink-0 border-r border-line bg-surface lg:block">
        <div className="sticky top-0 flex h-screen flex-col px-4 py-5">
          <div className="px-2">
            <Brand />
          </div>
          <label className="mt-6 flex h-10 items-center gap-2 rounded-full bg-surface-muted px-3.5 text-sm text-ink-faint ring-1 ring-inset ring-line">
            <Search size={16} />
            <span className="flex-1">Search the guides</span>
            <kbd className="rounded-md bg-surface px-1.5 text-2xs text-ink-muted ring-1 ring-line">/</kbd>
          </label>
          <nav className="mt-5 flex flex-col gap-1">
            {main.map((m) => (
              <NavItem key={m.id} item={m} current={m.id === page} />
            ))}
          </nav>
          <nav className="mt-auto flex flex-col gap-1 border-t border-line pt-3">
            {tools.map((m) => (
              <NavItem key={m.id} item={m} current={m.id === page} />
            ))}
          </nav>
          <div className="mt-3 flex items-center gap-3 rounded-2xl bg-surface-muted px-3 py-2.5 ring-1 ring-inset ring-line">
            <span className="flex h-9 w-9 items-center justify-center rounded-full bg-violet-soft text-xs font-semibold text-violet">PR</span>
            <div className="min-w-0">
              <div className="truncate text-sm font-medium">priya@seekahost.example</div>
              <div className="text-xs text-ink-muted">Owner</div>
            </div>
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
      <main className="min-w-0 flex-1 px-4 py-6 sm:px-6 lg:px-8 lg:py-7">
        <div className="mx-auto max-w-[1320px]">{children}</div>
      </main>
    </div>
  );
}
