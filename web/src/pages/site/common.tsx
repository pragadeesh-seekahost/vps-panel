import { useQuery } from "@tanstack/react-query";
import { api, Site, WWWMode } from "../../api";
import { Lock, LockOpen } from "lucide-react";
import { Badge } from "../../components/ui";

export function siteKindLabel(s: Site): string {
  if (s.kind === "php") return `PHP ${s.php}`;
  if (s.kind === "node") return `Node.js ${s.app?.version ?? ""} app`;
  if (s.kind === "python") return "Python app";
  return "Static site";
}

export function canonical(s: Site): string {
  return s.www === "www" ? `www.${s.display_domain}` : s.display_domain;
}

export function allHosts(s: Site): string[] {
  const h = [s.www === "www" ? `www.${s.domain}` : s.domain];
  if (s.www === "apex") h.push(`www.${s.domain}`);
  if (s.www === "www") h.push(s.domain);
  return [...h, ...s.aliases];
}

export function useSiteJobs(site?: Site) {
  return useQuery({
    queryKey: ["jobs", site?.slug],
    queryFn: () => api.jobs(100),
    enabled: !!site,
    select: (d) => d.jobs.filter((j) => j.target === `site:${site?.slug}`),
    refetchInterval: site?.busy ? 3000 : false,
  });
}

export function siteStateBadge(s: Site) {
  if (s.state === "error") return <Badge tone="bad">Needs attention</Badge>;
  if (s.state === "creating") return <Badge tone="accent">Setting up</Badge>;
  if (s.state === "deleting") return <Badge tone="warn">Deleting</Badge>;
  if (s.busy) return <Badge tone="accent">Updating</Badge>;
  return <Badge tone="good">Live</Badge>;
}

export function sslBadge(s: Site) {
  if (s.ssl_state === "active")
    return (
      <Badge tone="good">
        <Lock size={12} aria-hidden /> HTTPS
      </Badge>
    );
  if (s.ssl_state === "pending") return <Badge tone="accent">Getting certificate</Badge>;
  if (s.ssl_state === "error") return <Badge tone="bad">Certificate problem</Badge>;
  return (
    <Badge>
      <LockOpen size={12} aria-hidden /> HTTP only
    </Badge>
  );
}

export const wwwOptions = (domain: string): { value: WWWMode; label: string }[] => {
  const d = domain.replace(/^www\./, "") || "example.com";
  return [
    { value: "apex", label: `${d} (www. redirects here)` },
    { value: "www", label: `www.${d} (${d} redirects here)` },
    { value: "off", label: `Only ${d}` },
  ];
};

export function parseAliases(text: string): string[] {
  return text
    .split(/[\s,]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}
