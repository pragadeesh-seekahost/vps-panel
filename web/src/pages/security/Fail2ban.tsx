import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Ban, Eye, Settings2 } from "lucide-react";
import { api, errorMessage, Fail2banSettings, Fail2banStatus } from "../../api";
import { Alert, Badge, Button, Card, Field, LinkButton, Row, Select, TextArea, Toggle } from "../../components/ui";
import { durationLabel, SecurityTop, ToolInstall } from "./common";
import { timeUntil } from "../../format";

const jailInfo: Record<string, { title: string; what: string }> = {
  sshd: {
    title: "SSH logins",
    what: "Wrong passwords or keys over SSH and SFTP",
  },
  skpanel: { title: "Panel sign-ins", what: "Failed sign-ins to this panel" },
  wordpress: {
    title: "WordPress logins",
    what: "Failed wp-login.php logins and XML-RPC abuse on every site",
  },
  recidive: {
    title: "Repeat offenders",
    what: "Addresses banned again and again get a week-long ban",
  },
};

const banTimes = [600, 3600, 6 * 3600, 86400, 604800];
const findTimes = [600, 1800, 3600, 86400];

const titleOf = (name: string) => jailInfo[name]?.title ?? name;

function Watching({ st, onSaved }: { st: Fail2banStatus; onSaved: () => void }) {
  const toggle = useMutation({
    mutationFn: ({ name, on }: { name: string; on: boolean }) =>
      api.fail2banApply({ ...st.settings, jails: { ...st.settings.jails, [name]: on } }),
    onSuccess: onSaved,
  });
  const names = [...Object.keys(jailInfo), ...st.jails.map((j) => j.name).filter((n) => !jailInfo[n])];
  return (
    <Card className="xl:col-span-7" title="Watching" icon={<Eye />}>
      {toggle.isError && (
        <div className="mb-4">
          <Alert>{errorMessage(toggle.error)}</Alert>
        </div>
      )}
      <ul className="divide-y divide-line">
        {names.map((name) => {
          const j = st.jails.find((x) => x.name === name);
          const known = name in jailInfo;
          const on = known ? !!st.settings.jails[name] : !!j?.enabled;
          return (
            <li key={name} className="flex flex-wrap items-center gap-4 py-4 first:pt-0 last:pb-0">
              <div className="min-w-0 flex-1 basis-56">
                <div className="flex flex-wrap items-center gap-2 text-sm font-medium">
                  {titleOf(name)}
                  {on && st.running && !j?.running && <Badge tone="amber">No log yet</Badge>}
                </div>
                <div className="mt-0.5 text-sm text-ink-muted">
                  {jailInfo[name]?.what ?? "A jail set up outside the panel"}
                </div>
              </div>
              <div className="w-20 shrink-0 text-right">
                <div className={`text-md font-medium tabular-nums ${j?.currently_banned ? "text-red" : "text-ink"}`}>
                  {j?.running ? j.currently_banned : "–"}
                </div>
                <div className="text-xs text-ink-faint">banned now</div>
              </div>
              <div className="w-20 shrink-0 text-right">
                <div className="text-md font-medium tabular-nums">{j?.running ? j.total_banned : "–"}</div>
                <div className="text-xs text-ink-faint">in total</div>
              </div>
              {known && (
                <Toggle
                  label={`Watch ${titleOf(name)}`}
                  checked={on}
                  disabled={toggle.isPending}
                  onChange={(v) => toggle.mutate({ name, on: v })}
                />
              )}
            </li>
          );
        })}
      </ul>
    </Card>
  );
}

