import { FormEvent, useState } from "react";
import { api, errorMessage, TOTPSetup } from "../api";
import TOTPStep from "../components/TOTPStep";
import { Alert, AuthLayout, Button, Field, RecoveryCodes } from "../components/ui";

type Step = "code" | "account" | "totp" | "codes";

export default function Claim({ onDone }: { onDone: () => void }) {
  const [step, setStep] = useState<Step>("code");
  const [code, setCode] = useState("");
  const [setup, setSetup] = useState<TOTPSetup | null>(null);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [codes, setCodes] = useState<string[]>([]);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [accountError, setAccountError] = useState<{ email?: string; password?: string }>({});

  const submitCode = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      setSetup(await api.claimStart(code));
      setStep("account");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const submitAccount = (e: FormEvent) => {
    e.preventDefault();
    const errs: typeof accountError = {};
    if (password.length < 12) errs.password = "Use at least 12 characters.";
    else if (password !== confirm) errs.password = "The passwords don't match.";
    setAccountError(errs);
    if (!errs.password) setStep("totp");
  };

  const submitTotp = async (totp: string) => {
    if (!setup) return;
    setBusy(true);
    setError("");
    try {
      const res = await api.claimComplete({ ticket: setup.ticket, email, password, code: totp });
      setCodes(res.recovery_codes ?? []);
      setStep("codes");
    } catch (err) {
      const e = err as { code?: string; message: string };
      if (e.code === "weak_password") {
        setAccountError({ password: e.message });
        setStep("account");
      } else if (e.code === "invalid_email") {
        setAccountError({ email: e.message });
        setStep("account");
      } else if (e.code === "expired") {
        setError(e.message);
        setStep("code");
      } else {
        setError(errorMessage(err));
      }
    } finally {
      setBusy(false);
    }
  };

  if (step === "code") {
    return (
      <AuthLayout
        step="Step 1 of 4"
        title="Claim this server"
        subtitle="Prove you own this server by entering its one-time claim code."
      >
        <form onSubmit={submitCode} className="space-y-5">
          <Alert tone="info">
            The code is shown when you log in to the server over SSH. You can also run <code className="font-mono">sudo skpanel claim-token</code>.
          </Alert>
          <Field
            label="Claim code"
            placeholder="xxxx-xxxx-xxxx-xxxx"
            autoComplete="off"
            spellCheck={false}
            required
            value={code}
            onChange={(e) => setCode(e.target.value)}
          />
          {error && <Alert>{error}</Alert>}
          <Button type="submit" className="w-full" disabled={busy || !code.trim()}>
            {busy ? "Checking…" : "Continue"}
          </Button>
        </form>
      </AuthLayout>
    );
  }

  if (step === "account") {
    return (
      <AuthLayout step="Step 2 of 4" title="Create your admin account" subtitle="You'll use this to sign in to the panel.">
        <form onSubmit={submitAccount} className="space-y-4">
          <Field label="Email" type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} error={accountError.email} />
          <Field
            label="Password"
            type="password"
            autoComplete="new-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            hint="At least 12 characters. A short sentence is easy to remember and hard to guess."
            error={accountError.password}
          />
          <Field label="Confirm password" type="password" autoComplete="new-password" required value={confirm} onChange={(e) => setConfirm(e.target.value)} />
          <Button type="submit" className="w-full">
            Continue
          </Button>
        </form>
      </AuthLayout>
    );
  }

  if (step === "totp" && setup) {
    return (
      <AuthLayout step="Step 3 of 4" title="Set up two-step login" subtitle="Every sign-in will need a code from your phone as well as your password.">
        <TOTPStep setup={setup} busy={busy} error={error} onSubmit={submitTotp} submitLabel="Create account" />
        <Button variant="ghost" className="mt-3 w-full" onClick={() => setStep("account")}>
          Back
        </Button>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      step="Step 4 of 4"
      title="Save your recovery codes"
      subtitle="If you lose your phone, each of these codes lets you sign in once. Store them somewhere safe, like a password manager."
    >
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
