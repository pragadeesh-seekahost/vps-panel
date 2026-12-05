import { request, send } from "./client";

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

export type SignedIn = { user: User; csrf_token: string; recovery_codes?: string[] };

export const accountApi = {
  status: () => request<{ claimed: boolean; root_password_claim: boolean }>("GET", "/api/v1/status"),
  me: () => request<Me>("GET", "/api/v1/auth/me"),
  confirmPassword: (password: string) =>
    send<{ confirmed_until: string }>("POST", "/api/v1/auth/confirm", { password }),
  claimStart: (proof: { code: string } | { root_password: string }) =>
    request<TOTPSetup>("POST", "/api/v1/claim/start", proof),
  claimComplete: (b: { ticket: string; email: string; password: string; code: string }) =>
    request<SignedIn>("POST", "/api/v1/claim/complete", b),
  login: (email: string, password: string) =>
    request<{ mfa_required?: boolean; challenge?: string } & Partial<SignedIn>>("POST", "/api/v1/auth/login", {
      email,
      password,
    }),
  mfa: (challenge: string, code: string, recovery_code: string) =>
    request<SignedIn>("POST", "/api/v1/auth/mfa", { challenge, code, recovery_code }),
  logout: () => request<undefined>("POST", "/api/v1/auth/logout"),
  totpSetup: () => request<TOTPSetup>("POST", "/api/v1/account/totp/setup"),
  totpConfirm: (ticket: string, code: string) =>
    request<{ recovery_codes: string[] }>("POST", "/api/v1/account/totp/confirm", { ticket, code }),
  sessions: () => request<{ sessions: SessionInfo[]; current: string }>("GET", "/api/v1/account/sessions"),
  revokeSession: (id: string) => request<undefined>("DELETE", `/api/v1/account/sessions/${encodeURIComponent(id)}`),
  changePassword: (current_password: string, new_password: string) =>
    request<undefined>("POST", "/api/v1/account/password", { current_password, new_password }),
  regenerateRecoveryCodes: (password: string) =>
    request<{ recovery_codes: string[] }>("POST", "/api/v1/account/recovery-codes", { password }),
  users: () => request<{ users: UserInfo[] }>("GET", "/api/v1/users"),
  createUser: (b: { email: string; role: Role; site_ids: number[] }) =>
    request<{ user: User; password: string }>("POST", "/api/v1/users", b),
  updateUser: (id: number, b: { role: Role; site_ids: number[] }) =>
    request<undefined>("PUT", `/api/v1/users/${id}`, b),
  deleteUser: (id: number) => request<undefined>("DELETE", `/api/v1/users/${id}`),
  resetUserPassword: (id: number) => request<{ password: string }>("POST", `/api/v1/users/${id}/reset-password`),
  resetUserTOTP: (id: number) => request<undefined>("POST", `/api/v1/users/${id}/reset-totp`),
};
