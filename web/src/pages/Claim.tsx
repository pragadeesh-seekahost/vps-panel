import { FormEvent, useState } from "react";
import { api, errorMessage, TOTPSetup } from "../api";
import TOTPStep from "../components/TOTPStep";
import { Alert, AuthButton, AuthLayout, AuthLink, AuthNote, Checkbox, Field, RecoveryCodes } from "../components/ui";

type Step = "code" | "account" | "totp" | "codes";

export default function Claim({
  onDone,
  rootPasswordAvailable,
}: {
  onDone: () => void;
  rootPasswordAvailable: boolean;
}) {
  const [step, setStep] = useState<Step>("code");
  const [code, setCode] = useState("");
  const [useRoot, setUseRoot] = useState(false);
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
      setSetup(await api.claimStart(useRoot ? { root_password: code } : { code }));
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
      <AuthLayout step={{ at: 1, of: 4 }} title="Claim this server">
        <form onSubmit={(e) => void submitCode(e)} className="space-y-5">
          {useRoot ? (
            <>
              <AuthNote>Enter the root password from your server's welcome email.</AuthNote>
              <Field
                tall
                key="root"
                label="Root password"
                type="password"
                autoComplete="off"
                required
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </>
          ) : (
            <>
              <AuthNote>
                The claim code is shown when you log in to the server over SSH. You can also run{" "}
                <code className="font-mono text-[13px] text-ink">sudo skpanel claim-token</code>.
              </AuthNote>
              <Field
                tall
                key="code"
                label="Claim code"
                placeholder="xxxx-xxxx-xxxx-xxxx"
                autoComplete="off"
                spellCheck={false}
                required
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </>
          )}
          {error && <Alert>{error}</Alert>}
          <AuthButton disabled={busy || !code.trim()}>{busy ? "Checking…" : "Continue"}</AuthButton>
          {rootPasswordAvailable && (
            <AuthLink
              onClick={() => {
                setUseRoot(!useRoot);
                setCode("");
                setError("");
              }}
            >
              {useRoot ? "Use the claim code instead" : "Use the root password instead"}
            </AuthLink>
          )}
        </form>
      </AuthLayout>
    );
  }

  if (step === "account") {
    return (
      <AuthLayout
        step={{ at: 2, of: 4 }}
        title="Create your admin account"
        subtitle="You'll use this to sign in to the panel."
      >
        <form onSubmit={submitAccount} className="space-y-5">
          <Field
            tall
            label="Email"
            type="email"
            autoComplete="username"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            error={accountError.email}
          />
          <Field
            tall
            label="Password"
            type="password"
            autoComplete="new-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            hint="At least 12 characters. A short sentence is easy to remember and hard to guess."
            error={accountError.password}
          />
          <Field
            tall
            label="Confirm password"
            type="password"
            autoComplete="new-password"
            required
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
          />
          <AuthButton>Continue</AuthButton>
        </form>
      </AuthLayout>
    );
  }

  if (step === "totp" && setup) {
    return (
      <AuthLayout
        step={{ at: 3, of: 4 }}
        title="Set up two-step login"
        subtitle="Every sign-in will need a code from your phone as well as your password."
      >
        <TOTPStep setup={setup} busy={busy} error={error} onSubmit={submitTotp} submitLabel="Create account" />
        <div className="mt-4">
          <AuthLink muted onClick={() => setStep("account")}>
            Back
          </AuthLink>
        </div>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      step={{ at: 4, of: 4 }}
      title="Save your recovery codes"
      subtitle="If you lose your phone, each of these codes lets you sign in once. Store them somewhere safe, like a password manager."
    >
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
