import { Plus, ShieldPlus, Trash2, Waypoints } from "lucide-react";
import { Badge, Button, Card, Choice, Input, Row, Select, Td, Th } from "../../ui";
import { SecurityTop } from "./common";

const rules: {
  port: string;
  proto: string;
  from: string;
  action: "Allow" | "Allow, rate-limited" | "Block";
  note: string;
}[] = [
  { port: "22", proto: "TCP", from: "Anywhere", action: "Allow, rate-limited", note: "SSH" },
  { port: "80, 443", proto: "TCP", from: "Anywhere", action: "Allow", note: "Websites" },
  { port: "8443", proto: "TCP", from: "Anywhere", action: "Allow", note: "This panel" },
  { port: "3306", proto: "TCP", from: "198.51.100.24", action: "Allow", note: "Office database access" },
  { port: "10050", proto: "TCP", from: "198.51.100.30", action: "Allow", note: "Monitoring agent" },
  { port: "Every port", proto: "TCP and UDP", from: "45.155.205.0/24", action: "Block", note: "Scanner network" },
];

const tone = { Allow: "green", "Allow, rate-limited": "brand", Block: "red" } as const;

export default function Firewall() {
  return (
    <>
      <SecurityTop
        current="Firewall"
        status={
          <Badge tone="green" dot>
            Firewall on
          </Badge>
        }
      />
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          follow
          title="Rules"
          icon={<Waypoints />}
          actions={<span className="text-sm text-ink-faint">In force now</span>}
        >
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>Port</Th>
                  <Th>Protocol</Th>
                  <Th>From</Th>
                  <Th>Action</Th>
                  <Th>Note</Th>
                  <Th right>
                    <span className="sr-only">Remove</span>
                  </Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {rules.map((r) => (
                  <tr key={r.port + r.from}>
                    <Td className="font-medium tabular-nums">{r.port}</Td>
                    <Td className="text-ink-muted">{r.proto}</Td>
                    <Td className="tabular-nums text-ink-muted">{r.from}</Td>
                    <Td>
                      <Badge tone={tone[r.action]}>{r.action}</Badge>
                    </Td>
                    <Td className="text-ink-muted">{r.note}</Td>
                    <Td right>
                      <button
                        className="rounded-full p-1.5 text-ink-faint hover:bg-red-soft hover:text-red"
                        aria-label={`Remove the rule for ${r.note}`}
                      >
                        <Trash2 size={16} />
                      </button>
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
        <Card className="xl:col-span-4" wash="brand" title="Add a rule" icon={<ShieldPlus />}>
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-3">
              <Input label="Port" placeholder="e.g. 21" />
              <div>
                <span className="mb-1.5 block text-sm text-ink-muted">Protocol</span>
                <Select value="TCP" className="w-full justify-between" />
              </div>
            </div>
            <Input label="From" value="Anywhere" />
            <div>
              <span className="mb-1.5 block text-sm text-ink-muted">Action</span>
              <Choice label="Action" options={["Allow", "Allow, rate-limited", "Block"]} value="Allow" />
            </div>
            <Input label="Note" placeholder="Optional" />
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-sm text-ink-muted">Quick add</span>
              {["FTP (21)", "Mail (25)"].map((q) => (
                <button
                  key={q}
                  className="rounded-full border-card border-edge bg-surface px-3 py-1 text-xs text-ink-muted hover:text-ink"
                >
                  {q}
                </button>
              ))}
            </div>
            <Button icon={<Plus size={16} />}>Add rule</Button>
          </div>
        </Card>
      </Row>
    </>
  );
}
