import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { UserPlus, Users as UsersIcon } from "lucide-react";
import { api, errorMessage, Role, UserInfo } from "../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Field,
  LinkButton,
  Modal,
  OptionBoxes,
  PageHeader,
  Row,
  Secrets,
  TableScroll,
  Td,
  Th,
  Tone,
} from "../components/ui";
import { formatDateTime, timeAgo } from "../format";
import { useMe } from "../session";

const roleInfo: Record<Role, { label: string; text: string; tone: Tone }> = {
  owner: { label: "Owner", text: "Full control, including other admins.", tone: "violet" },
  admin: {
    label: "Admin",
    text: "Everything on the server: sites, services, updates and site accounts. Needs two-step login.",
    tone: "brand",
  },
  site_manager: {
    label: "Site manager",
    text: "Files, databases, cron jobs, SSH and HTTPS of the chosen sites only.",
    tone: "green",
  },
  viewer: { label: "Viewer", text: "Can look at the chosen sites but not change anything.", tone: "grey" },
};

function SitePicker({ value, onChange }: { value: number[]; onChange: (ids: number[]) => void }) {
  const q = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const sites = q.data?.sites ?? [];
  return (
    <fieldset>
      <legend className="mb-1.5 text-sm text-ink-muted">Sites</legend>
      {q.data && sites.length === 0 && <p className="text-sm text-ink-muted">Create a site first.</p>}
      {sites.length > 0 && (
        <div className="grid max-h-52 gap-2 overflow-auto rounded-xl bg-surface p-3 ring-1 ring-inset ring-line sm:grid-cols-2 xl:grid-cols-3">
          {sites.map((s) => (
            <Checkbox
              key={s.id}
              label={s.display_domain}
              checked={value.includes(s.id)}
              onChange={(on) => onChange(on ? [...value, s.id] : value.filter((x) => x !== s.id))}
            />
          ))}
        </div>
      )}
    </fieldset>
  );
}

