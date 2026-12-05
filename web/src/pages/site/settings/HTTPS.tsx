import { useMutation } from "@tanstack/react-query";
import { ChangeEvent, useState } from "react";
import { Lock, Upload } from "lucide-react";
import { api, errorMessage, Site } from "../../../api";
import { Alert, Button, Card, Checkbox, Modal, Tile } from "../../../components/ui";
import { formatDateTime } from "../../../format";
import { sslBadge } from "../common";
import { allHosts, canonical } from "../common";

export function HTTPS({ site, onJob, readOnly }: { site: Site; onJob: (id: string) => void; readOnly: boolean }) {
  const issue = useMutation({ mutationFn: () => api.issueCert(site.id), onSuccess: (r) => onJob(r.job.id) });
  const force = useMutation({
    mutationFn: (on: boolean) =>
      api.updateSite(site.id, { php: site.php ?? "", www: site.www, aliases: site.aliases, force_https: on }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const [uploading, setUploading] = useState(false);
  const hasCert = !!site.ssl_expires;
  const custom = site.ssl_source === "custom";
  const uncovered = hasCert ? allHosts(site).filter((h) => !site.ssl_hosts.includes(h)) : [];
  const days = site.ssl_expires ? Math.round((new Date(site.ssl_expires).getTime() - Date.now()) / 86_400_000) : 0;

  return (
    <Card
      title="HTTPS"
      info={
        custom
          ? "This site uses your own certificate. It is not renewed automatically: upload a new one before it expires, or switch to a free Let's Encrypt certificate."
          : "Free certificates from Let's Encrypt, renewed automatically 30 days before they expire. You can also upload your own."
      }
      actions={sslBadge(site)}
    >
      <div className="space-y-4">
        {hasCert ? (
          <div className="grid gap-3 md:grid-cols-2">
            <Tile>
              <div className="text-xs text-ink-muted">
                {custom ? "Your certificate, valid until" : "Let's Encrypt, valid until"}
              </div>
              <div className="mt-1 text-sm font-medium">
                {formatDateTime(site.ssl_expires!)} <span className="text-ink-muted">({days} days)</span>
              </div>
            </Tile>
            <Tile>
              <div className="text-xs text-ink-muted">Covers</div>
              <div className="mt-1 break-words text-sm font-medium">{site.ssl_hosts.join(", ")}</div>
            </Tile>
          </div>
        ) : (
          <p className="text-sm text-ink-muted">
            Before you start, point <span className="font-medium text-ink">{canonical(site)}</span> to this server in
            your domain's DNS settings. Let's Encrypt checks it can reach the site over HTTP.
          </p>
        )}
        {site.ssl_error && <Alert tone={site.ssl_state === "active" ? "warning" : "error"}>{site.ssl_error}</Alert>}
        {uncovered.length > 0 && (
          <Alert tone="info">
            Not covered by the certificate: {uncovered.join(", ")}.{" "}
            {custom
              ? "Get a certificate that includes them to serve them over HTTPS."
              : "Renew to include them once their DNS points here."}
          </Alert>
        )}
        {custom && days <= 30 && (
          <Alert tone={days <= 7 ? "error" : "warning"}>
            Your certificate expires in {days} days. Upload the renewed certificate, or switch to Let's Encrypt.
          </Alert>
        )}
        {issue.isError && <Alert>{errorMessage(issue.error)}</Alert>}
        {force.isError && <Alert>{errorMessage(force.error)}</Alert>}
        <div className={`flex flex-wrap items-center gap-4 ${readOnly ? "hidden" : ""}`}>
          <Button disabled={site.busy || site.state !== "active" || issue.isPending} onClick={() => issue.mutate()}>
            <Lock size={16} aria-hidden />{" "}
            {!hasCert ? "Get free certificate" : custom ? "Switch to Let's Encrypt" : "Renew now"}
          </Button>
          <Button
            variant="secondary"
            disabled={site.busy || site.state !== "active"}
            onClick={() => setUploading(true)}
          >
            <Upload size={16} aria-hidden /> {custom ? "Upload renewed certificate" : "Upload your own"}
          </Button>
          {hasCert && (
            <Checkbox
              label="Always use HTTPS (redirect http:// visitors)"
              checked={site.force_https}
              onChange={(on) => !site.busy && force.mutate(on)}
            />
          )}
        </div>
      </div>
      {uploading && (
        <UploadCert
          site={site}
          onClose={() => setUploading(false)}
          onJob={(id) => {
            setUploading(false);
            onJob(id);
          }}
        />
      )}
    </Card>
  );
}

export function UploadCert({ site, onClose, onJob }: { site: Site; onClose: () => void; onJob: (id: string) => void }) {
  const [certificate, setCertificate] = useState("");
  const [key, setKey] = useState("");
  const [chain, setChain] = useState("");
  const [untrusted, setUntrusted] = useState(false);
  const upload = useMutation({
    mutationFn: () => api.uploadCert(site.id, { certificate, private_key: key, chain, allow_untrusted: untrusted }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const readFile = (set: (v: string) => void) => (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (f) void f.text().then(set);
  };
  return (
    <Modal
      title="Upload your own certificate"
      description={`For ${canonical(site)}. Paste the PEM text or choose the files your certificate provider sent.`}
      onClose={onClose}
      wide
    >
      <div className="space-y-4">
        {[
          {
            label: "Certificate",
            value: certificate,
            set: setCertificate,
            hint: "Starts with -----BEGIN CERTIFICATE-----. The full chain may go here too.",
            accept: ".crt,.pem,.cer",
          },
          {
            label: "Private key",
            value: key,
            set: setKey,
            hint: "Starts with -----BEGIN PRIVATE KEY----- (or RSA / EC PRIVATE KEY). It never leaves this server.",
            accept: ".key,.pem",
          },
          {
            label: "Intermediate certificates (CA bundle)",
            value: chain,
            set: setChain,
            hint: "Optional if the certificate field already holds the full chain.",
            accept: ".crt,.pem,.ca-bundle,.cer",
          },
        ].map((f) => (
          <div key={f.label} className="space-y-1.5">
            <div className="flex items-center justify-between gap-3">
              <span className="text-sm font-medium">{f.label}</span>
              <label className="cursor-pointer text-xs font-medium text-accent-strong hover:underline">
                Choose file
                <input type="file" className="sr-only" accept={f.accept} onChange={readFile(f.set)} />
              </label>
            </div>
            <textarea
              aria-label={f.label}
              rows={4}
              value={f.value}
              spellCheck={false}
              onChange={(e) => f.set(e.target.value)}
              className="block w-full rounded-control border border-line bg-surface-sunken px-3.5 py-2.5 font-mono text-xs text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
            />
            <p className="text-xs text-ink-faint">{f.hint}</p>
          </div>
        ))}
        <Checkbox
          label="It is self-signed or from a private CA (browsers will show a warning)"
          checked={untrusted}
          onChange={setUntrusted}
        />
        {upload.isError && <Alert>{errorMessage(upload.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={upload.isPending || !certificate.trim() || !key.trim()} onClick={() => upload.mutate()}>
            {upload.isPending ? "Checking…" : "Check and install"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
