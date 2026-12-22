import { useEffect, useState } from "react";
import Shell from "./Shell";
import Overview from "./pages/Overview";
import Websites from "./pages/Websites";
import Website from "./pages/Website";
import SignIn from "./pages/SignIn";

const pages: Record<string, () => JSX.Element> = { overview: Overview, websites: Websites, website: Website };

export default function App() {
  const [page, setPage] = useState(location.hash.slice(1) || "overview");
  useEffect(() => {
    const on = () => setPage(location.hash.slice(1) || "overview");
    addEventListener("hashchange", on);
    return () => removeEventListener("hashchange", on);
  }, []);
  if (page === "signin") return <SignIn />;
  const Page = pages[page] ?? Overview;
  return (
    <Shell page={page === "website" ? "websites" : page}>
      <Page />
    </Shell>
  );
}
