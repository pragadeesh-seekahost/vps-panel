import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, ServiceStatus } from "../api";
import { Alert, Button } from "../components/ui";
import { formatBytes, formatUptime } from "../format";

function Stat({ label, value, detail }: { label: string; value: string; detail?: string }) {
  return (
    <div className="rounded-lg border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900">
      <div className="text-sm text-slate-500 dark:text-slate-400">{label}</div>
      <div className="mt-1 text-2xl font-semibold tabular-nums">{value}</div>
      {detail && <div className="mt-1 truncate text-xs text-slate-500 dark:text-slate-400">{detail}</div>}
    </div>
  );
}

function StateBadge({ s }: { s: ServiceStatus }) {
  const tone =
    s.active_state === "active"
      ? "bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300"
      : s.active_state === "failed"
        ? "bg-red-100 text-red-800 dark:bg-red-900/40 dark:text-red-300"
        : "bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300";
  return (
    <span className={`inline-flex rounded-full px-2 py-0.5 text-xs font-medium ${tone}`}>
      {s.active_state}
      {s.sub_state && s.sub_state !== s.active_state ? ` (${s.sub_state})` : ""}
    </span>
  );
}

function ServiceActions({ s, canManage }: { s: ServiceStatus; canManage: boolean }) {
  const qc = useQueryClient();
  const [confirming, setConfirming] = useState<string | null>(null);
  const m = useMutation({
    mutationFn: (action: string) => api.serviceAction(s.unit, action),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["services"] }),
    onSettled: () => setConfirming(null),
  });
  if (!canManage) return null;
  const running = s.active_state === "active";
  const actions = running ? ["restart", ...(s.unit === "ssh" ? [] : ["stop"])] : ["start"];
  if (confirming) {
    return (
      <div className="flex items-center justify-end gap-2">
        <span className="text-xs">
          {confirming} {s.unit}?
        </span>
        <Button variant={confirming === "stop" ? "danger" : "primary"} className="px-2.5 py-1 text-xs" disabled={m.isPending} onClick={() => m.mutate(confirming)}>
          {m.isPending ? "Working…" : "Yes"}
        </Button>
        <Button variant="ghost" className="px-2.5 py-1 text-xs" disabled={m.isPending} onClick={() => setConfirming(null)}>
          Cancel
        </Button>
      </div>
    );
  }
  return (
    <div className="flex flex-col items-end gap-1">
      <div className="flex justify-end gap-1">
        {actions.map((a) => (
          <Button key={a} variant="secondary" className="px-2.5 py-1 text-xs capitalize" onClick={() => setConfirming(a)}>
            {a}
          </Button>
        ))}
      </div>
      {m.isError && <span className="text-xs text-red-600 dark:text-red-400">{errorMessage(m.error)}</span>}
    </div>
  );
}

export default function Overview({ canManage }: { canManage: boolean }) {
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo, refetchInterval: 10_000 });
  const services = useQuery({ queryKey: ["services"], queryFn: api.services, refetchInterval: 15_000 });

  const d = info.data;
  const memUsed = d ? d.mem_total_bytes - d.mem_available_bytes : 0;
  const memPct = d && d.mem_total_bytes > 0 ? Math.round((memUsed / d.mem_total_bytes) * 100) : 0;

  return (
    <div className="space-y-8">
      <header>
        <h1 className="text-2xl font-semibold">Overview</h1>
        <p className="text-sm text-slate-500 dark:text-slate-400">
          {d ? `${d.hostname} · ${d.os} · kernel ${d.kernel} · panel ${d.panel_version}` : "Loading server details…"}
        </p>
      </header>

      {info.isError && <Alert>{errorMessage(info.error)}</Alert>}

      <section aria-label="Server summary" className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Uptime" value={d ? formatUptime(d.uptime_seconds) : "–"} />
        <Stat label="CPU" value={d ? `${d.cpus} cores` : "–"} detail={d?.arch} />
        <Stat label="Load average" value={d ? d.load[0].toFixed(2) : "–"} detail={d ? `5 min ${d.load[1].toFixed(2)} · 15 min ${d.load[2].toFixed(2)}` : undefined} />
        <Stat label="Memory" value={d ? `${memPct}%` : "–"} detail={d ? `${formatBytes(memUsed)} of ${formatBytes(d.mem_total_bytes)}` : undefined} />
      </section>

      <section aria-labelledby="services-heading" className="space-y-3">
        <h2 id="services-heading" className="text-lg font-semibold">
          Services
        </h2>
        {services.isError && <Alert>{errorMessage(services.error)}</Alert>}
        {services.data && services.data.services.length === 0 && <p className="text-sm text-slate-500">No managed services are installed yet.</p>}
        {services.data && services.data.services.length > 0 && (
          <div className="overflow-x-auto rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800 dark:text-slate-400">
                <tr>
                  <th className="px-4 py-2 font-medium">Service</th>
                  <th className="px-4 py-2 font-medium">State</th>
                  <th className="px-4 py-2 font-medium">Boot</th>
                  <th className="px-4 py-2 font-medium">
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {services.data.services.map((s) => (
                  <tr key={s.unit} className="border-b border-slate-100 last:border-0 dark:border-slate-800">
                    <td className="px-4 py-2">
                      <div className="font-medium">{s.unit}</div>
                      <div className="text-xs text-slate-500 dark:text-slate-400">{s.description}</div>
                    </td>
                    <td className="px-4 py-2">
                      <StateBadge s={s} />
                    </td>
                    <td className="px-4 py-2">{s.unit_file_state || "–"}</td>
                    <td className="px-4 py-2">
                      <ServiceActions s={s} canManage={canManage} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
