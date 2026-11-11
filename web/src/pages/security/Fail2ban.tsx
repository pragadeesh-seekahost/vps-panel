import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Ban, ShieldCheck } from "lucide-react";
import { api, errorMessage, Fail2banJail, Fail2banSettings } from "../../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Field,
  Select,
  TextArea,
  Tile,
} from "../../components/ui";
import { durationLabel, ToolInstall } from "./common";

export const jailInfo: Record<string, { title: string; what: string }> = {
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

function JailCard({
  jail,
  serviceRunning,
  onUnban,
  busy,
}: {
  jail: Fail2banJail;
  serviceRunning: boolean;
  onUnban: (ip: string) => void;
  busy: boolean;
}) {
  const info = jailInfo[jail.name] ?? {
    title: jail.name,
    what: "A jail set up outside the panel",
  };
  return (
    <Tile className="space-y-3">
      <div className="flex items-start justify-between gap-3">
        <div>
          <div className="text-sm font-medium">{info.title}</div>
          <div className="text-xs text-ink-muted">{info.what}</div>
        </div>
        <span className="shrink-0 whitespace-nowrap">
          {jail.running ? (
            <Badge tone="good">Watching</Badge>
          ) : !jail.enabled ? (
            <Badge>Off</Badge>
          ) : serviceRunning ? (
            <Badge tone="warn">No log yet</Badge>
          ) : (
            <Badge>Not running</Badge>
          )}
        </span>
      </div>
      {jail.running && (
        <div className="grid grid-cols-2 gap-2 text-center">
          <div className="rounded-control border border-line bg-surface px-2 py-2">
            <div className="text-lg font-semibold tabular-nums">
              {jail.currently_banned}
            </div>
            <div className="text-xs text-ink-faint">banned now</div>
          </div>
          <div className="rounded-control border border-line bg-surface px-2 py-2">
            <div className="text-lg font-semibold tabular-nums">
              {jail.total_failed}
            </div>
            <div className="text-xs text-ink-faint">failures seen</div>
          </div>
        </div>
      )}
      {jail.banned.length > 0 && (
        <ul className="space-y-1.5">
          {jail.banned.map((ip) => (
            <li
              key={ip}
              className="flex items-center justify-between gap-2 rounded-control border border-line bg-surface px-3 py-1.5"
            >
              <span className="font-mono text-xs">{ip}</span>
              <Button
                size="sm"
                variant="ghost"
                disabled={busy}
                onClick={() => onUnban(ip)}
              >
                Unban
              </Button>
            </li>
          ))}
        </ul>
      )}
    </Tile>
  );
}

function SettingsForm({
  settings,
  onSaved,
}: {
  settings: Fail2banSettings;
  onSaved: () => void;
}) {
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
        ignore_ip: ignore
          .split(/[\s,]+/)
          .map((x) => x.trim())
          .filter(Boolean),
      }),
    onSuccess: onSaved,
  });
  // The address this browser signs in from, so the owner can keep it from
  // being banned after a few mistyped passwords.
  const sessions = useQuery({ queryKey: ["sessions"], queryFn: api.sessions });
  const myIP = sessions.data?.sessions.find(
    (x) => x.id === sessions.data?.current,
  )?.ip;
  const listed = ignore.split(/[\s,]+/).includes(myIP ?? "");
  const opt = (v: number) => ({ value: String(v), label: durationLabel(v) });
  return (
    <Card
      title="Settings"
      description="An address that fails this many times within the window is banned for the ban time."
    >
      <div className="grid gap-4 md:grid-cols-3">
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
          options={[...new Set([...findTimes, s.find_time])]
            .sort((a, b) => a - b)
            .map(opt)}
        />
        <Select
          label="Ban time"
          value={String(s.ban_time)}
          onChange={(v) => setS({ ...s, ban_time: Number(v) })}
          options={[...new Set([...banTimes, s.ban_time])]
            .sort((a, b) => a - b)
            .map(opt)}
        />
      </div>
      <div className="mt-4 grid gap-4 md:grid-cols-2">
        <div className="space-y-2">
          <TextArea
            label="Never ban"
            rows={4}
            value={ignore}
            onChange={setIgnore}
            placeholder={"203.0.113.7\n198.51.100.0/24"}
            hint="Your office or home address, one per line. This server itself is never banned."
          />
          {myIP && !listed && (
            <Button
              size="sm"
              variant="secondary"
              onClick={() =>
                setIgnore((v) => (v.trim() ? v.trimEnd() + "\n" : "") + myIP)
              }
            >
              Add my address ({myIP})
            </Button>
          )}
        </div>
        <div className="space-y-2.5">
          <div className="text-sm font-medium">Watch</div>
          {Object.keys(jailInfo).map((j) => (
            <Checkbox
              key={j}
              label={jailInfo[j]!.title}
              checked={!!s.jails[j]}
              onChange={(v) => setS({ ...s, jails: { ...s.jails, [j]: v } })}
            />
          ))}
        </div>
      </div>
      {save.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      {save.isSuccess && (
        <div className="mt-4">
          <Alert tone="success">
            Saved. Fail2ban reloaded with the new settings.
          </Alert>
        </div>
      )}
      <div className="mt-4 flex justify-end">
        <Button disabled={save.isPending} onClick={() => save.mutate()}>
          {save.isPending ? "Saving…" : "Save settings"}
        </Button>
      </div>
    </Card>
  );
}

