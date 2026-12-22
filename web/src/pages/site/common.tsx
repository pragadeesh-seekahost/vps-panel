import { useQuery } from "@tanstack/react-query";
import { api, Site, WWWMode } from "../../api";
import { Badge, Tone } from "../../components/ui";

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

/** What a site is doing now, in a word, with the colour for its badge. */
export function siteStatus(s: Site): { tone: Tone; label: string } {
  if (s.state === "error") return { tone: "red", label: "Needs attention" };
  if (s.state === "creating") return { tone: "brand", label: "Setting up" };
  if (s.state === "deleting") return { tone: "amber", label: "Deleting" };
  if (s.busy) return { tone: "brand", label: "Updating" };
  return { tone: "green", label: "Running" };
}

export function siteStateBadge(s: Site) {
  const st = siteStatus(s);
  return (
    <Badge tone={st.tone} dot>
      {st.label}
    </Badge>
  );
}

export function sslBadge(s: Site) {
  if (s.ssl_state === "active") return <Badge tone="green">HTTPS</Badge>;
  if (s.ssl_state === "pending") return <Badge tone="brand">Getting certificate</Badge>;
  if (s.ssl_state === "error") return <Badge tone="red">Certificate problem</Badge>;
  return <Badge>HTTP only</Badge>;
}

export const wwwOptions = (domain: string): { value: WWWMode; label: string }[] => {
  const d = domain.replace(/^www\./, "") || "example.com";
  return [
    { value: "apex", label: `${d} (www. redirects here)` },
    { value: "www", label: `www.${d} (${d} redirects here)` },
    { value: "off", label: `Only ${d}` },
  ];
};

/** The address the browser reached the panel on, when it is an IP address: the one a domain points to. */
export function serverAddress(): string | undefined {
  const h = window.location.hostname;
  return /^\d{1,3}(\.\d{1,3}){3}$/.test(h) ? h : undefined;
}

export function parseAliases(text: string): string[] {
  return text
    .split(/[\s,]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/** The HTTPS column of the websites list: a few words, coloured by how urgent it is. */
export function httpsSummary(s: Site): { text: string; tone: "green" | "amber" | "red" | "grey" } {
  if (s.ssl_state === "error") return { text: "Failed", tone: "red" };
  if (s.ssl_state === "pending") return { text: "Getting a certificate", tone: "grey" };
  if (s.ssl_state !== "active") return { text: "Not set up", tone: "grey" };
  if (!s.ssl_expires) return { text: "On", tone: "green" };
  const days = Math.floor((new Date(s.ssl_expires).getTime() - Date.now()) / 86_400_000);
  if (days < 0) return { text: "Expired", tone: "red" };
  if (days < 14) return { text: `Expires in ${days} day${days === 1 ? "" : "s"}`, tone: "amber" };
  return { text: s.ssl_source === "custom" ? "Own certificate" : "On, renews by itself", tone: "green" };
}

const tiles: Record<Site["kind"], [string, string]> = {
  php: ["P", "bg-violet-soft text-violet"],
  static: ["S", "bg-pink-soft text-pink"],
  node: ["N", "bg-green-soft text-green"],
  python: ["Py", "bg-amber-soft text-amber"],
};

/** A small coloured square with the site type's letter. */
export function SiteTile({ site, large = false }: { site: Site; large?: boolean }) {
  const [letter, colour] = tiles[site.kind];
  return (
    <span
      className={`flex shrink-0 items-center justify-center font-medium ${colour} ${large ? "h-11 w-11 rounded-xl text-md" : "h-9 w-9 rounded-xl text-xs"}`}
      aria-hidden
    >
      {letter}
    </span>
  );
}
