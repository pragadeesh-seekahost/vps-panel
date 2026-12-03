// Typed client for the panel API. Types mirror internal/api, internal/auth,
// internal/audit and internal/agentproto.

export type Role = "owner" | "admin" | "site_manager" | "viewer";

export interface User {
  id: number;
  email: string;
  role: Role;
  totp_enabled: boolean;
  must_change_password?: boolean;
}

export interface UserInfo extends User {
  site_ids: number[];
  created_at: string;
  last_seen?: string;
}

export interface Me {
  user: User;
  csrf_token: string;
  recovery_codes_left: number;
  session_id: string;
}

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

export interface TOTPSetup {
  ticket: string;
  totp_secret: string;
  totp_uri: string;
  qr_code: string;
}

export interface SessionInfo {
  id: string;
  ip: string;
  user_agent: string;
  created_at: string;
  last_seen: string;
  expires_at: string;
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

export interface MetricPoint {
  t: number;
  v: number;
}

export interface MetricsResponse {
  range: string;
  step: number;
  from: number;
  to: number;
  series: Record<string, MetricPoint[]>;
  mounts: string[];
}

export interface LiveSample {
  time: string;
  values: Record<string, number>;
}

export interface LogEntry {
  time: number;
  unit: string;
  ident: string;
  priority: number;
  message: string;
  cursor: string;
}

export interface AlertRule {
  id: number;
  kind: "metric" | "service";
  name: string;
  series?: string;
  threshold: number;
  for_seconds: number;
  severity: "warning" | "critical";
  enabled: boolean;
}

export interface AlertEvent {
  id: number;
  rule_id: number;
  rule: string;
  severity: "warning" | "critical";
  subject: string;
  state: "firing" | "resolved";
  value: number;
  message: string;
  started_at: string;
  resolved_at?: string;
}

export type ChannelKind = "email" | "webhook" | "slack" | "discord" | "telegram";

export interface ChannelConfig {
  host?: string;
  port?: number;
  security?: string;
  username?: string;
  password?: string;
  from?: string;
  to?: string[];
  url?: string;
  bot_token?: string;
  chat_id?: string;
}

export interface AlertChannel {
  id: number;
  kind: ChannelKind;
  name: string;
  config: ChannelConfig;
  enabled: boolean;
  last_sent_at?: string;
  last_error?: string;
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

export type WWWMode = "apex" | "www" | "off";

export type SiteKind = "php" | "static" | "node" | "python";

/** An app's settings as listed with the site (variables' names only). */
export interface AppInfo {
  version?: string;
  command: string;
  port: number;
  memory_mb: number;
  env_names: string[];
}

/** An app's settings with its variables' values (people who may change the site). */
export interface AppSettings {
  kind: "node" | "python";
  version?: string;
  command: string;
  port: number;
  memory_mb: number;
  env: Record<string, string>;
}

export interface AppStatus {
  exists: boolean;
  active: string;
  /** False once the app was stopped in the panel. */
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
  ssl_source: "" | "letsencrypt" | "custom";
  created_at: string;
  busy: boolean;
  app?: AppInfo;
  /** The live site this one is a staging copy of. */
  staging_of?: number;
  redirects: Redirect[];
}

export interface Redirect {
  from: string;
  to: string;
  code: number;
}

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

export interface DBInfo {
  name: string;
  bytes: number;
  tables: number;
}

export interface DBUser {
  name: string;
  dbs: string[];
}

export interface DBList {
  installed: boolean;
  running: boolean;
  version?: string;
  dbs: DBInfo[];
  users: DBUser[];
}

export interface CronJob {
  id: number;
  label: string;
  schedule: string;
  description: string;
  next_run?: string;
  command: string;
  enabled: boolean;
  created_at: string;
}

export interface CronInput {
  label: string;
  schedule: string;
  command: string;
  enabled: boolean;
}

export interface CronRunResult {
  output: string;
  exit_code: number;
  duration_ms: number;
  timed_out: boolean;
}

export type SSHMode = "none" | "sftp" | "shell";

export interface SSHKey {
  id: number;
  label: string;
  type: string;
  fingerprint: string;
  comment: string;
  created_at: string;
}

export interface SSHAccess {
  mode: SSHMode;
  password_enabled: boolean;
  keys: SSHKey[];
  user: string;
  port: number;
  installed: boolean;
  start_folder: string;
}

export interface FileEntry {
  name: string;
  type: "file" | "dir" | "symlink" | "other";
  size: number;
  mode: string;
  mtime: string; // unix nanoseconds as a string (too large for a JS number)
  target?: string;
}

export interface FileContent {
  path: string;
  content: string;
  size: number;
  mtime: string;
  mode: string;
  binary: boolean;
}

export type FileOp = "mkdir" | "rename" | "copy" | "delete" | "chmod" | "extract" | "compress";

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

export interface PHPSettings {
  memory_mb: number;
  upload_mb: number;
  max_execution: number;
  max_input_vars: number;
  display_errors: boolean;
}

export interface PMAStatus {
  installed: boolean;
  ready: boolean;
  version?: string;
  latest: string;
  problem?: string;
  busy: boolean;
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

// ---- Server security (phase 6)

export type CheckStatus = "pass" | "warn" | "fail" | "na";

export interface SecurityCheck {
  id: string;
  title: string;
  status: CheckStatus;
  detail: string;
  weight: number;
  fix?: string;
  fix_label?: string;
  link?: string;
}

export interface ListeningPort {
  proto: string;
  address: string;
  port: number;
  process?: string;
  public: boolean;
}

export interface SSHSession {
  user: string;
  from: string;
  since: string;
}

export interface SSHDSettings {
  port?: number;
  permit_root_login?: "" | "yes" | "prohibit-password" | "no";
  password_auth?: "" | "yes" | "no";
}

export interface SSHDStatus {
  installed: boolean;
  port: number;
  permit_root_login: string;
  password_auth: boolean;
  root_keys: number;
  managed: SSHDSettings;
  sessions: SSHSession[];
}

export interface SecurityAudit {
  firewall_installed: boolean;
  firewall_active: boolean;
  fail2ban_installed: boolean;
  fail2ban_running: boolean;
  clamav_installed: boolean;
  clamav_signatures: boolean;
  ssh: SSHDStatus;
  auto_updates: boolean;
  pending_updates: number;
  security_updates: number;
  reboot_required: boolean;
  listening: ListeningPort[];
  world_writable: string[];
}

export interface MalwareSummary {
  open: number;
  last_scan?: string;
}

export interface SecurityOverview {
  score: number;
  checks: SecurityCheck[];
  audit: SecurityAudit;
  malware: MalwareSummary;
  checked: string;
}

export interface FirewallPending {
  id: string;
  summary: string;
  expires: number;
}

export interface FirewallRule {
  id: string;
  action: "allow" | "deny" | "reject" | "limit";
  direction: "in" | "out";
  port?: string;
  proto: string;
  from: string;
  app?: string;
  comment?: string;
  protects?: "ssh" | "panel";
  supported: boolean;
}

export interface FirewallStatus {
  installed: boolean;
  active: boolean;
  default_incoming: string;
  default_outgoing: string;
  rules: FirewallRule[];
  ssh_port: number;
  panel_port: number;
  pending?: FirewallPending;
}

export interface FirewallRuleSpec {
  action: "allow" | "deny" | "limit";
  port: string;
  proto: "tcp" | "udp" | "any";
  from: string;
  comment?: string;
}

export interface FirewallChange {
  action: "enable" | "disable" | "add" | "delete";
  rule?: FirewallRuleSpec;
  rule_id?: string;
  force?: boolean;
}

export interface FirewallChangeResult {
  added?: string[];
  pending?: FirewallPending;
}

export interface Fail2banSettings {
  ban_time: number;
  find_time: number;
  max_retry: number;
  ignore_ip: string[];
  jails: Record<string, boolean>;
}

export interface Fail2banJail {
  name: string;
  enabled: boolean;
  running: boolean;
  currently_failed: number;
  total_failed: number;
  currently_banned: number;
  total_banned: number;
  banned: string[];
}

export interface Fail2banStatus {
  installed: boolean;
  running: boolean;
  configured: boolean;
  jails: Fail2banJail[];
  settings: Fail2banSettings;
}

export interface MalwareScan {
  id: number;
  site_id: number;
  site: string;
  origin: "manual" | "schedule";
  state: "running" | "done" | "failed";
  scanned: number;
  found: number;
  official: boolean;
  error?: string;
  started_at: string;
  finished_at?: string;
}

export type FindingStatus = "open" | "quarantined" | "deleted" | "ignored" | "restored" | "gone";

export interface MalwareFinding {
  id: number;
  site_id: number;
  site: string;
  path: string;
  signature: string;
  status: FindingStatus;
  quarantined: boolean;
  /** "upload": blocked as it was uploaded through the file manager;
   *  "watch": caught by the file watcher as it arrived another way. */
  source: "scan" | "upload" | "watch";
  first_seen: string;
  last_seen: string;
}

export interface MalwareSchedule {
  enabled: boolean;
  hour: number;
}

export interface MalwareStatus {
  /** The agent's file watcher: new and changed files checked as they arrive. */
  watch: { running: boolean; sites: number; limited: boolean };
  time_zone: string;
  summary: MalwareSummary;
  schedule: MalwareSchedule;
  scans: MalwareScan[];
  findings: MalwareFinding[];
}

export interface RecentFile {
  path: string;
  size: number;
  mtime: number;
}

export interface FixResult {
  job?: Job;
  pending?: FirewallPending;
  added?: string[];
}

// ---- Backups (phase 7)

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

/** A database server: MariaDB ("") or PostgreSQL ("postgres"). */
export type DBEngine = "" | "postgres";

const engineQuery = (e: DBEngine) => (e ? `?engine=${e}` : "");

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

let csrfToken = "";
export function setCsrfToken(t: string) {
  csrfToken = t;
}

/**
 * upload sends a file as a raw body with progress reports (fetch cannot
 * report upload progress). Resolves with the parsed JSON response.
 */
export function upload<T>(path: string, file: Blob, onProgress?: (fraction: number) => void, signal?: AbortSignal): Promise<T> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", path);
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.setRequestHeader("Accept", "application/json");
    if (csrfToken) xhr.setRequestHeader("X-CSRF-Token", csrfToken);
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress?.(e.loaded / e.total);
    xhr.onerror = () => reject(new ApiError(0, "network", "The upload was interrupted. Check your connection and try again."));
    xhr.onabort = () => reject(new ApiError(0, "aborted", "Upload cancelled."));
    xhr.onload = () => {
      let data: unknown = null;
      try {
        data = xhr.responseText ? JSON.parse(xhr.responseText) : null;
      } catch {
        // not JSON
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve(data as T);
        return;
      }
      const err = (data as { error?: { code?: string; message?: string } } | null)?.error;
      const apiErr = new ApiError(xhr.status, err?.code ?? "http_error", err?.message ?? `Upload failed (${xhr.status})`);
      if (xhr.status === 401 && apiErr.code === "unauthenticated") onUnauthenticated();
      reject(apiErr);
    };
    signal?.addEventListener("abort", () => xhr.abort());
    xhr.send(file);
  });
}

