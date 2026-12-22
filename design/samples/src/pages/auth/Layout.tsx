import { ReactNode } from "react";
import { Eye } from "lucide-react";
import { Brand } from "../../Shell";

/** The page around every sign-in and setup screen: the logo, one white card, and an optional line below. */
export function AuthLayout({
  step,
  title,
  subtitle,
  below,
  children,
}: {
  step?: number;
  title: string;
  subtitle?: ReactNode;
  below?: ReactNode;
  children: ReactNode;
}) {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-canvas px-4 py-12">
      <Brand />
      <section className="mt-10 w-full max-w-[440px] rounded-[20px] border-card border-edge bg-surface px-6 py-10 sm:px-10">
        {step && (
          <div className="mb-6">
            <div className="flex gap-1.5" aria-hidden>
              {[1, 2, 3, 4].map((n) => (
                <span key={n} className={`h-1 flex-1 rounded-full ${n <= step ? "bg-brand" : "bg-track"}`} />
              ))}
            </div>
            <p className="mt-3 text-xs text-ink-faint">Step {step} of 4</p>
          </div>
        )}
        <h1 className="text-xl font-medium">{title}</h1>
        {subtitle && <p className="mt-1.5 text-sm text-ink-muted">{subtitle}</p>}
        <div className="mt-8">{children}</div>
      </section>
      {below && <p className="mt-8 max-w-[440px] text-center text-sm text-ink-muted">{below}</p>}
    </main>
  );
}

/** A tall form field for these screens; passwords show as dots with a reveal eye. */
export function AuthInput({
  label,
  type = "text",
  value,
  placeholder,
  hint,
  focus,
}: {
  label: string;
  type?: string;
  value?: string;
  placeholder?: string;
  hint?: string;
  focus?: boolean;
}) {
  return (
    <label className="block">
      <span className="text-sm font-medium text-ink">{label}</span>
      <span
        className={`mt-2 flex h-12 items-center rounded-control border bg-surface px-4 text-sm ${focus ? "border-brand ring-4 ring-brand/15" : "border-line-strong"}`}
      >
        <span className={`flex-1 ${value ? "text-ink" : "text-ink-faint"}`}>
          {value ? (type === "password" ? "•".repeat(value.length) : value) : placeholder}
        </span>
        {type === "password" && <Eye size={18} className="text-ink-faint" />}
      </span>
      {hint && <span className="mt-2 block text-xs text-ink-muted">{hint}</span>}
    </label>
  );
}

export function AuthButton({ children, disabled }: { children: ReactNode; disabled?: boolean }) {
  return (
    <button
      type="button"
      className={`h-12 w-full rounded-full text-sm font-medium ${disabled ? "bg-track text-ink-faint" : "bg-brand text-white hover:bg-brand/90"}`}
    >
      {children}
    </button>
  );
}

export function AuthLink({ children }: { children: ReactNode }) {
  return <button className="w-full text-center text-sm text-brand hover:underline">{children}</button>;
}

/** A note inside the card, for what the person needs to know before typing. */
export function AuthNote({ children }: { children: ReactNode }) {
  return <p className="rounded-xl bg-surface-muted px-4 py-3 text-sm text-ink-muted">{children}</p>;
}
