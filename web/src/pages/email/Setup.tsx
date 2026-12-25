import { useMutation } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Mail } from "lucide-react";
import { api, errorMessage, Job, MailSecurity, MailSettings, MailStatus } from "../../api";
import { Alert, Button, Card, Choice, Field, Row } from "../../components/ui";

interface Service {
  id: string;
  label: string;
  host: string;
  username?: string;
  hint: string;
}

const services: Service[] = [
  {
    id: "gmail",
    label: "Gmail",
    host: "smtp.gmail.com",
    hint: "Your Gmail address, and an app password made under Google Account, Security, App passwords.",
  },
  { id: "brevo", label: "Brevo", host: "smtp-relay.brevo.com", hint: "The SMTP login and key from Brevo, SMTP & API." },
  {
    id: "ses",
    label: "Amazon SES",
    host: "email-smtp.us-east-1.amazonaws.com",
    hint: "SMTP credentials made in the SES console. Change the region in the server name if yours is another.",
  },
  {
    id: "mailgun",
    label: "Mailgun",
    host: "smtp.mailgun.org",
    hint: "The SMTP login of your sending domain in Mailgun.",
  },
  {
    id: "sendgrid",
    label: "SendGrid",
    host: "smtp.sendgrid.net",
    username: "apikey",
    hint: "The username is apikey, and the password is a SendGrid API key.",
  },
  { id: "other", label: "Other", host: "", hint: "The SMTP details your email service gives you." },
];

const fixes = [
  ["WordPress", "Password resets and new-user emails"],
  ["Contact forms", "Visitors' messages reach your inbox"],
  ["Shops", "Order and payment emails to buyers"],
  ["Apps", "Node.js and Python apps send to localhost, port 25, with no login"],
];

function serviceOf(host: string): string {
  return services.find((s) => s.host !== "" && s.host === host)?.id ?? (host ? "other" : "brevo");
}

const empty: MailSettings = {
  host: "smtp-relay.brevo.com",
  port: 587,
  security: "starttls",
  username: "",
  password: "",
  from: "",
};

/** The email service form. Saved settings fill it in; their password stays on the server unless replaced. */
export function Setup({
  status,
  onStarted,
  onCancel,
}: {
  status: MailStatus;
  onStarted: (job: Job) => void;
  onCancel?: () => void;
}) {
  const saved = status.settings;
  const [s, setS] = useState<MailSettings>(saved ? { ...saved, password: "" } : empty);
  const [service, setService] = useState(serviceOf(s.host));
  const set = (patch: Partial<MailSettings>) => setS({ ...s, ...patch });
  const pick = (id: string) => {
    const svc = services.find((x) => x.id === id)!;
    setService(id);
    setS({ ...s, host: svc.host, port: 587, security: "starttls", username: svc.username ?? s.username });
  };
  const keepsPassword = !!saved && saved.host === s.host.trim().toLowerCase() && saved.username === s.username.trim();
  const turnOn = useMutation({ mutationFn: () => api.mailTurnOn(s), onSuccess: (r) => onStarted(r.job) });
  const turnOff = useMutation({ mutationFn: api.mailTurnOff, onSuccess: onCancel });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    turnOn.mutate();
  };
  const hint = services.find((x) => x.id === service)!.hint;

  return (
    <Row className="xl:grid-cols-12">
      <Card className="xl:col-span-8" title="Connect an email service" icon={<Mail />}>
        <form onSubmit={submit} className="space-y-5">
          {status.server.foreign && (
            <Alert tone="warning">
              This server already has its own Postfix settings. Turning on website email replaces them.
            </Alert>
          )}
          <Choice
            label="Email service"
            showLabel
            value={service}
            onChange={pick}
            options={services.map((x) => ({ value: x.id, label: x.label }))}
          />
          <div className="grid grid-cols-1 gap-4 md:grid-cols-[1fr_120px_auto]">
            <Field label="Server" required value={s.host} onChange={(e) => set({ host: e.target.value })} />
            <Field
              label="Port"
              type="number"
              required
              min={1}
              max={65535}
              value={s.port}
              onChange={(e) => set({ port: Number(e.target.value) })}
            />
            <div>
              <span className="mb-1.5 block text-sm text-ink-muted">Security</span>
              <div className="flex h-10 items-center">
                <Choice<MailSecurity>
                  label="Security"
                  value={s.security}
                  onChange={(v) => set({ security: v, port: v === "tls" ? 465 : 587 })}
                  options={[
                    { value: "starttls", label: "STARTTLS" },
                    { value: "tls", label: "TLS" },
                  ]}
                />
              </div>
            </div>
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field
              label="Username"
              required
              autoComplete="off"
              value={s.username}
              onChange={(e) => set({ username: e.target.value })}
              hint={hint}
            />
            <Field
              label="Password"
              type="password"
              required={!keepsPassword}
              autoComplete="new-password"
              value={s.password}
              onChange={(e) => set({ password: e.target.value })}
              hint={keepsPassword ? "Leave empty to keep the saved password." : undefined}
            />
          </div>
          <Field
            label="Send-from address"
            type="email"
            required
            placeholder="noreply@example.com"
            value={s.from}
            onChange={(e) => set({ from: e.target.value })}
            hint="Emails that don't name a sender go out from this address, and failed-delivery notices come back to it. Your email service must let you send from it."
          />
          {(turnOn.isError || turnOff.isError) && <Alert>{errorMessage(turnOn.error ?? turnOff.error)}</Alert>}
          <div className="flex flex-wrap items-center gap-4">
            <Button type="submit" disabled={turnOn.isPending}>
              {turnOn.isPending ? "Signing in…" : status.enabled ? "Check and save" : "Check and turn on"}
            </Button>
            {onCancel && (
              <Button variant="secondary" onClick={onCancel}>
                Cancel
              </Button>
            )}
            <span className="text-sm text-ink-muted">
              The panel signs in to the service first. Nothing changes if that fails.
            </span>
          </div>
          {status.enabled && (
            <div className="border-t border-line pt-5">
              <Button variant="danger" size="sm" disabled={turnOff.isPending} onClick={() => turnOff.mutate()}>
                Turn off website email
              </Button>
              <p className="mt-2 text-sm text-ink-muted">
                Websites' emails are then refused instead of sent. The settings are kept for turning it on again.
              </p>
            </div>
          )}
        </form>
      </Card>
      <Card className="xl:col-span-4" wash="brand" title="What this fixes">
        <p className="text-sm text-ink-muted">
          Websites send emails on their own. Without an email service, most of those emails never arrive.
        </p>
        <ul className="mt-4 divide-y divide-line">
          {fixes.map(([k, v]) => (
            <li key={k} className="py-3">
              <div className="text-sm font-medium">{k}</div>
              <div className="mt-0.5 text-sm text-ink-muted">{v}</div>
            </li>
          ))}
        </ul>
      </Card>
    </Row>
  );
}
