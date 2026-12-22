import { InputHTMLAttributes, ReactNode, useId, useState } from "react";
import { ChevronDown, Eye, EyeOff, Search } from "lucide-react";

const box =
  "rounded-control border-card border-edge bg-surface text-sm text-ink transition-colors placeholder:text-ink-faint hover:border-line-strong focus-within:border-brand focus-within:ring-4 focus-within:ring-brand/15";

function Label({ htmlFor, children }: { htmlFor: string; children: ReactNode }) {
  return (
    <label htmlFor={htmlFor} className="mb-1.5 block text-sm text-ink-muted">
      {children}
    </label>
  );
}

function Hint({ id, error, children }: { id: string; error?: boolean; children: ReactNode }) {
  return (
    <p id={id} className={`mt-1.5 text-xs ${error ? "text-red" : "text-ink-faint"}`}>
      {children}
    </p>
  );
}

/**
 * A text field: a label above a bordered box, with an optional unit at its end and a line below.
 * `tall` is the larger field of the sign-in and setup screens; a tall password field has an eye
 * that shows what was typed.
 */
export function Field({
  label,
  hint,
  error,
  suffix,
  tall = false,
  className = "",
  type,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & {
  label: string;
  hint?: ReactNode;
  error?: string;
  suffix?: string;
  tall?: boolean;
}) {
  const id = useId();
  const [shown, setShown] = useState(false);
  const described = hint || error ? `${id}-desc` : undefined;
  const reveal = tall && type === "password";
  return (
    <div className={className}>
      {tall ? (
        <label htmlFor={id} className="mb-2 block text-sm font-medium text-ink">
          {label}
        </label>
      ) : (
        <Label htmlFor={id}>{label}</Label>
      )}
      <div
        className={`flex items-center gap-2 ${tall ? "h-12 px-4" : "h-10 px-3"} ${box} ${error ? "border-red" : ""}`}
      >
        <input
          id={id}
          type={reveal && shown ? "text" : type}
          aria-invalid={error ? true : undefined}
          aria-describedby={described}
          {...props}
          className="h-full min-w-0 flex-1 bg-transparent text-sm text-ink placeholder:text-ink-faint focus:outline-none disabled:cursor-not-allowed disabled:text-ink-faint"
        />
        {suffix && <span className="shrink-0 text-ink-faint">{suffix}</span>}
        {reveal && (
          <button
            type="button"
            onClick={() => setShown(!shown)}
            aria-label={shown ? "Hide the password" : "Show the password"}
            aria-pressed={shown}
            className="shrink-0 text-ink-faint hover:text-ink"
          >
            {shown ? <EyeOff size={18} aria-hidden /> : <Eye size={18} aria-hidden />}
          </button>
        )}
      </div>
      {(hint || error) && (
        <Hint id={described!} error={!!error}>
          {error || hint}
        </Hint>
      )}
    </div>
  );
}

/** A bare input for rows of pairs (names and values, addresses and folders), named by its aria-label. */
export function PlainInput({
  mono = false,
  className = "",
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { "aria-label": string; mono?: boolean }) {
  return (
    <input
      {...props}
      className={`h-10 min-w-0 px-3 focus:outline-none ${box} ${mono ? "font-mono" : ""} ${className}`}
    />
  );
}

/** A small choice between a few options: pills, the chosen one filled blue. */
export function Choice<T extends string>({
  value,
  options,
  onChange,
  label,
  showLabel = false,
}: {
  value: T;
  options: { value: T; label: string; disabled?: boolean }[];
  onChange: (v: T) => void;
  label: string;
  showLabel?: boolean;
}) {
  const group = (
    <div className="inline-flex flex-wrap gap-1.5" role="radiogroup" aria-label={label}>
      {options.map((o) => {
        const on = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={on}
            disabled={o.disabled}
            onClick={() => onChange(o.value)}
            className={`rounded-full px-3 py-1 text-xs transition-colors disabled:cursor-not-allowed disabled:opacity-45 ${on ? "bg-brand font-medium text-white" : "border-card border-edge text-ink-muted hover:border-line-strong hover:text-ink"}`}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
  if (!showLabel) return group;
  return (
    <div>
      <div className="mb-1.5 text-sm text-ink-muted">{label}</div>
      {group}
    </div>
  );
}

/** Larger choices, each a bordered box with a name and one line about it; the chosen one is outlined blue. */
export function OptionBoxes<T extends string>({
  value,
  options,
  onChange,
  label,
  className = "",
}: {
  value: T;
  options: { value: T; label: string; about: ReactNode; badge?: ReactNode; disabled?: boolean }[];
  onChange: (v: T) => void;
  label: string;
  className?: string;
}) {
  return (
    <div role="radiogroup" aria-label={label} className={`grid gap-3 ${className}`}>
      {options.map((o) => {
        const on = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={on}
            disabled={o.disabled}
            onClick={() => onChange(o.value)}
            className={`rounded-xl border-card bg-surface p-4 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-45 ${on ? "border-brand ring-2 ring-inset ring-brand/40" : "border-line hover:border-line-strong"}`}
          >
            <span className="flex flex-wrap items-center gap-2 text-sm font-medium text-ink">
              {o.label}
              {o.badge}
            </span>
            <span className="mt-1 block text-sm text-ink-muted">{o.about}</span>
          </button>
        );
      })}
    </div>
  );
}

export function Checkbox({
  label,
  checked,
  onChange,
  disabled,
}: {
  label: ReactNode;
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <label
      className={`flex items-center gap-2.5 text-sm text-ink ${disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer"}`}
    >
      <input
        type="checkbox"
        className="h-4 w-4 shrink-0 rounded accent-[rgb(var(--brand))]"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span>{label}</span>
    </label>
  );
}

/** An on/off switch with its label beside it. */
export function Toggle({
  label,
  checked,
  onChange,
  disabled,
  showLabel = false,
}: {
  label: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  /** Show the label beside the switch; otherwise the row around it says what it does. */
  showLabel?: boolean;
}) {
  const id = useId();
  return (
    <div className={`flex items-center gap-3 ${disabled ? "opacity-60" : ""}`}>
      <button
        id={id}
        type="button"
        role="switch"
        aria-checked={checked}
        aria-label={showLabel ? undefined : label}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className={`flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors disabled:cursor-not-allowed ${checked ? "bg-brand" : "bg-line-strong"}`}
      >
        <span
          className={`h-4 w-4 rounded-full bg-white shadow-sm transition-transform ${checked ? "translate-x-4" : ""}`}
        />
      </button>
      {showLabel && (
        <label htmlFor={id} className={`text-sm text-ink ${disabled ? "cursor-not-allowed" : "cursor-pointer"}`}>
          {label}
        </label>
      )}
    </div>
  );
}

type Option = { value: string; label: string; disabled?: boolean };

/**
 * A dropdown. In a form it has its label above, like a text field; `inline` makes it a bordered
 * pill with the label inside, for filters beside a card's title.
 */
export function Select({
  label,
  value,
  onChange,
  options,
  hint,
  inline = false,
  className = "",
  disabled,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: Option[];
  hint?: ReactNode;
  inline?: boolean;
  className?: string;
  disabled?: boolean;
}) {
  const id = useId();
  const select = (
    <select
      id={id}
      value={value}
      disabled={disabled}
      aria-describedby={hint ? `${id}-desc` : undefined}
      onChange={(e) => onChange(e.target.value)}
      className={`min-w-0 flex-1 cursor-pointer appearance-none bg-transparent pr-6 text-sm text-ink focus:outline-none disabled:cursor-not-allowed ${inline ? "font-medium" : "h-full"}`}
    >
      {options.map((o) => (
        <option key={o.value} value={o.value} disabled={o.disabled}>
          {o.label}
        </option>
      ))}
    </select>
  );
  const chevron = (
    <ChevronDown size={15} className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-ink-faint" />
  );
  if (inline) {
    return (
      <div
        className={`relative inline-flex h-10 max-w-full items-center gap-2 rounded-full border-card border-edge bg-surface pl-4 pr-3 text-sm text-ink-muted hover:border-line-strong focus-within:border-brand ${className}`}
      >
        <label htmlFor={id} className="shrink-0">
          {label}
        </label>
        {select}
        {chevron}
      </div>
    );
  }
  return (
    <div className={className}>
      <Label htmlFor={id}>{label}</Label>
      <div className={`relative flex h-10 items-center pl-3 pr-3 ${box}`}>
        {select}
        {chevron}
      </div>
      {hint && <Hint id={`${id}-desc`}>{hint}</Hint>}
    </div>
  );
}

export function TextArea({
  label,
  hint,
  value,
  onChange,
  rows = 3,
  placeholder,
  mono = false,
  className = "",
}: {
  label: string;
  hint?: ReactNode;
  value: string;
  onChange: (v: string) => void;
  rows?: number;
  placeholder?: string;
  mono?: boolean;
  className?: string;
}) {
  const id = useId();
  return (
    <div className={className}>
      <Label htmlFor={id}>{label}</Label>
      <textarea
        id={id}
        rows={rows}
        value={value}
        placeholder={placeholder}
        aria-describedby={hint ? `${id}-desc` : undefined}
        onChange={(e) => onChange(e.target.value)}
        className={`block w-full px-3 py-2.5 focus:outline-none ${box} ${mono ? "font-mono text-xs" : ""}`}
      />
      {hint && <Hint id={`${id}-desc`}>{hint}</Hint>}
    </div>
  );
}

/** A rounded search field for filtering a list. */
export function SearchBox({
  label,
  value,
  onChange,
  placeholder,
  className = "",
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  className?: string;
}) {
  return (
    <label
      className={`flex h-10 items-center gap-2 rounded-full border-card border-edge bg-surface px-3.5 text-sm focus-within:border-brand ${className}`}
    >
      <Search size={15} className="shrink-0 text-ink-faint" aria-hidden />
      <input
        type="search"
        aria-label={label}
        value={value}
        placeholder={placeholder ?? label}
        onChange={(e) => onChange(e.target.value)}
        className="h-full min-w-0 flex-1 bg-transparent text-ink placeholder:text-ink-faint focus:outline-none"
      />
    </label>
  );
}
