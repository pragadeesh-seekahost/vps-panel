import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ArrowUpCircle, Boxes, Palette, Puzzle, ShieldCheck, Trash2 } from "lucide-react";
import { api, errorMessage, Job, Site, WPIntegrity, WPStatus } from "../../../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Field,
  LinkButton,
  Modal,
  Row,
  Secrets,
  ShownSecrets,
  Toggle,
} from "../../../components/ui";
import { useCanEdit } from "../../../session";
import { IntegrityRow, PluginTable, ThemeList } from "./Lists";

export function Manage({ site, status, onJob }: { site: Site; status: WPStatus; onJob: (job: Job) => void }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const [shown, setShown] = useState<ShownSecrets>();
  const [integrity, setIntegrity] = useState<WPIntegrity>();
  const [dialog, setDialog] = useState<"uninstall" | "reset">();
  const [confirm, setConfirm] = useState("");
  const refresh = () => void qc.invalidateQueries({ queryKey: ["wordpress", site.id] });

  const update = useMutation({
    mutationFn: (b: Parameters<typeof api.updateWordPress>[1]) => api.updateWordPress(site.id, b),
    onSuccess: (r) => onJob(r.job),
  });
  const login = useMutation({
    mutationFn: async () => {
      // Open the tab inside the click so pop-up blockers allow it.
      const tab = window.open("about:blank", "_blank");
      try {
        const r = await api.wordpressLogin(site.id);
        if (tab) {
          tab.opener = null;
          tab.location.href = r.url;
        } else {
          window.location.href = r.url;
        }
      } catch (e) {
        tab?.close();
        throw e;
      }
    },
  });
  const reset = useMutation({
    mutationFn: () => api.resetWordPressPassword(site.id),
    onSuccess: (r) => {
      setShown({
        title: "New WordPress admin password",
        items: [
          { label: "Username", value: r.user },
          { label: "Password", value: r.password, secret: true },
        ],
      });
      setDialog(undefined);
    },
  });
  const verify = useMutation({ mutationFn: () => api.verifyWordPress(site.id), onSuccess: setIntegrity });
  const settings = useMutation({
    mutationFn: (b: Parameters<typeof api.wordpressSettings>[1]) => api.wordpressSettings(site.id, b),
    onMutate: async (b) => {
      const key = ["wordpress", site.id];
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<WPStatus>(key);
      qc.setQueryData<WPStatus>(
        key,
        (s) =>
          s && {
            ...s,
            maintenance: b.maintenance ?? s.maintenance,
            plugins:
              b.plugin_auto_updates === undefined
                ? s.plugins
                : s.plugins.map((p) =>
                    p.status === "must-use" ? p : { ...p, auto_update: b.plugin_auto_updates ? "on" : "off" },
                  ),
          },
      );
      return { before };
    },
    onError: (_e, _b, ctx) => ctx?.before && qc.setQueryData(["wordpress", site.id], ctx.before),
    onSettled: refresh,
  });
  const uninstall = useMutation({
    mutationFn: () => api.uninstallWordPress(site.id, confirm),
    onSuccess: (r) => {
      setDialog(undefined);
      onJob(r.job);
    },
  });

  const autoOn =
    status.plugins.length > 0 &&
    status.plugins.filter((p) => p.status !== "must-use").every((p) => p.auto_update === "on");
  const httpOnly = site.ssl_state === "active" && status.url?.startsWith("http://");
  const actionError = login.error ?? verify.error ?? settings.error ?? update.error;
  const pluginUpdates = status.plugins.filter((p) => p.update === "available");
  const themeUpdates = status.themes.filter((p) => p.update === "available");
  const updates = (status.core_update ? 1 : 0) + pluginUpdates.length + themeUpdates.length;
  const removable = canEdit && status.managed;

  return (
    <>
      {shown && (
        <Row>
          <Secrets title={shown.title} items={shown.items} onDismiss={() => setShown(undefined)} />
        </Row>
      )}
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title={`WordPress ${status.version ?? ""}`}
          icon={<Boxes />}
          actions={
            <>
              {status.maintenance && <Badge tone="amber">Maintenance mode</Badge>}
              {!status.managed && <Badge>Installed outside the panel</Badge>}
              {status.core_update ? (
                <Badge tone="amber">{status.core_update} available</Badge>
              ) : (
                <Badge tone="green">Up to date</Badge>
              )}
            </>
          }
        >
          {canEdit && (
            <ul className="-mt-3.5 divide-y divide-line">
              <li className="flex items-center justify-between gap-4 py-3.5 text-sm">
                <span>Maintenance mode (visitors see “briefly unavailable”)</span>
                <Toggle
                  label="Maintenance mode"
                  checked={status.maintenance}
                  disabled={settings.isPending}
                  onChange={(v) => settings.mutate({ maintenance: v })}
                />
              </li>
              <li className="flex items-center justify-between gap-4 py-3.5 text-sm">
                <span>Update plugins automatically</span>
                <Toggle
                  label="Update plugins automatically"
                  checked={autoOn}
                  disabled={settings.isPending}
                  onChange={(v) => settings.mutate({ plugin_auto_updates: v })}
                />
              </li>
            </ul>
          )}
          <p className={`text-sm text-ink-muted ${canEdit ? "mt-3" : ""}`}>
            Security and minor WordPress releases install automatically. Theme and plugin file editing in wp-admin is
            switched off.
            {status.url && (
              <>
                {" "}
                Address:{" "}
                <a
                  href={status.url}
                  target="_blank"
                  rel="noreferrer noopener"
                  className="text-ink underline decoration-line-strong underline-offset-2"
                >
                  {status.url}
                </a>
              </>
            )}
          </p>
          {(actionError || (httpOnly && canEdit)) && (
            <div className="mt-5 space-y-3">
              {actionError && <Alert>{errorMessage(actionError)}</Alert>}
              {httpOnly && canEdit && (
                <Alert tone="info">
                  The site has a certificate but WordPress still uses http:// addresses.{" "}
                  <button
                    type="button"
                    className="font-medium underline"
                    disabled={settings.isPending}
                    onClick={() => settings.mutate({ https: true })}
                  >
                    Switch WordPress to HTTPS
                  </button>
                </Alert>
              )}
            </div>
          )}
          {canEdit && (
            <div className="mt-5 flex flex-wrap gap-3">
              <Button disabled={login.isPending} onClick={() => login.mutate()}>
                Open wp-admin
              </Button>
              <Button variant="secondary" onClick={() => setDialog("reset")}>
                New admin password
              </Button>
            </div>
          )}
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash={updates > 0 ? "warm" : "brand"}
          bodyClass="flex flex-col"
          title={updates > 0 ? `${updates} update${updates === 1 ? "" : "s"}` : "Updates"}
          icon={<ArrowUpCircle />}
        >
          {updates === 0 ? (
            <p className="text-sm text-ink-muted">WordPress, its plugins and themes are up to date.</p>
          ) : (
            <ul className="-mt-3 divide-y divide-line">
              {status.core_update && (
                <UpdateRow
                  name="WordPress"
                  from={status.version ?? ""}
                  to={status.core_update}
                  canEdit={canEdit}
                  busy={update.isPending}
                  onUpdate={() => update.mutate({ core: true })}
                />
              )}
              {[...pluginUpdates, ...themeUpdates].map((i) => (
                <UpdateRow
                  key={i.name}
                  name={i.title || i.name}
                  from={i.version}
                  to={i.update_version}
                  canEdit={canEdit}
                  busy={update.isPending}
                  onUpdate={() =>
                    update.mutate(pluginUpdates.includes(i) ? { plugins: [i.name] } : { themes: [i.name] })
                  }
                />
              ))}
            </ul>
          )}
          {canEdit && pluginUpdates.length > 1 && (
            <div className="mt-auto pt-4">
              <Button disabled={update.isPending} onClick={() => update.mutate({ plugins: ["*"] })}>
                Update all plugins ({pluginUpdates.length})
              </Button>
            </div>
          )}
        </Card>
      </Row>

      {status.list_error && (
        <Row>
          <Alert>WordPress did not answer as expected, so the lists below may be incomplete: {status.list_error}</Alert>
        </Row>
      )}
      <Row>
        <Card
          title="Plugins"
          icon={<Puzzle />}
          actions={<span className="text-sm text-ink-faint">{status.plugins.length} installed</span>}
        >
          <PluginTable
            items={status.plugins}
            canEdit={canEdit}
            busy={update.isPending}
            onUpdate={(name) => update.mutate({ plugins: [name] })}
          />
        </Card>
      </Row>

      <Row className={removable ? "xl:grid-cols-3" : "xl:grid-cols-2"}>
        <Card
          title="Themes"
          icon={<Palette />}
          actions={<span className="text-sm text-ink-faint">{status.themes.length} installed</span>}
        >
          <ThemeList items={status.themes} />
        </Card>
        <Card follow bodyClass="flex flex-col" title="Security check" icon={<ShieldCheck />}>
          {integrity ? (
            <div className="space-y-3">
              <IntegrityRow label="WordPress core" report={integrity.core} />
              <IntegrityRow label="Plugins" report={integrity.plugins} />
            </div>
          ) : (
            <p className="text-sm text-ink-muted">
              Compares every WordPress and plugin file with the official versions, to spot changed or injected code.
            </p>
          )}
          {canEdit && (
            <div className="mt-auto pt-4">
              <Button variant="secondary" disabled={verify.isPending} onClick={() => verify.mutate()}>
                {verify.isPending ? "Checking…" : "Check files"}
              </Button>
            </div>
          )}
        </Card>
        {removable && (
          <Card follow bodyClass="flex flex-col" title="Remove WordPress" icon={<Trash2 />}>
            <p className="text-sm text-ink-muted">
              Deletes WordPress files, uploads, its database and its scheduled task. The site itself stays.
            </p>
            <div className="mt-auto pt-4">
              <Button variant="danger" onClick={() => setDialog("uninstall")}>
                Remove WordPress
              </Button>
            </div>
          </Card>
        )}
      </Row>

      {dialog === "reset" && (
        <Modal
          title="New admin password?"
          description="The administrator's current password stops working. Sessions already signed in stay open."
          onClose={() => setDialog(undefined)}
        >
          {reset.isError && <Alert>{errorMessage(reset.error)}</Alert>}
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setDialog(undefined)}>
              Cancel
            </Button>
            <Button disabled={reset.isPending} onClick={() => reset.mutate()}>
              Create new password
            </Button>
          </div>
        </Modal>
      )}
      {dialog === "uninstall" && (
        <Modal
          title="Remove WordPress?"
          description="All posts, pages, uploads, plugins and the database are deleted. Export the database first if you may need it."
          onClose={() => setDialog(undefined)}
        >
          <div className="space-y-4">
            <Field
              label={`Type ${site.display_domain} to confirm`}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              autoComplete="off"
              autoFocus
            />
            {uninstall.isError && <Alert>{errorMessage(uninstall.error)}</Alert>}
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setDialog(undefined)}>
                Cancel
              </Button>
              <Button
                variant="danger"
                disabled={uninstall.isPending || confirm.trim().toLowerCase() !== site.display_domain.toLowerCase()}
                onClick={() => uninstall.mutate()}
              >
                Remove WordPress
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </>
  );
}

function UpdateRow({
  name,
  from,
  to,
  canEdit,
  busy,
  onUpdate,
}: {
  name: string;
  from: string;
  to: string;
  canEdit: boolean;
  busy: boolean;
  onUpdate: () => void;
}) {
  return (
    <li className="flex items-center justify-between gap-4 py-3 text-sm">
      <span className="min-w-0">
        <span className="block font-medium [overflow-wrap:anywhere]">{name}</span>
        <span className="block tabular-nums text-ink-muted">
          {from} to {to}
        </span>
      </span>
      {canEdit && (
        <LinkButton disabled={busy} onClick={onUpdate}>
          Update
        </LinkButton>
      )}
    </li>
  );
}
