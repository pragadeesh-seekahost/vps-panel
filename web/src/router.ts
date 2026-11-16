import { useEffect, useState } from "react";

// A tiny pushState router: the panel has a handful of top-level pages.
const listeners = new Set<() => void>();

/** section is the menu page a path belongs to ("/backups/plans" → "backups"). */
export function section(path: string): string {
  return path.split("/")[1] ?? "";
}

export function navigate(path: string) {
  if (path !== window.location.pathname) {
    // Opening another menu page starts at its top; tabs within a page keep
    // the scroll position.
    const newPage = section(path) !== section(window.location.pathname);
    window.history.pushState(null, "", path);
    listeners.forEach((l) => l());
    if (newPage) window.scrollTo({ top: 0 });
  }
}

export function usePath(): string {
  const [path, setPath] = useState(window.location.pathname);
  useEffect(() => {
    const update = () => setPath(window.location.pathname);
    listeners.add(update);
    window.addEventListener("popstate", update);
    return () => {
      listeners.delete(update);
      window.removeEventListener("popstate", update);
    };
  }, []);
  return path;
}
