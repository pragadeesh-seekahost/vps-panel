import { Tabs } from "../../components/ui";
import { navigate } from "../../router";
import { backupTabs } from "./tabs";
import { Plans } from "./Plans";
import { Snapshots } from "./Snapshots";
import { Destinations } from "./Destinations";

export default function Backups({ tab }: { tab: string }) {
  return (
    <div className="space-y-6">
      <Tabs
        label="Backup sections"
        tabs={backupTabs}
        current={tab}
        onSelect={(id) => navigate(id === "plans" ? "/backups" : `/backups/${id}`)}
      />
      {tab === "plans" && <Plans />}
      {tab === "snapshots" && <Snapshots />}
      {tab === "destinations" && <Destinations />}
    </div>
  );
}
