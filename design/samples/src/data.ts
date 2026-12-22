import type { Tone } from "./ui";

export interface SampleSite {
  domain: string;
  type: string;
  kind: "wordpress" | "php" | "node" | "python" | "static";
  status: string;
  statusTone: Tone;
  https: string;
  httpsTone: Tone;
  disk: string;
  visitors: string;
  trend: number[];
  created: string;
  tag?: { text: string; tone: Tone };
}

export const sites: SampleSite[] = [
  {
    domain: "seekahost-demo.example",
    type: "WordPress, PHP 8.3",
    kind: "wordpress",
    status: "Running",
    statusTone: "green",
    https: "Valid until 14 Mar",
    httpsTone: "green",
    disk: "4.2 GB",
    visitors: "5,912",
    trend: [5, 6, 6, 7, 6, 8, 9],
    created: "8 Oct 2026",
    tag: { text: "Staging", tone: "violet" },
  },
  {
    domain: "shop.example",
    type: "Node.js 22",
    kind: "node",
    status: "Running",
    statusTone: "green",
    https: "Expires in 9 days",
    httpsTone: "amber",
    disk: "1.8 GB",
    visitors: "3,240",
    trend: [3, 4, 3, 5, 6, 5, 7],
    created: "21 Dec 2026",
  },
  {
    domain: "docs.example",
    type: "Static site",
    kind: "static",
    status: "Running",
    statusTone: "green",
    https: "Valid until 2 Feb",
    httpsTone: "green",
    disk: "320 MB",
    visitors: "1,806",
    trend: [4, 4, 5, 4, 4, 5, 5],
    created: "2 Sep 2026",
  },
  {
    domain: "api.example",
    type: "Python 3.12, FastAPI",
    kind: "python",
    status: "Running",
    statusTone: "green",
    https: "Valid until 20 Feb",
    httpsTone: "green",
    disk: "640 MB",
    visitors: "1,102",
    trend: [2, 3, 3, 2, 4, 3, 3],
    created: "17 Nov 2026",
  },
  {
    domain: "blog.example",
    type: "WordPress, PHP 8.3",
    kind: "wordpress",
    status: "HTTPS failed",
    statusTone: "red",
    https: "Not set up",
    httpsTone: "red",
    disk: "1.1 GB",
    visitors: "420",
    trend: [6, 5, 4, 3, 3, 2, 2],
    created: "19 Dec 2026",
  },
  {
    domain: "crm.example",
    type: "PHP 8.4, Laravel",
    kind: "php",
    status: "Running",
    statusTone: "green",
    https: "Valid until 9 Mar",
    httpsTone: "green",
    disk: "2.6 GB",
    visitors: "—",
    trend: [1, 1, 2, 1, 2, 1, 1],
    created: "30 Jul 2026",
    tag: { text: "Password protected", tone: "grey" },
  },
  {
    domain: "old-site.example",
    type: "PHP 8.2",
    kind: "php",
    status: "Stopped",
    statusTone: "grey",
    https: "Valid until 1 Feb",
    httpsTone: "green",
    disk: "780 MB",
    visitors: "0",
    trend: [1, 1, 1, 0, 0, 0, 0],
    created: "11 Jan 2026",
  },
  {
    domain: "portal.example",
    type: "Node.js 24, Next.js",
    kind: "node",
    status: "Setting up",
    statusTone: "amber",
    https: "Waiting",
    httpsTone: "grey",
    disk: "—",
    visitors: "—",
    trend: [0, 0, 0, 0, 0, 0, 0],
    created: "Just now",
  },
];

/** The coloured tile beside a site's name, one colour and letter per kind of site. */
export const kindColor: Record<SampleSite["kind"], string> = {
  wordpress: "bg-brand-soft text-brand-strong",
  php: "bg-violet-soft text-violet",
  node: "bg-green-soft text-green",
  python: "bg-amber-soft text-amber",
  static: "bg-pink-soft text-pink",
};
export const kindLetter: Record<SampleSite["kind"], string> = {
  wordpress: "W",
  php: "P",
  node: "N",
  python: "Py",
  static: "S",
};