// Called when the server says the session is gone, so the app can show sign-in.
let onUnauthenticated: () => void = () => {};
export function setUnauthenticatedHandler(fn: () => void) {
  onUnauthenticated = fn;
}

/**
 * Sensitive actions answer "confirm_required" when the password was last
 * entered more than a few minutes ago. The app registers a handler that asks
 * for it; the request is then sent again once.
 */
let confirmHandler: (() => Promise<boolean>) | null = null;
let pendingConfirm: Promise<boolean> | null = null;
export function setConfirmHandler(fn: (() => Promise<boolean>) | null) {
  confirmHandler = fn;
}

async function withConfirm<T>(fn: () => Promise<T>): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (!(e instanceof ApiError && e.code === "confirm_required" && confirmHandler)) throw e;
    // Several requests may need it at once: ask only once.
    pendingConfirm ??= confirmHandler().finally(() => {
      pendingConfirm = null;
    });
    if (!(await pendingConfirm)) throw e;
    return fn();
  }
}

function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  return withConfirm(() => send<T>(method, path, body));
}

/** saveDownload fetches a file (asking for the password if needed) and saves it. */
async function saveDownload(path: string, fallbackName: string): Promise<void> {
  const res = await withConfirm(async () => {
    const r = await fetch(path, { credentials: "same-origin" });
    if (!r.ok) {
      let err: { code?: string; message?: string } | undefined;
      try {
        err = ((await r.json()) as { error?: { code?: string; message?: string } }).error;
      } catch {
        // not JSON
      }
      if (r.status === 401 && err?.code === "unauthenticated") onUnauthenticated();
      throw new ApiError(r.status, err?.code ?? "http_error", err?.message ?? `Download failed (${r.status})`);
    }
    return r;
  });
  const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? fallbackName;
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30_000);
}

