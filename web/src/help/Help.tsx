import { createContext, ReactNode, useCallback, useContext, useMemo, useRef, useState } from "react";
import { useIsAdmin } from "../session";
import { type Article } from "./types";
import { ArticlePanel } from "./Article";

// ------------------------------------------------------------------ state

interface HelpState {
  /** The article open in the side panel, if any. */
  article?: Article;
  open: (id: string) => void;
  close: () => void;
  /** Articles this account may read (empty until load is called). */
  articles: Article[];
  load: () => void;
}

export const HelpContext = createContext<HelpState | null>(null);

export function useHelp(): HelpState {
  const ctx = useContext(HelpContext);
  if (!ctx) throw new Error("useHelp outside HelpProvider");
  return ctx;
}

export function HelpProvider({ children }: { children: ReactNode }) {
  const isAdmin = useIsAdmin();
  // The articles are loaded the first time help is used, not with the app.
  const [all, setAll] = useState<Article[]>([]);
  const loading = useRef(false);
  const load = useCallback(() => {
    if (loading.current) return;
    loading.current = true;
    import("./articles").then((m) => setAll(m.allArticles)).catch(() => (loading.current = false));
  }, []);
  const articles = useMemo(() => all.filter((a) => isAdmin || !a.admin), [all, isAdmin]);
  const [history, setHistory] = useState<string[]>([]);
  const article = articles.find((a) => a.id === history[history.length - 1]);
  const open = useCallback(
    (id: string) => {
      load();
      setHistory((h) => (h[h.length - 1] === id ? h : [...h, id]));
    },
    [load],
  );
  const close = useCallback(() => setHistory([]), []);
  const back = useCallback(() => setHistory((h) => h.slice(0, -1)), []);
  const value = useMemo(() => ({ article, open, close, articles, load }), [article, open, close, articles, load]);
  return (
    <HelpContext.Provider value={value}>
      {children}
      {article && (
        <ArticlePanel
          article={article}
          canGoBack={history.length > 1}
          onBack={back}
          onClose={close}
          onOpen={open}
          articles={articles}
        />
      )}
    </HelpContext.Provider>
  );
}

// ------------------------------------------------------------------ text
