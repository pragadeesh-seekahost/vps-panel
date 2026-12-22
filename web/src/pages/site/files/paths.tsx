import { type FileEntry } from "../../../api";

export const join = (dir: string, name: string) => (dir ? `${dir}/${name}` : name);
export const parentOf = (p: string) => p.split("/").slice(0, -1).join("/");
export const baseOf = (p: string) => p.split("/").pop() ?? p;
export const isArchive = (name: string) => /\.(zip|tar|tar\.gz|tgz)$/i.test(name);
const textExt =
  /\.(php|phtml|html?|css|scss|js|mjs|cjs|jsx|ts|tsx|json|xml|svg|md|markdown|txt|ini|conf|env|htaccess|yml|yaml|sql|py|sh|log|csv|twig|blade\.php|lock|gitignore)$/i;
export const isProbablyText = (e: FileEntry) =>
  e.type === "file" && (textExt.test(e.name) || !e.name.includes(".") || e.name.startsWith("."));

export function formatMtime(ns: string): string {
  const d = new Date(Number(ns) / 1e6);
  const sameYear = d.getFullYear() === new Date().getFullYear();
  return d.toLocaleString(undefined, {
    day: "numeric",
    month: "short",
    ...(sameYear ? {} : { year: "numeric" }),
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function permString(mode: string, dir: boolean): string {
  const m = parseInt(mode, 8);
  const bits = ["r", "w", "x"];
  let s = dir ? "d" : "-";
  for (let i = 8; i >= 0; i--) s += m & (1 << i) ? bits[(8 - i) % 3]! : "-";
  return s;
}
