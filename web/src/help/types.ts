export type Block =
  | { p: string }
  | { h: string }
  | { steps: string[] }
  | { list: string[] }
  | { tip: string }
  | { warn: string }
  | { code: string };

type Category =
  | "Getting started"
  | "Websites"
  | "WordPress"
  | "Files"
  | "Databases"
  | "Cron jobs"
  | "SSH & SFTP"
  | "Backups"
  | "Security"
  | "Monitoring & alerts"
  | "Users & account"
  | "Panel"
  | "Troubleshooting";

export const categories: Category[] = [
  "Getting started",
  "Websites",
  "WordPress",
  "Files",
  "Databases",
  "Cron jobs",
  "SSH & SFTP",
  "Backups",
  "Security",
  "Monitoring & alerts",
  "Users & account",
  "Panel",
  "Troubleshooting",
];

export interface Article {
  id: string;
  title: string;
  category: Category;
  summary: string;
  keywords: string[];
  admin?: boolean;
  body: Block[];
  related?: string[];
}
