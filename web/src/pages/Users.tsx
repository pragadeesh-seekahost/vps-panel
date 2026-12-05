import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { KeyRound, Pencil, ShieldOff, Trash2, UserPlus, Users as UsersIcon } from "lucide-react";
import { api, errorMessage, Role, UserInfo } from "../api";
import { Alert, Badge, Button, Card, Checkbox, EmptyState, Field, Modal, Secrets } from "../components/ui";
import { timeAgo } from "../format";
import { useMe } from "../session";

const roleInfo: Record<Role, { label: string; text: string; tone: "accent" | "good" | "warn" | "neutral" }> = {
  owner: { label: "Owner", text: "Full control, including other admins.", tone: "accent" },
  admin: {
    label: "Admin",
    text: "Everything on the server: sites, services, updates and site accounts. Needs two-step login.",
    tone: "warn",
  },
  site_manager: {
    label: "Site manager",
    text: "Files, databases, cron jobs, SSH and HTTPS of the chosen sites only.",
    tone: "good",
  },
  viewer: { label: "Viewer", text: "Can look at the chosen sites but not change anything.", tone: "neutral" },
};

function RolePicker({
  value,
  onChange,
  allowAdmin,
}: {
  value: Role;
  onChange: (r: Role) => void;
  allowAdmin: boolean;
}) {
  const roles: Role[] = allowAdmin ? ["site_manager", "viewer", "admin"] : ["site_manager", "viewer"];
  return (
    <div role="radiogroup" aria-label="Role" className="space-y-2">
      {roles.map((r) => (
        <button
          key={r}
          type="button"
          role="radio"
          aria-checked={value === r}
          onClick={() => onChange(r)}
          className={`w-full rounded-control border p-3 text-left transition-colors ${value === r ? "border-accent/60 bg-accent/10" : "border-line bg-surface-sunken hover:border-line-strong"}`}
        >
          <div className={`text-sm font-medium ${value === r ? "text-accent-strong" : ""}`}>{roleInfo[r].label}</div>
          <div className="mt-0.5 text-xs text-ink-muted">{roleInfo[r].text}</div>
        </button>
      ))}
    </div>
  );
}

function SitePicker({ value, onChange }: { value: number[]; onChange: (ids: number[]) => void }) {
  const q = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const sites = q.data?.sites ?? [];
  return (
    <fieldset className="space-y-2">
      <legend className="mb-2 text-sm font-medium">Sites</legend>
      {q.data && sites.length === 0 && <p className="text-sm text-ink-muted">Create a site first.</p>}
      <div className="grid max-h-52 gap-2 overflow-auto sm:grid-cols-2">
        {sites.map((s) => (
          <Checkbox
            key={s.id}
            label={s.display_domain}
            checked={value.includes(s.id)}
            onChange={(on) => onChange(on ? [...value, s.id] : value.filter((x) => x !== s.id))}
          />
        ))}
      </div>
    </fieldset>
  );
}

function UserEditor({
  user,
  onClose,
  onCreated,
}: {
  user?: UserInfo;
  onClose: () => void;
  onCreated: (email: string, password: string) => void;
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
      if (r) onCreated(email, r.password);
      onClose();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const scoped = role === "site_manager" || role === "viewer";
  return (
    <Modal
      title={user ? `Edit ${user.email}` : "Add a user"}
      description={
        user
          ? "Changing the role signs the user out so the new rights apply at once."
          : "They sign in with a temporary password and choose their own."
      }
      onClose={onClose}
      wide
    >
      <form onSubmit={submit} className="space-y-5">
        {!user && (
          <Field
            label="Email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoFocus
            required
            autoComplete="off"
          />
        )}
        <RolePicker value={role} onChange={setRole} allowAdmin={me.user.role === "owner"} />
        {scoped && <SitePicker value={sites} onChange={setSites} />}
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={save.isPending || (!user && !email) || (scoped && sites.length === 0)}>
            {user ? "Save" : "Add user"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

type Dialog =
  | { kind: "edit"; user?: UserInfo }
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

  return (
    <div className="space-y-6">
      {secret && (
        <Secrets
          title={`Sign-in details for ${secret.email}`}
          items={[
            { label: "Panel address", value: window.location.origin },
            { label: "Email", value: secret.email },
            { label: "Temporary password", value: secret.password, secret: true },
          ]}
          onDismiss={() => setSecret(undefined)}
        />
      )}
      <Card
        title="Users"
        info="Everyone who can sign in to this panel."
        actions={
          <Button onClick={() => setDialog({ kind: "edit" })}>
            <UserPlus size={16} aria-hidden /> Add user
          </Button>
        }
      >
        {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
        {q.data && q.data.users.length === 0 && (
          <EmptyState icon={<UsersIcon size={22} aria-hidden />} title="No users" />
        )}
        <ul className="divide-y divide-line">
          {q.data?.users.map((u) => (
            <li key={u.id} className="flex flex-wrap items-center justify-between gap-3 py-3.5">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2 text-sm font-medium">
                  <span className="truncate">{u.email}</span>
                  <Badge tone={roleInfo[u.role].tone}>{roleInfo[u.role].label}</Badge>
                  {u.id === me.user.id && <Badge>You</Badge>}
                  {u.must_change_password && <Badge tone="warn">Hasn't signed in yet</Badge>}
                  {!u.totp_enabled && (u.role === "owner" || u.role === "admin") && (
                    <Badge tone="warn">No two-step login</Badge>
                  )}
                  {u.totp_enabled && <Badge tone="good">Two-step login</Badge>}
                </div>
                <div className="mt-1 text-xs text-ink-muted">
                  {u.role === "site_manager" || u.role === "viewer"
                    ? u.site_ids.length
                      ? u.site_ids.map(siteName).join(", ")
                      : "No sites"
                    : "All sites and the server"}
                  {" · "}
                  {u.last_seen ? `active ${timeAgo(u.last_seen)}` : "never signed in"}
                </div>
              </div>
              {canManage(u) && (
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "edit", user: u })}>
                    <Pencil size={14} aria-hidden /> Edit
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "reset", user: u })}>
                    <KeyRound size={14} aria-hidden /> New password
                  </Button>
                  {u.totp_enabled && (
                    <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "totp", user: u })}>
                      <ShieldOff size={14} aria-hidden /> Reset two-step
                    </Button>
                  )}
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={`Delete ${u.email}`}
                    onClick={() => setDialog({ kind: "delete", user: u })}
                  >
                    <Trash2 size={14} aria-hidden />
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      </Card>

      {dialog?.kind === "edit" && (
        <UserEditor
          user={dialog.user}
          onClose={close}
          onCreated={(email, password) => setSecret({ email, password })}
        />
      )}
      {dialog?.kind === "delete" && (
        <Modal
          title={`Delete ${dialog.user.email}?`}
          description="They are signed out and can no longer sign in. Their activity stays in the activity log."
          onClose={close}
        >
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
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
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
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
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={totp.isPending} onClick={() => totp.mutate(dialog.user)}>
              Reset two-step login
            </Button>
          </div>
        </Modal>
      )}
    </div>
  );
}
