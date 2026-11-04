import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { api, ApiError, errorMessage, Me, setCsrfToken, setUnauthenticatedHandler } from "./api";
import { Alert, AuthLayout, Button } from "./components/ui";
import Activity from "./pages/Activity";
import Claim from "./pages/Claim";
import EnrollTOTP from "./pages/EnrollTOTP";
import Login from "./pages/Login";
import Overview from "./pages/Overview";
import Security from "./pages/Security";
import { navigate, usePath } from "./router";

interface NavItem {
  path?: string;
  label: string;
  phase?: number; // planned delivery phase for items not built yet
  adminOnly?: boolean;
}

const nav: NavItem[] = [
  { path: "/", label: "Overview" },
  { label: "Websites", phase: 3 },
  { label: "One-click apps", phase: 5 },
  { label: "Files", phase: 4 },
  { label: "Databases", phase: 4 },
  { label: "Cron jobs", phase: 4 },
  { label: "SSL", phase: 3 },
  { label: "Firewall & security", phase: 6 },
  { label: "Backups", phase: 7 },
  { label: "Monitoring", phase: 2 },
  { label: "Logs", phase: 2 },
  { path: "/activity", label: "Activity log", adminOnly: true },
  { path: "/settings/security", label: "Account security" },
];

function Shell({ me, onSignOut }: { me: Me; onSignOut: () => void }) {
  const path = usePath();
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";
  const items = nav.filter((n) => !n.adminOnly || isAdmin);

  let page;
  if (path === "/settings/security") page = <Security me={me} />;
  else if (path === "/activity" && isAdmin) page = <Activity />;
  else page = <Overview canManage={isAdmin} />;

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <aside className="border-b border-slate-200 bg-white md:flex md:w-60 md:shrink-0 md:flex-col md:border-b-0 md:border-r dark:border-slate-800 dark:bg-slate-900">
        <div className="px-5 py-4 text-lg font-semibold">Server Panel</div>
        <nav aria-label="Main" className="flex gap-1 overflow-x-auto px-3 pb-3 md:flex-1 md:flex-col md:overflow-visible">
          {items.map((item) => {
            const disabled = !item.path;
            const current = item.path === path || (item.path === "/" && !items.some((i) => i.path && i.path !== "/" && i.path === path));
            return (
              <button
                key={item.label}
                type="button"
                disabled={disabled}
                aria-current={current && !disabled ? "page" : undefined}
                onClick={() => item.path && navigate(item.path)}
                title={disabled ? `Coming in phase ${item.phase}` : undefined}
                className={[
                  "flex shrink-0 items-center justify-between gap-2 rounded-md px-3 py-2 text-left text-sm",
                  current && !disabled
                    ? "bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900"
                    : "text-slate-700 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800",
                  disabled ? "cursor-not-allowed opacity-50 hover:bg-transparent dark:hover:bg-transparent" : "",
                ].join(" ")}
              >
                <span>{item.label}</span>
                {disabled && <span className="hidden text-xs md:inline">Soon</span>}
              </button>
            );
          })}
        </nav>
        <div className="hidden border-t border-slate-200 px-5 py-4 text-sm md:block dark:border-slate-800">
          <div className="truncate font-medium" title={me.user.email}>
            {me.user.email}
          </div>
          <div className="text-xs capitalize text-slate-500 dark:text-slate-400">{me.user.role.replace("_", " ")}</div>
          <Button variant="ghost" className="mt-2 -ml-3" onClick={onSignOut}>
            Sign out
          </Button>
        </div>
      </aside>
      <main className="min-w-0 flex-1 px-4 py-6 md:px-8">
        <div className="mx-auto max-w-6xl">
          <div className="mb-4 flex justify-end md:hidden">
            <Button variant="ghost" onClick={onSignOut}>
              Sign out
            </Button>
          </div>
          {me.recovery_codes_left === 0 && (
            <div className="mb-6">
              <Alert tone="warning">
                You have no recovery codes left.{" "}
                <button className="underline" onClick={() => navigate("/settings/security")}>
                  Create new ones
                </button>{" "}
                so you can still sign in if you lose your phone.
              </Alert>
            </div>
          )}
          {page}
        </div>
      </main>
    </div>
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
  if (!status.data.claimed) return <Claim onDone={refresh} />;
  if (me.isPending && me.fetchStatus !== "idle") return <Loading />;
  if (!me.data) return <Login onSignedIn={refresh} notice={notice} />;

  const u = me.data.user;
  if (!u.totp_enabled && (u.role === "owner" || u.role === "admin")) {
    return <EnrollTOTP onDone={refresh} onSignOut={() => void signOut()} />;
  }
  return <Shell me={me.data} onSignOut={() => void signOut()} />;
}

function Loading() {
  return (
    <div className="flex min-h-screen items-center justify-center text-sm text-slate-500" role="status">
      Loading…
    </div>
  );
}
