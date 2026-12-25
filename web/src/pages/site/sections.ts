import type { Site } from "../../api";

/** A website's sections, in order. App shows for app sites, WordPress for PHP sites. */
const all = [
  { id: "overview", label: "Overview" },
  { id: "app", label: "App" },
  { id: "wordpress", label: "WordPress" },
  { id: "deploy", label: "Deploy" },
  { id: "stats", label: "Stats" },
  { id: "usage", label: "Disk usage" },
  { id: "files", label: "Files" },
  { id: "databases", label: "Databases" },
  { id: "redirects", label: "Redirects" },
  { id: "cron", label: "Cron jobs" },
  { id: "access", label: "SSH & SFTP" },
  { id: "terminal", label: "Terminal" },
  { id: "backups", label: "Backups" },
  { id: "settings", label: "Settings" },
];

export function siteSections(site: Site) {
  return all
    .filter((t) => (t.id !== "app" || !!site.app) && (t.id !== "wordpress" || site.kind === "php"))
    .map((t) => ({ ...t, path: t.id === "overview" ? `/sites/${site.id}` : `/sites/${site.id}/${t.id}` }));
}

export const siteSectionIds = all.map((t) => t.id);
