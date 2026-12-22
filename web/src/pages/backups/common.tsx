import { useQuery } from "@tanstack/react-query";
import { api, BackupRun, DestinationInput } from "../../api";
import { ReactNode } from "react";
import { Badge, PageHeader, SegmentBar } from "../../components/ui";
import { backupSections } from "./sections";

export const weekdays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
export const hourLabel = (h: number) => `${String(h).padStart(2, "0")}:00`;
export const kindLabel = { local: "Folder on this server", s3: "S3-compatible storage", sftp: "SFTP server" };

export function runBadge(r: BackupRun) {
  switch (r.state) {
    case "running":
      return <Badge tone="brand">Running</Badge>;
    case "done":
      return <Badge tone="green">Done</Badge>;
    case "partial":
      return <Badge tone="amber">Partly done</Badge>;
    default:
      return <Badge tone="red">Failed</Badge>;
  }
}

export function useBackups() {
  return useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    refetchInterval: (q) => (q.state.data?.runs.some((r) => r.state === "running") ? 4000 : false),
  });
}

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

/** The Backups header and its section pills, shared by every Backups page. */
export function BackupsTop({
  current,
  actions,
  trailing,
}: {
  current: string;
  actions?: ReactNode;
  trailing?: ReactNode;
}) {
  const q = useBackups();
  const count: Record<string, number | undefined> = {
    plans: q.data?.plans.length,
    destinations: q.data?.destinations.length,
  };
  return (
    <>
      <PageHeader title="Backups" actions={actions} />
      <SegmentBar
        label="Backup sections"
        items={backupSections.map((s) => ({ ...s, count: count[s.id] || undefined }))}
        current={current}
        trailing={trailing}
      />
    </>
  );
}
