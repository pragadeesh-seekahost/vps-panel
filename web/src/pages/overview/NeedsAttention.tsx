import { useQuery } from "@tanstack/react-query";
import { BellRing, Check, ChevronRight } from "lucide-react";
import { api, Me } from "../../api";
import { Card } from "../../components/ui";
import { navigate } from "../../router";

type Attention = {
  tone: "bad" | "warn";
  text: string;
  detail?: string;
  to: string;
};

/** Everything on the server that wants the owner's attention, worst first. */
export function useAttention(me: Me): { items: Attention[]; loading: boolean } {
  const alerts = useQuery({
    queryKey: ["alerts"],
    queryFn: api.alerts,
    refetchInterval: 30_000,
  });
  const sec = useQuery({
    queryKey: ["security"],
    queryFn: api.security,
    staleTime: 5 * 60_000,
  });
  const bk = useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    staleTime: 60_000,
  });
  const sites = useQuery({
    queryKey: ["sites"],
    queryFn: api.sites,
    staleTime: 60_000,
  });
  const upd = useQuery({
    queryKey: ["updates"],
    queryFn: api.updates,
    staleTime: 5 * 60_000,
  });
  const verify = useQuery({
    queryKey: ["audit-verify"],
    queryFn: api.auditVerify,
    staleTime: 5 * 60_000,
  });
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo });
  const admin = me.user.role === "owner" || me.user.role === "admin";
  const repair = useQuery({
    queryKey: ["repair-status"],
    queryFn: api.repairStatus,
    staleTime: 5 * 60_000,
    enabled: admin,
  });

  const items: Attention[] = [];
  if (info.data?.platform_error)
    items.push({
      tone: "bad",
      text: "The panel does not support this system",
      detail: `${info.data.platform_error}. Websites keep running, but the panel cannot install or change anything until the system is supported.`,
      to: "/help",
    });
  for (const a of alerts.data?.active ?? []) {
    items.push({
      tone: a.severity === "critical" ? "bad" : "warn",
      text: a.rule,
      detail: a.message || a.subject,
      to: "/alerts",
    });
  }
  for (const site of sites.data?.sites ?? []) {
    if (site.state === "error")
      items.push({
        tone: "bad",
        text: `${site.display_domain} has a problem`,
        detail: "Open the website to see what failed and try again.",
        to: `/sites/${site.id}`,
      });
    if (site.ssl_state === "error")
      items.push({
        tone: "bad",
        text: `HTTPS failed for ${site.display_domain}`,
        detail: site.ssl_error,
        to: `/sites/${site.id}`,
      });
    else if (site.ssl_expires && site.ssl_state === "active") {
      const days = Math.floor((new Date(site.ssl_expires).getTime() - Date.now()) / 86_400_000);
      if (days < 14)
        items.push({
          tone: days < 3 ? "bad" : "warn",
          text: `Certificate for ${site.display_domain} expires ${days <= 0 ? "today" : `in ${days} day${days === 1 ? "" : "s"}`}`,
          to: `/sites/${site.id}`,
        });
    }
  }
  if (bk.data) {
    const plans = bk.data.plans.filter((p) => p.enabled).length;
    const last = bk.data.runs.find((r) => r.origin !== "pre_restore");
    if (bk.data.destinations.length === 0 || plans === 0)
      items.push({
        tone: "warn",
        text: "No scheduled backups",
        detail: "Set up a backup plan so a mistake or a failed disk cannot cost you your websites.",
        to: "/backups",
      });
    else if (last && (last.state === "failed" || last.state === "partial"))
      items.push({
        tone: "bad",
        text: last.state === "failed" ? "The last backup failed" : "The last backup partly failed",
        detail: last.title,
        to: "/backups",
      });
  }
  for (const c of (sec.data?.checks ?? []).filter((c) => c.status === "fail").slice(0, 4)) {
    items.push({ tone: "bad", text: c.detail || c.title, to: "/security" });
  }
  if (upd.data?.status.available)
    items.push({
      tone: upd.data.status.forced ? "bad" : "warn",
      text: `Panel update ${upd.data.status.latest ?? ""} is ready`,
      to: "/updates",
    });
  if (!me.user.totp_enabled)
    items.push({
      tone: "bad",
      text: "Two-step login is off",
      to: "/settings/security",
    });
  else if (me.recovery_codes_left <= 2)
    items.push({
      tone: "warn",
      text: `Only ${me.recovery_codes_left} recovery code${me.recovery_codes_left === 1 ? "" : "s"} left`,
      detail: "Create new ones so you can still sign in if you lose your phone.",
      to: "/settings/security",
    });
  if (verify.data && !verify.data.ok)
    items.push({
      tone: "bad",
      text: "The activity log was changed",
      detail: `Entry #${verify.data.broken_at} does not match the record.`,
      to: "/activity",
    });
  if (repair.data) {
    const drifted = repair.data.sites;
    const first = drifted[0];
    if (first)
      items.push({
        tone: "bad",
        text:
          drifted.length === 1
            ? `${first.domain}'s configuration differs from its settings`
            : `${drifted.length} websites' configuration differs from their settings`,
        detail: first.problems[0]?.text,
        to: drifted.length === 1 ? `/sites/${first.id}` : "/sites",
      });
    const last = repair.data.last;
    if (last && last.state === "failed" && drifted.length === 0)
      items.push({
        tone: "warn",
        text: "The last repair of the server could not fix everything",
        detail: last.error,
        to: "/sites",
      });
  }
  items.sort((a, b) => (a.tone === b.tone ? 0 : a.tone === "bad" ? -1 : 1));

  const loading = [alerts, sec, bk, sites, upd, ...(admin ? [repair] : [])].some((q) => q.isLoading);
  return { items, loading };
}

