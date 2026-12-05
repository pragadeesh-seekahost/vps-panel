import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, PHPSettings, Site } from "../../../api";
import { Alert, Button, Card, Checkbox, Select } from "../../../components/ui";

export const phpDefaults: PHPSettings = {
  memory_mb: 256,
  upload_mb: 128,
  max_execution: 300,
  max_input_vars: 3000,
  display_errors: false,
};

export function choices(values: number[], current: number, label: (n: number) => string) {
  return [...new Set([...values, current])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: label(n) }));
}

export const mb = (n: number) => (n >= 1024 && n % 1024 === 0 ? `${n / 1024} GB` : `${n} MB`);
export const secs = (n: number) => (n >= 60 && n % 60 === 0 ? `${n / 60} min` : `${n} s`);

/** PHPLimits edits the site's PHP limits; saving re-applies the site. */
export function PHPLimits({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const cur = site.php_settings!;
  const [p, setP] = useState<PHPSettings>(cur);
  const save = useMutation({
    mutationFn: (next: PHPSettings) =>
      api.updateSite(site.id, {
        php: site.php ?? "",
        www: site.www,
        aliases: site.aliases,
        force_https: site.force_https,
        php_settings: next,
      }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const dirty = JSON.stringify(p) !== JSON.stringify(cur);
  const isDefault = JSON.stringify(cur) === JSON.stringify(phpDefaults);
  return (
    <Card
      title="PHP settings"
      info="Limits for this website's PHP. The web server's upload limit and timeouts follow them."
      actions={
        !isDefault && (
          <Button
            size="sm"
            variant="ghost"
            disabled={save.isPending || site.busy}
            onClick={() => save.mutate(phpDefaults)}
          >
            Reset to defaults
          </Button>
        )
      }
    >
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Select
          label="Memory limit"
          value={String(p.memory_mb)}
          onChange={(v) => setP({ ...p, memory_mb: Number(v) })}
          options={choices([128, 256, 512, 768, 1024, 2048], p.memory_mb, mb)}
          hint="Per PHP process. WordPress needs 256 MB or more."
        />
        <Select
          label="Max upload size"
          value={String(p.upload_mb)}
          onChange={(v) => setP({ ...p, upload_mb: Number(v) })}
          options={choices([8, 32, 64, 128, 256, 512, 1024, 2048], p.upload_mb, mb)}
          hint="Largest file a visitor or admin can upload."
        />
        <Select
          label="Max execution time"
          value={String(p.max_execution)}
          onChange={(v) => setP({ ...p, max_execution: Number(v) })}
          options={choices([30, 60, 120, 300, 600, 1200], p.max_execution, secs)}
          hint="How long one request may run."
        />
        <Select
          label="Max input vars"
          value={String(p.max_input_vars)}
          onChange={(v) => setP({ ...p, max_input_vars: Number(v) })}
          options={choices([1000, 3000, 5000, 10000, 20000], p.max_input_vars, String)}
          hint="Raise it if long menus or forms do not save."
        />
      </div>
      <div className="mt-4 space-y-2">
        <Checkbox
          label="Show PHP errors on the page (only while debugging)"
          checked={p.display_errors}
          onChange={(v) => setP({ ...p, display_errors: v })}
        />
        {p.display_errors && (
          <Alert tone="warning">
            Visitors will see error details, which can reveal file paths. Turn this off when you are done.
          </Alert>
        )}
      </div>
      {save.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      <div className="mt-4 flex justify-end">
        <Button disabled={!dirty || save.isPending || site.busy} onClick={() => save.mutate(p)}>
          {save.isPending ? "Saving…" : "Save PHP settings"}
        </Button>
      </div>
    </Card>
  );
}
