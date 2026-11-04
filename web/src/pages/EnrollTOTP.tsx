import { useEffect, useState } from "react";
import { api, errorMessage, TOTPSetup } from "../api";
import TOTPStep from "../components/TOTPStep";
import { Alert, AuthLayout, Button, RecoveryCodes } from "../components/ui";

// Shown after `skpanel admin disable-2fa`: the owner must set up a new
// authenticator before using the panel.
export default function EnrollTOTP({ onDone, onSignOut }: { onDone: () => void; onSignOut: () => void }) {
  const [setup, setSetup] = useState<TOTPSetup | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    api.totpSetup().then(setSetup, (e) => setError(errorMessage(e)));
  }, []);

  const confirm = async (code: string) => {
    if (!setup) return;
    setBusy(true);
    setError("");
    try {
      setCodes((await api.totpConfirm(setup.ticket, code)).recovery_codes);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  if (codes) {
    return (
      <AuthLayout title="Save your new recovery codes" subtitle="Your old recovery codes no longer work.">
        <div className="space-y-5">
          <RecoveryCodes codes={codes} />
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-0.5" checked={saved} onChange={(e) => setSaved(e.target.checked)} />
            <span>I've saved my recovery codes.</span>
          </label>
          <Button className="w-full" disabled={!saved} onClick={onDone}>
            Go to the panel
          </Button>
        </div>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout title="Set up two-step login" subtitle="Two-step login was reset from the server. Add your account to an authenticator app to continue.">
      {setup ? <TOTPStep setup={setup} busy={busy} error={error} onSubmit={confirm} submitLabel="Turn on two-step login" /> : error ? <Alert>{error}</Alert> : <p className="text-sm">Loading…</p>}
      <Button variant="ghost" className="mt-3 w-full" onClick={onSignOut}>
        Sign out
      </Button>
    </AuthLayout>
  );
}
