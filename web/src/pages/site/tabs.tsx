import {
  ArchiveRestore,
  BarChart3,
  HardDrive,
  CornerUpRight,
  Cpu,
  SquareTerminal,
  Boxes,
  Clock,
  Database,
  FolderOpen as FolderIcon,
  KeyRound,
  LayoutGrid,
} from "lucide-react";

export const siteTabs = [
  { id: "overview", label: "Overview", icon: <LayoutGrid size={16} aria-hidden /> },
  { id: "app", label: "App", icon: <Cpu size={16} aria-hidden /> },
  { id: "wordpress", label: "WordPress", icon: <Boxes size={16} aria-hidden /> },
  { id: "stats", label: "Stats", icon: <BarChart3 size={16} aria-hidden /> },
  { id: "usage", label: "Disk usage", icon: <HardDrive size={16} aria-hidden /> },
  { id: "files", label: "Files", icon: <FolderIcon size={16} aria-hidden /> },
  { id: "databases", label: "Databases", icon: <Database size={16} aria-hidden /> },
  { id: "redirects", label: "Redirects", icon: <CornerUpRight size={16} aria-hidden /> },
  { id: "cron", label: "Cron jobs", icon: <Clock size={16} aria-hidden /> },
  { id: "access", label: "SSH & SFTP", icon: <KeyRound size={16} aria-hidden /> },
  { id: "terminal", label: "Terminal", icon: <SquareTerminal size={16} aria-hidden /> },
  { id: "backups", label: "Backups", icon: <ArchiveRestore size={16} aria-hidden /> },
];
