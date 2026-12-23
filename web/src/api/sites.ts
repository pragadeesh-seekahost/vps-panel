import { request } from "./client";
import type { SSHMode } from "./ssh";
import type { UsageSummary } from "./stats";
import type { ConfigProblem, Job, JobStarted } from "./system";

export type WWWMode = "apex" | "www" | "off";

export type SiteKind = "php" | "static" | "node" | "python";

export interface AppInfo {
  version?: string;
  command: string;
  port: number;
  memory_mb: number;
  env_names: string[];
  static?: StaticDir[];
}

export interface StaticDir {
  path: string;
  folder: string;
}

export interface AppSettings {
  kind: "node" | "python";
  version?: string;
  command: string;
  port: number;
  memory_mb: number;
  env: Record<string, string>;
  static: StaticDir[];
}

export interface AppStatus {
  exists: boolean;
  active: string;
  enabled: boolean;
  sub: string;
  since?: string;
  memory_bytes: number;
  restarts: number;
}

export interface Site {
  id: number;
  domain: string;
  display_domain: string;
  slug: string;
  system_user: string;
  doc_root: string;
  kind: SiteKind;
  php?: string;
  www: WWWMode;
  aliases: string[];
  state: "creating" | "active" | "error" | "deleting";
  ssl_state: "none" | "pending" | "active" | "error";
  ssl_expires?: string;
  ssl_error?: string;
  ssl_hosts: string[];
  force_https: boolean;
  ssh_mode: SSHMode;
  ssh_password: boolean;
  php_settings?: PHPSettings;
  web_folder: string;
  ssl_source: "" | "letsencrypt" | "custom";
  created_at: string;
  busy: boolean;
  app?: AppInfo;
  staging_of?: number;
  redirects: Redirect[];
}

export interface Redirect {
  from: string;
  to: string;
  code: number;
}

export interface PHPSettings {
  memory_mb: number;
  upload_mb: number;
  max_execution: number;
  max_input_vars: number;
  display_errors: boolean;
}

export const sitesApi = {
  app: (site: number) =>
    request<{ app?: AppSettings; status: AppStatus; node_versions: string[]; python_versions: string[] }>(
      "GET",
      `/api/v1/sites/${site}/app`,
    ),
  updateApp: (
    site: number,
    b: { version: string; command: string; memory_mb: number; env: Record<string, string>; static: StaticDir[] },
  ) => request<JobStarted>("PUT", `/api/v1/sites/${site}/app`, b),
  appControl: (site: number, action: "start" | "stop" | "restart") =>
    request<{ status: AppStatus }>("POST", `/api/v1/sites/${site}/app/${action}`),
  appDeps: (site: number) => request<JobStarted>("POST", `/api/v1/sites/${site}/app/deps`),
  appLog: (site: number, lines = 300) =>
    request<{ lines: string[] }>("GET", `/api/v1/sites/${site}/app/log?lines=${lines}`),
  siteCheck: (site: number) => request<{ problems: ConfigProblem[] }>("GET", `/api/v1/sites/${site}/check`),
  repairSite: (site: number) => request<JobStarted>("POST", `/api/v1/sites/${site}/repair`),
  sites: () =>
    request<{ sites: Site[]; usage: Record<string, UsageSummary>; visitors: Record<string, number> }>(
      "GET",
      "/api/v1/sites",
    ),
  site: (id: number) => request<{ site: Site }>("GET", `/api/v1/sites/${id}`),
  createSite: (b: {
    domain: string;
    kind: SiteKind;
    php: string;
    node?: string;
    python?: string;
    www: WWWMode;
    aliases: string[];
  }) => request<JobStarted>("POST", "/api/v1/sites", b),
  updateSite: (
    id: number,
    b: {
      php: string;
      www: WWWMode;
      aliases: string[];
      force_https: boolean;
      php_settings?: PHPSettings;
      web_folder?: string;
    },
  ) => request<JobStarted>("PUT", `/api/v1/sites/${id}`, b),
  updateRedirects: (id: number, redirects: Redirect[]) =>
    request<JobStarted>("PUT", `/api/v1/sites/${id}/redirects`, { redirects }),
  createStaging: (id: number, domain: string) => request<JobStarted>("POST", `/api/v1/sites/${id}/staging`, { domain }),
  pushStaging: (id: number, b: { files: boolean; databases: boolean; destination_id: number }) =>
    request<JobStarted>("POST", `/api/v1/sites/${id}/staging/push`, b),
  deleteSite: (id: number, confirm: string) => request<JobStarted>("DELETE", `/api/v1/sites/${id}`, { confirm }),
  issueCert: (id: number) => request<JobStarted>("POST", `/api/v1/sites/${id}/ssl`),
  uploadCert: (
    site: number,
    b: { certificate: string; private_key: string; chain: string; allow_untrusted: boolean },
  ) =>
    request<{ job: Job; covers: string[]; missing: string[]; expires: string }>(
      "POST",
      `/api/v1/sites/${site}/ssl/upload`,
      b,
    ),
};
