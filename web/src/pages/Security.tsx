import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { KeyRound, LockKeyhole, MonitorSmartphone } from "lucide-react";
import { api, errorMessage, Me } from "../api";
import { Alert, Badge, Button, Card, Field, PageHeader, RecoveryCodes, Row } from "../components/ui";
import { describeBrowser, formatDateTime, timeAgo } from "../format";

function Sessions() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["sessions"], queryFn: api.sessions });
  const revoke = useMutation({
    mutationFn: api.revokeSession,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["sessions"] }),
  });
  return (
    <Card className="xl:col-span-7" title="Signed-in devices" icon={<MonitorSmartphone />}>
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {revoke.isError && <Alert>{errorMessage(revoke.error)}</Alert>}
      <ul className="divide-y divide-line">
        {q.data?.sessions.map((s) => (
          <li key={s.id} className="flex flex-wrap items-center justify-between gap-3 py-3.5 first:pt-0 last:pb-0">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2 text-sm font-medium">
                {describeBrowser(s.user_agent)}
                {s.id === q.data.current && <Badge tone="brand">This device</Badge>}
              </div>
              <div className="mt-0.5 text-xs text-ink-faint">
                {s.ip}, signed in {formatDateTime(s.created_at)}, active {timeAgo(s.last_seen)}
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
      <p className="mt-4 border-t border-line pt-4 text-xs text-ink-faint">
        Sessions end after 30 minutes of inactivity or 12 hours.
      </p>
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
    <Card title="Password" icon={<LockKeyhole />}>
      <form onSubmit={submit}>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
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
            placeholder="At least 12 characters"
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
        </div>
        {(m.isError || done) && (
          <div className="mt-5">
            {m.isError && <Alert>{errorMessage(m.error)}</Alert>}
            {done && <Alert tone="success">Password changed.</Alert>}
          </div>
        )}
        <div className="mt-5 flex flex-wrap items-center gap-4">
          <Button type="submit" variant="secondary" disabled={m.isPending || mismatch}>
            {m.isPending ? "Saving…" : "Change password"}
          </Button>
          <span className="text-sm text-ink-muted">Changing your password signs out every other device.</span>
        </div>
      </form>
    </Card>
  );
}

function TwoStep({ me }: { me: Me }) {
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
  const low = left <= 3;
  return (
    <Card
      className="xl:col-span-5"
      follow
      wash={low && !m.data ? "warm" : "brand"}
      title="Two-step login"
      icon={<KeyRound />}
      bodyClass="flex flex-col"
    >
      <p className="text-sm text-ink-muted">Your account needs a code from your authenticator app at every sign-in.</p>
      {m.data ? (
        <div className="mt-5 space-y-3">
          <Alert tone="success">New recovery codes created. Your old codes no longer work.</Alert>
          <RecoveryCodes codes={m.data.recovery_codes} />
        </div>
      ) : (
        <>
          <div className="mt-5 flex items-baseline gap-2">
            <span className="text-2xl font-medium tabular-nums">{left}</span>
            <span className="text-sm text-ink-muted">of 10 recovery codes left</span>
          </div>
          <div className="mt-3 grid grid-cols-10 gap-1.5" aria-hidden>
            {Array.from({ length: 10 }, (_, i) => (
              <span key={i} className={`h-2 rounded-full ${i < left ? (low ? "bg-amber" : "bg-brand") : "bg-track"}`} />
            ))}
          </div>
          {low && <p className="mt-5 text-sm">You're running low on recovery codes. Create new ones.</p>}
          <div className="mt-auto pt-5">
            {open ? (
              <form
                className="space-y-3"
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
                  <Button variant="secondary" onClick={() => setOpen(false)}>
                    Cancel
                  </Button>
                </div>
              </form>
            ) : (
              <Button variant={low ? "primary" : "secondary"} onClick={() => setOpen(true)}>
                Create new recovery codes
              </Button>
            )}
          </div>
        </>
      )}
    </Card>
  );
}

export default function Security({ me }: { me: Me }) {
  return (
    <>
      <PageHeader title="Account security" subtitle={me.user.email} />
      <Row className="xl:grid-cols-12">
        <Sessions />
        <TwoStep me={me} />
      </Row>
      <Row>
        <ChangePassword />
      </Row>
    </>
  );
}
