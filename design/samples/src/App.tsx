import { useEffect, useState } from "react";
import Shell, { Theme } from "./Shell";
import Overview from "./pages/Overview";
import Websites from "./pages/Websites";
import Website from "./pages/Website";
import SignIn from "./pages/SignIn";
import TabOptions from "./pages/TabOptions";

const pages: Record<string, () => JSX.Element> = { overview: Overview, websites: Websites, website: Website, tabs: TabOptions };

/** The starting theme: ?theme= in the address (for screenshots), then the saved choice, then the system's. */
function initialTheme(): Theme {
  const asked = new URLSearchParams(location.search).get("theme");
  if (asked === "light" || asked === "dark") return asked;
  try {
    const saved = localStorage.getItem("theme");
    if (saved === "light" || saved === "dark") return saved;
  } catch {
    /* storage blocked: fall through */
  }
  return matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

export default function App() {
  const [page, setPage] = useState(location.hash.slice(1) || "overview");
  const [theme, setTheme] = useState<Theme>(initialTheme);
  useEffect(() => {
    const on = () => setPage(location.hash.slice(1) || "overview");
    addEventListener("hashchange", on);
    return () => removeEventListener("hashchange", on);
  }, []);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    try {
      localStorage.setItem("theme", theme);
    } catch {
      /* storage blocked: the choice lasts for this visit */
    }
  }, [theme]);
  if (page === "signin") return <SignIn />;
  const Page = pages[page] ?? Overview;
  return (
    <Shell page={page === "website" || page === "tabs" ? "websites" : page} theme={theme} onTheme={setTheme}>
      <Page />
    </Shell>
  );
}
