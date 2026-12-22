import { FormEvent, useState } from "react";
import { api, errorMessage } from "../api";
import { Alert, AuthButton, AuthLayout, AuthLink, Field } from "../components/ui";

export default function Login({ onSignedIn, notice }: { onSignedIn: () => void; notice?: string }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [challenge, setChallenge] = useState("");
  const [code, setCode] = useState("");
  const [useRecovery, setUseRecovery] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submitPassword = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const res = await api.login(email, password);
      if (res.mfa_required && res.challenge) {
        setChallenge(res.challenge);
        setPassword("");
      } else {
        onSignedIn();
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const submitCode = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.mfa(challenge, useRecovery ? "" : code, useRecovery ? code : "");
      onSignedIn();
    } catch (err) {
      const e = err as { code?: string };
      if (e.code === "expired") {
        setChallenge("");
        setCode("");
      }
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  if (challenge) {
    return (
      <AuthLayout
        title="Two-step login"
        subtitle={
          useRecovery
            ? "Enter one of your recovery codes. Each code works once."
            : "Enter the 6-digit code from your authenticator app."
        }
      >
        <form onSubmit={(e) => void submitCode(e)} className="space-y-6">
          {useRecovery ? (
            <Field
              tall
              key="rc"
              label="Recovery code"
              autoComplete="off"
              spellCheck={false}
              required
              value={code}
              onChange={(e) => setCode(e.target.value)}
            />
          ) : (
            <Field
              tall
              key="totp"
              label="6-digit code"
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={7}
              required
              autoFocus
              value={code}
              onChange={(e) => setCode(e.target.value)}
            />
          )}
          {error && <Alert>{error}</Alert>}
          <AuthButton disabled={busy || !code.trim()}>{busy ? "Checking…" : "Sign in"}</AuthButton>
          <AuthLink
            onClick={() => {
              setUseRecovery(!useRecovery);
              setCode("");
              setError("");
            }}
          >
            {useRecovery ? "Use my authenticator app instead" : "Lost your phone? Use a recovery code"}
          </AuthLink>
        </form>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      title="Sign in"
      below={
        <>
          Locked out? On the server, run{" "}
          <code className="whitespace-nowrap font-mono text-[13px] text-ink">sudo skpanel admin reset-password</code>
        </>
      }
    >
      <form onSubmit={(e) => void submitPassword(e)} className="space-y-6">
        {notice && <Alert tone="info">{notice}</Alert>}
        <Field
          tall
          label="Email"
          type="email"
          autoComplete="username"
          required
          autoFocus
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <Field
          tall
          label="Password"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error && <Alert>{error}</Alert>}
        <AuthButton disabled={busy}>{busy ? "Signing in…" : "Continue"}</AuthButton>
      </form>
    </AuthLayout>
  );
}
