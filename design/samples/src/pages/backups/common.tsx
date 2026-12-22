import { ReactNode } from "react";
import { PageHeader, SegmentBar } from "../../ui";

const tabs = [{ label: "Plans", count: 2 }, { label: "Snapshots" }, { label: "Destinations", count: 3 }];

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
  return (
    <>
      <PageHeader title="Backups" actions={actions} />
      <SegmentBar label="Backup sections" items={tabs} current={current} trailing={trailing} />
    </>
  );
}
