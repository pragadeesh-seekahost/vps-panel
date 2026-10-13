import { useQuery } from "@tanstack/react-query";
import { api, ServiceStatus } from "../api";
import { formatBytes, formatUptime } from "../format";

function Card({ label, value, detail }: { label: string; value: string; detail?: string }) {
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

function ErrorNote({ error }: { error: unknown }) {
  const msg = error instanceof Error ? error.message : "Something went wrong";
  return (
    <div role="alert" className="rounded-md border border-red-200 bg-red-50 p-3 text-sm text-red-800 dark:border-red-900 dark:bg-red-950 dark:text-red-300">
      {msg}
    </div>
  );
}

export default function Overview() {
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo, refetchInterval: 10_000 });
  const services = useQuery({ queryKey: ["services"], queryFn: api.services, refetchInterval: 15_000 });

  const d = info.data;
  const memUsed = d ? d.mem_total_bytes - d.mem_available_bytes : 0;
  const memPct = d && d.mem_total_bytes > 0 ? Math.round((memUsed / d.mem_total_bytes) * 100) : 0;

  return (
    <div className="mx-auto max-w-6xl space-y-8">
      <header>
        <h1 className="text-2xl font-semibold">Overview</h1>
        <p className="text-sm text-slate-500 dark:text-slate-400">
          {d ? `${d.hostname} · ${d.os} · kernel ${d.kernel} · panel ${d.panel_version}` : "Loading server details…"}
        </p>
      </header>

      {info.isError && <ErrorNote error={info.error} />}

      <section aria-label="Server summary" className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card label="Uptime" value={d ? formatUptime(d.uptime_seconds) : "–"} />
        <Card label="CPU" value={d ? `${d.cpus} cores` : "–"} detail={d ? `${d.arch}` : undefined} />
        <Card
          label="Load average"
          value={d ? d.load[0].toFixed(2) : "–"}
          detail={d ? `5 min ${d.load[1].toFixed(2)} · 15 min ${d.load[2].toFixed(2)}` : undefined}
        />
        <Card
          label="Memory"
          value={d ? `${memPct}%` : "–"}
          detail={d ? `${formatBytes(memUsed)} of ${formatBytes(d.mem_total_bytes)}` : undefined}
        />
      </section>

      <section aria-labelledby="services-heading" className="space-y-3">
        <h2 id="services-heading" className="text-lg font-semibold">
          Services
        </h2>
        {services.isError && <ErrorNote error={services.error} />}
        {services.data && services.data.services.length === 0 && (
          <p className="text-sm text-slate-500">No managed services are installed yet.</p>
        )}
        {services.data && services.data.services.length > 0 && (
          <div className="overflow-x-auto rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800 dark:text-slate-400">
                <tr>
                  <th className="px-4 py-2 font-medium">Service</th>
                  <th className="px-4 py-2 font-medium">State</th>
                  <th className="px-4 py-2 font-medium">Boot</th>
                  <th className="px-4 py-2 font-medium">PID</th>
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
                    <td className="px-4 py-2 tabular-nums">{s.main_pid || "–"}</td>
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