export default function Fail2ban() {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["fail2ban"],
    queryFn: api.fail2ban,
    refetchInterval: 15000,
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["fail2ban"] });
    void qc.invalidateQueries({ queryKey: ["security"] });
  };
  const unban = useMutation({
    mutationFn: ({ jail, ip }: { jail: string; ip: string }) =>
      api.fail2banUnban(jail, ip),
    onSuccess: refresh,
  });
  const setup = useMutation({
    mutationFn: (s: Fail2banSettings) => api.fail2banApply(s),
    onSuccess: refresh,
  });

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  const st = q.data;
  if (!st) return <p className="text-sm text-ink-muted">Loading…</p>;
  if (!st.installed) {
    return (
      <ToolInstall
        tool="fail2ban"
        title="Install Fail2ban"
        icon={<Ban size={22} aria-hidden />}
      >
        Fail2ban watches the logs for failed logins to SSH, this panel and your
        WordPress sites, and bans the addresses that keep trying. It is set up
        with safe defaults right after installing.
      </ToolInstall>
    );
  }
  const banned = st.jails.reduce((n, j) => n + j.currently_banned, 0);

  return (
    <div className="space-y-6">
      <Card
        title={
          <span className="flex items-center gap-2">
            Fail2ban{" "}
            {st.running ? (
              <Badge tone="good">Running</Badge>
            ) : (
              <Badge tone="bad">Stopped</Badge>
            )}
          </span>
        }
        description={
          st.running
            ? `${banned} address${banned === 1 ? " is" : "es are"} banned right now.`
            : "Fail2ban is installed but not protecting anything yet."
        }
        actions={
          (!st.running || !st.configured) && (
            <Button
              disabled={setup.isPending}
              onClick={() => setup.mutate(st.settings)}
            >
              <ShieldCheck size={16} aria-hidden />{" "}
              {setup.isPending ? "Starting…" : "Set up and start"}
            </Button>
          )
        }
      >
        {setup.isError && <Alert>{errorMessage(setup.error)}</Alert>}
        {unban.isError && <Alert>{errorMessage(unban.error)}</Alert>}
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {st.jails.map((j) => (
            <JailCard
              key={j.name}
              jail={j}
              serviceRunning={st.running}
              busy={unban.isPending}
              onUnban={(ip) => unban.mutate({ jail: j.name, ip })}
            />
          ))}
        </div>
      </Card>
      <SettingsForm settings={st.settings} onSaved={refresh} />
    </div>
  );
}
