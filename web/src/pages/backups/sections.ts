/** The Backups sections, in menu order. Kept apart so the router can read them without loading the pages. */
export const backupSections = [
  { id: "plans", label: "Plans", path: "/backups" },
  { id: "snapshots", label: "Snapshots", path: "/backups/snapshots" },
  { id: "destinations", label: "Destinations", path: "/backups/destinations" },
];
