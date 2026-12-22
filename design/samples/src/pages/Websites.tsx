import { ExternalLink, FolderOpen, MoreHorizontal, Plus, Wrench } from "lucide-react";
import { Badge, Button, Card, Filter, PageHeader, Pager, SearchBox, Td, Th } from "../ui";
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
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line pb-5">
          <div className="flex flex-wrap items-center gap-1">
            <Filter label="Type" value="All" />
            <Filter label="Status" value="All" />
            <Filter label="Sort by" value="Newest" />
          </div>
          <SearchBox placeholder="Search websites" className="w-full sm:w-64" />
        </div>
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead className="border-b border-line">
              <tr>
                <Th>Website</Th>
                <Th>Type</Th>
                <Th>Status</Th>
                <Th>HTTPS</Th>
                <Th right>Disk</Th>
                <Th right>Visitors today</Th>
                <Th>Created</Th>
                <Th right>Actions</Th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {sites.map((s) => (
                <tr key={s.domain} className="hover:bg-surface-muted/60">
                  <Td>
                    <div className="flex items-center gap-3">
                      <span className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-xs font-semibold ${kindColor[s.kind]}`}>
                        {kindLetter[s.kind]}
                      </span>
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="font-medium text-ink">{s.domain}</span>
                          {s.tag && <Badge tone={s.tag.tone}>{s.tag.text}</Badge>}
                        </div>
                        <div className="mt-0.5 text-xs text-ink-faint">www.{s.domain} redirects here</div>
                      </div>
                    </div>
                  </Td>
                  <Td className="text-ink-muted">{s.type}</Td>
                  <Td>
                    <Badge tone={s.statusTone} dot>
                      {s.status}
                    </Badge>
                  </Td>
                  <Td>
                    <span className={s.httpsTone === "green" ? "text-ink-muted" : s.httpsTone === "red" ? "font-medium text-red" : s.httpsTone === "amber" ? "font-medium text-amber" : "text-ink-faint"}>
                      {s.https}
                    </span>
                  </Td>
                  <Td right className="tabular-nums text-ink-muted">
                    {s.disk}
                  </Td>
                  <Td right className="tabular-nums">
                    {s.visitors}
                  </Td>
                  <Td className="text-ink-muted">{s.created}</Td>
                  <Td right>
                    <div className="flex justify-end gap-1 text-ink-faint">
                      <button className="rounded-full p-1.5 hover:bg-surface hover:text-ink" aria-label="Visit">
                        <ExternalLink size={16} />
                      </button>
                      <button className="rounded-full p-1.5 hover:bg-surface hover:text-ink" aria-label="Files">
                        <FolderOpen size={16} />
                      </button>
                      <button className="rounded-full p-1.5 hover:bg-surface hover:text-ink" aria-label="More">
                        <MoreHorizontal size={16} />
                      </button>
                    </div>
                  </Td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <Pager shown="1 to 8" total={8} />
      </Card>
    </>
  );
}
