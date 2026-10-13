import { useState } from "react";
import Overview from "./pages/Overview";

interface NavItem {
  id: string;
  label: string;
  phase?: number; // planned delivery phase; undefined = available now
}

const nav: NavItem[] = [
  { id: "overview", label: "Overview" },
  { id: "sites", label: "Websites", phase: 3 },
  { id: "apps", label: "One-click apps", phase: 5 },
  { id: "files", label: "Files", phase: 4 },
  { id: "databases", label: "Databases", phase: 4 },
  { id: "cron", label: "Cron jobs", phase: 4 },
  { id: "ssl", label: "SSL", phase: 3 },
  { id: "security", label: "Security", phase: 6 },
  { id: "backups", label: "Backups", phase: 7 },
  { id: "monitoring", label: "Monitoring", phase: 2 },
  { id: "logs", label: "Logs", phase: 2 },
  { id: "settings", label: "Settings", phase: 1 },
];

export default function App() {
  const [active, setActive] = useState("overview");

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <aside className="border-b border-slate-200 bg-white md:w-60 md:shrink-0 md:border-b-0 md:border-r dark:border-slate-800 dark:bg-slate-900">
        <div className="px-5 py-4 text-lg font-semibold">Server Panel</div>
        <nav aria-label="Main" className="flex gap-1 overflow-x-auto px-3 pb-3 md:flex-col md:overflow-visible">
          {nav.map((item) => {
            const disabled = item.phase !== undefined;
            const current = item.id === active;
            return (
              <button
                key={item.id}
                type="button"
                disabled={disabled}
                aria-current={current ? "page" : undefined}
                onClick={() => setActive(item.id)}
                title={disabled ? `Planned for phase ${item.phase}` : undefined}
                className={[
                  "flex shrink-0 items-center justify-between gap-2 rounded-md px-3 py-2 text-left text-sm",
                  current
                    ? "bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900"
                    : "text-slate-700 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800",
                  disabled ? "cursor-not-allowed opacity-50 hover:bg-transparent" : "",
                ].join(" ")}
              >
                <span>{item.label}</span>
                {disabled && <span className="hidden text-xs md:inline">Soon</span>}
              </button>
            );
          })}
        </nav>
      </aside>
      <main className="min-w-0 flex-1 px-4 py-6 md:px-8">
        <Overview />
      </main>
    </div>
  );
}
