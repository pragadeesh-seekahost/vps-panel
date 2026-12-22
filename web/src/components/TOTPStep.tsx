import { FormEvent, useState } from "react";
import { TOTPSetup } from "../api";
import { Alert, AuthButton, AuthLink, Field } from "./ui";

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
  onSubmit: (code: string) => Promise<void>;
  submitLabel: string;
}) {
  const [code, setCode] = useState("");
  const [showSecret, setShowSecret] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void onSubmit(code);
  };
  return (
    <form onSubmit={submit} className="space-y-6">
      <ol className="list-decimal space-y-1.5 pl-5 text-sm text-ink-muted">
        <li>
          Open an authenticator app on your phone (Google Authenticator, Microsoft Authenticator, 1Password, Authy…).
        </li>
        <li>Scan this QR code.</li>
        <li>Enter the 6-digit code the app shows.</li>
      </ol>
      <div className="flex flex-col items-center gap-3">
        {/* Always dark on white: phones scan that best, in either theme. */}
        <div className="rounded-xl bg-white p-2 ring-1 ring-inset ring-line">
          <img src={setup.qr_code} alt="QR code for your authenticator app" width={176} height={176} />
        </div>
        <div className="w-full text-center text-sm">
          {showSecret ? (
            <div>
              <div className="text-ink-muted">Or enter this key manually:</div>
              <code className="mt-1 block break-all font-mono text-base tracking-wider text-ink">
                {setup.totp_secret.replace(/(.{4})/g, "$1 ").trim()}
              </code>
            </div>
          ) : (
            <AuthLink onClick={() => setShowSecret(true)}>Can't scan? Enter a key instead</AuthLink>
          )}
        </div>
      </div>
      <Field
        tall
        label="6-digit code"
        placeholder="000 000"
        inputMode="numeric"
        autoComplete="one-time-code"
        pattern="[0-9 ]{6,7}"
        maxLength={7}
        required
        value={code}
        onChange={(e) => setCode(e.target.value)}
      />
      {error && <Alert>{error}</Alert>}
      <AuthButton disabled={busy || code.replace(/\s/g, "").length !== 6}>
        {busy ? "Checking…" : submitLabel}
      </AuthButton>
    </form>
  );
}
