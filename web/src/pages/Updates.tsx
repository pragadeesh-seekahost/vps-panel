import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useEffect, useState } from "react";
import { CheckCircle2, Download, History as HistoryIcon, RefreshCw, Settings2, Sparkles } from "lucide-react";
import { api, errorMessage, UpdateEvent, UpdateInfo, UpdatePolicy } from "../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Choice,
  Detail,
  Details,
  Field,
  PageHeader,
  Row,
  TableScroll,
  Td,
  Th,
  Toggle,
  Tone,
} from "../components/ui";
import { formatDateTime, timeAgo } from "../format";

const results: Record<UpdateEvent["result"], { text: string; tone: Tone }> = {
  updated: { text: "Updated", tone: "green" },
  rolled_back: { text: "Rolled back", tone: "amber" },
  failed: { text: "Failed", tone: "red" },
};

function useSetInfo() {
  const qc = useQueryClient();
  return (d: UpdateInfo) => qc.setQueryData(["updates"], d);
}

function Version({ info }: { info: UpdateInfo }) {
  const st = info.status;
  const set = useSetInfo();
  const channel = useMutation({
    mutationFn: (c: string) => api.updatePolicy({ ...info.policy, channel: c }),
    onSuccess: set,
  });
  return (
    <Card className="xl:col-span-7" title="Panel version" icon={<Sparkles />}>
      <Details>
        <Detail k="Running">
          <span className="tabular-nums">{info.version}</span>
        </Detail>
        <Detail k={`Latest on ${(st.channel || info.policy.channel) === "beta" ? "Beta" : "Stable"}`}>
          <span className="tabular-nums">{st.latest ?? "–"}</span>
        </Detail>
        <Detail k="Last checked">{st.last_check ? timeAgo(st.last_check) : "Not yet"}</Detail>
        <Detail k="Channel">
          <Choice
            label="Channel"
            value={info.policy.channel === "beta" ? "beta" : "stable"}
            onChange={(c) => channel.mutate(c)}
            options={[
              { value: "stable", label: "Stable", disabled: channel.isPending },
              { value: "beta", label: "Beta", disabled: channel.isPending },
            ]}
          />
        </Detail>
      </Details>
      {channel.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(channel.error)}</Alert>
        </div>
      )}
      {st.last_error && (
        <div className="mt-4">
          <Alert>{st.last_error}</Alert>
        </div>
      )}
    </Card>
  );
}

function Ready({ info }: { info: UpdateInfo }) {
  const st = info.status;
  const set = useSetInfo();
  const apply = useMutation({ mutationFn: api.updateApply, onSuccess: set });
  const [start, end] = (info.policy.window || "-").split("-");
  const installing = st.state === "applying" || apply.isPending;

  if (!st.available) {
    return (
      <Card className="xl:col-span-5" follow title="Up to date" icon={<CheckCircle2 />}>
        <ul className="divide-y divide-line">
          <li className="pb-3.5 text-sm text-ink">
            {st.last_check ? `No newer release${st.reason ? ` (${st.reason})` : ""}.` : "Not checked yet."}
          </li>
          <li className="py-3.5 text-sm text-ink">Updates are looked for every hour.</li>
          <li className="pt-3.5 text-sm text-ink">Every update is signed and checked on this server first.</li>
        </ul>
      </Card>
    );
  }
  return (
    <Card
      className="xl:col-span-5"
      follow
      wash="brand"
      bodyClass="flex flex-col"
      title={`Version ${st.latest} is ready`}
      icon={<Download />}
      actions={st.forced && <Badge tone="amber">Required</Badge>}
    >
      <ul className="divide-y divide-brand/15">
        {st.forced && st.reason && <li className="pb-3.5 text-sm text-ink">Required: {st.reason}.</li>}
        <li className="py-3.5 text-sm text-ink first:pt-0">A few seconds of restart. Websites keep running.</li>
        <li className="py-3.5 text-sm text-ink">Goes back to {info.version} by itself if anything fails.</li>
        {info.policy.auto && (
          <li className="pt-3.5 text-sm text-ink">
            {start && end ? `Left alone, it installs between ${start} and ${end}.` : "Left alone, it installs soon."}
          </li>
        )}
      </ul>
      {apply.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(apply.error)}</Alert>
        </div>
      )}
      <div className="mt-auto pt-6">
        <Button disabled={installing} onClick={() => apply.mutate()}>
          <Download size={16} aria-hidden /> {installing ? "Installing…" : "Install now"}
        </Button>
      </div>
    </Card>
  );
}

