import { ArchiveRestore, CalendarClock, HardDrive } from "lucide-react";

export const backupTabs = [
  { id: "plans", label: "Plans", icon: <CalendarClock size={16} aria-hidden /> },
  { id: "snapshots", label: "Snapshots", icon: <ArchiveRestore size={16} aria-hidden /> },
  { id: "destinations", label: "Destinations", icon: <HardDrive size={16} aria-hidden /> },
];
