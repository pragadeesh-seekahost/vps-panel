import { ArchiveRestore, Eye, Globe, ShieldCheck } from "lucide-react";
import { Brand, BrandMark } from "../Shell";

function Input({ label, type = "text", value, focus }: { label: string; type?: string; value?: string; focus?: boolean }) {
  return (
    <label className="block">
      <span className="text-sm font-medium text-ink">{label}</span>
      <span
        className={`mt-1.5 flex h-11 items-center rounded-control border bg-surface px-3.5 text-sm ${
          focus ? "border-brand ring-4 ring-brand/15" : "border-line-strong"
        }`}
      >
        <span className="flex-1 text-ink">{type === "password" ? "•".repeat(value?.length ?? 0) : value}</span>
        {type === "password" && <Eye size={17} className="text-ink-faint" />}
      </span>
    </label>
  );
}

export default function SignIn() {
  return (
    <main className="flex min-h-screen items-center justify-center bg-canvas p-4 sm:p-8">
      <div className="grid w-full max-w-[960px] overflow-hidden rounded-[24px] border border-line bg-surface shadow-pop md:grid-cols-2">
        <section className="relative hidden flex-col justify-between overflow-hidden bg-brand p-10 text-white md:flex">
          <div className="pointer-events-none absolute -right-24 -top-24 h-72 w-72 rounded-full bg-white/10" />
          <div className="pointer-events-none absolute -bottom-32 -left-16 h-80 w-80 rounded-full bg-white/[0.07]" />
          <div className="relative flex items-center gap-2.5">
            <BrandMark size={34} inverse />
            <span className="text-lg font-semibold">SeekaDock</span>
          </div>
          <div className="relative">
            <h2 className="text-2xl font-semibold leading-tight">Your server, in one place.</h2>
            <ul className="mt-6 space-y-4 text-sm text-white/85">
              {[
                [Globe, "Websites, databases and HTTPS certificates"],
                [ArchiveRestore, "Backups that run every night by themselves"],
                [ShieldCheck, "A firewall and login protection, already on"],
              ].map(([Icon, text], i) => {
                const I = Icon as typeof Globe;
                return (
                  <li key={i} className="flex items-center gap-3">
                    <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-white/15">
                      <I size={16} />
                    </span>
                    {text as string}
                  </li>
                );
              })}
            </ul>
          </div>
          <div className="relative rounded-2xl bg-white/10 p-4 ring-1 ring-white/20 backdrop-blur">
            <div className="flex items-center justify-between text-xs text-white/75">
              <span>web-lon-1</span>
              <span className="flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#6ee7a0]" /> Online
              </span>
            </div>
            <div className="mt-2 grid grid-cols-3 gap-3">
              {[
                ["CPU", "18%"],
                ["Memory", "35%"],
                ["Websites", "8"],
              ].map(([k, v]) => (
                <div key={k}>
                  <div className="text-2xs text-white/70">{k}</div>
                  <div className="text-lg font-semibold">{v}</div>
                </div>
              ))}
            </div>
          </div>
        </section>

        <section className="flex flex-col justify-center px-6 py-10 sm:px-12 sm:py-14">
          <div className="mb-8 md:hidden">
            <Brand />
          </div>
          <h1 className="text-xl font-semibold">Sign in</h1>
          <p className="mt-1 text-sm text-ink-muted">to manage web-lon-1</p>
          <form className="mt-8 space-y-5">
            <Input label="Email" value="priya@seekahost.example" focus />
            <Input label="Password" type="password" value="hunter2hunter" />
            <button type="button" className="h-11 w-full rounded-full bg-brand text-sm font-medium text-white shadow-brand hover:bg-brand-strong">
              Continue
            </button>
          </form>
          <div className="mt-8 rounded-xl bg-surface-muted px-4 py-3 text-xs text-ink-muted ring-1 ring-inset ring-line">
            Locked out? On the server, run <code className="font-mono text-ink">sudo skpanel admin reset-password</code>
          </div>
        </section>
      </div>
    </main>
  );
}
