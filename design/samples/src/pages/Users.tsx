import { UserPlus, Users as UsersIcon } from "lucide-react";
import { Badge, Button, Card, Input, PageHeader, Row, Select, Td, Th, Tone } from "../ui";

type Role = "Owner" | "Admin" | "Site manager" | "Viewer";

const users: {
  email: string;
  role: Role;
  sites: string;
  twoStep: boolean;
  seen: string;
}[] = [
  {
    email: "priya@seekahost.example",
    role: "Owner",
    sites: "All sites and the server",
    twoStep: true,
    seen: "Now",
  },
  {
    email: "arun@seekahost.example",
    role: "Admin",
    sites: "All sites and the server",
    twoStep: true,
    seen: "Today 10:12",
  },
  {
    email: "dev@agency.example",
    role: "Site manager",
    sites: "shop.example, api.example",
    twoStep: true,
    seen: "Yesterday 17:40",
  },
  {
    email: "sam@seekahost.example",
    role: "Site manager",
    sites: "crm.example",
    twoStep: false,
    seen: "3 days ago",
  },
  {
    email: "maria@client.example",
    role: "Viewer",
    sites: "blog.example",
    twoStep: false,
    seen: "Hasn't signed in yet",
  },
];

const roleTone: Record<Role, Tone> = {
  Owner: "violet",
  Admin: "brand",
  "Site manager": "green",
  Viewer: "grey",
};

/** The roles an owner can give, in the panel's own words. */
const roles: { role: Role; text: string }[] = [
  {
    role: "Admin",
    text: "Everything on the server: sites, services, updates and site accounts. Needs two-step login.",
  },
  {
    role: "Site manager",
    text: "Files, databases, cron jobs, SSH and HTTPS of the chosen sites only.",
  },
  {
    role: "Viewer",
    text: "Can look at the chosen sites but not change anything.",
  },
];

export default function Users() {
  return (
    <>
      <PageHeader title="Users" />
      <Row>
        <Card
          title="Everyone who can sign in"
          icon={<UsersIcon />}
          actions={<span className="text-sm text-ink-faint">{users.length} users</span>}
        >
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>User</Th>
                  <Th>Role</Th>
                  <Th>Sites</Th>
                  <Th>Two-step login</Th>
                  <Th right>Last signed in</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {users.map((u) => (
                  <tr key={u.email}>
                    <Td className="font-medium">{u.email}</Td>
                    <Td>
                      <Badge tone={roleTone[u.role]}>{u.role}</Badge>
                    </Td>
                    <Td className="text-ink-muted">{u.sites}</Td>
                    <Td>{u.twoStep ? <Badge tone="green">On</Badge> : <Badge tone="amber">Off</Badge>}</Td>
                    <Td right className="text-ink-muted">
                      {u.seen}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>
      <Row>
        <Card wash="brand" title="Add a user" icon={<UserPlus />}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Input label="Email" placeholder="name@example.com" />
            <div>
              <span className="mb-1.5 block text-sm text-ink-muted">Sites</span>
              <Select value="shop.example" className="w-full justify-between" />
            </div>
          </div>
          <span className="mb-1.5 mt-5 block text-sm text-ink-muted">Role</span>
          <ul className="grid grid-cols-1 gap-3 md:grid-cols-3" role="radiogroup" aria-label="Role">
            {roles.map((r) => (
              <li
                key={r.role}
                role="radio"
                aria-checked={r.role === "Site manager"}
                className={`rounded-xl bg-surface p-4 ${r.role === "Site manager" ? "ring-2 ring-brand" : "ring-1 ring-inset ring-line"}`}
              >
                <div className="text-sm font-medium">{r.role}</div>
                <div className="mt-1 text-sm text-ink-muted">{r.text}</div>
              </li>
            ))}
          </ul>
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button>Add user</Button>
            <span className="text-sm text-ink-muted">They sign in with a temporary password and choose their own.</span>
          </div>
        </Card>
      </Row>
    </>
  );
}
