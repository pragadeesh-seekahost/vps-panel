import { useQuery } from "@tanstack/react-query";
import { lazy, Suspense, useState } from "react";
import { SquareTerminal } from "lucide-react";
import { api, errorMessage } from "../../api";
import { Alert, Button, Card, PageHeader, Row } from "../../components/ui";

const TerminalView = lazy(() => import("../../components/TerminalView"));

export default function UpdateTerminal() {
  const sec = useQuery({ queryKey: ["security"], queryFn: api.security });
  const stuck = sec.data?.checks.find((c) => c.id === "updates_finished");
  const [opened, setOpened] = useState(false);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  const start = async () => {
    setError(undefined);
    setBusy(true);
    try {
      await api.terminalReady();
      setOpened(true);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <PageHeader title="Finish the update" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-9" title="Ubuntu update" icon={<SquareTerminal />}>
          {opened ? (
            <Suspense fallback={<p className="text-sm text-ink-muted">Loading the terminal…</p>}>
              <TerminalView path="/api/v1/security/updates/terminal" label="update" />
            </Suspense>
          ) : (
            <div className="flex min-h-[320px] flex-col items-start justify-center gap-4 rounded-xl bg-code p-6 xl:min-h-[440px]">
              <p className="max-w-lg text-sm text-code-ink">
                {stuck?.status === "fail"
                  ? stuck.detail
                  : "Every update finished. You can still open this to run the update with its questions shown."}
              </p>
              {error && <Alert>{error}</Alert>}
              <Button disabled={busy} onClick={() => void start()}>
                {busy ? "Opening…" : "Continue the update"}
              </Button>
            </div>
          )}
        </Card>
        <Card className="xl:col-span-3" wash="warm" title="Answering the questions">
          <div className="space-y-3 text-sm text-ink-muted">
            <p>
              The update goes on from where it stopped and shows each question. Use the arrow keys, Space to tick and
              Enter to go on.
            </p>
            <p>
              Asked which disk to install GRUB on, tick the server's main disk, usually /dev/sda or /dev/vda, not a
              partition.
            </p>
            <p>Your own changes to settings files are kept without asking.</p>
            <p>Closing this page does not stop the update. Open it again to see where it is.</p>
          </div>
        </Card>
      </Row>
    </>
  );
}
