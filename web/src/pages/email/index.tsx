import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Send } from "lucide-react";
import { api, errorMessage, Job, MailLog } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Button, Card, Field, Insight, Modal, PageHeader, Row } from "../../components/ui";
import { formatWhen } from "../../format";
import { useMe } from "../../session";
import { Recent, Today } from "./Activity";
import { Setup } from "./Setup";

/** Website email: the email service every website sends through, and what happened to each email. */
export default function Email() {
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [job, setJob] = useState<Job>();
  const [testing, setTesting] = useState(false);
  const [testSent, setTestSent] = useState<{ to: string; at: number }>();
  const status = useQuery({ queryKey: ["mail"], queryFn: api.mail });
  const on = !!status.data?.enabled;
  const log = useQuery({
    queryKey: ["mail-log"],
    queryFn: api.mailLog,
    enabled: on,
    refetchInterval: testSent ? 5_000 : 30_000,
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["mail"] });
    void qc.invalidateQueries({ queryKey: ["mail-log"] });
  };

  return (
    <>
      <PageHeader
        title="Website email"
        actions={
          on &&
          !editing && (
            <>
              <Button variant="secondary" onClick={() => setEditing(true)}>
                Change settings
              </Button>
              <Button onClick={() => setTesting(true)}>
                <Send size={16} />
                Send test email
              </Button>
            </>
          )
        }
      />
      {status.isError && <Alert>{errorMessage(status.error)}</Alert>}
      {job && (
        <Row>
          <Card
            title={job.title}
            actions={
              <Button variant="ghost" size="sm" onClick={() => setJob(undefined)}>
                Close
              </Button>
            }
          >
            <JobProgress
              jobId={job.id}
              onFinished={(j) => {
                if (j.state === "succeeded") setEditing(false);
                refresh();
              }}
            />
          </Card>
        </Row>
      )}
      {status.data && (!on || editing) && (
        <Setup
          key={status.dataUpdatedAt}
          status={status.data}
          onStarted={setJob}
          onCancel={
            on
              ? () => {
                  setEditing(false);
                  refresh();
                }
              : undefined
          }
        />
      )}
      {status.data && on && !editing && (
        <>
          {testSent && <TestResult {...testSent} log={log.data} />}
          {!status.data.server.running && (
            <Row>
              <Alert>
                The mail relay is not running, so websites' emails are not going out. Open Change settings and save to
                start it again.
              </Alert>
            </Row>
          )}
          <Today status={status.data} log={log.data} />
          <Recent status={status.data} log={log.data} onRetried={refresh} />
        </>
      )}
      {testing && (
        <SendTest
          onClose={() => setTesting(false)}
          onSent={(to) => {
            setTesting(false);
            setTestSent({ to, at: Date.now() });
            refresh();
          }}
        />
      )}
    </>
  );
}

function SendTest({ onClose, onSent }: { onClose: () => void; onSent: (to: string) => void }) {
  const me = useMe();
  const [to, setTo] = useState(me.user.email);
  const send = useMutation({ mutationFn: () => api.mailTest(to), onSuccess: () => onSent(to) });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    send.mutate();
  };
  return (
    <Modal
      title="Send a test email"
      description="It goes out through your email service, as websites' emails do."
      onClose={onClose}
    >
      <form onSubmit={submit} className="space-y-5">
        <Field label="Send to" type="email" required value={to} onChange={(e) => setTo(e.target.value)} />
        {send.isError && <Alert>{errorMessage(send.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={send.isPending}>
            Send
          </Button>
        </div>
      </form>
    </Modal>
  );
}

/** What happened to the test email sent at `at`, as soon as the mail relay logs it. */
function TestResult({ to, at, log }: { to: string; at: number; log?: MailLog }) {
  const e = log?.emails.find(
    (x) => x.source === "test" && x.to.toLowerCase() === to.toLowerCase() && Date.parse(x.time) >= at - 60_000,
  );
  let text = `Sending the test email to ${to}…`;
  if (e?.status === "sent")
    text = `The test email to ${to} was accepted by your email service at ${formatWhen(e.updated)}.`;
  if (e?.status === "waiting") text = `The test email to ${to} is waiting to be retried. ${e.reason ?? ""}`;
  if (e?.status === "failed") text = `The test email to ${to} failed. ${e.reason ?? ""}`;
  return (
    <Row>
      <Insight>{text}</Insight>
    </Row>
  );
}
