import { createContext } from "react";
import { DBEngine, DBUser } from "../../../api";

export type Shown = { title: string; items: { label: string; value: string; secret?: boolean }[] };

/** The database server the tab shows: MariaDB or PostgreSQL. */
export const EngineContext = createContext<DBEngine>("");
export const engineName = (e: DBEngine) => (e === "postgres" ? "PostgreSQL" : "MariaDB");

/** PrefixedInput shows the fixed "<slug>_" part in front of the typed name. */
export function PrefixedInput({
  label,
  prefix,
  value,
  onChange,
  hint,
  autoFocus,
}: {
  label: string;
  prefix: string;
  value: string;
  onChange: (v: string) => void;
  hint?: string;
  autoFocus?: boolean;
}) {
  return (
    <div className="space-y-1.5">
      <label className="block text-sm font-medium text-ink">
        {label}
        <div className="mt-1.5 flex h-11 overflow-hidden rounded-control border border-line bg-surface-sunken focus-within:border-accent focus-within:ring-2 focus-within:ring-accent/30">
          <span className="flex items-center border-r border-line bg-surface-raised px-3 font-mono text-sm text-ink-muted">
            {prefix}
          </span>
          <input
            className="min-w-0 flex-1 bg-transparent px-3 font-mono text-sm text-ink placeholder:text-ink-faint focus:outline-none"
            value={value}
            autoFocus={autoFocus}
            placeholder="wordpress"
            maxLength={32}
            onChange={(e) => onChange(e.target.value.toLowerCase().replace(/[^a-z0-9_]/g, ""))}
          />
        </div>
      </label>
      {hint && <p className="text-xs text-ink-faint">{hint}</p>}
    </div>
  );
}

export type Dialog =
  | { kind: "create" }
  | { kind: "import"; db: string }
  | { kind: "drop"; db: string }
  | { kind: "user"; user?: DBUser }
  | { kind: "reset"; user: DBUser }
  | { kind: "dropUser"; user: DBUser };
