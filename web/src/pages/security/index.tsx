import Fail2ban from "./Fail2ban";
import Firewall from "./Firewall";
import Malware from "./Malware";
import SecurityOverview from "./Overview";
import SSHServer from "./SSH";

export default function ServerSecurity({ tab }: { tab: string }) {
  if (tab === "firewall") return <Firewall />;
  if (tab === "fail2ban") return <Fail2ban />;
  if (tab === "ssh") return <SSHServer />;
  if (tab === "malware") return <Malware />;
  return <SecurityOverview />;
}
