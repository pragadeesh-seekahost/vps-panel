import { request } from "./client";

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

export const sshApi = {
  ssh: (site: number) => request<SSHAccess>("GET", `/api/v1/sites/${site}/ssh`),
  updateSSH: (site: number, b: { mode: SSHMode; password_enabled: boolean; reset_password?: boolean }) =>
    request<{ password: string }>("PUT", `/api/v1/sites/${site}/ssh`, { reset_password: false, ...b }),
  addSSHKey: (site: number, label: string, key: string) =>
    request<SSHKey>("POST", `/api/v1/sites/${site}/ssh/keys`, { label, key }),
  deleteSSHKey: (site: number, id: number) => request<undefined>("DELETE", `/api/v1/sites/${site}/ssh/keys/${id}`),
};
