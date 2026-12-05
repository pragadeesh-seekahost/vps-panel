import { ButtonHTMLAttributes } from "react";

export type Variant = "primary" | "secondary" | "danger" | "ghost";

export const buttonStyles: Record<Variant, string> = {
  primary: "bg-ink text-white hover:bg-ink/85 shadow-glow",
  secondary: "bg-white text-ink border border-line hover:border-line-strong",
  danger: "bg-bad text-white hover:bg-bad/90",
  ghost: "text-ink-muted hover:text-ink hover:bg-white/70",
};

export function Button({
  variant = "primary",
  size = "md",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: "sm" | "md" }) {
  const sizing = size === "sm" ? "h-8 px-3.5 text-xs" : "h-10 px-5 text-sm";
  return (
    <button
      type="button"
      {...props}
      className={`inline-flex items-center justify-center gap-2 rounded-pill font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-45 disabled:shadow-none ${sizing} ${buttonStyles[variant]} ${className}`}
    />
  );
}

export function IconButton({
  label,
  className = "",
  children,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      {...props}
      className={`inline-flex h-10 w-10 items-center justify-center rounded-pill border border-white bg-white/80 text-ink-muted shadow-card transition-colors hover:text-ink ${className}`}
    >
      {children}
    </button>
  );
}
