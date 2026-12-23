import { request } from "./client";
import type { JobStarted } from "./system";

export type DestinationKind = "local" | "s3" | "sftp";

export interface BackupDestination {
  id: number;
  name: string;
  kind: DestinationKind;
  summary: string;
  created_at: string;
  last_check_at?: string;
  last_check_ok: boolean;
  last_check_error?: string;
  plans: number;
  /** What the backups take up there, compressed and without duplicates; measured after each run and check. */
  stored_bytes: number;
  stored_at?: string;
}

export interface DestinationInput {
  name: string;
  kind: DestinationKind;
  path: string;
  endpoint: string;
  bucket: string;
  region: string;
  access_key: string;
  secret_key: string;
  host: string;
  port: number;
  user: string;
  password: string;
}

export interface BackupRun {
  id: number;
  plan_id?: number;
  destination_id?: number;
  destination: string;
  title: string;
  origin: "manual" | "schedule" | "pre_restore";
  state: "running" | "done" | "partial" | "failed";
  job_id?: string;
  snapshots: number;
  failures: number;
  bytes: number;
  added: number;
  error?: string;
  started_at: string;
  finished_at?: string;
}

export interface BackupPlan {
  id: number;
  name: string;
  destination_id: number;
  destination: string;
  all_sites: boolean;
  site_ids: number[];
  include_system: boolean;
  frequency: "daily" | "weekly";
  weekday: number;
  hour: number;
  keep_daily: number;
  keep_weekly: number;
  keep_monthly: number;
  enabled: boolean;
  next_run?: string;
  last_run?: BackupRun;
}

export type BackupPlanInput = Omit<BackupPlan, "id" | "destination" | "next_run" | "last_run">;

export interface BackupSnapshot {
  id: string;
  time: string;
  tags: string[];
  files: number;
  bytes: number;
  added: number;
  site?: string;
  site_id?: number;
  system: boolean;
  safety: boolean;
  site_deleted?: boolean;
}

export interface BackupEntry {
  name: string;
  type: "file" | "dir" | "symlink";
  size: number;
  mtime: string;
}

export interface RestoreRequest {
  destination_id: number;
  snapshot: string;
  files: boolean;
  paths: string[];
  dbs: string[];
}

export const backupsApi = {
  backups: () =>
    request<{ destinations: BackupDestination[]; plans: BackupPlan[]; runs: BackupRun[]; time_zone: string }>(
      "GET",
      "/api/v1/backups",
    ),
  backupSSHKey: () => request<{ public_key: string }>("GET", "/api/v1/backups/ssh-key"),
  createBackupDestination: (d: DestinationInput) =>
    request<{ destination: BackupDestination; password: string; created: boolean }>(
      "POST",
      "/api/v1/backups/destinations",
      d,
    ),
  deleteBackupDestination: (id: number) => request<undefined>("DELETE", `/api/v1/backups/destinations/${id}`),
  backupDestinationPassword: (id: number) =>
    request<{ password: string }>("POST", `/api/v1/backups/destinations/${id}/password`),
  checkBackupDestination: (id: number) => request<JobStarted>("POST", `/api/v1/backups/destinations/${id}/check`),
  backupDestinationSnapshots: (id: number) =>
    request<{ snapshots: BackupSnapshot[] }>("GET", `/api/v1/backups/destinations/${id}/snapshots`),
  createBackupPlan: (p: BackupPlanInput) => request<BackupPlan>("POST", "/api/v1/backups/plans", p),
  updateBackupPlan: (id: number, p: BackupPlanInput) => request<BackupPlan>("PUT", `/api/v1/backups/plans/${id}`, p),
  deleteBackupPlan: (id: number) => request<undefined>("DELETE", `/api/v1/backups/plans/${id}`),
  runBackupPlan: (id: number) => request<JobStarted>("POST", `/api/v1/backups/plans/${id}/run`),
  siteBackupDestinations: (site: number) =>
    request<{ destinations: { id: number; name: string; kind: DestinationKind }[] }>(
      "GET",
      `/api/v1/sites/${site}/backup-destinations`,
    ),
  siteBackups: (site: number, destination: number) =>
    request<{ snapshots: BackupSnapshot[] }>("GET", `/api/v1/sites/${site}/backups?destination=${destination}`),
  siteBackupNow: (site: number, destination: number) =>
    request<JobStarted>("POST", `/api/v1/sites/${site}/backups`, { destination_id: destination }),
  siteBackupBrowse: (site: number, destination: number, snapshot: string, path: string) =>
    request<{ entries: BackupEntry[]; databases: string[] }>(
      "GET",
      `/api/v1/sites/${site}/backups/browse?destination=${destination}&snapshot=${encodeURIComponent(snapshot)}&path=${encodeURIComponent(path)}`,
    ),
  siteBackupRestore: (site: number, r: RestoreRequest) =>
    request<JobStarted>("POST", `/api/v1/sites/${site}/backups/restore`, r),
};
