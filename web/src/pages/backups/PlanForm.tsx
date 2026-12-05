import { useMutation, useQuery } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { api, BackupDestination, BackupPlan, BackupPlanInput, errorMessage } from "../../api";
import { Alert, Button, Checkbox, Field, Modal, Segmented, Select } from "../../components/ui";
import { hourLabel, weekdays } from "./common";

export function PlanForm({
  plan,
  destinations,
  timeZone,
  onClose,
  onSaved,
}: {
  plan?: BackupPlan;
  destinations: BackupDestination[];
  timeZone: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const sites = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const [p, setP] = useState<BackupPlanInput>(
    plan ?? {
      name: "Nightly backup",
      destination_id: destinations[0]?.id ?? 0,
      all_sites: true,
      site_ids: [],
      include_system: true,
      frequency: "daily",
      weekday: 0,
      hour: 3,
      keep_daily: 7,
      keep_weekly: 4,
      keep_monthly: 6,
      enabled: true,
    },
  );
  const save = useMutation({
    mutationFn: () => (plan ? api.updateBackupPlan(plan.id, p) : api.createBackupPlan(p)),
    onSuccess: () => {
      onSaved();
      onClose();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const num = (v: string) => Math.max(0, Math.min(365, Number(v) || 0));
  return (
    <Modal title={plan ? "Edit backup plan" : "New backup plan"} onClose={onClose} wide>
      <form onSubmit={submit} className="space-y-5">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" value={p.name} onChange={(e) => setP({ ...p, name: e.target.value })} required />
          <Select
            label="Destination"
            value={String(p.destination_id)}
            onChange={(v) => setP({ ...p, destination_id: Number(v) })}
            options={destinations.map((d) => ({ value: String(d.id), label: d.name }))}
          />
        </div>
        <div className="space-y-2">
          <div className="text-sm font-medium">What to back up</div>
          <Segmented
            label="Websites"
            value={p.all_sites ? "all" : "some"}
            onChange={(v) => setP({ ...p, all_sites: v === "all" })}
            options={[
              { value: "all", label: "Every website" },
              { value: "some", label: "Chosen websites" },
            ]}
          />
          {!p.all_sites && (
            <div className="grid gap-2 rounded-control border border-line bg-surface-sunken p-3 sm:grid-cols-2">
              {(sites.data?.sites ?? []).map((s) => (
                <Checkbox
                  key={s.id}
                  label={s.display_domain}
                  checked={p.site_ids.includes(s.id)}
                  onChange={(v) =>
                    setP({ ...p, site_ids: v ? [...p.site_ids, s.id] : p.site_ids.filter((x) => x !== s.id) })
                  }
                />
              ))}
              {sites.data?.sites.length === 0 && <p className="text-sm text-ink-muted">No websites yet.</p>}
            </div>
          )}
          <p className="text-xs text-ink-faint">
            Websites include their files and databases. New websites are included automatically with “Every website”.
          </p>
          <Checkbox
            label="Also back up the panel's own settings (users, sites, certificates)"
            checked={p.include_system}
            onChange={(v) => setP({ ...p, include_system: v })}
          />
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <Select
            label="How often"
            value={p.frequency}
            onChange={(v) => setP({ ...p, frequency: v as BackupPlanInput["frequency"] })}
            options={[
              { value: "daily", label: "Every day" },
              { value: "weekly", label: "Once a week" },
            ]}
          />
          {p.frequency === "weekly" && (
            <Select
              label="Day"
              value={String(p.weekday)}
              onChange={(v) => setP({ ...p, weekday: Number(v) })}
              options={weekdays.map((d, i) => ({ value: String(i), label: d }))}
            />
          )}
          <Select
            label={`Time (${timeZone}, the server's time)`}
            value={String(p.hour)}
            onChange={(v) => setP({ ...p, hour: Number(v) })}
            options={Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: hourLabel(h) }))}
          />
        </div>
        <div>
          <div className="text-sm font-medium">Keep</div>
          <p className="mb-2 text-xs text-ink-faint">
            The newest backup of each day, week and month is kept this many times; older ones are removed.
          </p>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field
              label="Daily"
              type="number"
              min={0}
              max={365}
              value={p.keep_daily}
              onChange={(e) => setP({ ...p, keep_daily: num(e.target.value) })}
            />
            <Field
              label="Weekly"
              type="number"
              min={0}
              max={365}
              value={p.keep_weekly}
              onChange={(e) => setP({ ...p, keep_weekly: num(e.target.value) })}
            />
            <Field
              label="Monthly"
              type="number"
              min={0}
              max={365}
              value={p.keep_monthly}
              onChange={(e) => setP({ ...p, keep_monthly: num(e.target.value) })}
            />
          </div>
        </div>
        <Checkbox label="Run on schedule" checked={p.enabled} onChange={(v) => setP({ ...p, enabled: v })} />
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={save.isPending}>
            {save.isPending ? "Saving…" : plan ? "Save plan" : "Create plan"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
