import { useMutation } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Boxes, Rocket } from "lucide-react";
import { api, errorMessage, Job, Site, WPStatus } from "../../../api";
import { Alert, Button, Card, Field, Row, Select, ShownSecrets, Toggle } from "../../../components/ui";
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
      <Row>
        <Card title="WordPress needs MariaDB" icon={<Boxes />} wash="brand">
          <p className="text-sm text-ink-muted">Install the MariaDB database on the Websites page first.</p>
          <Button className="mt-5" onClick={() => navigate("/sites")}>
            Go to Websites
          </Button>
        </Card>
      </Row>
    );
  }
  return (
    <Row className="xl:grid-cols-12">
      <Card className="xl:col-span-8" title="Install WordPress" icon={<Boxes />}>
        <form onSubmit={submit}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field
              label="Site title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              maxLength={200}
              required
            />
            <Select label="Language" value={locale} onChange={setLocale} options={locales} />
            <Field
              label="Admin username"
              value={user}
              onChange={(e) => setUser(e.target.value)}
              placeholder="Not “admin”: attackers try it first"
              autoComplete="off"
              required
            />
            <Field label="Admin email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
          </div>
          {files.length > 0 && (
            <div className="mt-5 rounded-xl bg-amber-soft/60 p-4 ring-1 ring-inset ring-amber/25">
              <p className="text-sm">
                The public folder already has files:{" "}
                <span className="font-mono text-[13px]">{files.slice(0, 5).join(", ")}</span>
                {files.length > 5 && ` and ${files.length - 5} more`}.
              </p>
              <div className="mt-3">
                <Toggle
                  showLabel
                  label="Replace existing files (they are deleted)"
                  checked={replace}
                  onChange={setReplace}
                />
              </div>
            </div>
          )}
          {(site.ssl_state !== "active" || install.isError) && (
            <div className="mt-5 space-y-3">
              {site.ssl_state !== "active" && (
                <Alert tone="info">
                  This site has no HTTPS certificate yet. WordPress uses http:// now and switches to https:// by itself
                  when the site gets one.
                </Alert>
              )}
              {install.isError && <Alert>{errorMessage(install.error)}</Alert>}
            </div>
          )}
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button
              type="submit"
              disabled={install.isPending || !title || !user || !email || (files.length > 0 && !replace)}
            >
              Install WordPress
            </Button>
            <span className="text-sm text-ink-muted">The admin password is shown once, when the install starts.</span>
          </div>
        </form>
      </Card>
      <Card
        className="xl:col-span-4"
        follow
        wash="brand"
        bodyClass="flex flex-col"
        title="Ready in about a minute"
        icon={<Rocket />}
      >
        <ul className="flex flex-1 flex-col justify-between divide-y divide-line">
          {[
            "Its own database",
            "Verified files",
            "Unique security keys",
            "Scheduled tasks run by the server",
            "Security releases install automatically",
          ].map((t) => (
            <li key={t} className="py-3.5 text-sm first:pt-0">
              {t}
            </li>
          ))}
        </ul>
      </Card>
    </Row>
  );
}
