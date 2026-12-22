import { useEffect, useState } from "react";
import { api, errorMessage, TOTPSetup } from "../api";
import TOTPStep from "../components/TOTPStep";
import { Alert, AuthButton, AuthLayout, AuthLink, Checkbox, RecoveryCodes } from "../components/ui";

export default function EnrollTOTP({ onDone, onSignOut }: { onDone: () => void; onSignOut: () => void }) {
  const [setup, setSetup] = useState<TOTPSetup | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    api.totpSetup().then(setSetup, (e: unknown) => setError(errorMessage(e)));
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
          <Checkbox label="I've saved my recovery codes." checked={saved} onChange={setSaved} />
          <AuthButton type="button" disabled={!saved} onClick={onDone}>
            Go to the panel
          </AuthButton>
        </div>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      title="Turn on two-step login"
      subtitle="Two-step login was reset from the server. Add your account to an authenticator app to continue."
    >
      {setup ? (
        <TOTPStep setup={setup} busy={busy} error={error} onSubmit={confirm} submitLabel="Turn on two-step login" />
      ) : error ? (
        <Alert>{error}</Alert>
      ) : (
        <p className="text-sm text-ink-muted">Loading…</p>
      )}
      <div className="mt-4">
        <AuthLink muted onClick={onSignOut}>
          Sign out
        </AuthLink>
      </div>
    </AuthLayout>
  );
}
