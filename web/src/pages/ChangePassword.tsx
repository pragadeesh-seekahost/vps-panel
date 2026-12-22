import { FormEvent, useState } from "react";
import { api, errorMessage } from "../api";
import { Alert, AuthButton, AuthLayout, AuthLink, Field } from "../components/ui";

export default function ChangePassword({
  email,
  onDone,
  onSignOut,
}: {
  email: string;
  onDone: () => void;
  onSignOut: () => void;
}) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [again, setAgain] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (next !== again) {
      setError("The new passwords don't match.");
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      await api.changePassword(current, next);
      onDone();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <AuthLayout title="Welcome" subtitle={`Choose your own password for ${email}. The temporary one stops working.`}>
      <form onSubmit={(e) => void submit(e)} className="space-y-5">
        <Field
          tall
          label="Temporary password"
          type="password"
          autoComplete="current-password"
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
          required
        />
        <Field
          tall
          label="New password"
          type="password"
          autoComplete="new-password"
          value={next}
          onChange={(e) => setNext(e.target.value)}
          hint="At least 12 characters. A few random words work well."
          required
        />
        <Field
          tall
          label="New password again"
          type="password"
          autoComplete="new-password"
          value={again}
          onChange={(e) => setAgain(e.target.value)}
          required
        />
        {error && <Alert>{error}</Alert>}
        <AuthButton disabled={busy || !current || !next || !again}>Save password</AuthButton>
        <AuthLink muted onClick={onSignOut}>
          Sign out
        </AuthLink>
      </form>
    </AuthLayout>
  );
}
