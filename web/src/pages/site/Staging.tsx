import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { ArrowUpFromLine, Copy } from "lucide-react";
import { api, errorMessage, Site } from "../../api";
import { Alert, Button, Card, Checkbox, Field, Modal, Select } from "../../components/ui";
import { navigate } from "../../router";

/** Staging: a copy of a live site to try changes on, pushed back to live
 * after a safety backup. Owners and admins only. */
export default function Staging({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const sites = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  if (site.staging_of) {
    const live = sites.data?.sites.find((s) => s.id === site.staging_of);
    return <StagingCopy site={site} live={live} onJob={onJob} />;
  }
  if (site.kind !== "php" && site.kind !== "static") return null;
  const copy = sites.data?.sites.find((s) => s.staging_of === site.id);
  return (
    <Card
      title="Staging copy"
      info="A private copy of this site (files and databases) at its own address, to try changes safely. It is hidden from search engines. When the changes look right, push them back to this site."
    >
      {copy ? (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="truncate font-medium">{copy.display_domain}</div>
            <div className="text-xs text-ink-muted">Open the copy to push its changes here.</div>
          </div>
          <Button variant="secondary" onClick={() => navigate(`/sites/${copy.id}`)}>
            Open staging copy
          </Button>
        </div>
      ) : (
        <CreateStaging site={site} />
      )}
    </Card>
  );
}

function CreateStaging({ site }: { site: Site }) {
  const [open, setOpen] = useState(false);
  const [domain, setDomain] = useState(`staging.${site.display_domain}`);
  const create = useMutation({
    mutationFn: () => api.createStaging(site.id, domain.trim()),
    onSuccess: (r) => r.site && navigate(`/sites/${r.site.id}`),
  });
  if (!open)
    return (
      <Button variant="secondary" disabled={site.busy || site.state !== "active"} onClick={() => setOpen(true)}>
        <Copy size={16} aria-hidden /> Create staging copy…
      </Button>
    );
  return (
    <div className="max-w-md space-y-4">
      <Field
        label="Address of the copy"
        value={domain}
        onChange={(e) => setDomain(e.target.value)}
        autoComplete="off"
        hint="Point this name's DNS at this server, like the site's own address."
      />
      <Alert tone="info">
        The copy gets its own system user and databases. WordPress is set to the new address; other code that names its
        databases needs them changed in its settings.
      </Alert>
      {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
      <div className="flex gap-2">
        <Button disabled={create.isPending || !domain.trim()} onClick={() => create.mutate()}>
          Create copy
        </Button>
        <Button variant="ghost" onClick={() => setOpen(false)}>
          Cancel
        </Button>
      </div>
    </div>
  );
}

function StagingCopy({ site, live, onJob }: { site: Site; live?: Site; onJob: (id: string) => void }) {
  const [open, setOpen] = useState(false);
  return (
    <Card
      title="Staging copy"
      info="This site is a copy for trying changes; search engines are asked not to index it. Pushing copies its files, databases or both over the live site, after a safety backup of the live site."
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 text-sm">
          Copy of{" "}
          {live ? (
            <button
              type="button"
              className="font-medium text-accent-strong hover:underline"
              onClick={() => navigate(`/sites/${live.id}`)}
            >
              {live.display_domain}
            </button>
          ) : (
            "the live site"
          )}
        </div>
        <Button disabled={site.busy || !live || live.busy} onClick={() => setOpen(true)}>
          <ArrowUpFromLine size={16} aria-hidden /> Push to live…
        </Button>
      </div>
      {open && live && (
        <PushDialog
          site={site}
          live={live}
          onClose={() => setOpen(false)}
          onStarted={(id) => {
            setOpen(false);
            onJob(id);
          }}
        />
      )}
    </Card>
  );
}

function PushDialog({
  site,
  live,
  onClose,
  onStarted,
}: {
  site: Site;
  live: Site;
  onClose: () => void;
  onStarted: (id: string) => void;
}) {
  const [files, setFiles] = useState(true);
  const [databases, setDatabases] = useState(true);
  const [dest, setDest] = useState("");
  const [sure, setSure] = useState(false);
  const dests = useQuery({
    queryKey: ["site-backup-destinations", live.id],
    queryFn: () => api.siteBackupDestinations(live.id),
  });
  const list = dests.data?.destinations ?? [];
  const destination = dest || (list[0] ? String(list[0].id) : "");
  const push = useMutation({
    mutationFn: () => api.pushStaging(site.id, { files, databases, destination_id: Number(destination) }),
    onSuccess: (r) => onStarted(r.job.id),
  });
  return (
    <Modal title="Push to live" description={`${site.display_domain} → ${live.display_domain}`} onClose={onClose}>
      <div className="space-y-4">
        <div className="space-y-2">
          <Checkbox
            label="Website files (the live site keeps its own wp-config.php)"
            checked={files}
            onChange={setFiles}
          />
          <Checkbox
            label="Databases (each replaces the live database of the same name)"
            checked={databases}
            onChange={setDatabases}
          />
        </div>
        {dests.isError && <Alert>{errorMessage(dests.error)}</Alert>}
        {dests.isSuccess && list.length === 0 ? (
          <Alert tone="warning">
            A safety backup of the live site is made first. Add a backup destination on the Backups page, then come
            back.
          </Alert>
        ) : (
          <Select
            label="Safety backup of the live site goes to"
            value={destination}
            onChange={setDest}
            options={list.map((d) => ({ value: String(d.id), label: d.name }))}
            hint="Restore it to undo the push."
          />
        )}
        <Alert tone="warning">
          Changes made on {live.display_domain} since the copy was made{" "}
          {files && databases
            ? "(files, orders, comments, sign-ups)"
            : databases
              ? "(orders, comments, sign-ups)"
              : "(uploaded files)"}{" "}
          are replaced.
        </Alert>
        <Checkbox label="I understand" checked={sure} onChange={setSure} />
        {push.isError && <Alert>{errorMessage(push.error)}</Alert>}
        <div className="flex gap-2">
          <Button
            disabled={push.isPending || !sure || !destination || (!files && !databases)}
            onClick={() => push.mutate()}
          >
            Push to live
          </Button>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
        </div>
      </div>
    </Modal>
  );
}
