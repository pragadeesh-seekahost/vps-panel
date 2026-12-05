import {} from "lucide-react";
import { Tabs } from "../../components/ui";
import { securityTabs } from "./tabs";
import { navigate } from "../../router";
import Fail2ban from "./Fail2ban";
import Firewall from "./Firewall";
import Malware from "./Malware";
import SecurityOverview from "./Overview";
import SSHServer from "./SSH";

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
