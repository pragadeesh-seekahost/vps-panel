import { request } from "./client";
import type { JobStarted } from "./system";

/** One deploy: a job that got the code and installed the packages. */
export interface Deploy {
  job_id: string;
  state: "running" | "succeeded" | "failed" | "interrupted";
  error?: string;
  commit?: string;
  subject?: string;
  auto: boolean;
  /** The email of the person who started it; empty for an automatic deploy. */
  by?: string;
  started_at: string;
  finished_at?: string;
}

export interface DeployStatus {
  connected: boolean;
  repo?: string;
  /** The repository as people name it, such as "priya/shop". */
  name?: string;
  branch?: string;
  auto: boolean;
  /** Git reaches the repository over SSH, with the deploy key. */
  ssh: boolean;
  check_error?: string;
  checked_at?: string;
  public_key: string;
  /** The folder in the website's home the code goes into. */
  folder: string;
  /** Newest first. */
  deploys: Deploy[];
}

export interface DeployRequest {
  repo: string;
  branch: string;
  auto: boolean;
}

export const deployApi = {
  deploy: (site: number) => request<DeployStatus>("GET", `/api/v1/sites/${site}/deploy`),
  /** Connects the repository and deploys it; changing only `auto` starts no deploy. */
  deployConnect: (site: number, r: DeployRequest) =>
    request<JobStarted | undefined>("PUT", `/api/v1/sites/${site}/deploy`, r),
  deployNow: (site: number) => request<JobStarted>("POST", `/api/v1/sites/${site}/deploy/run`),
  deployDisconnect: (site: number) => request<undefined>("DELETE", `/api/v1/sites/${site}/deploy`),
};
