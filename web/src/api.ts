// Typed client for the panel API. Types mirror internal/api and
// internal/agentproto; they will be generated from the OpenAPI spec in Phase 1.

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

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: { Accept: "application/json", ...init?.headers },
    credentials: "same-origin",
  });
  if (!res.ok) {
    let code = "http_error";
    let message = `Request failed (${res.status})`;
    try {
      const body = await res.json();
      code = body?.error?.code ?? code;
      message = body?.error?.message ?? message;
    } catch {
      // non-JSON error body
    }
    throw new ApiError(res.status, code, message);
  }
  return res.json() as Promise<T>;
}

export const api = {
  systemInfo: () => request<SystemInfo>("/api/v1/system/info"),
  services: () => request<{ services: ServiceStatus[] }>("/api/v1/services"),
};