/** Role and sites for a new user (with an email) or an existing one. */
function UserForm({
  user,
  onDone,
  onCancel,
  onCreated,
}: {
  user?: UserInfo;
  onDone?: () => void;
  onCancel?: () => void;
  onCreated?: (email: string, password: string) => void;
}) {
  const qc = useQueryClient();
  const me = useMe();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>(user?.role ?? "site_manager");
  const [sites, setSites] = useState<number[]>(user?.site_ids ?? []);
  const save = useMutation({
    mutationFn: () =>
      user
        ? api.updateUser(user.id, { role, site_ids: sites }).then(() => undefined)
        : api.createUser({ email, role, site_ids: sites }),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["users"] });
      if (r) onCreated?.(email, r.password);
      if (!user) {
        setEmail("");
        setSites([]);
      }
      onDone?.();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const scoped = role === "site_manager" || role === "viewer";
  const roles: Role[] = me.user.role === "owner" ? ["admin", "site_manager", "viewer"] : ["site_manager", "viewer"];
  return (
    <form onSubmit={submit}>
      {!user && (
        <div className="max-w-md">
          <Field
            label="Email"
            type="email"
            placeholder="name@example.com"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
            autoComplete="off"
          />
        </div>
      )}
      <div className={`mb-1.5 text-sm text-ink-muted ${user ? "" : "mt-5"}`}>Role</div>
      <OptionBoxes
        label="Role"
        value={role}
        onChange={setRole}
        className="grid-cols-1 md:grid-cols-3"
        options={roles.map((r) => ({ value: r, label: roleInfo[r].label, about: roleInfo[r].text }))}
      />
      {scoped && (
        <div className="mt-5">
          <SitePicker value={sites} onChange={setSites} />
        </div>
      )}
      {save.isError && (
        <div className="mt-5">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      <div className="mt-6 flex flex-wrap items-center gap-3">
        <Button type="submit" disabled={save.isPending || (!user && !email) || (scoped && sites.length === 0)}>
          {user ? "Save" : save.isPending ? "Adding…" : "Add user"}
        </Button>
        {onCancel && (
          <Button variant="secondary" onClick={onCancel}>
            Cancel
          </Button>
        )}
        <span className="ml-1 text-sm text-ink-muted">
          {user
            ? "Changing the role signs them out so the new rights apply at once."
            : "They sign in with a temporary password and choose their own."}
        </span>
      </div>
    </form>
  );
}

type Dialog =
  | { kind: "edit"; user: UserInfo }
  | { kind: "delete"; user: UserInfo }
  | { kind: "reset"; user: UserInfo }
  | { kind: "totp"; user: UserInfo };

export default function Users() {
  const qc = useQueryClient();
  const me = useMe();
  const q = useQuery({ queryKey: ["users"], queryFn: api.users });
  const sitesQ = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const [dialog, setDialog] = useState<Dialog>();
  const [secret, setSecret] = useState<{ email: string; password: string }>();
  const close = () => setDialog(undefined);
  const invalidate = () => void qc.invalidateQueries({ queryKey: ["users"] });

  const del = useMutation({
    mutationFn: (u: UserInfo) => api.deleteUser(u.id),
    onSuccess: () => {
      invalidate();
      close();
    },
  });
  const reset = useMutation({
    mutationFn: (u: UserInfo) => api.resetUserPassword(u.id).then((r) => ({ email: u.email, password: r.password })),
    onSuccess: (r) => {
      setSecret(r);
      invalidate();
      close();
    },
  });
  const totp = useMutation({
    mutationFn: (u: UserInfo) => api.resetUserTOTP(u.id),
    onSuccess: () => {
      invalidate();
      close();
    },
  });

  const siteName = (id: number) => sitesQ.data?.sites.find((s) => s.id === id)?.display_domain ?? `site ${id}`;
  const canManage = (u: UserInfo) =>
    u.id !== me.user.id &&
    u.role !== "owner" &&
    (me.user.role === "owner" || u.role === "site_manager" || u.role === "viewer");
  const users = q.data?.users ?? [];

  return (
    <>
      <PageHeader title="Users" />
      {secret && (
        <Row>
          <Secrets
            title={`Sign-in details for ${secret.email}`}
            items={[
              { label: "Panel address", value: window.location.origin },
              { label: "Email", value: secret.email },
              { label: "Temporary password", value: secret.password, secret: true },
            ]}
            onDismiss={() => setSecret(undefined)}
          />
        </Row>
      )}
      <Row>
        <Card
          title="Everyone who can sign in"
          icon={<UsersIcon />}
          actions={
            q.data && (
              <span className="text-sm text-ink-faint">
                {users.length} user{users.length === 1 ? "" : "s"}
              </span>
            )
          }
        >
          {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
          {users.length > 0 && (
            <TableScroll label="Users">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>User</Th>
                    <Th>Role</Th>
                    <Th>Sites</Th>
                    <Th>Two-step login</Th>
                    <Th>Last signed in</Th>
                    <Th right>
                      <span className="sr-only">Actions</span>
                    </Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {users.map((u) => (
                    <tr key={u.id}>
                      <Td className="font-medium [overflow-wrap:anywhere]">
                        <span className="flex flex-wrap items-center gap-2">
                          {u.email}
                          {u.id === me.user.id && <Badge>You</Badge>}
                        </span>
                      </Td>
                      <Td>
                        <Badge tone={roleInfo[u.role].tone}>{roleInfo[u.role].label}</Badge>
                      </Td>
                      <Td className="text-ink-muted">
                        {u.role === "site_manager" || u.role === "viewer"
                          ? u.site_ids.length
                            ? u.site_ids.map(siteName).join(", ")
                            : "No sites"
                          : "All sites and the server"}
                      </Td>
                      <Td>{u.totp_enabled ? <Badge tone="green">On</Badge> : <Badge tone="amber">Off</Badge>}</Td>
                      <Td className="whitespace-nowrap text-ink-muted">
                        {u.must_change_password || !u.last_seen ? (
                          "Hasn't signed in yet"
                        ) : (
                          <span title={formatDateTime(u.last_seen)}>{timeAgo(u.last_seen)}</span>
                        )}
                      </Td>
                      <Td right>
                        {canManage(u) && (
                          <span className="inline-flex flex-wrap justify-end gap-3">
                            <LinkButton onClick={() => setDialog({ kind: "edit", user: u })}>Edit</LinkButton>
                            <LinkButton onClick={() => setDialog({ kind: "reset", user: u })}>New password</LinkButton>
                            {u.totp_enabled && (
                              <LinkButton onClick={() => setDialog({ kind: "totp", user: u })}>
                                Reset two-step
                              </LinkButton>
                            )}
                            <LinkButton
                              tone="red"
                              aria-label={`Delete ${u.email}`}
                              onClick={() => setDialog({ kind: "delete", user: u })}
                            >
                              Delete
                            </LinkButton>
                          </span>
                        )}
                      </Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
      </Row>
      <Row>
        <Card wash="brand" title="Add a user" icon={<UserPlus />}>
          <UserForm onCreated={(email, password) => setSecret({ email, password })} />
        </Card>
      </Row>

      {dialog?.kind === "edit" && (
        <Modal title={`Edit ${dialog.user.email}`} onClose={close} wide>
          <UserForm user={dialog.user} onDone={close} onCancel={close} />
        </Modal>
      )}
      {dialog?.kind === "delete" && (
        <Modal
          title={`Delete ${dialog.user.email}?`}
          description="They are signed out and can no longer sign in. Their activity stays in the activity log."
          onClose={close}
        >
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={del.isPending} onClick={() => del.mutate(dialog.user)}>
              Delete user
            </Button>
          </div>
        </Modal>
      )}
      {dialog?.kind === "reset" && (
        <Modal
          title={`New password for ${dialog.user.email}?`}
          description="Their current password stops working and they are signed out. Share the temporary password with them securely."
          onClose={close}
        >
          {reset.isError && <Alert>{errorMessage(reset.error)}</Alert>}
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={close}>
              Cancel
            </Button>
            <Button disabled={reset.isPending} onClick={() => reset.mutate(dialog.user)}>
              Create temporary password
            </Button>
          </div>
        </Modal>
      )}
      {dialog?.kind === "totp" && (
        <Modal
          title={`Reset two-step login for ${dialog.user.email}?`}
          description="Use this when they lost their phone. They are signed out and set up two-step login again at next sign-in."
          onClose={close}
        >
          {totp.isError && <Alert>{errorMessage(totp.error)}</Alert>}
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={totp.isPending} onClick={() => totp.mutate(dialog.user)}>
              Reset two-step login
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}
