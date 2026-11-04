import { FormEvent, useState } from "react";
import { TOTPSetup } from "../api";
import { Alert, Button, Field } from "./ui";

// Shows the QR code and secret for an authenticator app and asks for the
// first code to prove it was added correctly.
export default function TOTPStep({
  setup,
  busy,
  error,
  onSubmit,
  submitLabel,
}: {
  setup: TOTPSetup;
  busy: boolean;
  error?: string;
  onSubmit: (code: string) => void;
  submitLabel: string;
}) {
  const [code, setCode] = useState("");
  const [showSecret, setShowSecret] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    onSubmit(code);
  };
  return (
    <form onSubmit={submit} className="space-y-5">
      <ol className="list-decimal space-y-1 pl-5 text-sm text-slate-600 dark:text-slate-400">
        <li>Open an authenticator app on your phone (Google Authenticator, Microsoft Authenticator, 1Password, Authy…).</li>
        <li>Scan this QR code.</li>
        <li>Enter the 6-digit code the app shows.</li>
      </ol>
      <div className="flex justify-center">
        <img src={setup.qr_code} alt="QR code for your authenticator app" width={200} height={200} className="rounded-md bg-white p-2" />
      </div>
      <div className="text-center text-sm">
        {showSecret ? (
          <div>
            <div className="text-slate-500 dark:text-slate-400">Or enter this key manually:</div>
            <code className="mt-1 block break-all font-mono text-base tracking-wider">{setup.totp_secret.replace(/(.{4})/g, "$1 ").trim()}</code>
          </div>
        ) : (
          <button type="button" className="text-sky-700 underline-offset-2 hover:underline dark:text-sky-400" onClick={() => setShowSecret(true)}>
            Can't scan? Enter a key instead
          </button>
        )}
      </div>
      <Field
        label="6-digit code"
        inputMode="numeric"
        autoComplete="one-time-code"
        pattern="[0-9 ]{6,7}"
        maxLength={7}
        required
        value={code}
        onChange={(e) => setCode(e.target.value)}
      />
      {error && <Alert>{error}</Alert>}
      <Button type="submit" className="w-full" disabled={busy || code.replace(/\s/g, "").length !== 6}>
        {busy ? "Checking…" : submitLabel}
      </Button>
    </form>
  );
}
