// Typed client for the panel API. Types mirror internal/api, internal/auth,
// internal/audit and internal/agentproto.

export interface User {
  id: number;
  email: string;
  role: "owner" | "admin" | "site_manager" | "viewer";
  totp_enabled: boolean;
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
}

export interface ServiceStatus {
  unit: string;
  description: string;
  load_state: string;
  active_state: string;
  sub_state: string;
  unit_file_state: string;
  main_pid: number;
  active_since?: string;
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

// Called when the server says the session is gone, so the app can show sign-in.
let onUnauthenticated: () => void = () => {};
export function setUnauthenticatedHandler(fn: () => void) {
  onUnauthenticated = fn;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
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

  updates: () => request<UpdateInfo>("GET", "/api/v1/updates"),
  updateCheck: () => request<UpdateInfo>("POST", "/api/v1/updates/check"),
  updateApply: () => request<UpdateInfo>("POST", "/api/v1/updates/apply"),
  updatePolicy: (p: UpdatePolicy) => request<UpdateInfo>("PUT", "/api/v1/updates/policy", { ...p, pin: p.pin ?? "" }),
};

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : "Something went wrong.";
}
