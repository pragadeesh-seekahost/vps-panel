/** The Security sections, in menu order. Kept apart so the router can read them without loading the pages. */
export const securitySections = [
  { id: "overview", label: "Score", path: "/security" },
  { id: "firewall", label: "Firewall", path: "/security/firewall" },
  { id: "fail2ban", label: "Fail2ban", path: "/security/fail2ban" },
  { id: "ssh", label: "SSH", path: "/security/ssh" },
  { id: "malware", label: "Malware", path: "/security/malware" },
];
