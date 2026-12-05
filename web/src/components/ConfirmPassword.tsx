import { FormEvent, useEffect, useRef, useState } from "react";
import { ShieldCheck } from "lucide-react";
import { api, errorMessage, setConfirmHandler } from "../api";
import { Alert, Button, Field, Modal } from "./ui";

/**
 * ConfirmPassword asks for the password again when a sensitive action
 * (deleting a site, changing the firewall, managing users…) was not
 * preceded by one in the last few minutes, then lets the action continue.
 */
export default function ConfirmPassword() {
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const resolver = useRef<(ok: boolean) => void>();

  useEffect(() => {
    setConfirmHandler(
      () =>
        new Promise<boolean>((resolve) => {
          resolver.current = resolve;
          setPassword("");
          setError(undefined);
          setOpen(true);
        }),
    );
    return () => setConfirmHandler(null);
  }, []);

  const finish = (ok: boolean) => {
    setOpen(false);
    setPassword("");
    resolver.current?.(ok);
    resolver.current = undefined;
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      await api.confirmPassword(password);
      finish(true);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  if (!open) return null;
  return (
    <Modal
      title="Confirm it's you"
      description="This is a sensitive action. Enter your password to continue; you won't be asked again for 10 minutes."
      onClose={() => finish(false)}
    >
      <form onSubmit={(e) => void submit(e)} className="space-y-4">
        <div className="flex items-center gap-3 rounded-control border border-line bg-surface-raised px-3.5 py-3 text-sm text-ink-muted">
          <ShieldCheck size={18} className="shrink-0 text-accent-strong" aria-hidden />
          This protects your server if someone else gets hold of your open browser.
        </div>
        {error && <Alert>{error}</Alert>}
        <Field
          label="Password"
          type="password"
          autoComplete="current-password"
          autoFocus
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={() => finish(false)}>
            Cancel
          </Button>
          <Button type="submit" disabled={!password || busy}>
            {busy ? "Checking…" : "Continue"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
