import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, Site, WWWMode } from "../../../api";
import { Alert, Button, Card, Select, TextArea } from "../../../components/ui";
import { parseAliases, wwwOptions } from "../common";

export function Settings({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const stack = useQuery({ queryKey: ["stack"], queryFn: api.stack });
  const [php, setPHP] = useState(site.php ?? "");
  const [www, setWWW] = useState<WWWMode>(site.www);
  const [aliases, setAliases] = useState(site.aliases.join("\n"));
  const save = useMutation({
    mutationFn: () =>
      api.updateSite(site.id, { php, www, aliases: parseAliases(aliases), force_https: site.force_https }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const dirty =
    php !== (site.php ?? "") || www !== site.www || parseAliases(aliases).join(",") !== site.aliases.join(",");
  const installed = stack.data?.stack.php.filter((p) => p.installed || p.version === site.php) ?? [];

  return (
    <Card
      title="Settings"
      info="Changes are checked before they go live; if the web server rejects them, nothing changes."
    >
      <div className="space-y-5">
        <div className="grid gap-5 md:grid-cols-2">
          <Select
            label="www address"
            value={www}
            onChange={(v) => setWWW(v as WWWMode)}
            options={wwwOptions(site.display_domain)}
          />
          {site.kind === "php" && (
            <Select
              label="PHP version"
              value={php}
              onChange={setPHP}
              options={installed.map((p) => ({ value: p.version, label: `PHP ${p.version}` }))}
              hint="Switching takes effect without downtime."
            />
          )}
        </div>
        <TextArea
          label="Extra domains"
          value={aliases}
          onChange={setAliases}
          placeholder="shop.example.net"
          hint="Other names that show this same site, one per line."
          rows={3}
        />
        {site.ssl_state === "active" && dirty && site.ssl_source !== "custom" && (
          <Alert tone="info">
            New names get the certificate extended to them when you save, once they point to this server.
          </Alert>
        )}
        {site.ssl_state === "active" && dirty && site.ssl_source === "custom" && (
          <Alert tone="info">Your own certificate is not changed: upload one that covers any new names.</Alert>
        )}
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex gap-2">
          <Button disabled={!dirty || site.busy || save.isPending} onClick={() => save.mutate()}>
            Save changes
          </Button>
        </div>
      </div>
    </Card>
  );
}
