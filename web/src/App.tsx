import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import { ReactNode, useEffect, useState } from "react";
import { api, ApiError, errorMessage, Me, setCsrfToken, setUnauthenticatedHandler } from "./api";
import ConfirmPassword from "./components/ConfirmPassword";
import { HelpProvider } from "./help/Help";
import Shell from "./components/Shell";
import { Alert, AuthLayout, Button } from "./components/ui";
import Activity from "./pages/Activity";
import Claim from "./pages/Claim";
import EnrollTOTP from "./pages/EnrollTOTP";
import Login from "./pages/Login";
import Help from "./pages/Help";
import ServerTerminal from "./pages/ServerTerminal";
import Logs from "./pages/Logs";
import Monitoring from "./pages/Monitoring";
import Alerts from "./pages/Alerts";
import Overview from "./pages/Overview";
import Security from "./pages/Security";
import ServerSecurity, { securityTabs } from "./pages/security";
import Backups, { backupTabs } from "./pages/backups";
import SiteDetail, { siteTabs } from "./pages/SiteDetail";
import Sites from "./pages/Sites";
import Updates from "./pages/Updates";
import Users from "./pages/Users";
import ChangePassword from "./pages/ChangePassword";
import { MeContext } from "./session";
import { navigate, usePath } from "./router";

function Routes({ me, onSignOut }: { me: Me; onSignOut: () => void }) {
  const path = usePath();
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";

  let title = "Overview";
  let subtitle: string | undefined = "Server health, services and what needs your attention";
  let page = <Overview me={me} />;
  let action: ReactNode;
  if (!isAdmin && path === "/") {
    title = "Your sites";
    subtitle = "The sites your account can manage";
    page = <Sites />;
  } else if (path === "/settings/security") {
    title = "Account security";
    subtitle = `Signed in as ${me.user.email}`;
    page = <Security me={me} />;
  } else if (path === "/activity" && isAdmin) {
    title = "Activity log";
    subtitle = "Who did what, when and from where";
    page = <Activity />;
  } else if (path === "/monitoring" && isAdmin) {
    title = "Monitoring";
    subtitle = "CPU, memory, disk and network history";
    page = <Monitoring />;
  } else if (path === "/logs" && isAdmin) {
    title = "Logs";
    subtitle = "System, service and panel logs";
    page = <Logs />;
  } else if (path === "/alerts" && isAdmin) {
    title = "Alerts";
    subtitle = "Rules, active alerts and where notifications go";
    page = <Alerts />;
  } else if (path === "/users" && isAdmin) {
    title = "Users";
    subtitle = "Who can sign in, and what they can reach";
    page = <Users />;
  } else if (path === "/sites") {
    title = "Websites";
    subtitle = "Sites, domains, HTTPS and the web server they run on";
    page = <Sites />;
  } else if (/^\/sites\/\d+(\/[a-z]+)?$/.test(path)) {
    const [, , idPart, tabPart] = path.split("/");
    const id = Number(idPart);
    const tab = siteTabs.some((t) => t.id === tabPart) ? tabPart! : "overview";
    title = "Website";
    subtitle = undefined;
    action = (
      <Button variant="secondary" onClick={() => navigate("/sites")}>
        <ArrowLeft size={16} aria-hidden /> All sites
      </Button>
    );
    page = <SiteDetail key={id} id={id} tab={tab} />;
  } else if (/^\/security(\/[a-z0-9]+)?$/.test(path) && isAdmin) {
    const sub = path.split("/")[2] ?? "overview";
    title = "Security";
    subtitle = "Firewall, blocked attackers, SSH, updates and malware scans";
    page = <ServerSecurity tab={securityTabs.some((t) => t.id === sub) ? sub : "overview"} />;
  } else if (/^\/backups(\/[a-z]+)?$/.test(path) && isAdmin) {
    const sub = path.split("/")[2] ?? "plans";
    title = "Backups";
    subtitle = "Scheduled, encrypted backups of your websites and databases, and restores";
    page = <Backups tab={backupTabs.some((t) => t.id === sub) ? sub : "plans"} />;
  } else if (path === "/terminal" && isAdmin) {
    title = "Terminal";
    subtitle = "A command line on the server, in your browser";
    page = <ServerTerminal />;
  } else if (path === "/help") {
    title = "Help";
    subtitle = "Short guides for everyday tasks";
    page = <Help />;
  } else if (path === "/updates" && isAdmin) {
    title = "Updates";
    subtitle = "Signed panel updates with automatic rollback";
    page = <Updates />;
  }

  const banner =
    me.user.totp_enabled && me.recovery_codes_left === 0 ? (
      <Alert tone="warning">
        You have no recovery codes left.{" "}
        <button className="font-medium underline" onClick={() => navigate("/settings/security")}>
          Create new ones
        </button>{" "}
        so you can still sign in if you lose your phone.
      </Alert>
    ) : undefined;

  return (
    <MeContext.Provider value={me}>
      <HelpProvider>
        <Shell me={me} onSignOut={onSignOut} title={title} subtitle={subtitle} action={action} banner={banner}>
          {page}
        </Shell>
      </HelpProvider>
      <ConfirmPassword />
    </MeContext.Provider>
  );
}

export default function App() {
  const qc = useQueryClient();
  const [notice, setNotice] = useState<string>();
  const status = useQuery({ queryKey: ["status"], queryFn: api.status, retry: 2 });
  const me = useQuery({
    queryKey: ["me"],
    queryFn: api.me,
    enabled: status.data?.claimed === true,
    retry: (n, e) => !(e instanceof ApiError && e.status === 401) && n < 2,
  });

  useEffect(() => {
    if (me.data) setCsrfToken(me.data.csrf_token);
  }, [me.data]);

  useEffect(() => {
    setUnauthenticatedHandler(() => {
      setNotice("Your session ended. Please sign in again.");
      qc.setQueryData(["me"], null);
      void qc.invalidateQueries({ queryKey: ["me"] });
    });
  }, [qc]);

  const refresh = () => {
    setNotice(undefined);
    void qc.invalidateQueries({ queryKey: ["status"] });
    void qc.invalidateQueries({ queryKey: ["me"] });
  };

  const signOut = async () => {
    try {
      await api.logout();
    } finally {
      setCsrfToken("");
      qc.clear();
      navigate("/");
      setNotice("You've signed out.");
      void qc.invalidateQueries();
    }
  };

  if (status.isError) {
    return (
      <AuthLayout title="Can't reach the panel">
        <Alert>{errorMessage(status.error)}</Alert>
        <Button className="mt-4" onClick={() => void status.refetch()}>
          Try again
        </Button>
      </AuthLayout>
    );
  }
  if (!status.data) return <Loading />;
  if (!status.data.claimed) return <Claim onDone={refresh} rootPasswordAvailable={status.data.root_password_claim} />;
  if (me.isPending && me.fetchStatus !== "idle") return <Loading />;
  if (!me.data) return <Login onSignedIn={refresh} notice={notice} />;

  const u = me.data.user;
  if (u.must_change_password) {
    return <ChangePassword email={u.email} onDone={refresh} onSignOut={() => void signOut()} />;
  }
  if (!u.totp_enabled && (u.role === "owner" || u.role === "admin")) {
    return <EnrollTOTP onDone={refresh} onSignOut={() => void signOut()} />;
  }
  return <Routes me={me.data} onSignOut={() => void signOut()} />;
}

function Loading() {
  return (
    <div className="flex min-h-screen items-center justify-center text-sm text-ink-muted" role="status">
      Loading…
    </div>
  );
}
