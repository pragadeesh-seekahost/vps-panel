import { useEffect, useState } from "react";

const listeners = new Set<() => void>();

export function section(path: string): string {
  return path.split("/")[1] ?? "";
}

export function navigate(path: string) {
  if (path !== window.location.pathname) {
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
