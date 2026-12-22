import { ArchiveRestore, Boxes, Lock, Settings2, Users } from "lucide-react";
import { AreaChart } from "../../charts";
import { Badge, Card, Delta, Field, Insight, Kpi, Meter, Row, Toggle } from "../../ui";
import { SiteTop } from "./common";

export default function Overview() {
  return (
    <>
      <SiteTop current="Overview" />

      <div className="mt-8 grid grid-cols-2 gap-6 xl:grid-cols-4">
        <Kpi label="Visitors today" value="5,912" delta={<Delta value="+9%" note="vs last Tue" />} />
        <Kpi label="Page views today" value="18,340" delta={<Delta value="+4%" note="vs last Tue" />} />
        <Kpi label="Data sent today" value="1.9" unit="GB" />
        <Kpi label="Disk used" value="4.2" unit="GB">
          <div className="mt-3">
            <Meter value={42} tone="amber" />
          </div>
        </Kpi>
      </div>

      <Row className="xl:grid-cols-12">
        <Card title="Visitors" icon={<Users />} className="xl:col-span-8">
          <AreaChart
            values={[3900, 4200, 4100, 4800, 5200, 4900, 5600, 5300, 5800, 5400, 6100, 5912]}
            max={8000}
            unit=""
            height={196}
            labels={["12 Dec", "14 Dec", "16 Dec", "18 Dec", "20 Dec", "Today"]}
            marker={{ index: 10, text: "6,100 on Sunday" }}
          />
          <div className="mt-5">
            <Insight>Up 24% in 12 days. Busiest between 19:00 and 22:00.</Insight>
          </div>
        </Card>
        <Card title="Details" icon={<Settings2 />} follow className="xl:col-span-4">
          <dl className="divide-y divide-line">
            <Field k="Also answers to" v="www (redirects)" action="Change" />
            <Field k="Files folder" v="public" />
            <Field k="PHP version" v="8.3" action="Change" />
            <Field k="System user" v="s_seekahost_demo" />
            <Field k="Server address" v="203.0.113.10" />
            <Field k="Staging copy" v="staging.seekahost-demo.example" />
          </dl>
        </Card>
      </Row>

      {/* WordPress sets the height; HTTPS and backups fit it. */}
      <Row className="xl:grid-cols-3">
        <Card title="HTTPS" icon={<Lock />} follow actions={<Badge tone="green">Valid</Badge>}>
          <dl className="divide-y divide-line">
            <Field k="Certificate" v="Let's Encrypt" />
            <Field k="Valid until" v="14 March 2027" />
            <div className="flex items-center justify-between py-3 text-sm">
              <dt className="text-ink-muted">Always use HTTPS</dt>
              <Toggle on />
            </div>
            <div className="flex items-center justify-between py-3 text-sm">
              <dt className="text-ink-muted">Covers www too</dt>
              <Toggle on />
            </div>
          </dl>
        </Card>
        <Card title="WordPress" icon={<Boxes />} wash="warm" actions={<Badge tone="amber">2 updates</Badge>}>
          <dl className="divide-y divide-line">
            <Field k="Version" v="6.9.1" />
            <Field k="Plugins" v="14, 2 need updates" action="Update" />
            <Field k="Theme" v="Astra 4.8" />
            <Field k="Cache" v="Redis, on" />
          </dl>
        </Card>
        <Card title="Recent backups" icon={<ArchiveRestore />} follow>
          <ul className="divide-y divide-line">
            {[
              ["Today 03:24", "412 MB"],
              ["Yesterday 03:22", "410 MB"],
              ["Mon 03:31", "409 MB"],
              ["Sun 03:19", "405 MB"],
              ["Sat 03:20", "404 MB"],
              ["Fri 03:26", "401 MB"],
            ].map(([when, size]) => (
              <li key={when} className="flex items-center justify-between py-3 text-sm">
                <span>{when}</span>
                <span className="text-ink-muted tabular-nums">{size}</span>
                <button className="text-xs font-medium text-brand hover:underline">Restore</button>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
