import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ArrowUpCircle, ExternalLink, KeyRound, Lock, Palette, ShieldCheck, Trash2, Wrench } from "lucide-react";
import { api, errorMessage, Job, Site, WPIntegrity, WPStatus } from "../../../api";
import { Alert, Badge, Button, Card, Checkbox, Field, Modal, Secrets, Tile } from "../../../components/ui";
import { useCanEdit } from "../../../session";
import { Shown } from "./common";
import { IntegrityRow, ItemTable } from "./Lists";

export function Manage({ site, status, onJob }: { site: Site; status: WPStatus; onJob: (job: Job) => void }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const [shown, setShown] = useState<Shown>();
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
      // Open the tab now (inside the click) so pop-up blockers allow it.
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
  // The switches flip at once; the server's answer follows in the background
  // and a failure puts them back.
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

  return (
    <div className="space-y-6">
      {shown && <Secrets title={shown.title} items={shown.items} onDismiss={() => setShown(undefined)} />}
      <Card>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-lg font-semibold">WordPress {status.version}</h2>
              {status.core_update ? (
                <Badge tone="warn">Version {status.core_update} available</Badge>
              ) : (
                <Badge tone="good">Up to date</Badge>
              )}
              {status.maintenance && <Badge tone="warn">Maintenance mode</Badge>}
              {!status.managed && <Badge>Installed outside the panel</Badge>}
            </div>
            {status.url && (
              <a
                href={status.url}
                target="_blank"
                rel="noreferrer noopener"
                className="mt-1 inline-flex items-center gap-1 text-sm text-ink-muted hover:text-ink"
              >
                {status.url} <ExternalLink size={12} aria-hidden />
              </a>
            )}
          </div>
          {canEdit && (
            <div className="flex flex-wrap gap-2">
              <Button disabled={login.isPending} onClick={() => login.mutate()}>
                <ExternalLink size={16} aria-hidden /> Open wp-admin
              </Button>
              {status.core_update && (
                <Button variant="secondary" disabled={update.isPending} onClick={() => update.mutate({ core: true })}>
                  <ArrowUpCircle size={16} aria-hidden /> Update WordPress
                </Button>
              )}
            </div>
          )}
        </div>
        {actionError && (
          <div className="mt-4">
            <Alert>{errorMessage(actionError)}</Alert>
          </div>
        )}
        {httpOnly && canEdit && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-control border border-accent/30 bg-accent/10 px-4 py-3 text-sm">
            <span>The site has a certificate but WordPress still uses http:// addresses.</span>
            <Button size="sm" disabled={settings.isPending} onClick={() => settings.mutate({ https: true })}>
              <Lock size={14} aria-hidden /> Switch WordPress to HTTPS
            </Button>
          </div>
        )}
        {canEdit && (
          <div className="mt-5 grid gap-3 md:grid-cols-2">
            <Tile>
              <Checkbox
                label="Maintenance mode (visitors see “briefly unavailable”)"
                checked={status.maintenance}
                onChange={(v) => !settings.isPending && settings.mutate({ maintenance: v })}
              />
            </Tile>
            <Tile>
              <Checkbox
                label="Update plugins automatically"
                checked={autoOn}
                onChange={(v) => !settings.isPending && settings.mutate({ plugin_auto_updates: v })}
              />
            </Tile>
          </div>
        )}
        <p className="mt-3 text-xs text-ink-faint">
          Security and minor WordPress releases install automatically. Theme and plugin file editing in wp-admin is
          switched off.
        </p>
      </Card>

      <Card
        title="Security check"
        info="Compares every WordPress and plugin file with the official versions, to spot changed or injected code."
        actions={
          canEdit && (
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" disabled={verify.isPending} onClick={() => verify.mutate()}>
                <ShieldCheck size={16} aria-hidden /> {verify.isPending ? "Checking…" : "Check files"}
              </Button>
              <Button variant="secondary" onClick={() => setDialog("reset")}>
                <KeyRound size={16} aria-hidden /> New admin password
              </Button>
            </div>
          )
        }
      >
        {!integrity && (
          <p className="text-sm text-ink-muted">Run a check after an update or if the site behaves strangely.</p>
        )}
        {integrity && (
          <div className="space-y-3">
            <IntegrityRow label="WordPress core" report={integrity.core} />
            <IntegrityRow label="Plugins" report={integrity.plugins} />
          </div>
        )}
      </Card>

      {status.list_error && (
        <Alert>WordPress did not answer as expected, so the lists below may be incomplete: {status.list_error}</Alert>
      )}
      <Card
        title="Plugins"
        description={`${status.plugins.length} installed`}
        actions={<Wrench size={18} className="text-ink-faint" aria-hidden />}
      >
        <ItemTable
          items={status.plugins}
          kind="plugin"
          canEdit={canEdit}
          busy={update.isPending}
          onUpdate={(names) => update.mutate({ plugins: names })}
        />
      </Card>
      <Card
        title="Themes"
        description={`${status.themes.length} installed`}
        actions={<Palette size={18} className="text-ink-faint" aria-hidden />}
      >
        <ItemTable
          items={status.themes}
          kind="theme"
          canEdit={canEdit}
          busy={update.isPending}
          onUpdate={(names) => update.mutate({ themes: names })}
        />
      </Card>

      {canEdit && status.managed && (
        <Card
          title="Remove WordPress"
          info="Deletes WordPress files, uploads, its database and its scheduled task. The site itself stays."
        >
          <Button variant="danger" onClick={() => setDialog("uninstall")}>
            <Trash2 size={16} aria-hidden /> Remove WordPress…
          </Button>
        </Card>
      )}

      {dialog === "reset" && (
        <Modal
          title="New admin password?"
          description="The administrator's current password stops working. Sessions already signed in stay open."
          onClose={() => setDialog(undefined)}
        >
          {reset.isError && <Alert>{errorMessage(reset.error)}</Alert>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={() => setDialog(undefined)}>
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
              <Button variant="ghost" onClick={() => setDialog(undefined)}>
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
    </div>
  );
}
