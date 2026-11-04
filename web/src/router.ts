import { useEffect, useState } from "react";

// A tiny pushState router: the panel has a handful of top-level pages.
const listeners = new Set<() => void>();

export function navigate(path: string) {
  if (path !== window.location.pathname) {
    window.history.pushState(null, "", path);
    listeners.forEach((l) => l());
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
