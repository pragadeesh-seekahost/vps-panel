import { lazy, Suspense, useState } from "react";
import { ShieldAlert, SquareTerminal } from "lucide-react";
import { api, errorMessage } from "../api";
import { Alert, Button, Card } from "../components/ui";

const TerminalView = lazy(() => import("../components/TerminalView"));

/** A root shell on the server, for owners and admins. */
export default function ServerTerminal() {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  const start = async () => {
    setError(undefined);
    setBusy(true);
    try {
      await api.terminalReady(); // asks for the password if needed
      setOpen(true);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card
      title="Server terminal"
      description="A command line as root: full control of the whole server, the same as logging in with SSH as root."
    >
      {open ? (
        <Suspense
          fallback={
            <p className="text-sm text-ink-muted">Loading the terminal…</p>
          }
        >
          <TerminalView path="/api/v1/terminal" label="root" />
        </Suspense>
      ) : (
        <div className="space-y-4">
          <div className="flex gap-3 rounded-control border border-warn/30 bg-warn/10 p-4 text-sm text-ink">
            <ShieldAlert
              size={20}
              className="mt-0.5 shrink-0 text-warn"
              aria-hidden
            />
            <p>
              Commands run here can change or delete anything on the server,
              including every website. Opening the terminal asks for your
              password, and each session is recorded in the activity log. For
              work on one website, use the Terminal tab on that website instead:
              it cannot touch the others.
            </p>
          </div>
          {error && <Alert>{error}</Alert>}
          <Button disabled={busy} onClick={() => void start()}>
            <SquareTerminal size={16} aria-hidden />{" "}
            {busy ? "Opening…" : "Open root terminal"}
          </Button>
        </div>
      )}
    </Card>
  );
}
