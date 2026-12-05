import { request } from "./client";
import type { JobStarted } from "./system";

export type StatsRange = "today" | "7d" | "30d" | "12m";

export interface StatsCounts {
  visitors: number;
  page_views: number;
  requests: number;
  bytes: number;
  bots: number;
  s2xx: number;
  s3xx: number;
  s4xx: number;
  s5xx: number;
}

export interface StatsPoint {
  label: string; // "10:00", "2026-12-03" or "2026-12"
  visitors: number;
  page_views: number;
  requests: number;
}

export interface StatsEntry {
  key: string;
  count: number;
}

export interface SiteStats {
  range: StatsRange;
  from: string;
  to: string;
  totals: StatsCounts;
  series: StatsPoint[];
  top: { pages: StatsEntry[]; referrers: StatsEntry[]; countries: StatsEntry[]; not_found: StatsEntry[] };
  geo: boolean;
  collected_at?: string;
  since: string;
}

export interface UsageItem {
  path: string; // relative to the website's home folder
  bytes: number;
}

export interface UsageBackup {
  destination_id: number;
  name: string;
  kind: "local" | "s3" | "sftp";
  bytes: number;
  snapshots: number;
}

export interface UsageDetail {
  measured_at: string;
  files: number;
  file_count: number;
  databases: { name: string; engine: "mariadb" | "postgres"; bytes: number }[];
  backups: UsageBackup[];
  folders: UsageItem[];
  largest: UsageItem[];
  skipped: number;
  truncated?: boolean;
  problems?: string[];
}

export interface UsageSummary {
  files: number;
  databases: number;
  backups_here: number;
  backups_elsewhere: number;
  total: number; // on this server: files, databases and the backups kept here
  measured_at: string;
}

export interface UsageDay {
  day: string;
  files: number;
  databases: number;
  backups_here: number;
  backups_elsewhere: number;
}

export interface SiteUsage {
  detail: UsageDetail | null;
  summary: UsageSummary | null;
  history: UsageDay[];
}

export const statsApi = {
  siteStats: (id: number, range: StatsRange) => request<SiteStats>("GET", `/api/v1/sites/${id}/stats?range=${range}`),
  siteUsage: (id: number) => request<SiteUsage>("GET", `/api/v1/sites/${id}/usage`),
  siteUsageMeasure: (id: number) => request<JobStarted>("POST", `/api/v1/sites/${id}/usage/measure`),
};
