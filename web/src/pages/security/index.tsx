import { Ban, Bug, Flame, ShieldCheck, Terminal } from "lucide-react";
import { Tabs } from "../../components/ui";
import { navigate } from "../../router";
import Fail2ban from "./Fail2ban";
import Firewall from "./Firewall";
import Malware from "./Malware";
import SecurityOverview from "./Overview";
import SSHServer from "./SSH";

export const securityTabs = [
  { id: "overview", label: "Score", icon: <ShieldCheck size={16} aria-hidden /> },
  { id: "firewall", label: "Firewall", icon: <Flame size={16} aria-hidden /> },
  { id: "fail2ban", label: "Fail2ban", icon: <Ban size={16} aria-hidden /> },
  { id: "ssh", label: "SSH", icon: <Terminal size={16} aria-hidden /> },
  { id: "malware", label: "Malware", icon: <Bug size={16} aria-hidden /> },
];

export default function ServerSecurity({ tab }: { tab: string }) {
  return (
    <div className="space-y-6">
      <Tabs
        label="Security sections"
        tabs={securityTabs}
        current={tab}
        onSelect={(id) => navigate(id === "overview" ? "/security" : `/security/${id}`)}
      />
      {tab === "overview" && <SecurityOverview />}
      {tab === "firewall" && <Firewall />}
      {tab === "fail2ban" && <Fail2ban />}
      {tab === "ssh" && <SSHServer />}
      {tab === "malware" && <Malware />}
    </div>
  );
}
