import { ReactNode } from "react";
import { PageHeader, SegmentBar } from "../../ui";

const tabs = [{ label: "Score" }, { label: "Firewall" }, { label: "Fail2ban" }, { label: "SSH" }, { label: "Malware" }];

/** The Security header and its section pills, shared by every Security page. */
export function SecurityTop({
  current,
  actions,
  status,
}: {
  current: string;
  actions?: ReactNode;
  status?: ReactNode;
}) {
  return (
    <>
      <PageHeader title="Security" actions={actions} />
      <SegmentBar label="Security sections" items={tabs} current={current} trailing={status} />
    </>
  );
}
