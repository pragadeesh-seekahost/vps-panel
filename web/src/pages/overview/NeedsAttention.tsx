import { useQuery } from "@tanstack/react-query";
import { BellRing, ChevronRight } from "lucide-react";
import { api, Me } from "../../api";
import { Badge, Card } from "../../components/ui";
import { navigate } from "../../router";

type Attention = {
  tone: "red" | "amber";
  text: string;
  detail?: string;
  to: string;
};

export function NeedsAttention({ me, className }: { me: Me; className?: string }) {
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
      tone: "red",
      text: "The panel does not support this system",
      detail: `${info.data.platform_error}. Websites keep running, but the panel cannot install or change anything until the system is supported.`,
      to: "/help",
    });
  for (const a of alerts.data?.active ?? []) {
    items.push({
      tone: a.severity === "critical" ? "red" : "amber",
      text: a.rule,
      detail: a.message || a.subject,
      to: "/alerts",
    });
  }
  for (const site of sites.data?.sites ?? []) {
    if (site.state === "error")
      items.push({
        tone: "red",
        text: `${site.display_domain} has a problem`,
        detail: "Open the website to see what failed and try again.",
        to: `/sites/${site.id}`,
      });
    if (site.ssl_state === "error")
      items.push({
        tone: "red",
        text: `HTTPS failed for ${site.display_domain}`,
        detail: site.ssl_error,
        to: `/sites/${site.id}`,
      });
    else if (site.ssl_expires && site.ssl_state === "active") {
      const days = Math.floor((new Date(site.ssl_expires).getTime() - Date.now()) / 86_400_000);
      if (days < 14)
        items.push({
          tone: days < 3 ? "red" : "amber",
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
        tone: "amber",
        text: "No scheduled backups",
        detail: "Set up a backup plan so a mistake or a failed disk cannot cost you your websites.",
        to: "/backups",
      });
    else if (last && (last.state === "failed" || last.state === "partial"))
      items.push({
        tone: "red",
        text: last.state === "failed" ? "The last backup failed" : "The last backup partly failed",
        detail: last.title,
        to: "/backups",
      });
  }
  for (const c of (sec.data?.checks ?? []).filter((c) => c.status === "fail").slice(0, 4)) {
    items.push({ tone: "red", text: c.detail || c.title, to: "/security" });
  }
  if (upd.data?.status.available)
    items.push({
      tone: upd.data.status.forced ? "red" : "amber",
      text: `Panel update ${upd.data.status.latest ?? ""} is ready`,
      to: "/updates",
    });
  if (!me.user.totp_enabled)
    items.push({
      tone: "red",
      text: "Two-step login is off",
      to: "/settings/security",
    });
  else if (me.recovery_codes_left <= 2)
    items.push({
      tone: "amber",
      text: `Only ${me.recovery_codes_left} recovery code${me.recovery_codes_left === 1 ? "" : "s"} left`,
      detail: "Create new ones so you can still sign in if you lose your phone.",
      to: "/settings/security",
    });
  if (verify.data && !verify.data.ok)
    items.push({
      tone: "red",
      text: "The activity log was changed",
      detail: `Entry #${verify.data.broken_at} does not match the record.`,
      to: "/activity",
    });
  if (repair.data) {
    const drifted = repair.data.sites;
    const first = drifted[0];
    if (first)
      items.push({
        tone: "red",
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
        tone: "amber",
        text: "The last repair of the server could not fix everything",
        detail: last.error,
        to: "/sites",
      });
  }
  items.sort((a, b) => (a.tone === b.tone ? 0 : a.tone === "red" ? -1 : 1));

  const loading = [alerts, sec, bk, sites, upd, ...(admin ? [repair] : [])].some((q) => q.isLoading);
  return (
    <Card
      title="Needs attention"
      icon={<BellRing />}
      follow
      wash="warm"
      className={className}
      actions={!loading && <Badge tone={items.length ? "red" : "green"}>{items.length || "All clear"}</Badge>}
    >
      {loading ? (
        <p className="text-sm text-ink-muted">Checking the server…</p>
      ) : items.length === 0 ? (
        <p className="text-sm text-ink-muted">
          No alerts, security problems, failed backups or expiring certificates. Two-step login is on and the activity
          log checks out.
        </p>
      ) : (
        <ul className="-mx-2 space-y-1">
          {items.map((it, i) => (
            <li key={i}>
              <button
                type="button"
                onClick={() => navigate(it.to)}
                className="flex w-full gap-3 rounded-xl px-2 py-3 text-left hover:bg-surface-muted"
              >
                <span
                  className={`w-[3px] shrink-0 self-stretch rounded-full ${it.tone === "red" ? "bg-red" : "bg-amber"}`}
                  aria-hidden
                />
                <span className="min-w-0 flex-1">
                  <span className="block text-sm font-medium text-ink [overflow-wrap:anywhere]">{it.text}</span>
                  {it.detail && (
                    <span className="mt-1 line-clamp-2 block text-xs text-ink-muted [overflow-wrap:anywhere]">
                      {it.detail}
                    </span>
                  )}
                </span>
                <ChevronRight size={16} className="mt-0.5 shrink-0 text-ink-faint" aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
