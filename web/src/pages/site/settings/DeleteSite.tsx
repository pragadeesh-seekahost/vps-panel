import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Trash2 } from "lucide-react";
import { api, errorMessage, Site } from "../../../api";
import { Alert, Button, Card, Field } from "../../../components/ui";

export function DeleteSite({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState("");
  const del = useMutation({ mutationFn: () => api.deleteSite(site.id, confirm), onSuccess: (r) => onJob(r.job.id) });
  return (
    <Card
      title="Delete site"
      info={`Removes the site's web server settings, ${site.kind === "php" ? "PHP process, " : site.kind === "node" || site.kind === "python" ? "app and its service, " : ""}certificate, system user and every file in its folder.`}
    >
      {!open ? (
        <Button variant="danger" disabled={site.busy} onClick={() => setOpen(true)}>
          <Trash2 size={16} aria-hidden /> Delete site…
        </Button>
      ) : (
        <div className="max-w-md space-y-4">
          <Alert tone="warning">This cannot be undone. Download anything you need first.</Alert>
          <Field
            label={`Type ${site.display_domain} to confirm`}
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            autoComplete="off"
          />
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="flex gap-2">
            <Button
              variant="danger"
              disabled={del.isPending || confirm.trim().toLowerCase() !== site.display_domain.toLowerCase()}
              onClick={() => del.mutate()}
            >
              Delete permanently
            </Button>
            <Button variant="ghost" onClick={() => setOpen(false)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
    </Card>
  );
}
