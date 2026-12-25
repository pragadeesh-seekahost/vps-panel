import { useEffect, useState } from "react";
import Shell, { Theme } from "./Shell";
import Overview from "./pages/Overview";
import Websites from "./pages/Websites";
import SetupA, { SetupB, SetupInstalling } from "./pages/websites/Setup";
import WebsiteOverview from "./pages/website/Overview";
import WebsiteApp from "./pages/website/App";
import WebsiteWordPress from "./pages/website/WordPress";
import WebsiteStats from "./pages/website/Stats";
import WebsiteUsage from "./pages/website/Usage";
import WebsiteFiles from "./pages/website/Files";
import WebsiteDatabases from "./pages/website/Databases";
import WebsiteRedirects from "./pages/website/Redirects";
import WebsiteCron from "./pages/website/Cron";
import WebsiteAccess from "./pages/website/Access";
import WebsiteTerminal from "./pages/website/Terminal";
import WebsiteBackups from "./pages/website/Backups";
import WebsiteSettings from "./pages/website/Settings";
import DeployConnect, { Deploy } from "./pages/website/Deploy";
import EmailSetup, { EmailOn } from "./pages/Email";
import StepsStyles from "./pages/StepsStyles";
import { AddWebsite, Creating, InstallWordPress } from "./pages/website/Add";
import SignIn from "./pages/SignIn";
import Monitoring from "./pages/Monitoring";
import Logs from "./pages/Logs";
import Alerts from "./pages/Alerts";
import Updates from "./pages/Updates";
import SecurityScore from "./pages/security/Score";
import Firewall from "./pages/security/Firewall";
import Fail2ban from "./pages/security/Fail2ban";
import SSH from "./pages/security/SSH";
import Malware from "./pages/security/Malware";
import BackupPlans from "./pages/backups/Plans";
import Snapshots from "./pages/backups/Snapshots";
import Destinations from "./pages/backups/Destinations";
import Users from "./pages/Users";
import Activity from "./pages/Activity";
import Account from "./pages/Account";
import Terminal from "./pages/Terminal";
import Help from "./pages/Help";
import { AccountStep, ClaimStep, CodesStep, Enrol, TwoStepStep, Welcome } from "./pages/auth/Setup";

const pages: Record<string, () => JSX.Element> = {
  overview: Overview,
  websites: Websites,
  "websites-setup-a": SetupA,
  "websites-setup-b": SetupB,
  "websites-setup-installing": SetupInstalling,
  website: WebsiteOverview,
  "website-app": WebsiteApp,
  "website-wordpress": WebsiteWordPress,
  "website-stats": WebsiteStats,
  "website-usage": WebsiteUsage,
  "website-files": WebsiteFiles,
  "website-databases": WebsiteDatabases,
  "website-redirects": WebsiteRedirects,
  "website-cron": WebsiteCron,
  "website-access": WebsiteAccess,
  "website-terminal": WebsiteTerminal,
  "website-backups": WebsiteBackups,
  "website-settings": WebsiteSettings,
  "website-deploy-connect": DeployConnect,
  "website-deploy": Deploy,
  "add-website": AddWebsite,
  "add-website-creating": Creating,
  "add-website-wordpress": InstallWordPress,
  monitoring: Monitoring,
  logs: Logs,
  alerts: Alerts,
  updates: Updates,
  email: EmailOn,
  "email-setup": EmailSetup,
  steps: StepsStyles,
  security: SecurityScore,
  "security-firewall": Firewall,
  "security-fail2ban": Fail2ban,
  "security-ssh": SSH,
  "security-malware": Malware,
  backups: BackupPlans,
  "backups-snapshots": Snapshots,
  "backups-destinations": Destinations,
  users: Users,
  activity: Activity,
  account: Account,
  terminal: Terminal,
  help: Help,
};

/** Screens shown without the sidebar: sign in, first-time setup and account recovery. */
const bare: Record<string, () => JSX.Element> = {
  signin: SignIn,
  "setup-1": ClaimStep,
  "setup-2": AccountStep,
  "setup-3": TwoStepStep,
  "setup-4": CodesStep,
  welcome: Welcome,
  enrol: Enrol,
};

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

/** Whether the sidebar starts open: ?nav=closed in the address (for screenshots), then the saved choice. */
function initialOpen(): boolean {
  if (new URLSearchParams(location.search).get("nav") === "closed") return false;
  try {
    return localStorage.getItem("nav") !== "closed";
  } catch {
    return true;
  }
}

/** The sidebar entry a page belongs to: a website's tabs and the Add website steps sit under Websites. */
function navFor(page: string): string {
  const section = page.split("-")[0];
  return section === "website" || section === "add" ? "websites" : section;
}

export default function App() {
  const [page, setPage] = useState(location.hash.slice(1) || "overview");
  const [theme, setTheme] = useState<Theme>(initialTheme);
  const [open, setOpen] = useState(initialOpen);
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
  useEffect(() => {
    try {
      localStorage.setItem("nav", open ? "open" : "closed");
    } catch {
      /* storage blocked: the choice lasts for this visit */
    }
  }, [open]);
  const Bare = bare[page];
  if (Bare) return <Bare />;
  const Page = pages[page] ?? Overview;
  return (
    <Shell page={navFor(page)} theme={theme} onTheme={setTheme} open={open} onOpen={setOpen}>
      <Page />
    </Shell>
  );
}
