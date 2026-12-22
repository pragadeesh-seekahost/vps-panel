import { Destinations } from "./Destinations";
import { Plans } from "./Plans";
import { Snapshots } from "./Snapshots";

export default function Backups({ tab }: { tab: string }) {
  if (tab === "snapshots") return <Snapshots />;
  if (tab === "destinations") return <Destinations />;
  return <Plans />;
}
