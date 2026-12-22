import { useMutation } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Package } from "lucide-react";
import { api, errorMessage, Job, Site, WPStatus } from "../../../api";
import { Alert, Button, Card, Checkbox, EmptyState, Field, Select, ShownSecrets } from "../../../components/ui";
import { navigate } from "../../../router";
import { useMe } from "../../../session";
import { locales } from "./common";

export function InstallForm({
  site,
  status,
  onStarted,
}: {
  site: Site;
  status: WPStatus;
  onStarted: (job: Job, shown: ShownSecrets) => void;
}) {
  const me = useMe();
  const [title, setTitle] = useState(site.display_domain);
  const [user, setUser] = useState("");
  const [email, setEmail] = useState(me.user.email);
  const [locale, setLocale] = useState("en_US");
  const [replace, setReplace] = useState(false);
  const files = status.public_files ?? [];
  const install = useMutation({
    mutationFn: () => api.installWordPress(site.id, { title, admin_user: user, admin_email: email, locale, replace }),
    onSuccess: (r) =>
      onStarted(r.job, {
        title: "WordPress admin sign-in",
        items: [
          {
            label: "Admin address",
            value: `${site.ssl_state === "active" ? "https" : "http"}://${site.www === "www" ? "www." : ""}${site.display_domain}/wp-admin`,
          },
          { label: "Username", value: r.admin_user },
          { label: "Password", value: r.admin_password, secret: true },
        ],
      }),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    install.mutate();
  };
  if (site.kind !== "php") return <Alert tone="info">WordPress needs a PHP site. This is a static site.</Alert>;
  if (!status.mariadb) {
    return (
      <Card>
        <EmptyState icon={<Package size={22} aria-hidden />} title="WordPress needs MariaDB">
          <p>Install the MariaDB database on the Websites page first.</p>
          <div className="mt-4">
            <Button onClick={() => navigate("/sites")}>Go to Websites</Button>
          </div>
        </EmptyState>
      </Card>
    );
  }
  return (
    <Card
      title="Install WordPress"
      info="A fresh, secure WordPress in about a minute: its own database, verified files, unique security keys and scheduled tasks run by the server."
    >
      <form onSubmit={submit} className="space-y-5">
        <div className="grid gap-5 md:grid-cols-2">
          <Field label="Site title" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} required />
          <Select label="Language" value={locale} onChange={setLocale} options={locales} />
          <Field
            label="Admin username"
            value={user}
            onChange={(e) => setUser(e.target.value)}
            placeholder="e.g. pragadeesh"
            autoComplete="off"
            required
            hint="Avoid “admin”: it is the first name attackers try."
          />
          <Field
            label="Admin email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
            hint="For password resets and WordPress notices."
          />
        </div>
        <p className="text-sm text-ink-muted">
          A strong admin password is generated for you and shown once when the installation starts.
        </p>
        {files.length > 0 && (
          <div className="space-y-3 rounded-control border border-amber/30 bg-amber/10 p-4">
            <p className="text-sm">
              The public folder already has files: <span className="font-mono">{files.slice(0, 5).join(", ")}</span>
              {files.length > 5 && ` and ${files.length - 5} more`}.
            </p>
            <Checkbox label="Replace existing files (they are deleted)" checked={replace} onChange={setReplace} />
          </div>
        )}
        {site.ssl_state !== "active" && (
          <Alert tone="info">
            This site has no HTTPS certificate yet. WordPress will use http:// now and switch to https:// automatically
            when you get a certificate.
          </Alert>
        )}
        {install.isError && <Alert>{errorMessage(install.error)}</Alert>}
        <Button
          type="submit"
          disabled={install.isPending || !title || !user || !email || (files.length > 0 && !replace)}
        >
          <Package size={16} aria-hidden /> Install WordPress
        </Button>
      </form>
    </Card>
  );
}
