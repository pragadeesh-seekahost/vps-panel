import { Eye } from "lucide-react";
import { Brand } from "../Shell";

function Input({ label, type = "text", value, focus }: { label: string; type?: string; value?: string; focus?: boolean }) {
  return (
    <label className="block">
      <span className="text-sm font-medium text-ink">{label}</span>
      <span
        className={`mt-2 flex h-12 items-center rounded-control border bg-surface px-4 text-sm ${
          focus ? "border-brand ring-4 ring-brand/15" : "border-line-strong"
        }`}
      >
        <span className="flex-1 text-ink">{type === "password" ? "•".repeat(value?.length ?? 0) : value}</span>
        {type === "password" && <Eye size={18} className="text-ink-faint" />}
      </span>
    </label>
  );
}

/** Sign in: one white card on the grey page, the logo above it and the recovery hint below. */
export default function SignIn() {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-canvas px-4 py-12">
      <Brand />
      <section className="mt-10 w-full max-w-[440px] rounded-[20px] border border-line bg-surface px-6 py-10 shadow-card sm:px-10">
        <h1 className="text-xl font-semibold">Sign in</h1>
        <p className="mt-1.5 text-sm text-ink-muted">to manage web-lon-1</p>
        <form className="mt-8 space-y-6">
          <Input label="Email" value="priya@seekahost.example" focus />
          <Input label="Password" type="password" value="hunter2hunter" />
          <button type="button" className="h-12 w-full rounded-full bg-brand text-sm font-medium text-white hover:bg-brand-strong">
            Continue
          </button>
        </form>
      </section>
      <p className="mt-8 max-w-[440px] text-center text-sm text-ink-muted">
        Locked out? On the server, run <code className="whitespace-nowrap font-mono text-[13px] text-ink">sudo skpanel admin reset-password</code>
      </p>
    </main>
  );
}
