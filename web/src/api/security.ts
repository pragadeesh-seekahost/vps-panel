import { request } from "./client";
import type { Job, JobStarted } from "./system";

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
  /** The keys in root's authorized_keys. */
  root_keys: { type: string; fingerprint: string; comment?: string; bits?: number }[];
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
  /** Banned now; until is when the ban ends, missing for a ban that lasts until someone lifts it. */
  banned: { ip: string; until?: string }[];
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
  source: "scan" | "upload" | "watch";
  first_seen: string;
  last_seen: string;
}

export interface MalwareSchedule {
  enabled: boolean;
  hour: number;
}

export interface MalwareStatus {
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

export const securityApi = {
  security: () => request<SecurityOverview>("GET", "/api/v1/security"),
  securityFix: (id: string) => request<FixResult>("POST", `/api/v1/security/fix/${encodeURIComponent(id)}`),
  securityInstall: (tool: "ufw" | "fail2ban" | "clamav") =>
    request<JobStarted>("POST", `/api/v1/security/install/${tool}`),
  securityUpdates: (action: "auto_on" | "auto_off" | "install") =>
    request<JobStarted | undefined>("POST", "/api/v1/security/updates", { action }),
  firewall: () => request<FirewallStatus>("GET", "/api/v1/firewall"),
  firewallChange: (c: FirewallChange) => request<FirewallChangeResult>("POST", "/api/v1/firewall/change", c),
  firewallConfirm: (id: string) => request<undefined>("POST", "/api/v1/firewall/confirm", { id }),
  fail2ban: () => request<Fail2banStatus>("GET", "/api/v1/fail2ban"),
  fail2banApply: (s: Fail2banSettings) => request<undefined>("PUT", "/api/v1/fail2ban", s),
  fail2banUnban: (jail: string, ip: string) => request<undefined>("POST", "/api/v1/fail2ban/unban", { jail, ip }),
  sshServer: () => request<SSHDStatus>("GET", "/api/v1/ssh-server"),
  sshServerApply: (settings: SSHDSettings, force = false) =>
    request<undefined>("PUT", "/api/v1/ssh-server", { settings, force }),
  malware: () => request<MalwareStatus>("GET", "/api/v1/malware"),
  malwareScan: (siteId = 0) => request<JobStarted>("POST", "/api/v1/malware/scan", { site_id: siteId }),
  malwareSchedule: (s: MalwareSchedule) => request<MalwareSchedule>("PUT", "/api/v1/malware/schedule", s),
  malwareAct: (id: number, action: "quarantine" | "delete" | "ignore" | "restore" | "purge" | "reopen") =>
    request<MalwareFinding>("POST", `/api/v1/malware/findings/${id}/${action}`),
  malwareRecent: (site: number, days: number) =>
    request<{ files: RecentFile[]; truncated: boolean }>("GET", `/api/v1/malware/recent?site=${site}&days=${days}`),
};
