import { ReactNode, useEffect, useRef, useState } from "react";
import {
  Activity,
  ArchiveRestore,
  BellRing,
  ChevronsUpDown,
  FileText,
  Globe,
  LayoutGrid,
  LifeBuoy,
  LogOut,
  Mail,
  Moon,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  ScrollText,
  Settings,
  Sun,
  ShieldCheck,
  Sparkles,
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
      { id: "email", label: "Website email", icon: Mail },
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
        current ? "bg-brand font-medium text-white" : "text-menu hover:bg-surface-muted hover:text-ink"
      }`}
    >
      <Icon
        size={18}
        strokeWidth={1.75}
        className={`shrink-0 ${current ? "" : "text-menu-icon group-hover:text-ink"}`}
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

/** Light or dark, side by side; the chosen one is raised. */
function ThemeSwitch({ theme, onChange }: { theme: Theme; onChange: (t: Theme) => void }) {
  return (
    <div
      className="grid grid-cols-2 gap-1 rounded-full bg-surface-muted p-1 ring-1 ring-inset ring-line"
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

/** One line of the account menu. */
function MenuLine({ icon: Icon, label, href }: { icon: typeof Globe; label: string; href?: string }) {
  return (
    <a
      href={href}
      role="menuitem"
      className="flex h-10 items-center gap-3 rounded-xl px-3 text-sm text-menu hover:bg-surface-muted hover:text-ink"
    >
      <Icon size={18} strokeWidth={1.75} className="shrink-0 text-menu-icon" />
      {label}
    </a>
  );
}

/**
 * Who is signed in: a coloured initials disc, the email and the role. Clicking it opens the account
 * menu above it: account security, help, the terminal, the theme and sign out.
 */
function Account({ open, theme, onTheme }: { open: boolean; theme: Theme; onTheme: (t: Theme) => void }) {
  const [shown, setShown] = useState(() => new URLSearchParams(location.search).get("menu") === "open");
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!shown) return;
    const away = (e: MouseEvent) => box.current && !box.current.contains(e.target as Node) && setShown(false);
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setShown(false);
    document.addEventListener("mousedown", away);
    document.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("mousedown", away);
      document.removeEventListener("keydown", esc);
    };
  }, [shown]);
  const disc = (
    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-gradient-to-br from-brand to-violet text-xs font-medium text-white">
      PR
    </span>
  );
  return (
    <div ref={box} className="relative mt-4">
      {shown && (
        <div
          role="menu"
          aria-label="Account"
          className={`absolute bottom-full z-30 mb-2 rounded-2xl border border-edge bg-raised p-2 shadow-pop ${open ? "inset-x-0" : "left-0 w-[232px]"}`}
        >
          <MenuLine icon={Settings} label="Account security" href="#account" />
          <MenuLine icon={LifeBuoy} label="Help" href="#help" />
          <MenuLine icon={SquareTerminal} label="Terminal" href="#terminal" />
          <div className="my-2 border-t border-line" />
          <div className="px-1 pb-1">
            <ThemeSwitch theme={theme} onChange={onTheme} />
          </div>
          <div className="my-2 border-t border-line" />
          <MenuLine icon={LogOut} label="Sign out" />
        </div>
      )}
      <button
        onClick={() => setShown(!shown)}
        aria-haspopup="menu"
        aria-expanded={shown}
        title={open ? undefined : "priya@seekahost.example, Owner"}
        aria-label={open ? undefined : "Account"}
        className={
          open
            ? `flex w-full items-center gap-3 rounded-2xl border px-3 py-2.5 text-left transition-colors hover:bg-surface-muted ${shown ? "border-line-strong bg-surface-muted" : "border-edge"}`
            : "rounded-full"
        }
      >
        {disc}
        {open && (
          <>
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-medium">priya@seekahost.example</span>
              <span className="block text-xs text-ink-muted">Owner</span>
            </span>
            <ChevronsUpDown size={16} className="shrink-0 text-menu-icon" />
          </>
        )}
      </button>
    </div>
  );
}

/**
 * The guide search, floating at the bottom centre of every page. Scrolling down shrinks it to a small
 * sparkle; scrolling up, pointing at it or clicking it brings it back. A mint, aqua and sky-blue tint
 * sets it apart from the page.
 */
function GuideSearch({ sidebar }: { sidebar: "open" | "closed" }) {
  const [small, setSmall] = useState(() => new URLSearchParams(location.search).get("search") === "small");
  const [hover, setHover] = useState(false);
  const [focus, setFocus] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    let last = window.scrollY;
    const on = () => {
      const y = window.scrollY;
      if (Math.abs(y - last) < 8) return;
      setSmall(y > last && y > 80);
      last = y;
    };
    addEventListener("scroll", on, { passive: true });
    return () => removeEventListener("scroll", on);
  }, []);
  const big = !small || hover || focus;
  return (
    <div
      className={`pointer-events-none fixed inset-x-0 bottom-0 z-20 flex justify-center px-4 pb-5 ${sidebar === "open" ? "lg:left-[256px]" : "lg:left-[76px]"}`}
    >
      <div
        className="pointer-events-auto relative rounded-full shadow-pop transition-[width] duration-500 ease-[cubic-bezier(0.2,0.8,0.2,1)]"
        style={{ width: big ? "min(560px, 100%)" : "56px" }}
        onMouseEnter={() => setHover(true)}
        onMouseLeave={() => setHover(false)}
      >
        <label
          className={`guide-fill relative flex items-center overflow-hidden rounded-full transition-[height] duration-500 ease-[cubic-bezier(0.2,0.8,0.2,1)] ${big ? "h-[52px]" : "h-14 cursor-pointer"}`}
          onClick={() => input.current?.focus()}
        >
          <span
            className={`absolute inset-0 flex items-center justify-center transition-opacity duration-300 ${big ? "opacity-0" : "opacity-100"}`}
          >
            <Sparkles size={19} className="text-ink" />
          </span>
          <span
            className={`flex min-w-0 flex-1 items-center gap-3 pl-5 pr-2 transition-opacity duration-300 ${big ? "opacity-100 delay-150" : "pointer-events-none opacity-0"}`}
          >
            <Sparkles size={18} className="shrink-0 text-ink-muted" />
            <input
              ref={input}
              onFocus={() => setFocus(true)}
              onBlur={() => setFocus(false)}
              placeholder="Search the guides: what do you want to do?"
              aria-label="Search the help guides"
              className="min-w-0 flex-1 bg-transparent text-sm text-ink placeholder:text-ink-muted focus:outline-none"
            />
            <kbd className="hidden h-8 min-w-8 shrink-0 items-center justify-center rounded-full bg-raised/70 px-2.5 text-xs text-ink-muted ring-1 ring-inset ring-line sm:flex">
              /
            </kbd>
          </span>
        </label>
      </div>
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
      className="flex h-9 w-9 items-center justify-center rounded-full text-menu-icon hover:bg-surface-muted hover:text-ink"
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
          <nav
            className={`mt-6 min-h-0 flex-1 overflow-y-auto ${open ? "-mx-1 px-1" : "flex flex-col items-center"}`}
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
          <Account open={open} theme={theme} onTheme={onTheme} />
        </div>
      </aside>
      <header className="sticky top-0 z-20 flex h-14 items-center justify-between border-b border-edge bg-surface px-4 lg:hidden">
        <Brand />
        <div className="flex items-center gap-1 text-menu-icon">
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
        <div className="mx-auto max-w-[1360px] pb-24">{children}</div>
      </main>
      <GuideSearch sidebar={open ? "open" : "closed"} />
    </div>
  );
}
