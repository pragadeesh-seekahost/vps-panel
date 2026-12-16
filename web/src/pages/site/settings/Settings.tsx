import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, Site, WWWMode } from "../../../api";
import { Alert, Button, Card, Field, Select, TextArea } from "../../../components/ui";
import { parseAliases, wwwOptions } from "../common";

export function Settings({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const stack = useQuery({ queryKey: ["stack"], queryFn: api.stack });
  const [php, setPHP] = useState(site.php ?? "");
  const [www, setWWW] = useState<WWWMode>(site.www);
  const [aliases, setAliases] = useState(site.aliases.join("\n"));
  const hasWebFolder = site.kind === "php" || site.kind === "static";
  const [webFolder, setWebFolder] = useState(site.web_folder);
  const folder = webFolder.trim().replace(/^\/+|\/+$/g, "");
  const save = useMutation({
    mutationFn: () =>
      api.updateSite(site.id, {
        php,
        www,
        aliases: parseAliases(aliases),
        force_https: site.force_https,
        ...(hasWebFolder && { web_folder: folder }),
      }),
    onSuccess: (r) => onJob(r.job.id),
  });
  // A saved web folder that does not exist yet leaves visitors with an error page.
  const served = useQuery({
    queryKey: ["files", site.id, `public/${site.web_folder}`],
    queryFn: () => api.files(site.id, `public/${site.web_folder}`),
    enabled: hasWebFolder && site.web_folder !== "",
    retry: false,
  });
  const dirty =
    php !== (site.php ?? "") ||
    www !== site.www ||
    parseAliases(aliases).join(",") !== site.aliases.join(",") ||
    folder !== site.web_folder;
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
        {hasWebFolder && (
          <Field
            label="Web folder"
            value={webFolder}
            onChange={(e) => setWebFolder(e.target.value)}
            placeholder="Leave empty for most sites"
            hint="The folder inside public that visitors see. For Laravel, enter public: the app's code and .env then stay private."
            spellCheck={false}
            autoCapitalize="off"
          />
        )}
        {served.isError && !dirty && (
          <Alert tone="info">
            The web folder public/{site.web_folder} does not exist yet, so visitors see an error page. Upload your
            files, or create the folder in Files.
          </Alert>
        )}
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
