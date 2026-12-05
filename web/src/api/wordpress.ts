import { request } from "./client";
import type { Job, JobStarted } from "./system";

export interface WPItem {
  name: string;
  title: string;
  status: string;
  version: string;
  update: string;
  update_version: string;
  auto_update?: string;
}

export interface WPStatus {
  installed: boolean;
  managed: boolean;
  app?: { kind: string; admin_user: string; db_name: string; db_user: string; installed_at: string };
  version?: string;
  core_update?: string;
  plugins: WPItem[];
  themes: WPItem[];
  /** Why the plugin or theme list could not be read (shown empty then). */
  list_error?: string;
  maintenance: boolean;
  url?: string;
  mariadb: boolean;
  public_files?: string[];
}

export interface ChecksumReport {
  ok: boolean;
  changed: string[];
  missing: string[];
  extra: string[];
  detail?: string;
}

export interface WPIntegrity {
  core: ChecksumReport;
  plugins: ChecksumReport;
  summary: string;
}

export const wordpressApi = {
  wordpress: (site: number) => request<WPStatus>("GET", `/api/v1/sites/${site}/wordpress`),
  installWordPress: (
    site: number,
    b: { title: string; admin_user: string; admin_email: string; locale: string; replace: boolean },
  ) =>
    request<{ job: Job; admin_user: string; admin_password: string }>(
      "POST",
      `/api/v1/sites/${site}/wordpress/install`,
      b,
    ),
  updateWordPress: (site: number, b: { core?: boolean; plugins?: string[]; themes?: string[] }) =>
    request<JobStarted>("POST", `/api/v1/sites/${site}/wordpress/update`, b),
  verifyWordPress: (site: number) => request<WPIntegrity>("POST", `/api/v1/sites/${site}/wordpress/verify`),
  wordpressLogin: (site: number) => request<{ url: string }>("POST", `/api/v1/sites/${site}/wordpress/login`),
  resetWordPressPassword: (site: number) =>
    request<{ user: string; password: string }>("POST", `/api/v1/sites/${site}/wordpress/reset-password`),
  wordpressSettings: (site: number, b: { maintenance?: boolean; plugin_auto_updates?: boolean; https?: boolean }) =>
    request<undefined>("PUT", `/api/v1/sites/${site}/wordpress/settings`, b),
  uninstallWordPress: (site: number, confirm: string) =>
    request<JobStarted>("POST", `/api/v1/sites/${site}/wordpress/uninstall`, { confirm }),
};
