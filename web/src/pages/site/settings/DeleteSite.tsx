import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Trash2 } from "lucide-react";
import { api, errorMessage, Site } from "../../../api";
import { Alert, Button, Card, Field, Modal } from "../../../components/ui";

export function DeleteSite({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState("");
  const del = useMutation({ mutationFn: () => api.deleteSite(site.id, confirm), onSuccess: (r) => onJob(r.job.id) });
  const what =
    site.kind === "php"
      ? "PHP process, "
      : site.kind === "node" || site.kind === "python"
        ? "app and its service, "
        : "";
  return (
    <Card title="Delete site" icon={<Trash2 />}>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-3xl text-sm text-ink-muted">
          Removes the site&apos;s web server settings, {what}certificate, system user and every file in its folder. This
          cannot be undone.
        </p>
        <Button variant="danger" disabled={site.busy} onClick={() => setOpen(true)}>
          Delete site
        </Button>
      </div>
      {open && (
        <Modal title={`Delete ${site.display_domain}?`} onClose={() => setOpen(false)}>
          <div className="space-y-4">
            <Alert tone="warning">This cannot be undone. Download anything you need first.</Alert>
            <Field
              label={`Type ${site.display_domain} to confirm`}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              autoComplete="off"
            />
            {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button
                variant="danger"
                disabled={del.isPending || confirm.trim().toLowerCase() !== site.display_domain.toLowerCase()}
                onClick={() => del.mutate()}
              >
                Delete permanently
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </Card>
  );
}