function Banned({ st, onUnbanned }: { st: Fail2banStatus; onUnbanned: () => void }) {
  const unban = useMutation({
    mutationFn: ({ jail, ip }: { jail: string; ip: string }) => api.fail2banUnban(jail, ip),
    onSuccess: onUnbanned,
  });
  const banned = st.jails
    .flatMap((j) => j.banned.map((b) => ({ ...b, jail: j.name })))
    .sort((a, b) => (a.until ?? "~").localeCompare(b.until ?? "~"));
  return (
    <Card
      className="xl:col-span-5"
      follow
      wash={banned.length ? "warm" : undefined}
      title="Banned now"
      icon={<Ban />}
      actions={<Badge tone={banned.length ? "red" : "green"}>{banned.length || "None"}</Badge>}
    >
      {unban.isError && (
        <div className="mb-4">
          <Alert>{errorMessage(unban.error)}</Alert>
        </div>
      )}
      {banned.length === 0 ? (
        <p className="text-sm text-ink-muted">No address is banned right now.</p>
      ) : (
        <ul className="space-y-3">
          {banned.map((b) => (
            <li
              key={b.jail + b.ip}
              className="flex items-center gap-3 rounded-xl border-card border-edge bg-surface px-4 py-3"
            >
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-medium tabular-nums">{b.ip}</div>
                <div className="text-xs text-ink-faint">
                  {titleOf(b.jail)}, {b.until ? `ends ${timeUntil(b.until)}` : "until someone lifts it"}
                </div>
              </div>
              <Button
                size="sm"
                variant="secondary"
                disabled={unban.isPending}
                onClick={() => unban.mutate({ jail: b.jail, ip: b.ip })}
              >
                Unban
              </Button>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

function SettingsForm({ settings, onSaved }: { settings: Fail2banSettings; onSaved: () => void }) {
  const [s, setS] = useState(settings);
  const [ignore, setIgnore] = useState(settings.ignore_ip.join("\n"));
  useEffect(() => {
    setS(settings);
    setIgnore(settings.ignore_ip.join("\n"));
  }, [settings]);
  const save = useMutation({
    mutationFn: () =>
      api.fail2banApply({
        ...s,
        jails: settings.jails,
        ignore_ip: ignore
          .split(/[\s,]+/)
          .map((x) => x.trim())
          .filter(Boolean),
      }),
    onSuccess: onSaved,
  });
  const sessions = useQuery({ queryKey: ["sessions"], queryFn: api.sessions });
  const myIP = sessions.data?.sessions.find((x) => x.id === sessions.data.current)?.ip;
  const listed = ignore.split(/[\s,]+/).includes(myIP ?? "");
  const opt = (v: number) => ({ value: String(v), label: durationLabel(v) });
  return (
    <Card title="Settings" icon={<Settings2 />}>
      <div className="grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-4">
        <Field
          label="Failed attempts before a ban"
          type="number"
          min={1}
          max={100}
          value={s.max_retry}
          onChange={(e) => setS({ ...s, max_retry: Number(e.target.value) })}
        />
        <Select
          label="Counting window"
          value={String(s.find_time)}
          onChange={(v) => setS({ ...s, find_time: Number(v) })}
          options={[...new Set([...findTimes, s.find_time])].sort((a, b) => a - b).map(opt)}
        />
        <Select
          label="Ban time"
          value={String(s.ban_time)}
          onChange={(v) => setS({ ...s, ban_time: Number(v) })}
          options={[...new Set([...banTimes, s.ban_time])].sort((a, b) => a - b).map(opt)}
        />
        <div>
          <TextArea
            label="Never ban"
            rows={2}
            value={ignore}
            onChange={setIgnore}
            placeholder={"203.0.113.7\n198.51.100.0/24"}
            hint="One per line. This server itself is never banned."
          />
          {myIP && !listed && (
            <LinkButton className="mt-2" onClick={() => setIgnore((v) => (v.trim() ? v.trimEnd() + "\n" : "") + myIP)}>
              Add my address ({myIP})
            </LinkButton>
          )}
        </div>
      </div>
      {save.isError && (
        <div className="mt-5">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      {save.isSuccess && (
        <div className="mt-5">
          <Alert tone="success">Saved. Fail2ban reloaded with the new settings.</Alert>
        </div>
      )}
      <div className="mt-5">
        <Button variant="secondary" disabled={save.isPending} onClick={() => save.mutate()}>
          {save.isPending ? "Saving…" : "Save"}
        </Button>
      </div>
    </Card>
  );
}

export default function Fail2ban() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["fail2ban"], queryFn: api.fail2ban, refetchInterval: 15000 });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["fail2ban"] });
    void qc.invalidateQueries({ queryKey: ["security"] });
  };
  const setup = useMutation({ mutationFn: (s: Fail2banSettings) => api.fail2banApply(s), onSuccess: refresh });
  const st = q.data;

  const top = (
    <SecurityTop
      current="fail2ban"
      actions={
        st?.installed &&
        (!st.running || !st.configured) && (
          <Button disabled={setup.isPending} onClick={() => setup.mutate(st.settings)}>
            {setup.isPending ? "Starting…" : "Set up and start"}
          </Button>
        )
      }
      status={
        st?.installed &&
        (st.running ? (
          <Badge tone="green" dot>
            Running
          </Badge>
        ) : (
          <Badge tone="red" dot>
            Stopped
          </Badge>
        ))
      }
    />
  );
  if (q.isError)
    return (
      <>
        {top}
        <Row>
          <Alert>{errorMessage(q.error)}</Alert>
        </Row>
      </>
    );
  if (!st) return top;
  if (!st.installed) {
    return (
      <>
        {top}
        <ToolInstall tool="fail2ban" title="Install Fail2ban" icon={<Ban />}>
          Fail2ban watches the logs for failed logins to SSH, this panel and your WordPress sites, and bans the
          addresses that keep trying. It is set up with safe defaults right after installing.
        </ToolInstall>
      </>
    );
  }
  return (
    <>
      {top}
      {setup.isError && (
        <Row>
          <Alert>{errorMessage(setup.error)}</Alert>
        </Row>
      )}
      <Row className="xl:grid-cols-12">
        <Watching st={st} onSaved={refresh} />
        <Banned st={st} onUnbanned={refresh} />
      </Row>
      <Row>
        <SettingsForm settings={st.settings} onSaved={refresh} />
      </Row>
    </>
  );
}
