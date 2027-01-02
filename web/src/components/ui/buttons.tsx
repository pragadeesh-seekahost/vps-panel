import { ButtonHTMLAttributes, ReactNode } from "react";

type Variant = "primary" | "secondary" | "ghost" | "danger";

const variants: Record<Variant, string> = {
  primary: "bg-accent text-white enabled:hover:brightness-110",
  secondary: "border border-line-strong bg-surface text-ink hover:bg-surface-muted",
  ghost: "text-brand-strong hover:bg-brand-soft",
  danger: "border border-red/30 bg-surface text-red hover:bg-red-soft",
};

export function Button({
  variant = "primary",
  size = "md",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: "sm" | "md" }) {
  const sizing = size === "sm" ? "h-8 px-3 text-xs" : "h-10 px-4 text-sm";
  return (
    <button
      type="button"
      {...props}
      className={`inline-flex shrink-0 items-center justify-center gap-2 whitespace-nowrap rounded-full font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-45 ${sizing} ${variants[variant]} ${className}`}
    />
  );
}

/** A small blue text action inside a list row or table cell. */
export function LinkButton({
  tone = "brand",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { tone?: "brand" | "red" }) {
  return (
    <button
      type="button"
      {...props}
      className={`shrink-0 whitespace-nowrap text-xs font-medium hover:underline disabled:cursor-not-allowed disabled:opacity-45 disabled:no-underline ${tone === "red" ? "text-red" : "text-brand-strong"} ${className}`}
    />
  );
}

export function IconButton({
  label,
  className = "",
  badge,
  children,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string; badge?: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      {...props}
      className={`relative inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full border border-line bg-surface text-ink-muted transition-colors hover:text-ink disabled:cursor-not-allowed disabled:opacity-45 ${className}`}
    >
      {children}
      {badge}
    </button>
  );
}
