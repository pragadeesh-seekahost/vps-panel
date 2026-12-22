import { useQuery } from "@tanstack/react-query";
import { lazy, Suspense, useState } from "react";
import { ShieldAlert, SquareTerminal } from "lucide-react";
import { api, errorMessage } from "../api";
import { Alert, Button, Card, Detail, Details, PageHeader, Row } from "../components/ui";
import { useMe } from "../session";

const TerminalView = lazy(() => import("../components/TerminalView"));

export default function ServerTerminal() {
  const me = useMe();
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo });
  const sessions = useQuery({ queryKey: ["sessions"], queryFn: api.sessions });
  const [opened, setOpened] = useState<Date>();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const myIP = sessions.data?.sessions.find((s) => s.id === sessions.data.current)?.ip;

  const start = async () => {
    setError(undefined);
    setBusy(true);
    try {
      await api.terminalReady();
      setOpened(new Date());
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <PageHeader title="Server terminal" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-9" title={`root@${info.data?.hostname ?? "server"}`} icon={<SquareTerminal />}>
          {opened ? (
            <Suspense fallback={<p className="text-sm text-ink-muted">Loading the terminal…</p>}>
              <TerminalView path="/api/v1/terminal" label="root" />
            </Suspense>
          ) : (
            <div className="flex min-h-[320px] flex-col items-start justify-center gap-4 rounded-xl bg-code p-6 xl:min-h-[440px]">
              <p className="max-w-lg text-sm text-code-ink">
                Opening the terminal asks for your password, and each session is recorded in the activity log.
              </p>
              {error && <Alert>{error}</Alert>}
              <Button disabled={busy} onClick={() => void start()}>
                {busy ? "Opening…" : "Open root terminal"}
              </Button>
            </div>
          )}
        </Card>
        <div className="flex flex-col gap-6 xl:col-span-3">
          <Card wash="warm" title="Root access" icon={<ShieldAlert />}>
            <p className="text-sm text-ink-muted">
              Full control of the whole server, the same as logging in with SSH as root. For one website, use the
              Terminal tab on that website instead: it cannot touch the others.
            </p>
            {opened && (
              <Button className="mt-4" variant="secondary" onClick={() => setOpened(undefined)}>
                Close terminal
              </Button>
            )}
          </Card>
          <Card className="xl:flex-1" title="This session">
            <Details>
              <Detail k="Opened">
                {opened ? opened.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" }) : "Not yet"}
              </Detail>
              {myIP && <Detail k="From">{myIP}</Detail>}
              <Detail k="By">{me.user.email}</Detail>
            </Details>
            <p className="mt-3 text-xs text-ink-faint">Opening and closing it is written to the activity log.</p>
          </Card>
        </div>
      </Row>
    </>
  );
}
