import { request } from "./client";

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

export const monitoringApi = {
  metrics: (range: string, series: string[]) =>
    request<MetricsResponse>(
      "GET",
      `/api/v1/metrics?range=${encodeURIComponent(range)}&series=${series.map(encodeURIComponent).join(",")}`,
    ),
  logSources: () => request<{ sources: { id: string; label: string }[] }>("GET", "/api/v1/logs/sources"),
  logs: (q: { source: string; priority: number; since: string; search: string; limit?: number; after?: string }) => {
    const p = new URLSearchParams({
      source: q.source,
      priority: String(q.priority),
      since: q.since,
      search: q.search,
      limit: String(q.limit ?? 300),
    });
    if (q.after) p.set("after", q.after);
    return request<{ entries: LogEntry[] }>("GET", `/api/v1/logs?${p.toString()}`);
  },
  alerts: () => request<{ active: AlertEvent[]; recent: AlertEvent[] }>("GET", "/api/v1/alerts"),
  alertRules: () => request<{ rules: AlertRule[] }>("GET", "/api/v1/alerts/rules"),
  updateAlertRule: (id: number, r: { enabled: boolean; threshold: number; for_seconds: number }) =>
    request<AlertRule>("PUT", `/api/v1/alerts/rules/${id}`, r),
  alertChannels: () => request<{ notifiers: AlertChannel[] }>("GET", "/api/v1/alerts/channels"),
  addAlertChannel: (c: { kind: ChannelKind; name: string; config: ChannelConfig }) =>
    request<AlertChannel>("POST", "/api/v1/alerts/channels", c),
  setAlertChannel: (id: number, enabled: boolean) =>
    request<undefined>("PUT", `/api/v1/alerts/channels/${id}`, { enabled }),
  deleteAlertChannel: (id: number) => request<undefined>("DELETE", `/api/v1/alerts/channels/${id}`),
  testAlertChannel: (id: number) => request<undefined>("POST", `/api/v1/alerts/channels/${id}/test`),
};
