import { useState } from "react";
import { LifeBuoy } from "lucide-react";
import { api, errorMessage } from "../../api";
import { Alert, Button, Card } from "../../components/ui";

export function SupportCard() {
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const download = async () => {
    setError(undefined);
    setBusy(true);
    try {
      await api.supportBundle();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title="Need help?" icon={<LifeBuoy />}>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-2xl text-sm text-ink-muted">
          Send SeekaHost support a file that shows what is going on: health checks, service states, versions and recent
          logs. Passwords, keys and tokens are removed; website files, databases and backups are never included.
        </p>
        <Button variant="secondary" disabled={busy} onClick={() => void download()}>
          {busy ? "Collecting… (up to a minute)" : "Download support file"}
        </Button>
      </div>
      {error && (
        <div className="mt-3">
          <Alert>{error}</Alert>
        </div>
      )}
    </Card>
  );
}
