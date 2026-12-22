import { Database, Table2, Users } from "lucide-react";
import { Badge, Button, Card, Choice, Row } from "../../ui";
import { SiteTop } from "./common";

const users = [
  { name: "seekahost_demo_wp", dbs: ["seekahost_demo_wp"] },
  { name: "seekahost_demo_reports", dbs: [] as string[] },
];

export default function Databases() {
  return (
    <>
      <SiteTop current="Databases" />

      <div className="mt-6">
        <Choice label="Database server" options={["MariaDB", "PostgreSQL"]} value="MariaDB" />
      </div>

      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Databases" icon={<Database />} actions={<Button>New database</Button>}>
          <p className="text-sm text-ink-muted">MariaDB 11.4, connect from the site with host localhost</p>
          <ul className="mt-2 divide-y divide-line">
            <li className="flex flex-wrap items-center justify-between gap-4 py-4">
              <div className="min-w-0">
                <div className="truncate font-mono text-sm">seekahost_demo_wp</div>
                <div className="mt-1 text-sm text-ink-muted">286 MB, 42 tables, used by seekahost_demo_wp</div>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button size="sm" variant="secondary">
                  Browse
                </Button>
                <Button size="sm" variant="secondary">
                  Export
                </Button>
                <Button size="sm" variant="secondary">
                  Import
                </Button>
                <Button size="sm" variant="danger">
                  Delete
                </Button>
              </div>
            </li>
          </ul>
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash="brand"
          bodyClass="flex flex-col"
          title="phpMyAdmin"
          icon={<Table2 />}
          actions={<Badge tone="green">Ready</Badge>}
        >
          <p className="text-sm text-ink-muted">Browse tables, run SQL and edit rows in your browser.</p>
          <div className="mt-auto pt-5">
            <Button>Open phpMyAdmin</Button>
          </div>
        </Card>
      </Row>

      <Row>
        <Card
          title="Database users"
          icon={<Users />}
          actions={
            <Button size="sm" variant="secondary">
              New user
            </Button>
          }
        >
          <ul className="divide-y divide-line">
            {users.map((u) => (
              <li key={u.name} className="flex flex-wrap items-center justify-between gap-4 py-4">
                <div className="flex min-w-0 flex-wrap items-center gap-3">
                  <span className="truncate font-mono text-sm">{u.name}</span>
                  {u.dbs.length ? (
                    u.dbs.map((d) => <Badge key={d}>{d}</Badge>)
                  ) : (
                    <span className="text-sm text-ink-faint">No database access</span>
                  )}
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="secondary">
                    Access
                  </Button>
                  <Button size="sm" variant="secondary">
                    New password
                  </Button>
                  <Button size="sm" variant="danger">
                    Delete
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
