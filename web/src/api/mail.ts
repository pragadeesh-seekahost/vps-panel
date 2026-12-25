import { request } from "./client";
import type { JobStarted } from "./system";

export type MailSecurity = "starttls" | "tls";

/** The email service every website sends through. The password is never sent back. */
export interface MailSettings {
  host: string;
  port: number;
  security: MailSecurity;
  username: string;
  password: string;
  from: string;
}

export interface MailStatus {
  enabled: boolean;
  settings?: MailSettings;
  server: { installed: boolean; foreign?: boolean; running: boolean; waiting: number };
}

export type MailEmailStatus = "sent" | "waiting" | "failed";

export interface MailEmail {
  time: string;
  /** site: a website's own user; test: the panel's test email; server: root, another account, or an app over SMTP. */
  source: "site" | "test" | "server";
  site?: string;
  site_id?: number;
  to: string;
  subject?: string;
  status: MailEmailStatus;
  reason?: string;
  detail?: string;
  updated: string;
}

export interface MailCounts {
  sent: number;
  waiting: number;
  failed: number;
}

export interface MailLog {
  emails: MailEmail[];
  day: MailCounts;
  by_site: (MailCounts & { site: string; site_id: number })[];
}

export const mailApi = {
  mail: () => request<MailStatus>("GET", "/api/v1/mail"),
  mailTurnOn: (s: MailSettings) => request<JobStarted>("PUT", "/api/v1/mail", s),
  mailTurnOff: () => request<undefined>("POST", "/api/v1/mail/off"),
  mailLog: () => request<MailLog>("GET", "/api/v1/mail/log"),
  mailTest: (to: string) => request<undefined>("POST", "/api/v1/mail/test", { to }),
  mailRetry: () => request<undefined>("POST", "/api/v1/mail/retry"),
};
