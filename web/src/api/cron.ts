import { request } from "./client";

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

export const cronApi = {
  cronJobs: (site: number) => request<{ jobs: CronJob[] }>("GET", `/api/v1/sites/${site}/cron`),
  addCronJob: (site: number, j: CronInput) => request<{ id: number }>("POST", `/api/v1/sites/${site}/cron`, j),
  updateCronJob: (site: number, id: number, j: CronInput) =>
    request<undefined>("PUT", `/api/v1/sites/${site}/cron/${id}`, j),
  deleteCronJob: (site: number, id: number) => request<undefined>("DELETE", `/api/v1/sites/${site}/cron/${id}`),
  runCronJob: (site: number, id: number) => request<CronRunResult>("POST", `/api/v1/sites/${site}/cron/${id}/run`),
  cronLog: (site: number, id: number) =>
    request<{ output: string; modified: number }>("GET", `/api/v1/sites/${site}/cron/${id}/log`),
  cronPreview: (schedule: string) =>
    request<{ valid: boolean; error?: string; description?: string; next?: string[] }>(
      "GET",
      `/api/v1/cron/preview?schedule=${encodeURIComponent(schedule)}`,
    ),
};