async function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (method !== "GET" && csrfToken) headers["X-CSRF-Token"] = csrfToken;
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
  });
  if (res.status === 204) return undefined as T;
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    // empty or non-JSON body
  }
  if (!res.ok) {
    const err = (data as { error?: { code?: string; message?: string } } | null)?.error;
    const apiErr = new ApiError(res.status, err?.code ?? "http_error", err?.message ?? `Request failed (${res.status})`);
    if (res.status === 401 && apiErr.code === "unauthenticated") onUnauthenticated();
    throw apiErr;
  }
  const maybe = data as { csrf_token?: string } | null;
  if (maybe?.csrf_token) csrfToken = maybe.csrf_token;
  return data as T;
}

type SignedIn = { user: User; csrf_token: string; recovery_codes?: string[] };

export const api = {
  status: () => request<{ claimed: boolean; root_password_claim: boolean }>("GET", "/api/v1/status"),
  me: () => request<Me>("GET", "/api/v1/auth/me"),
  app: (site: number) => request<{ app?: AppSettings; status: AppStatus; node_versions: string[] }>("GET", `/api/v1/sites/${site}/app`),
  updateApp: (site: number, b: { version: string; command: string; memory_mb: number; env: Record<string, string> }) =>
    request<JobStarted>("PUT", `/api/v1/sites/${site}/app`, b),
  appControl: (site: number, action: "start" | "stop" | "restart") => request<{ status: AppStatus }>("POST", `/api/v1/sites/${site}/app/${action}`),
  appDeps: (site: number) => request<JobStarted>("POST", `/api/v1/sites/${site}/app/deps`),
  appLog: (site: number, lines = 300) => request<{ lines: string[] }>("GET", `/api/v1/sites/${site}/app/log?lines=${lines}`),
  terminalReady: () => request<void>("POST", "/api/v1/terminal/ready"),
  supportBundle: () => saveDownload("/api/v1/support-bundle", "skpanel-support.tar.gz"),
  confirmPassword: (password: string) => send<{ confirmed_until: string }>("POST", "/api/v1/auth/confirm", { password }),

  claimStart: (proof: { code: string } | { root_password: string }) => request<TOTPSetup>("POST", "/api/v1/claim/start", proof),
  claimComplete: (b: { ticket: string; email: string; password: string; code: string }) =>
    request<SignedIn>("POST", "/api/v1/claim/complete", b),

  login: (email: string, password: string) =>
    request<{ mfa_required?: boolean; challenge?: string } & Partial<SignedIn>>("POST", "/api/v1/auth/login", { email, password }),
  mfa: (challenge: string, code: string, recovery_code: string) =>
    request<SignedIn>("POST", "/api/v1/auth/mfa", { challenge, code, recovery_code }),
  logout: () => request<void>("POST", "/api/v1/auth/logout"),

  totpSetup: () => request<TOTPSetup>("POST", "/api/v1/account/totp/setup"),
  totpConfirm: (ticket: string, code: string) =>
    request<{ recovery_codes: string[] }>("POST", "/api/v1/account/totp/confirm", { ticket, code }),

  sessions: () => request<{ sessions: SessionInfo[]; current: string }>("GET", "/api/v1/account/sessions"),
  revokeSession: (id: string) => request<void>("DELETE", `/api/v1/account/sessions/${encodeURIComponent(id)}`),
  changePassword: (current_password: string, new_password: string) =>
    request<void>("POST", "/api/v1/account/password", { current_password, new_password }),
  regenerateRecoveryCodes: (password: string) =>
    request<{ recovery_codes: string[] }>("POST", "/api/v1/account/recovery-codes", { password }),

  systemInfo: () => request<SystemInfo>("GET", "/api/v1/system/info"),
  services: () => request<{ services: ServiceStatus[] }>("GET", "/api/v1/services"),
  serviceAction: (unit: string, action: string) =>
    request<ServiceStatus>("POST", `/api/v1/services/${encodeURIComponent(unit)}/${encodeURIComponent(action)}`),

  audit: (before?: number) =>
    request<{ entries: AuditEntry[] }>("GET", `/api/v1/audit?limit=50${before ? `&before=${before}` : ""}`),
  auditVerify: () => request<AuditVerify>("GET", "/api/v1/audit/verify"),

  metrics: (range: string, series: string[]) =>
    request<MetricsResponse>("GET", `/api/v1/metrics?range=${encodeURIComponent(range)}&series=${series.map(encodeURIComponent).join(",")}`),
  logSources: () => request<{ sources: { id: string; label: string }[] }>("GET", "/api/v1/logs/sources"),
  logs: (q: { source: string; priority: number; since: string; search: string; limit?: number; after?: string }) => {
    const p = new URLSearchParams({ source: q.source, priority: String(q.priority), since: q.since, search: q.search, limit: String(q.limit ?? 300) });
    if (q.after) p.set("after", q.after);
    return request<{ entries: LogEntry[] }>("GET", `/api/v1/logs?${p.toString()}`);
  },
  alerts: () => request<{ active: AlertEvent[]; recent: AlertEvent[] }>("GET", "/api/v1/alerts"),
  alertRules: () => request<{ rules: AlertRule[] }>("GET", "/api/v1/alerts/rules"),
  updateAlertRule: (id: number, r: { enabled: boolean; threshold: number; for_seconds: number }) =>
    request<AlertRule>("PUT", `/api/v1/alerts/rules/${id}`, r),
  alertChannels: () => request<{ notifiers: AlertChannel[] }>("GET", "/api/v1/alerts/channels"),
  addAlertChannel: (c: { kind: ChannelKind; name: string; config: ChannelConfig }) => request<AlertChannel>("POST", "/api/v1/alerts/channels", c),
  deleteAlertChannel: (id: number) => request<void>("DELETE", `/api/v1/alerts/channels/${id}`),
  testAlertChannel: (id: number) => request<void>("POST", `/api/v1/alerts/channels/${id}/test`),

  jobs: (limit = 50) => request<{ jobs: Job[] }>("GET", `/api/v1/jobs?limit=${limit}`),
  job: (id: string) => request<{ job: Job }>("GET", `/api/v1/jobs/${encodeURIComponent(id)}`),
  stack: () => request<{ stack: StackStatus; busy: boolean; node_versions: string[]; default_node: string }>("GET", "/api/v1/stack"),
  installStack: (b: { nginx: boolean; mariadb: boolean; postgres?: boolean; php: string[] }) => request<JobStarted>("POST", "/api/v1/stack/install", b),
  siteCheck: (site: number) => request<{ problems: ConfigProblem[] }>("GET", `/api/v1/sites/${site}/check`),
  repairSite: (site: number) => request<JobStarted>("POST", `/api/v1/sites/${site}/repair`),
  repairStatus: () => request<RepairStatus>("GET", "/api/v1/repair"),
  repairAll: () => request<JobStarted>("POST", "/api/v1/repair"),
  sites: () => request<{ sites: Site[]; usage: Record<string, UsageSummary> }>("GET", "/api/v1/sites"),
  site: (id: number) => request<{ site: Site }>("GET", `/api/v1/sites/${id}`),
  createSite: (b: { domain: string; kind: SiteKind; php: string; node?: string; www: WWWMode; aliases: string[] }) =>
    request<JobStarted>("POST", "/api/v1/sites", b),
  updateSite: (id: number, b: { php: string; www: WWWMode; aliases: string[]; force_https: boolean; php_settings?: PHPSettings }) =>
    request<JobStarted>("PUT", `/api/v1/sites/${id}`, b),
  siteStats: (id: number, range: StatsRange) => request<SiteStats>("GET", `/api/v1/sites/${id}/stats?range=${range}`),
  siteUsage: (id: number) => request<SiteUsage>("GET", `/api/v1/sites/${id}/usage`),
  siteUsageMeasure: (id: number) => request<JobStarted>("POST", `/api/v1/sites/${id}/usage/measure`),
  updateRedirects: (id: number, redirects: Redirect[]) => request<JobStarted>("PUT", `/api/v1/sites/${id}/redirects`, { redirects }),
  createStaging: (id: number, domain: string) => request<JobStarted>("POST", `/api/v1/sites/${id}/staging`, { domain }),
  pushStaging: (id: number, b: { files: boolean; databases: boolean; destination_id: number }) => request<JobStarted>("POST", `/api/v1/sites/${id}/staging/push`, b),
  deleteSite: (id: number, confirm: string) => request<JobStarted>("DELETE", `/api/v1/sites/${id}`, { confirm }),
  issueCert: (id: number) => request<JobStarted>("POST", `/api/v1/sites/${id}/ssl`),
  uploadCert: (site: number, b: { certificate: string; private_key: string; chain: string; allow_untrusted: boolean }) =>
    request<{ job: Job; covers: string[]; missing: string[]; expires: string }>("POST", `/api/v1/sites/${site}/ssl/upload`, b),

  databases: (site: number, engine: DBEngine = "") => request<DBList>("GET", `/api/v1/sites/${site}/databases${engineQuery(engine)}`),
  createDatabase: (site: number, name: string, user: string, engine: DBEngine = "") =>
    request<{ name: string; user?: string; password?: string }>("POST", `/api/v1/sites/${site}/databases${engineQuery(engine)}`, { name, user }),
  dropDatabase: (site: number, name: string, engine: DBEngine = "") =>
    request<void>("DELETE", `/api/v1/sites/${site}/databases/${encodeURIComponent(name)}${engineQuery(engine)}`, { confirm: name }),
  createDatabaseUser: (site: number, name: string, dbs: string[], engine: DBEngine = "") =>
    request<{ name: string; password: string }>("POST", `/api/v1/sites/${site}/database-users${engineQuery(engine)}`, { name, dbs }),
  updateDatabaseUser: (site: number, name: string, b: { dbs: string[]; generate_password?: boolean }, engine: DBEngine = "") =>
    request<{ name: string; password: string }>("PUT", `/api/v1/sites/${site}/database-users/${encodeURIComponent(name)}${engineQuery(engine)}`, b),
  dropDatabaseUser: (site: number, name: string, engine: DBEngine = "") =>
    request<void>("DELETE", `/api/v1/sites/${site}/database-users/${encodeURIComponent(name)}${engineQuery(engine)}`),
  cronJobs: (site: number) => request<{ jobs: CronJob[] }>("GET", `/api/v1/sites/${site}/cron`),
  addCronJob: (site: number, j: CronInput) => request<{ id: number }>("POST", `/api/v1/sites/${site}/cron`, j),
  updateCronJob: (site: number, id: number, j: CronInput) => request<void>("PUT", `/api/v1/sites/${site}/cron/${id}`, j),
  deleteCronJob: (site: number, id: number) => request<void>("DELETE", `/api/v1/sites/${site}/cron/${id}`),
  runCronJob: (site: number, id: number) => request<CronRunResult>("POST", `/api/v1/sites/${site}/cron/${id}/run`),
  cronLog: (site: number, id: number) => request<{ output: string; modified: number }>("GET", `/api/v1/sites/${site}/cron/${id}/log`),
  cronPreview: (schedule: string) =>
    request<{ valid: boolean; error?: string; description?: string; next?: string[] }>("GET", `/api/v1/cron/preview?schedule=${encodeURIComponent(schedule)}`),
  ssh: (site: number) => request<SSHAccess>("GET", `/api/v1/sites/${site}/ssh`),
  updateSSH: (site: number, b: { mode: SSHMode; password_enabled: boolean; reset_password?: boolean }) =>
    request<{ password: string }>("PUT", `/api/v1/sites/${site}/ssh`, { reset_password: false, ...b }),
  addSSHKey: (site: number, label: string, key: string) => request<SSHKey>("POST", `/api/v1/sites/${site}/ssh/keys`, { label, key }),
  deleteSSHKey: (site: number, id: number) => request<void>("DELETE", `/api/v1/sites/${site}/ssh/keys/${id}`),
  files: (site: number, path: string) =>
    request<{ path: string; entries: FileEntry[]; truncated: boolean }>("GET", `/api/v1/sites/${site}/files?path=${encodeURIComponent(path)}`),
  fileOp: (site: number, b: { op: FileOp; path?: string; to?: string; paths?: string[]; mode?: string; overwrite?: boolean }) =>
    request<{ count?: number; entry?: FileEntry }>("POST", `/api/v1/sites/${site}/files/op`, b),
  fileContent: (site: number, path: string) => request<FileContent>("GET", `/api/v1/sites/${site}/files/content?path=${encodeURIComponent(path)}`),
  saveFile: (site: number, b: { path: string; content: string; expect_mtime?: string; create?: boolean }) =>
    request<{ entry?: FileEntry }>("PUT", `/api/v1/sites/${site}/files/content`, b),
  fileDownloadURL: (site: number, path: string) => `/api/v1/sites/${site}/files/download?path=${encodeURIComponent(path)}`,
  zipDownloadURL: (site: number, paths: string[]) => `/api/v1/sites/${site}/files/zip?${paths.map((p) => `path=${encodeURIComponent(p)}`).join("&")}`,
  uploadFile: (site: number, path: string, file: Blob, overwrite: boolean, onProgress?: (f: number) => void, signal?: AbortSignal) =>
    upload<{ entry?: FileEntry }>(`/api/v1/sites/${site}/files/upload?path=${encodeURIComponent(path)}${overwrite ? "&overwrite=1" : ""}`, file, onProgress, signal),
  users: () => request<{ users: UserInfo[] }>("GET", "/api/v1/users"),
  createUser: (b: { email: string; role: Role; site_ids: number[] }) => request<{ user: User; password: string }>("POST", "/api/v1/users", b),
  updateUser: (id: number, b: { role: Role; site_ids: number[] }) => request<void>("PUT", `/api/v1/users/${id}`, b),
  deleteUser: (id: number) => request<void>("DELETE", `/api/v1/users/${id}`),
  resetUserPassword: (id: number) => request<{ password: string }>("POST", `/api/v1/users/${id}/reset-password`),
  resetUserTOTP: (id: number) => request<void>("POST", `/api/v1/users/${id}/reset-totp`),
  wordpress: (site: number) => request<WPStatus>("GET", `/api/v1/sites/${site}/wordpress`),
  installWordPress: (site: number, b: { title: string; admin_user: string; admin_email: string; locale: string; replace: boolean }) =>
    request<{ job: Job; admin_user: string; admin_password: string }>("POST", `/api/v1/sites/${site}/wordpress/install`, b),
  updateWordPress: (site: number, b: { core?: boolean; plugins?: string[]; themes?: string[] }) => request<JobStarted>("POST", `/api/v1/sites/${site}/wordpress/update`, b),
  verifyWordPress: (site: number) => request<WPIntegrity>("POST", `/api/v1/sites/${site}/wordpress/verify`),
  wordpressLogin: (site: number) => request<{ url: string }>("POST", `/api/v1/sites/${site}/wordpress/login`),
  resetWordPressPassword: (site: number) => request<{ user: string; password: string }>("POST", `/api/v1/sites/${site}/wordpress/reset-password`),
  wordpressSettings: (site: number, b: { maintenance?: boolean; plugin_auto_updates?: boolean; https?: boolean }) =>
    request<void>("PUT", `/api/v1/sites/${site}/wordpress/settings`, b),
  uninstallWordPress: (site: number, confirm: string) => request<JobStarted>("POST", `/api/v1/sites/${site}/wordpress/uninstall`, { confirm }),
  phpMyAdmin: () => request<PMAStatus>("GET", "/api/v1/phpmyadmin"),
  phpMyAdminInstall: () => request<JobStarted>("POST", "/api/v1/phpmyadmin/install"),
  openPhpMyAdmin: (site: number, db?: string) => request<{ url: string }>("POST", `/api/v1/sites/${site}/phpmyadmin`, { db: db ?? "" }),
  databaseExportURL: (site: number, name: string, engine: DBEngine = "") =>
    `/api/v1/sites/${site}/databases/${encodeURIComponent(name)}/export${engineQuery(engine)}`,
  importDatabase: (site: number, name: string, file: File, onProgress?: (f: number) => void, engine: DBEngine = "") =>
    upload<{ bytes: number }>(`/api/v1/sites/${site}/databases/${encodeURIComponent(name)}/import${engineQuery(engine)}`, file, onProgress),

  updates: () => request<UpdateInfo>("GET", "/api/v1/updates"),
  updateCheck: () => request<UpdateInfo>("POST", "/api/v1/updates/check"),
  updateApply: () => request<UpdateInfo>("POST", "/api/v1/updates/apply"),
  updatePolicy: (p: UpdatePolicy) => request<UpdateInfo>("PUT", "/api/v1/updates/policy", { ...p, pin: p.pin ?? "" }),
  security: () => request<SecurityOverview>("GET", "/api/v1/security"),
  securityFix: (id: string) => request<FixResult>("POST", `/api/v1/security/fix/${encodeURIComponent(id)}`),
  securityInstall: (tool: "ufw" | "fail2ban" | "clamav") => request<JobStarted>("POST", `/api/v1/security/install/${tool}`),
  securityUpdates: (action: "auto_on" | "auto_off" | "install") => request<JobStarted | undefined>("POST", "/api/v1/security/updates", { action }),
  firewall: () => request<FirewallStatus>("GET", "/api/v1/firewall"),
  firewallChange: (c: FirewallChange) => request<FirewallChangeResult>("POST", "/api/v1/firewall/change", c),
  firewallConfirm: (id: string) => request<void>("POST", "/api/v1/firewall/confirm", { id }),
  fail2ban: () => request<Fail2banStatus>("GET", "/api/v1/fail2ban"),
  fail2banApply: (s: Fail2banSettings) => request<void>("PUT", "/api/v1/fail2ban", s),
  fail2banUnban: (jail: string, ip: string) => request<void>("POST", "/api/v1/fail2ban/unban", { jail, ip }),
  sshServer: () => request<SSHDStatus>("GET", "/api/v1/ssh-server"),
  sshServerApply: (settings: SSHDSettings, force = false) => request<void>("PUT", "/api/v1/ssh-server", { settings, force }),
  malware: () => request<MalwareStatus>("GET", "/api/v1/malware"),
  malwareScan: (siteId = 0) => request<JobStarted>("POST", "/api/v1/malware/scan", { site_id: siteId }),
  malwareSchedule: (s: MalwareSchedule) => request<MalwareSchedule>("PUT", "/api/v1/malware/schedule", s),
  malwareAct: (id: number, action: "quarantine" | "delete" | "ignore" | "restore" | "purge" | "reopen") =>
    request<MalwareFinding>("POST", `/api/v1/malware/findings/${id}/${action}`),
  malwareRecent: (site: number, days: number) => request<{ files: RecentFile[]; truncated: boolean }>("GET", `/api/v1/malware/recent?site=${site}&days=${days}`),
  backups: () => request<{ destinations: BackupDestination[]; plans: BackupPlan[]; runs: BackupRun[]; time_zone: string }>("GET", "/api/v1/backups"),
  backupSSHKey: () => request<{ public_key: string }>("GET", "/api/v1/backups/ssh-key"),
  createBackupDestination: (d: DestinationInput) =>
    request<{ destination: BackupDestination; password: string; created: boolean }>("POST", "/api/v1/backups/destinations", d),
  deleteBackupDestination: (id: number) => request<void>("DELETE", `/api/v1/backups/destinations/${id}`),
  backupDestinationPassword: (id: number) => request<{ password: string }>("POST", `/api/v1/backups/destinations/${id}/password`),
  checkBackupDestination: (id: number) => request<JobStarted>("POST", `/api/v1/backups/destinations/${id}/check`),
  backupDestinationSnapshots: (id: number) => request<{ snapshots: BackupSnapshot[] }>("GET", `/api/v1/backups/destinations/${id}/snapshots`),
  createBackupPlan: (p: BackupPlanInput) => request<BackupPlan>("POST", "/api/v1/backups/plans", p),
  updateBackupPlan: (id: number, p: BackupPlanInput) => request<BackupPlan>("PUT", `/api/v1/backups/plans/${id}`, p),
  deleteBackupPlan: (id: number) => request<void>("DELETE", `/api/v1/backups/plans/${id}`),
  runBackupPlan: (id: number) => request<JobStarted>("POST", `/api/v1/backups/plans/${id}/run`),
  siteBackupDestinations: (site: number) => request<{ destinations: { id: number; name: string; kind: DestinationKind }[] }>("GET", `/api/v1/sites/${site}/backup-destinations`),
  siteBackups: (site: number, destination: number) => request<{ snapshots: BackupSnapshot[] }>("GET", `/api/v1/sites/${site}/backups?destination=${destination}`),
  siteBackupNow: (site: number, destination: number) => request<JobStarted>("POST", `/api/v1/sites/${site}/backups`, { destination_id: destination }),
  siteBackupBrowse: (site: number, destination: number, snapshot: string, path: string) =>
    request<{ entries: BackupEntry[]; databases: string[] }>(
      "GET",
      `/api/v1/sites/${site}/backups/browse?destination=${destination}&snapshot=${encodeURIComponent(snapshot)}&path=${encodeURIComponent(path)}`,
    ),
  siteBackupRestore: (site: number, r: RestoreRequest) => request<JobStarted>("POST", `/api/v1/sites/${site}/backups/restore`, r),
};

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : "Something went wrong.";
}