function Policy({ policy }: { policy: UpdatePolicy }) {
  const set = useSetInfo();
  const [p, setP] = useState(policy);
  useEffect(() => setP(policy), [policy]);
  const save = useMutation({ mutationFn: () => api.updatePolicy(p), onSuccess: set });
  const [start, end] = (p.window || "-").split("-");
  const dirty = JSON.stringify(p) !== JSON.stringify(policy);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  return (
    <Card className="xl:col-span-4" title="Install updates" icon={<Settings2 />}>
      <form onSubmit={submit}>
        <div className="flex items-center justify-between gap-4 pb-4">
          <span className="text-sm text-ink-muted">By themselves</span>
          <Toggle label="Install updates by themselves" checked={p.auto} onChange={(auto) => setP({ ...p, auto })} />
        </div>
        <div className="grid grid-cols-2 gap-4">
          <Field
            label="From"
            type="time"
            value={start ?? ""}
            onChange={(e) => setP({ ...p, window: e.target.value && end ? `${e.target.value}-${end}` : "" })}
          />
          <Field
            label="Until"
            type="time"
            value={end ?? ""}
            onChange={(e) => setP({ ...p, window: start && e.target.value ? `${start}-${e.target.value}` : "" })}
          />
        </div>
        <p className="mt-4 text-xs text-ink-faint">
          Server time; empty means any time. Required security fixes install at once.
        </p>
        {save.isError && (
          <div className="mt-4">
            <Alert>{errorMessage(save.error)}</Alert>
          </div>
        )}
        {save.isSuccess && !dirty && (
          <div className="mt-4">
            <Alert tone="success">Settings saved.</Alert>
          </div>
        )}
        <Button type="submit" variant="secondary" className="mt-4" disabled={!dirty || save.isPending}>
          {save.isPending ? "Saving…" : "Save"}
        </Button>
      </form>
    </Card>
  );
}

function History({ info }: { info: UpdateInfo }) {
  const events = info.status.history ?? [];
  const bad = info.status.bad_versions ?? [];
  return (
    <Card className="xl:col-span-8" follow title="History" icon={<HistoryIcon />}>
      {events.length === 0 ? (
        <p className="text-sm text-ink-muted">No updates installed yet.</p>
      ) : (
        <TableScroll label="Update history">
          <table className="w-full">
            <thead className="border-b border-line">
              <tr>
                <Th>Version</Th>
                <Th>From</Th>
                <Th>Result</Th>
                <Th right>When</Th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {events.map((e) => (
                <tr key={e.time + e.to}>
                  <Td className="whitespace-nowrap font-medium tabular-nums">{e.to}</Td>
                  <Td className="whitespace-nowrap tabular-nums text-ink-muted">{e.from}</Td>
                  <Td>
                    <span className="flex flex-wrap items-center gap-2">
                      <Badge tone={results[e.result].tone}>{results[e.result].text}</Badge>
                      {e.detail && <span className="text-xs text-ink-muted">{e.detail}</span>}
                    </span>
                  </Td>
                  <Td right className="whitespace-nowrap text-ink-muted">
                    {formatDateTime(e.time)}
                  </Td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableScroll>
      )}
      {bad.length > 0 && (
        <p className="mt-4 text-xs text-ink-faint">Never retried after failing here: {bad.join(", ")}</p>
      )}
    </Card>
  );
}

export default function Updates() {
  const q = useQuery({
    queryKey: ["updates"],
    queryFn: api.updates,
    refetchInterval: (query) => (query.state.data?.status.state === "applying" ? 3000 : 60_000),
  });
  const set = useSetInfo();
  const check = useMutation({ mutationFn: api.updateCheck, onSuccess: set });
  return (
    <>
      <PageHeader
        title="Updates"
        actions={
          <Button variant="secondary" disabled={check.isPending || !q.data} onClick={() => check.mutate()}>
            <RefreshCw size={16} className={check.isPending ? "animate-spin" : ""} aria-hidden />{" "}
            {check.isPending ? "Checking…" : "Check now"}
          </Button>
        }
      />
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {check.isError && (
        <div className="mb-6">
          <Alert>{errorMessage(check.error)}</Alert>
        </div>
      )}
      {q.data && (
        <>
          <Row className="xl:grid-cols-12">
            <Version info={q.data} />
            <Ready info={q.data} />
          </Row>
          <Row className="xl:grid-cols-12">
            <Policy policy={q.data.policy} />
            <History info={q.data} />
          </Row>
        </>
      )}
    </>
  );
}
