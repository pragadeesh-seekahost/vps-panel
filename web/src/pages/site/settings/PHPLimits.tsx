import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, PHPSettings, Site } from "../../../api";
import { Variable } from "lucide-react";
import { Alert, Button, Card, LinkButton, Select, Toggle } from "../../../components/ui";

const phpDefaults: PHPSettings = {
  memory_mb: 256,
  upload_mb: 128,
  max_execution: 300,
  max_input_vars: 3000,
  display_errors: false,
};

function choices(values: number[], current: number, label: (n: number) => string) {
  return [...new Set([...values, current])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: label(n) }));
}

export const mb = (n: number) => (n >= 1024 && n % 1024 === 0 ? `${n / 1024} GB` : `${n} MB`);
const secs = (n: number) => (n >= 60 && n % 60 === 0 ? `${n / 60} min` : `${n} s`);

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
      className="xl:col-span-5"
      follow
      bodyClass="flex flex-col"
      title="PHP settings"
      icon={<Variable />}
      actions={
        !isDefault && (
          <LinkButton disabled={save.isPending || site.busy} onClick={() => save.mutate(phpDefaults)}>
            Reset to defaults
          </LinkButton>
        )
      }
    >
      <div className="grid grid-cols-2 gap-4">
        <Select
          label="Memory limit"
          value={String(p.memory_mb)}
          onChange={(v) => setP({ ...p, memory_mb: Number(v) })}
          options={choices([128, 256, 512, 768, 1024, 2048], p.memory_mb, mb)}
        />
        <Select
          label="Max upload size"
          value={String(p.upload_mb)}
          onChange={(v) => setP({ ...p, upload_mb: Number(v) })}
          options={choices([8, 32, 64, 128, 256, 512, 1024, 2048], p.upload_mb, mb)}
        />
        <Select
          label="Max execution time"
          value={String(p.max_execution)}
          onChange={(v) => setP({ ...p, max_execution: Number(v) })}
          options={choices([30, 60, 120, 300, 600, 1200], p.max_execution, secs)}
        />
        <Select
          label="Max input vars"
          value={String(p.max_input_vars)}
          onChange={(v) => setP({ ...p, max_input_vars: Number(v) })}
          options={choices([1000, 3000, 5000, 10000, 20000], p.max_input_vars, String)}
        />
      </div>
      <div className="mt-5">
        <Toggle
          showLabel
          label="Show PHP errors on the page (only while debugging)"
          checked={p.display_errors}
          onChange={(v) => setP({ ...p, display_errors: v })}
        />
      </div>
      {(p.display_errors || save.isError) && (
        <div className="mt-4 space-y-3">
          {p.display_errors && (
            <Alert tone="warning">
              Visitors will see error details, which can reveal file paths. Turn this off when you are done.
            </Alert>
          )}
          {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        </div>
      )}
      <div className="mt-auto pt-6">
        <Button variant="secondary" disabled={!dirty || save.isPending || site.busy} onClick={() => save.mutate(p)}>
          {save.isPending ? "Saving…" : "Save PHP settings"}
        </Button>
      </div>
    </Card>
  );
}
