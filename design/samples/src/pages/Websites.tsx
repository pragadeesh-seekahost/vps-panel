import { ExternalLink, MoreHorizontal, Plus, Wrench } from "lucide-react";
import { Badge, Button, Card, PageHeader, SearchBox, SegmentBar, Td, Th } from "../ui";
import { sites, SampleSite } from "../data";

const kindColor: Record<SampleSite["kind"], string> = {
  wordpress: "bg-brand-soft text-brand-strong",
  php: "bg-violet-soft text-violet",
  node: "bg-green-soft text-green",
  python: "bg-amber-soft text-amber",
  static: "bg-pink-soft text-pink",
};
const kindLetter = { wordpress: "W", php: "P", node: "N", python: "Py", static: "S" };

export default function Websites() {
  return (
    <>
      <PageHeader
        title="Websites"
        subtitle="8 websites on this server, using 11.4 GB of disk"
        actions={
          <>
            <Button variant="secondary" icon={<Wrench size={16} />}>
              Repair all
            </Button>
            <Button icon={<Plus size={16} />}>Add website</Button>
          </>
        }
      />
      {/* The status filter is the page's main control: it sits on its own, above the list. */}
      <SegmentBar
        label="Show"
        current="All"
        items={[
          { label: "All", count: 8 },
          { label: "Running", count: 5 },
          { label: "Has a problem", count: 1, tone: "red" },
          { label: "Stopped", count: 1 },
        ]}
        trailing={<SearchBox placeholder="Search websites" className="w-56" />}
      />
      <Card className="mt-6">
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead className="border-b border-line">
              <tr>
                <Th>Website</Th>
                <Th>Type</Th>
                <Th>Status</Th>
                <Th>HTTPS</Th>
                <Th right className="hidden min-[1400px]:table-cell">
                  Disk
                </Th>
                <Th right>Visitors today</Th>
                <Th />
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {sites.map((s) => (
                <tr
                  key={s.domain}
                  className={
                    s.statusTone === "red"
                      ? "bg-gradient-to-r from-red-soft/80 via-red-soft/20 to-transparent"
                      : "hover:bg-surface-muted/60"
                  }
                >
                  <Td>
                    <div className="flex items-center gap-3">
                      <span
                        className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-xs font-medium ${kindColor[s.kind]}`}
                      >
                        {kindLetter[s.kind]}
                      </span>
                      <span className="font-medium text-ink">{s.domain}</span>
                      {s.tag && <Badge tone={s.tag.tone}>{s.tag.text}</Badge>}
                    </div>
                  </Td>
                  <Td className="text-ink-muted">{s.type}</Td>
                  <Td>
                    <Badge tone={s.statusTone} dot>
                      {s.status}
                    </Badge>
                  </Td>
                  <Td>
                    <span
                      className={
                        s.httpsTone === "green"
                          ? "text-ink-muted"
                          : s.httpsTone === "red"
                            ? "font-medium text-red"
                            : s.httpsTone === "amber"
                              ? "font-medium text-amber"
                              : "text-ink-faint"
                      }
                    >
                      {s.https}
                    </span>
                  </Td>
                  <Td right className="hidden tabular-nums text-ink-muted min-[1400px]:table-cell">
                    {s.disk}
                  </Td>
                  <Td right className="tabular-nums">
                    {s.visitors}
                  </Td>
                  <Td right>
                    <div className="flex justify-end gap-1 text-ink-faint">
                      <button
                        className="rounded-full p-1.5 hover:bg-surface hover:text-ink"
                        aria-label="Visit website"
                        title="Visit website"
                      >
                        <ExternalLink size={16} />
                      </button>
                      <button
                        className="rounded-full p-1.5 hover:bg-surface hover:text-ink"
                        aria-label="More actions"
                        title="More actions"
                      >
                        <MoreHorizontal size={16} />
                      </button>
                    </div>
                  </Td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </>
  );
}
