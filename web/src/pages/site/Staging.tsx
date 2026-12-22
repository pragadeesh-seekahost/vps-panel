import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Copy } from "lucide-react";
import { api, errorMessage, Site } from "../../api";
import { Alert, Button, Card, Checkbox, Field, Modal, Select } from "../../components/ui";
import { navigate } from "../../router";

/** Whether a site has a staging card: a copy, or a PHP or static site that can have one. */
export function hasStaging(site: Site): boolean {
  return !!site.staging_of || site.kind === "php" || site.kind === "static";
}

export default function Staging({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const sites = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const [creating, setCreating] = useState(false);
  const [pushing, setPushing] = useState(false);
  const live = site.staging_of ? sites.data?.sites.find((s) => s.id === site.staging_of) : undefined;
  const copy = sites.data?.sites.find((s) => s.staging_of === site.id);

  let body;
  if (site.staging_of) {
    body = (
      <>
        <div className="min-w-0">
          <div className="text-sm text-ink-muted">Copy of</div>
          <div className="font-medium [overflow-wrap:anywhere]">{live?.display_domain ?? "the live site"}</div>
        </div>
        <Button disabled={site.busy || !live || live.busy} onClick={() => setPushing(true)}>
          Push to live
        </Button>
      </>
    );
  } else if (copy) {
    body = (
      <>
        <div className="min-w-0">
          <div className="font-medium [overflow-wrap:anywhere]">{copy.display_domain}</div>
          <p className="text-sm text-ink-muted">Open the copy to push its changes here.</p>
        </div>
        <Button onClick={() => navigate(`/sites/${copy.id}`)}>Open staging copy</Button>
      </>
    );
  } else {
    body = (
      <>
        <p className="min-w-0 text-sm text-ink-muted">
          A private copy of the files and databases at its own address, to try changes safely.
        </p>
        <Button disabled={site.busy || site.state !== "active"} onClick={() => setCreating(true)}>
          Create staging copy
        </Button>
      </>
    );
  }
  return (
    <Card follow wash="brand" title="Staging copy" icon={<Copy />} bodyClass="flex flex-col justify-center">
      <div className="flex flex-wrap items-center justify-between gap-4">{body}</div>
      {creating && <CreateStaging site={site} onClose={() => setCreating(false)} />}
      {pushing && live && (
        <PushDialog
          site={site}
          live={live}
          onClose={() => setPushing(false)}
          onStarted={(id) => {
            setPushing(false);
            onJob(id);
          }}
        />
      )}
    </Card>
  );
}

function CreateStaging({ site, onClose }: { site: Site; onClose: () => void }) {
  const [domain, setDomain] = useState(`staging.${site.display_domain}`);
  const create = useMutation({
    mutationFn: () => api.createStaging(site.id, domain.trim()),
    onSuccess: (r) => r.site && navigate(`/sites/${r.site.id}`),
  });
  return (
    <Modal title="Create a staging copy" description="It is hidden from search engines." onClose={onClose}>
      <div className="space-y-4">
        <Field
          label="Address of the copy"
          value={domain}
          onChange={(e) => setDomain(e.target.value)}
          autoComplete="off"
          hint="Point this name's DNS at this server, like the site's own address."
        />
        <Alert tone="info">
          The copy gets its own system user and databases. WordPress is set to the new address; other code that names
          its databases needs them changed in its settings.
        </Alert>
        {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={create.isPending || !domain.trim()} onClick={() => create.mutate()}>
            Create copy
          </Button>
        </div>
      </div>
    </Modal>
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
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button
            disabled={push.isPending || !sure || !destination || (!files && !databases)}
            onClick={() => push.mutate()}
          >
            Push to live
          </Button>
        </div>
      </div>
    </Modal>
  );
}
