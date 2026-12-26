import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, Site, WWWMode } from "../../../api";
import { SlidersHorizontal } from "lucide-react";
import { Alert, Button, Card, Choice, Field, Select, TextArea } from "../../../components/ui";
import { parseAliases, wwwOptions } from "../common";
import { PHPSupportNote, phpLabel } from "../../sites/php";

export function Settings({
  site,
  onJob,
  className = "",
}: {
  site: Site;
  onJob: (id: string) => void;
  className?: string;
}) {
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
    <Card className={className} title="Settings" icon={<SlidersHorizontal />}>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Select
          label="www address"
          value={www}
          onChange={(v) => setWWW(v as WWWMode)}
          options={wwwOptions(site.display_domain)}
        />
        {hasWebFolder && (
          <Field
            label="Web folder"
            value={webFolder}
            onChange={(e) => setWebFolder(e.target.value)}
            placeholder="Leave empty for most sites"
            hint="The folder inside public that visitors see. For Laravel, enter public."
            spellCheck={false}
            autoCapitalize="off"
          />
        )}
      </div>
      {site.kind === "php" && installed.length > 0 && (
        <div className="mt-5">
          <Choice
            showLabel
            label="PHP version"
            value={php}
            onChange={setPHP}
            options={installed.map((p) => ({ value: p.version, label: phpLabel(p) }))}
          />
          <PHPSupportNote php={installed.find((p) => p.version === php)} installed={installed} />
        </div>
      )}
      <TextArea
        className="mt-5"
        label="Extra domains"
        value={aliases}
        onChange={setAliases}
        placeholder="Other names that show this same site, one per line"
        rows={3}
      />
      {(served.isError && !dirty) || (site.ssl_state === "active" && dirty) || save.isError ? (
        <div className="mt-5 space-y-3">
          {served.isError && !dirty && (
            <Alert tone="info">
              The web folder public/{site.web_folder} does not exist yet, so visitors see an error page. Upload your
              files, or create the folder in Files.
            </Alert>
          )}
          {site.ssl_state === "active" && dirty && site.ssl_source !== "custom" && (
            <Alert tone="info">
              New names get the certificate extended to them when you save, once they point to this server.
            </Alert>
          )}
          {site.ssl_state === "active" && dirty && site.ssl_source === "custom" && (
            <Alert tone="info">Your own certificate is not changed: upload one that covers any new names.</Alert>
          )}
          {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        </div>
      ) : null}
      <div className="mt-6 flex flex-wrap items-center gap-4">
        <Button disabled={!dirty || site.busy || save.isPending} onClick={() => save.mutate()}>
          Save settings
        </Button>
        <span className="text-sm text-ink-muted">Changes are checked before they go live.</span>
      </div>
    </Card>
  );
}
