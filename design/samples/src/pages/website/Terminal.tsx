import { History, SquareTerminal, UserRound } from "lucide-react";
import { Badge, Card, Field, Row } from "../../ui";
import { SiteTop } from "./common";

/** A short session as the website's own user. */
const lines: { prompt?: string; text: string }[] = [
  { prompt: "~", text: "cd public" },
  { prompt: "~/public", text: "wp core version" },
  { text: "6.9.1" },
  { prompt: "~/public", text: "wp plugin list --update=available" },
  { text: "+-------------+--------+-----------+---------+" },
  { text: "| name        | status | update    | version |" },
  { text: "+-------------+--------+-----------+---------+" },
  { text: "| woocommerce | active | available | 9.4.2   |" },
  { text: "| elementor   | active | available | 3.25.4  |" },
  { text: "+-------------+--------+-----------+---------+" },
  { prompt: "~/public", text: "du -sh wp-content/uploads" },
  { text: "3.2G    wp-content/uploads" },
];

const user = "s_seekahost_demo@web-lon-1";

export default function Terminal() {
  return (
    <>
      <SiteTop current="Terminal" />

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-9"
          follow
          bodyClass="flex flex-col"
          title={user}
          icon={<SquareTerminal />}
          actions={
            <Badge tone="green" dot>
              Connected
            </Badge>
          }
        >
          <div className="h-[420px] overflow-auto rounded-xl bg-[#0f141c] p-5 font-mono text-[13px] leading-6 text-[#d6dde8] xl:h-auto xl:min-h-0 xl:flex-1">
            {lines.map((l, i) => (
              <div key={i} className="whitespace-pre">
                {l.prompt && <span className="text-[#7cc4ff]">{`${user}:${l.prompt}$ `}</span>}
                {l.text}
              </div>
            ))}
            <div>
              <span className="text-[#7cc4ff]">{`${user}:~/public$ `}</span>
              <span className="inline-block h-4 w-2 translate-y-0.5 animate-pulse bg-[#d6dde8]" />
            </div>
          </div>
        </Card>
        <div className="flex flex-col gap-6 xl:col-span-3">
          <Card wash="brand" title="Only this website" icon={<UserRound />}>
            <p className="text-sm text-ink-muted">
              Runs as s_seekahost_demo, the website's own user. It cannot see other websites.
            </p>
          </Card>
          <Card title="This session" icon={<History />}>
            <dl className="divide-y divide-line">
              <Field k="Opened" v="14:20" />
              <Field k="From" v="198.51.100.24" />
              <Field k="By" v="priya" />
            </dl>
            <p className="mt-3 text-sm text-ink-muted">Opening a terminal is written to the activity log.</p>
          </Card>
        </div>
      </Row>
    </>
  );
}
