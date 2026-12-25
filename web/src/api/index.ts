import { accountApi } from "./account";
import { systemApi } from "./system";
import { monitoringApi } from "./monitoring";
import { sitesApi } from "./sites";
import { statsApi } from "./stats";
import { databasesApi } from "./databases";
import { cronApi } from "./cron";
import { sshApi } from "./ssh";
import { filesApi } from "./files";
import { wordpressApi } from "./wordpress";
import { securityApi } from "./security";
import { backupsApi } from "./backups";
import { mailApi } from "./mail";
import { deployApi } from "./deploy";

export * from "./client";
export * from "./account";
export * from "./system";
export * from "./monitoring";
export * from "./sites";
export * from "./stats";
export * from "./databases";
export * from "./cron";
export * from "./ssh";
export * from "./files";
export * from "./wordpress";
export * from "./security";
export * from "./backups";
export * from "./mail";
export * from "./deploy";

export const api = {
  ...accountApi,
  ...systemApi,
  ...monitoringApi,
  ...sitesApi,
  ...statsApi,
  ...databasesApi,
  ...cronApi,
  ...sshApi,
  ...filesApi,
  ...wordpressApi,
  ...securityApi,
  ...backupsApi,
  ...mailApi,
  ...deployApi,
};
