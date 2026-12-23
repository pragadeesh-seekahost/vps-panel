import { request, upload } from "./client";
import type { JobStarted } from "./system";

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

export interface PMAStatus {
  installed: boolean;
  ready: boolean;
  version?: string;
  latest: string;
  problem?: string;
  /** Why phpMyAdmin cannot be set up on this server yet. */
  blocked?: string;
  busy: boolean;
}

export type DBEngine = "" | "postgres";

const engineQuery = (e: DBEngine) => (e ? `?engine=${e}` : "");

export const databasesApi = {
  databases: (site: number, engine: DBEngine = "") =>
    request<DBList>("GET", `/api/v1/sites/${site}/databases${engineQuery(engine)}`),
  createDatabase: (site: number, name: string, user: string, engine: DBEngine = "") =>
    request<{ name: string; user?: string; password?: string }>(
      "POST",
      `/api/v1/sites/${site}/databases${engineQuery(engine)}`,
      { name, user },
    ),
  dropDatabase: (site: number, name: string, engine: DBEngine = "") =>
    request<undefined>("DELETE", `/api/v1/sites/${site}/databases/${encodeURIComponent(name)}${engineQuery(engine)}`, {
      confirm: name,
    }),
  createDatabaseUser: (site: number, name: string, dbs: string[], engine: DBEngine = "") =>
    request<{ name: string; password: string }>("POST", `/api/v1/sites/${site}/database-users${engineQuery(engine)}`, {
      name,
      dbs,
    }),
  updateDatabaseUser: (
    site: number,
    name: string,
    b: { dbs: string[]; generate_password?: boolean },
    engine: DBEngine = "",
  ) =>
    request<{ name: string; password: string }>(
      "PUT",
      `/api/v1/sites/${site}/database-users/${encodeURIComponent(name)}${engineQuery(engine)}`,
      b,
    ),
  dropDatabaseUser: (site: number, name: string, engine: DBEngine = "") =>
    request<undefined>(
      "DELETE",
      `/api/v1/sites/${site}/database-users/${encodeURIComponent(name)}${engineQuery(engine)}`,
    ),
  phpMyAdmin: () => request<PMAStatus>("GET", "/api/v1/phpmyadmin"),
  phpMyAdminInstall: () => request<JobStarted>("POST", "/api/v1/phpmyadmin/install"),
  openPhpMyAdmin: (site: number, db?: string) =>
    request<{ url: string }>("POST", `/api/v1/sites/${site}/phpmyadmin`, { db: db ?? "" }),
  databaseExportURL: (site: number, name: string, engine: DBEngine = "") =>
    `/api/v1/sites/${site}/databases/${encodeURIComponent(name)}/export${engineQuery(engine)}`,
  importDatabase: (site: number, name: string, file: File, onProgress?: (f: number) => void, engine: DBEngine = "") =>
    upload<{ bytes: number }>(
      `/api/v1/sites/${site}/databases/${encodeURIComponent(name)}/import${engineQuery(engine)}`,
      file,
      onProgress,
    ),
};
