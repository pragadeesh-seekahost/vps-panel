import { useQuery, useQueryClient } from "@tanstack/react-query";
import { lazy, Suspense, useEffect, useState } from "react";
import { api, ApiError, errorMessage, Me, setCsrfToken, setUnauthenticatedHandler } from "./api";
import ConfirmPassword from "./components/ConfirmPassword";
import { HelpProvider } from "./help/Help";
import Shell from "./components/Shell";
import { Alert, AuthLayout, Button } from "./components/ui";
import Claim from "./pages/Claim";
import EnrollTOTP from "./pages/EnrollTOTP";
import Login from "./pages/Login";
import ChangePassword from "./pages/ChangePassword";
import { securitySections } from "./pages/security/sections";
import { backupSections } from "./pages/backups/sections";
import { MeContext } from "./session";
import { navigate, usePath } from "./router";

const AddSite = lazy(() => import("./pages/sites/AddSite"));
const Activity = lazy(() => import("./pages/Activity"));
const Alerts = lazy(() => import("./pages/Alerts"));
const Backups = lazy(() => import("./pages/backups"));
const Email = lazy(() => import("./pages/email"));
const Help = lazy(() => import("./pages/Help"));
const Logs = lazy(() => import("./pages/Logs"));
const Monitoring = lazy(() => import("./pages/Monitoring"));
const Overview = lazy(() => import("./pages/Overview"));
const Security = lazy(() => import("./pages/Security"));
const ServerSecurity = lazy(() => import("./pages/security"));
const ServerTerminal = lazy(() => import("./pages/ServerTerminal"));
const SiteDetail = lazy(() => import("./pages/SiteDetail"));
const Sites = lazy(() => import("./pages/Sites"));
const Updates = lazy(() => import("./pages/Updates"));
const Users = lazy(() => import("./pages/Users"));

function Routes({ me, onSignOut }: { me: Me; onSignOut: () => void }) {
  const path = usePath();
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";

  let page = isAdmin ? <Overview me={me} /> : <Sites />;
  if (path === "/settings/security") page = <Security me={me} />;
  else if (path === "/sites") page = <Sites />;
  else if (path === "/sites/new") page = <AddSite />;
  else if (/^\/sites\/\d+(\/[a-z]+)?$/.test(path)) {
    const [, , idPart, tabPart] = path.split("/");
    const id = Number(idPart);
    page = <SiteDetail key={id} id={id} tab={tabPart ?? "overview"} />;
  } else if (path === "/help") page = <Help />;
  else if (isAdmin) {
    const sub = path.split("/")[2];
    if (path === "/activity") page = <Activity />;
    else if (path === "/monitoring") page = <Monitoring />;
    else if (path === "/logs") page = <Logs />;
    else if (path === "/alerts") page = <Alerts />;
    else if (path === "/users") page = <Users />;
    else if (path === "/terminal") page = <ServerTerminal />;
    else if (path === "/updates") page = <Updates />;
    else if (path === "/email") page = <Email />;
    else if (/^\/security(\/[a-z0-9]+)?$/.test(path))
      page = <ServerSecurity tab={securitySections.some((t) => t.id === sub) ? sub! : "overview"} />;
    else if (/^\/backups(\/[a-z]+)?$/.test(path))
      page = <Backups tab={backupSections.some((t) => t.id === sub) ? sub! : "plans"} />;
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
        <Shell me={me} onSignOut={onSignOut} banner={banner}>
          <Suspense fallback={<p className="text-sm text-ink-muted">Loading…</p>}>{page}</Suspense>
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
      // A 401 also answers the first "who am I?" of a visitor who never signed in; only someone who was
      // signed in has a session that can end.
      if (qc.getQueryData(["me"])) setNotice("Your session ended. Please sign in again.");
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
