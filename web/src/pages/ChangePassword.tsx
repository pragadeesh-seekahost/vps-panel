import { FormEvent, useState } from "react";
import { api, errorMessage } from "../api";
import { Alert, AuthLayout, Button, Field } from "../components/ui";

/** Shown at first sign-in with a temporary password from an admin. */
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
    <AuthLayout
      title="Choose your own password"
      subtitle={`You signed in as ${email} with a temporary password. Replace it with one only you know.`}
      step="Welcome"
    >
      <form onSubmit={(e) => void submit(e)} className="space-y-4">
        <Field
          label="Temporary password"
          type="password"
          autoComplete="current-password"
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
          required
        />
        <Field
          label="New password"
          type="password"
          autoComplete="new-password"
          value={next}
          onChange={(e) => setNext(e.target.value)}
          hint="At least 12 characters. A few random words work well."
          required
        />
        <Field
          label="New password again"
          type="password"
          autoComplete="new-password"
          value={again}
          onChange={(e) => setAgain(e.target.value)}
          required
        />
        {error && <Alert>{error}</Alert>}
        <Button type="submit" className="w-full" disabled={busy || !current || !next || !again}>
          Save password
        </Button>
        <button type="button" onClick={onSignOut} className="w-full text-center text-sm text-ink-muted hover:text-ink">
          Sign out
        </button>
      </form>
    </AuthLayout>
  );
}
