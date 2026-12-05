import { request, saveDownload } from "./client";
import type { Site } from "./sites";

export interface SystemInfo {
  hostname: string;
  os: string;
  kernel: string;
  arch: string;
  uptime_seconds: number;
  cpus: number;
  load: [number, number, number];
  mem_total_bytes: number;
  mem_available_bytes: number;
  disk_total_bytes: number;
  disk_free_bytes: number;
  panel_version: string;
  /** The supported system this is ("ubuntu-24.04"); empty when unsupported. */
  platform: string;
  platform_error?: string;
}

export interface ServiceStatus {
  unit: string;
  /** Cannot be stopped from the panel (stopping SSH would lock you out). */
  protected: boolean;
  description: string;
  load_state: string;
  active_state: string;
  sub_state: string;
  unit_file_state: string;
  main_pid: number;
  active_since?: string;
  /** Who stopped it from the panel, while it stays stopped. */
  stopped_by?: string;
  stopped_at?: string;
}

export interface AuditEntry {
  id: number;
  time: string;
  actor: string;
  ip: string;
  user_agent: string;
  action: string;
  target: string;
  details?: Record<string, string>;
  result: "ok" | "failed";
}

export interface AuditVerify {
  ok: boolean;
  entries: number;
  broken_at?: number;
}

export interface UpdatePolicy {
  auto: boolean;
  channel: string;
  window: string;
  pin?: string;
}

export interface UpdateEvent {
  time: string;
  from: string;
  to: string;
  result: "updated" | "rolled_back" | "failed";
  detail?: string;
}

export interface UpdateStatus {
  current: string;
  channel: string;
  latest?: string;
  available: boolean;
  forced: boolean;
  reason?: string;
  last_check?: string;
  last_error?: string;
  state: "idle" | "applying" | "updated" | "rolled_back" | "failed";
  bad_versions?: string[];
  history?: UpdateEvent[];
}

export interface UpdateInfo {
  version: string;
  status: UpdateStatus;
  policy: UpdatePolicy;
}

export interface Job {
  id: string;
  kind: string;
  target: string;
  title: string;
  state: "running" | "succeeded" | "failed" | "interrupted";
  steps: string[];
  step: number;
  log: string;
  error?: string;
  created_at: string;
  finished_at?: string;
}

export interface PackageStatus {
  installed: boolean;
  version?: string;
}

export interface PHPStatus {
  version: string;
  installed: boolean;
  package?: string;
  native: boolean;
}

export interface StackStatus {
  codename: string;
  /** The system's name ("Ubuntu 24.04 LTS"). */
  system: string;
  /** Where PHP versions the system does not ship come from ("ppa:ondrej/php"). */
  extra_php: string;
  nginx: PackageStatus;
  mariadb: PackageStatus;
  /** PostgreSQL; version is its major release ("16"). */
  postgres: PackageStatus;
  php: PHPStatus[];
  configured: boolean;
}

export interface JobStarted {
  job: Job;
  site?: Site;
}

/** One way a site's files on the server differ from its settings. */
export interface ConfigProblem {
  path: string;
  problem: "missing" | "changed" | "permissions" | "left_over" | "no_user" | "no_cert";
  /** The difference in plain words. */
  text: string;
}

export interface RepairStatus {
  /** Sites whose files differ from their settings. */
  sites: { id: number; domain: string; problems: ConfigProblem[] }[];
  /** A repair of everything is running. */
  busy: boolean;
  /** The latest repair of everything (also run after each panel update). */
  last: Job | null;
}

export const systemApi = {
  terminalReady: () => request<undefined>("POST", "/api/v1/terminal/ready"),
  supportBundle: () => saveDownload("/api/v1/support-bundle", "skpanel-support.tar.gz"),
  systemInfo: () => request<SystemInfo>("GET", "/api/v1/system/info"),
  services: () => request<{ services: ServiceStatus[] }>("GET", "/api/v1/services"),
  serviceAction: (unit: string, action: string) =>
    request<ServiceStatus>("POST", `/api/v1/services/${encodeURIComponent(unit)}/${encodeURIComponent(action)}`),
  audit: (before?: number) =>
    request<{ entries: AuditEntry[] }>("GET", `/api/v1/audit?limit=50${before ? `&before=${before}` : ""}`),
  auditVerify: () => request<AuditVerify>("GET", "/api/v1/audit/verify"),
  jobs: (limit = 50) => request<{ jobs: Job[] }>("GET", `/api/v1/jobs?limit=${limit}`),
  job: (id: string) => request<{ job: Job }>("GET", `/api/v1/jobs/${encodeURIComponent(id)}`),
  stack: () =>
    request<{ stack: StackStatus; busy: boolean; node_versions: string[]; default_node: string }>(
      "GET",
      "/api/v1/stack",
    ),
  installStack: (b: { nginx: boolean; mariadb: boolean; postgres?: boolean; php: string[] }) =>
    request<JobStarted>("POST", "/api/v1/stack/install", b),
  repairStatus: () => request<RepairStatus>("GET", "/api/v1/repair"),
  repairAll: () => request<JobStarted>("POST", "/api/v1/repair"),
  updates: () => request<UpdateInfo>("GET", "/api/v1/updates"),
  updateCheck: () => request<UpdateInfo>("POST", "/api/v1/updates/check"),
  updateApply: () => request<UpdateInfo>("POST", "/api/v1/updates/apply"),
  updatePolicy: (p: UpdatePolicy) => request<UpdateInfo>("PUT", "/api/v1/updates/policy", { ...p, pin: p.pin ?? "" }),
};
