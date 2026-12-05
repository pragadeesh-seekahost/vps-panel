import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { api, errorMessage, Me } from "../api";
import { Monitor, Smartphone } from "lucide-react";
import { Alert, Badge, Button, Card, Field, RecoveryCodes } from "../components/ui";
import { describeBrowser, formatDateTime, timeAgo } from "../format";

function Sessions() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["sessions"], queryFn: api.sessions });
  const revoke = useMutation({
    mutationFn: api.revokeSession,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["sessions"] }),
  });
  return (
    <Card
      title="Signed-in devices"
      info="Sign out any device you don't recognise. Sessions end after 30 minutes of inactivity or 12 hours."
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      <ul className="space-y-2">
        {q.data?.sessions.map((s) => (
          <li
            key={s.id}
            className="flex flex-wrap items-center justify-between gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3"
          >
            <div className="flex items-center gap-3">
              <span className="flex h-9 w-9 items-center justify-center rounded-control bg-surface-raised text-ink-muted">
                {/Android|iPhone|iPad/.test(s.user_agent) ? (
                  <Smartphone size={17} aria-hidden />
                ) : (
                  <Monitor size={17} aria-hidden />
                )}
              </span>
              <div>
                <div className="flex items-center gap-2 text-sm font-medium">
                  {describeBrowser(s.user_agent)}
                  {s.id === q.data.current && <Badge tone="accent">This device</Badge>}
                </div>
                <div className="text-xs text-ink-muted">
                  {s.ip} · signed in {formatDateTime(s.created_at)} · active {timeAgo(s.last_seen)}
                </div>
              </div>
            </div>
            {s.id !== q.data.current && (
              <Button variant="secondary" size="sm" disabled={revoke.isPending} onClick={() => revoke.mutate(s.id)}>
                Sign out
              </Button>
            )}
          </li>
        ))}
      </ul>
    </Card>
  );
}

function ChangePassword() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [done, setDone] = useState(false);
  const qc = useQueryClient();
  const m = useMutation({
    mutationFn: () => api.changePassword(current, next),
    onSuccess: () => {
      setDone(true);
      setCurrent("");
      setNext("");
      setConfirm("");
      void qc.invalidateQueries({ queryKey: ["sessions"] });
    },
  });
  const mismatch = confirm !== "" && confirm !== next;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setDone(false);
    if (!mismatch) m.mutate();
  };
  return (
    <Card title="Password" info="Changing your password signs out every other device.">
      <form onSubmit={submit} className="max-w-sm space-y-4">
        <Field
          label="Current password"
          type="password"
          autoComplete="current-password"
          required
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
        />
        <Field
          label="New password"
          type="password"
          autoComplete="new-password"
          required
          minLength={12}
          hint="At least 12 characters."
          value={next}
          onChange={(e) => setNext(e.target.value)}
        />
        <Field
          label="Confirm new password"
          type="password"
          autoComplete="new-password"
          required
          value={confirm}
          error={mismatch ? "The passwords don't match." : undefined}
          onChange={(e) => setConfirm(e.target.value)}
        />
        {m.isError && <Alert>{errorMessage(m.error)}</Alert>}
        {done && <Alert tone="success">Password changed.</Alert>}
        <Button type="submit" disabled={m.isPending || mismatch}>
          {m.isPending ? "Saving…" : "Change password"}
        </Button>
      </form>
    </Card>
  );
}

function RecoveryCodesCard({ me }: { me: Me }) {
  const [password, setPassword] = useState("");
  const [open, setOpen] = useState(false);
  const qc = useQueryClient();
  const m = useMutation({
    mutationFn: () => api.regenerateRecoveryCodes(password),
    onSuccess: () => {
      setPassword("");
      void qc.invalidateQueries({ queryKey: ["me"] });
    },
  });
  const left = me.recovery_codes_left;
  return (
    <Card title="Two-step login" info="Your account needs a code from your authenticator app at every sign-in.">
      <div className="space-y-4">
        <p className="text-sm">
          <span className="font-medium">{left}</span> of 10 recovery codes left.
        </p>
        {left <= 3 && !m.data && <Alert tone="warning">You're running low on recovery codes. Create new ones.</Alert>}
        {m.data ? (
          <div className="space-y-3">
            <Alert tone="success">New recovery codes created. Your old codes no longer work.</Alert>
            <RecoveryCodes codes={m.data.recovery_codes} />
          </div>
        ) : open ? (
          <form
            className="max-w-sm space-y-3"
            onSubmit={(e) => {
              e.preventDefault();
              m.mutate();
            }}
          >
            <Field
              label="Confirm your password"
              type="password"
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            {m.isError && <Alert>{errorMessage(m.error)}</Alert>}
            <div className="flex gap-2">
              <Button type="submit" disabled={m.isPending}>
                Create new codes
              </Button>
              <Button variant="ghost" onClick={() => setOpen(false)}>
                Cancel
              </Button>
            </div>
          </form>
        ) : (
          <Button variant="secondary" onClick={() => setOpen(true)}>
            Create new recovery codes
          </Button>
        )}
      </div>
    </Card>
  );
}

export default function Security({ me }: { me: Me }) {
  return (
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
      <div className="space-y-5">
        <RecoveryCodesCard me={me} />
        <ChangePassword />
      </div>
      <Sessions />
    </div>
  );
}
