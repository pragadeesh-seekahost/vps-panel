import { useState } from "react";
import { History as HistoryIcon } from "lucide-react";
import { Deploy } from "../../../api";
import JobProgress from "../../../components/JobProgress";
import { Badge, Card, Modal, Td, Th, Tone } from "../../../components/ui";
import { formatDuration, formatWhen } from "../../../format";

/** A deploy's status in a word: the newest one that worked is what's live. */
function status(d: Deploy, live?: Deploy): { tone: Tone; label: string } {
  if (d.state === "running") return { tone: "brand", label: "Deploying" };
  if (d.state !== "succeeded") return { tone: "red", label: "Failed" };
  return d === live ? { tone: "green", label: "Live" } : { tone: "grey", label: "Done" };
}

function took(d: Deploy): string {
  if (!d.finished_at) return "–";
  const s = Math.round((new Date(d.finished_at).getTime() - new Date(d.started_at).getTime()) / 1000);
  return formatDuration(Math.max(1, s));
}

/** The commit a deploy got, short, with its message. */
export function Version({ d }: { d?: Deploy }) {
  if (!d?.commit) return <span className="text-ink-muted">–</span>;
  return (
    <>
      <span className="font-mono text-ink-muted">{d.commit.slice(0, 7)}</span>{" "}
      <span className="font-medium">{d.subject}</span>
    </>
  );
}

/** Every deploy so far, newest first, each with its log. */
export default function History({ deploys, live }: { deploys: Deploy[]; live?: Deploy }) {
  const [shown, setShown] = useState<Deploy>();
  return (
    <Card title="Deploys" icon={<HistoryIcon />}>
      {deploys.length === 0 ? (
        <p className="text-sm text-ink-muted">No deploys yet.</p>
      ) : (
        <div className="-mx-3.5 overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr>
                <Th>Version</Th>
                <Th>Started by</Th>
                <Th>When</Th>
                <Th>Took</Th>
                <Th>Status</Th>
                <Th />
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {deploys.map((d) => {
                const st = status(d, live);
                return (
                  <tr key={d.job_id} className="whitespace-nowrap align-top">
                    <Td>
                      <Version d={d} />
                    </Td>
                    <Td className="text-ink-muted">{d.auto ? "Automatic" : (d.by ?? "–")}</Td>
                    <Td className="whitespace-nowrap tabular-nums text-ink-muted">{formatWhen(d.started_at)}</Td>
                    <Td className="tabular-nums text-ink-muted">{took(d)}</Td>
                    <Td>
                      <Badge tone={st.tone}>{st.label}</Badge>
                      {d.error && (
                        <div className="mt-1.5 max-w-xs whitespace-normal text-xs text-ink-muted">{d.error}</div>
                      )}
                    </Td>
                    <Td right>
                      <button
                        type="button"
                        className="whitespace-nowrap text-xs font-medium text-brand hover:underline"
                        onClick={() => setShown(d)}
                      >
                        View log
                      </button>
                    </Td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {shown && (
        <Modal title="Deploy log" onClose={() => setShown(undefined)} wide>
          <JobProgress jobId={shown.job_id} />
        </Modal>
      )}
    </Card>
  );
}
