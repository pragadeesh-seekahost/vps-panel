import { useQuery } from "@tanstack/react-query";
import { Cloud, KeyRound, Server } from "lucide-react";
import { api, BackupRun, DestinationInput } from "../../api";
import { Badge } from "../../components/ui";

export const weekdays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
export const hourLabel = (h: number) => `${String(h).padStart(2, "0")}:00`;
export const kindIcon = { local: Server, s3: Cloud, sftp: KeyRound };
export const kindLabel = { local: "Folder on this server", s3: "S3-compatible storage", sftp: "SFTP server" };

export function runBadge(r: BackupRun) {
  switch (r.state) {
    case "running":
      return <Badge tone="accent">Running</Badge>;
    case "done":
      return <Badge tone="good">Done</Badge>;
    case "partial":
      return <Badge tone="warn">Partly failed</Badge>;
    default:
      return <Badge tone="bad">Failed</Badge>;
  }
}

export const lastRunText: Record<BackupRun["state"], string> = {
  running: "Backing up now",
  done: "Last backup finished",
  partial: "Last backup partly failed",
  failed: "Last backup failed",
};
export const lastRunDot: Record<BackupRun["state"], string> = {
  running: "bg-accent animate-pulse",
  done: "bg-good",
  partial: "bg-warn",
  failed: "bg-bad",
};

export function useBackups() {
  return useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    refetchInterval: (q) => (q.state.data?.runs.some((r) => r.state === "running") ? 4000 : false),
  });
}

// ---------------------------------------------------------------- plans

export const emptyDest: DestinationInput = {
  name: "",
  kind: "local",
  path: "/var/backups/skpanel",
  endpoint: "",
  bucket: "",
  region: "",
  access_key: "",
  secret_key: "",
  host: "",
  port: 22,
  user: "",
  password: "",
};
