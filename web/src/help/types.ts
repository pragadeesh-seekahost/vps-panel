/**
 * Help articles are plain data so they are easy to write, search and check.
 *
 * Inline text may use **bold**, `code`, [link text](/panel/path) to open a
 * page, and [link text](#article-id) to open another article.
 */
export type Block =
  | { p: string } // paragraph
  | { h: string } // sub-heading inside an article
  | { steps: string[] } // numbered steps, in order
  | { list: string[] } // bullet points, no order
  | { tip: string } // helpful note
  | { warn: string } // be careful
  | { code: string }; // a command or value to copy

export type Category =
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
  /** One sentence shown under the title in search results. */
  summary: string;
  /** Other words people may type for this topic. */
  keywords: string[];
  /** Only owners and admins can do this; hidden from other roles. */
  admin?: boolean;
  body: Block[];
  /** Ids of articles worth reading next. */
  related?: string[];
}
