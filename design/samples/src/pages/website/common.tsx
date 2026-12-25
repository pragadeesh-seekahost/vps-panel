import { ArchiveRestore, Boxes, ChevronLeft, ExternalLink } from "lucide-react";
import { Badge, Button, SectionTabs } from "../../ui";
import { kindColor, kindLetter, SampleSite } from "../../data";

/** The websites the samples show: the WordPress demo, a Node.js app for the App tab, and a site just added. */
const sites = {
  demo: {
    domain: "seekahost-demo.example",
    kind: "wordpress",
    about: "WordPress on PHP 8.3, created 8 October 2026",
    first: { label: "WordPress", href: "#website-wordpress" },
  },
  shop: {
    domain: "shop.example",
    kind: "node",
    about: "Node.js 22 app, created 21 December 2026",
    first: { label: "App", href: "#website-app" },
  },
  fresh: {
    domain: "new-shop.example",
    kind: "php",
    about: "PHP 8.3, created just now",
    first: { label: "WordPress", href: "#add-website-wordpress" },
  },
} satisfies Record<
  string,
  {
    domain: string;
    kind: SampleSite["kind"];
    about: string;
    first: { label: string; href: string };
  }
>;

export type SiteKey = keyof typeof sites;

/** A website's sections. The second one depends on the site: WordPress for a PHP site, App for an app. */
function sections(site: SiteKey) {
  return [
    { label: "Overview", href: "#website" },
    sites[site].first,
    ...(sites[site].kind === "wordpress" ? [] : [{ label: "Deploy", href: "#website-deploy" }]),
    { label: "Stats", href: "#website-stats" },
    { label: "Disk usage", href: "#website-usage" },
    { label: "Files", href: "#website-files" },
    { label: "Databases", href: "#website-databases" },
    { label: "Redirects", href: "#website-redirects" },
    { label: "Cron jobs", href: "#website-cron" },
    { label: "SSH & SFTP", href: "#website-access" },
    { label: "Terminal", href: "#website-terminal" },
    { label: "Backups", href: "#website-backups" },
    { label: "Settings", href: "#website-settings" },
  ];
}

/** The top of every website page: the way back, the site's header card and its sections. */
export function SiteTop({ site = "demo", current }: { site?: SiteKey; current: string }) {
  const s = sites[site];
  return (
    <>
      <a href="#websites" className="mb-5 inline-flex items-center gap-1 text-sm text-ink-muted hover:text-ink">
        <ChevronLeft size={16} /> Websites
      </a>
      <section className="rounded-card border-card border-edge bg-surface">
        <div className="flex flex-wrap items-center justify-between gap-6 p-6">
          <div className="flex min-w-0 items-center gap-4">
            <span
              className={`flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl text-lg font-medium ${kindColor[s.kind]}`}
            >
              {kindLetter[s.kind]}
            </span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-3">
                <h1 className="truncate text-xl font-medium">{s.domain}</h1>
                <Badge tone="green" dot>
                  Running
                </Badge>
              </div>
              <p className="mt-1 text-sm text-ink-muted">{s.about}</p>
            </div>
          </div>
          <div className="flex flex-wrap gap-3">
            <Button variant="secondary" icon={<ExternalLink size={16} />}>
              Visit website
            </Button>
            {s.kind === "wordpress" && (
              <Button variant="secondary" icon={<Boxes size={16} />}>
                WordPress admin
              </Button>
            )}
            <Button icon={<ArchiveRestore size={16} />}>Back up now</Button>
          </div>
        </div>
      </section>
      <SectionTabs items={sections(site)} current={current} />
    </>
  );
}
