import { Boxes, ChevronLeft, Globe, ListChecks, Rocket, Route } from "lucide-react";
import { Badge, Button, Card, Choice, Input, PageHeader, Row, Select, Td, Th, Toggle } from "../../ui";
import { SiteTop } from "./common";

const kinds = [
  { title: "PHP", text: "WordPress, Laravel and other PHP sites." },
  { title: "Static HTML", text: "Plain files, served as they are." },
  { title: "Node.js app", text: "Your app runs on its own port." },
  { title: "Python app", text: "Django, FastAPI or Flask." },
];

/** Step 1: the form. */
export function AddWebsite() {
  return (
    <>
      <a href="#websites" className="mb-5 inline-flex items-center gap-1 text-sm text-ink-muted hover:text-ink">
        <ChevronLeft size={16} /> Websites
      </a>
      <PageHeader title="Add a website" />

      <Row>
        <Card title="New website" icon={<Globe />}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Input label="Domain" value="new-shop.example" />
            <div>
              <span className="mb-1.5 block text-sm text-ink-muted">www address</span>
              <Select value="new-shop.example (www. redirects here)" className="w-full justify-between" />
            </div>
          </div>

          <span className="mb-1.5 mt-5 block text-sm text-ink-muted">Site type</span>
          <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4" role="radiogroup" aria-label="Site type">
            {kinds.map((k) => (
              <li
                key={k.title}
                role="radio"
                aria-checked={k.title === "PHP"}
                className={`rounded-xl bg-surface p-4 ${k.title === "PHP" ? "ring-2 ring-brand" : "ring-1 ring-inset ring-line"}`}
              >
                <div className="text-sm font-medium">{k.title}</div>
                <div className="mt-1 text-sm text-ink-muted">{k.text}</div>
              </li>
            ))}
          </ul>

          <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <span className="mb-2 block text-sm text-ink-muted">PHP version</span>
              <Choice label="PHP version" options={["8.1", "8.2", "8.3", "8.4"]} value="8.3" />
            </div>
            <Input label="Extra domains (optional)" placeholder="shop.example.net" />
          </div>

          <div className="mt-6 flex flex-wrap items-center gap-3">
            <Button>Create site</Button>
            <Button variant="secondary">Cancel</Button>
            <span className="ml-1 text-sm text-ink-muted">
              Each site gets its own system user, folder and PHP process or app, so sites can't read each other's files.
            </span>
          </div>
        </Card>
      </Row>

      <Row>
        <Card wash="brand" title="Point the domain here" icon={<Route />}>
          <div className="-mx-3.5">
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <Th>Type</Th>
                  <Th>Name</Th>
                  <Th right>Value</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {["@", "www"].map((n) => (
                  <tr key={n}>
                    <Td className="py-3.5">A</Td>
                    <Td className="py-3.5 font-mono text-[13px]">{n}</Td>
                    <Td right className="py-3.5 font-mono text-[13px]">
                      203.0.113.10
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>
    </>
  );
}

const log = [
  "System user s_new_shop, files in /home/s_new_shop/public",
  "PHP 8.3 pool s_new_shop",
  "Serving new-shop.example, www.new-shop.example",
];

/** Step 2: the site is made; the next two things to do. */
export function Creating() {
  return (
    <>
      <SiteTop site="fresh" current="Overview" />

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Create new-shop.example"
          icon={<ListChecks />}
          actions={<Badge tone="green">Done in 6 s</Badge>}
        >
          <div className="flex items-center justify-between gap-4 text-sm">
            <span>Set up the site user, files, PHP or app, and Nginx</span>
            <Badge tone="green">Done</Badge>
          </div>
          <pre className="mt-4 overflow-auto rounded-xl bg-surface-muted p-4 font-mono text-[12.5px] leading-6 text-ink-muted ring-1 ring-inset ring-line">
            {log.join("\n")}
          </pre>
        </Card>
        <Card className="xl:col-span-4" follow wash="brand" bodyClass="flex flex-col" title="Next" icon={<Rocket />}>
          <ul className="flex flex-1 flex-col justify-between divide-y divide-line">
            <li className="flex items-center justify-between gap-4 pb-4">
              <span className="text-sm">Free HTTPS certificate</span>
              <Button size="sm">Get certificate</Button>
            </li>
            <li className="flex items-center justify-between gap-4 pt-4">
              <span className="text-sm">WordPress</span>
              <Button size="sm" variant="secondary">
                Install
              </Button>
            </li>
          </ul>
        </Card>
      </Row>
    </>
  );
}

/** Step 3: WordPress on the new site. */
export function InstallWordPress() {
  return (
    <>
      <SiteTop site="fresh" current="WordPress" />

      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Install WordPress" icon={<Boxes />}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Input label="Site title" value="New Shop" />
            <div>
              <span className="mb-1.5 block text-sm text-ink-muted">Language</span>
              <Select value="English (UK)" className="w-full justify-between" />
            </div>
            <Input label="Admin username" value="priya" />
            <Input label="Admin email" value="priya@seekahost.example" />
          </div>
          <label className="mt-5 flex items-center gap-3 text-sm">
            <Toggle on={false} />
            Replace existing files (they are deleted)
          </label>
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button>Install WordPress</Button>
            <span className="text-sm text-ink-muted">The admin password is shown once, when the install starts.</span>
          </div>
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash="brand"
          bodyClass="flex flex-col"
          title="Ready in about a minute"
          icon={<Rocket />}
        >
          <ul className="flex flex-1 flex-col justify-between divide-y divide-line">
            {[
              "Its own database",
              "Verified files",
              "Unique security keys",
              "Scheduled tasks run by the server",
              "Security releases install automatically",
            ].map((t) => (
              <li key={t} className="py-3.5 text-sm first:pt-0">
                {t}
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
