import { FormEvent, useState } from "react";
import { api, errorMessage } from "../api";
import { Alert, AuthLayout, Button, Field } from "../components/ui";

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
        <form onSubmit={(e) => void submitCode(e)} className="space-y-4">
          {useRecovery ? (
            <Field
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
          <Button type="submit" className="w-full" disabled={busy || !code.trim()}>
            {busy ? "Checking…" : "Sign in"}
          </Button>
          <button
            type="button"
            className="w-full text-center text-sm font-medium text-accent-strong hover:underline"
            onClick={() => {
              setUseRecovery(!useRecovery);
              setCode("");
              setError("");
            }}
          >
            {useRecovery ? "Use my authenticator app instead" : "Lost your phone? Use a recovery code"}
          </button>
        </form>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout title="Sign in">
      <form onSubmit={(e) => void submitPassword(e)} className="space-y-4">
        {notice && <Alert tone="info">{notice}</Alert>}
        <Field
          label="Email"
          type="email"
          autoComplete="username"
          required
          autoFocus
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <Field
          label="Password"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error && <Alert>{error}</Alert>}
        <Button type="submit" className="w-full" disabled={busy}>
          {busy ? "Signing in…" : "Continue"}
        </Button>
        <p className="text-center text-xs text-ink-faint">
          Locked out? On the server, run <code className="font-mono">sudo skpanel admin reset-password</code>.
        </p>
      </form>
    </AuthLayout>
  );
}
