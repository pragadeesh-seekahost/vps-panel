import { Ban, Bug, Flame, ShieldCheck, Terminal } from "lucide-react";

export const securityTabs = [
  { id: "overview", label: "Score", icon: <ShieldCheck size={16} aria-hidden /> },
  { id: "firewall", label: "Firewall", icon: <Flame size={16} aria-hidden /> },
  { id: "fail2ban", label: "Fail2ban", icon: <Ban size={16} aria-hidden /> },
  { id: "ssh", label: "SSH", icon: <Terminal size={16} aria-hidden /> },
  { id: "malware", label: "Malware", icon: <Bug size={16} aria-hidden /> },
];
