import { useEffect, useState } from "react";

export type Theme = "light" | "dark";

const key = "skp-theme";

function stored(): Theme | undefined {
  try {
    const t = localStorage.getItem(key);
    return t === "light" || t === "dark" ? t : undefined;
  } catch {
    return undefined;
  }
}

/** The theme to show: the one the person chose, else what their system prefers. */
export function initialTheme(): Theme {
  return stored() ?? (window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light");
}

export function applyTheme(t: Theme) {
  document.documentElement.dataset.theme = t;
}

export function useTheme(): [Theme, (t: Theme) => void] {
  const [theme, setTheme] = useState<Theme>(initialTheme);
  useEffect(() => applyTheme(theme), [theme]);
  const choose = (t: Theme) => {
    setTheme(t);
    try {
      localStorage.setItem(key, t);
    } catch {
      // Private windows may refuse storage; the choice then lasts for this visit.
    }
  };
  return [theme, choose];
}

/** A per-browser on/off preference, such as whether the menu is open. */
export function useStoredFlag(name: string, initial: boolean): [boolean, (v: boolean) => void] {
  const [v, setV] = useState(() => {
    try {
      const s = localStorage.getItem(name);
      return s === null ? initial : s === "1";
    } catch {
      return initial;
    }
  });
  const set = (n: boolean) => {
    setV(n);
    try {
      localStorage.setItem(name, n ? "1" : "0");
    } catch {
      // As above: kept for this visit only.
    }
  };
  return [v, set];
}