/** What useAttention looks at, said the way it reads when none of it needs attention. */
const allClear = [
  "No active alerts",
  "Every website is working",
  "HTTPS certificates are valid",
  "Backups are running on schedule",
  "No failed security checks",
  "The panel is up to date",
  "Two-step login is on",
  "The activity log checks out",
];

export function NeedsAttention({ me }: { me: Me }) {
  const { items, loading } = useAttention(me);
  const tone = loading || items.length === 0 ? "good" : items[0]?.tone === "bad" ? "bad" : "warn";
  return (
    <Card title="Needs attention" icon={<BellRing />} tone={tone} padded={false} fill className="xl:h-[440px]">
      <div className="flex min-h-0 flex-1 flex-col px-3 pb-3 pt-2">
        {!loading && items.length === 0 ? (
          <ul aria-label="All clear" className="space-y-0.5 px-3 py-1">
            {allClear.map((text) => (
              <li key={text} className="flex items-center gap-3 py-1.5 text-sm text-ink">
                <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-good/[0.14] text-good-ink">
                  <Check size={13} strokeWidth={2.5} aria-hidden />
                </span>
                {text}
              </li>
            ))}
          </ul>
        ) : (
          <ul className="max-h-[420px] min-h-0 flex-1 overflow-y-auto xl:max-h-none">
            {items.map((it, i) => (
              <li key={i}>
                <button
                  type="button"
                  onClick={() => navigate(it.to)}
                  className="flex w-full items-start gap-3 rounded-control px-3 py-2.5 text-left transition-colors hover:bg-ink/[0.04]"
                >
                  <span
                    className={`mt-[7px] h-2 w-2 shrink-0 rounded-full ${it.tone === "bad" ? "bg-bad" : "bg-warn"}`}
                    aria-hidden
                  />
                  <span className="min-w-0 flex-1">
                    <span className="line-clamp-2 block text-sm font-medium text-ink">{it.text}</span>
                    {it.detail && <span className="mt-0.5 block truncate text-xs text-ink-muted">{it.detail}</span>}
                  </span>
                  <ChevronRight size={16} className="mt-[3px] shrink-0 text-ink-faint" aria-hidden />
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Card>
  );
}
