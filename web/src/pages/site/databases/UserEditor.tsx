import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useContext, useState } from "react";
import { api, DBInfo, DBUser, errorMessage, Site } from "../../../api";
import { Alert, Button, Checkbox, Modal, ShownSecrets } from "../../../components/ui";
import { EngineContext, PrefixedInput } from "./common";

export function UserEditor({
  site,
  dbs,
  user,
  onSaved,
  onClose,
}: {
  site: Site;
  dbs: DBInfo[];
  user?: DBUser;
  onSaved: (s?: ShownSecrets) => void;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const [name, setName] = useState("");
  const [access, setAccess] = useState<string[]>(user?.dbs ?? (dbs.length === 1 ? [dbs[0]!.name] : []));
  const save = useMutation({
    mutationFn: () =>
      user
        ? api.updateDatabaseUser(site.id, user.name, { dbs: access }, engine)
        : api.createDatabaseUser(site.id, name, access, engine),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["databases", site.id] });
      onSaved(
        r.password
          ? {
              title: `User ${r.name} created`,
              items: [
                { label: "User", value: r.name },
                { label: "Password", value: r.password, secret: true },
                { label: "Host", value: "localhost" },
              ],
            }
          : undefined,
      );
      onClose();
    },
  });
  const toggle = (db: string, on: boolean) => setAccess(on ? [...access, db] : access.filter((x) => x !== db));
  return (
    <Modal
      title={user ? `Access for ${user.name}` : "New database user"}
      description="A user can read and change only the databases ticked here."
      onClose={onClose}
    >
      <div className="space-y-5">
        {!user && (
          <PrefixedInput
            label="User name"
            prefix={`${site.slug}_`}
            value={name}
            onChange={setName}
            autoFocus
            hint="A strong password is generated for you."
          />
        )}
        <fieldset className="space-y-2">
          <legend className="mb-2 text-sm font-medium">Databases</legend>
          {dbs.length === 0 && <p className="text-sm text-ink-muted">Create a database first.</p>}
          {dbs.map((d) => (
            <Checkbox
              key={d.name}
              label={d.name}
              checked={access.includes(d.name)}
              onChange={(on) => toggle(d.name, on)}
            />
          ))}
        </fieldset>
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={(!user && !name) || save.isPending} onClick={() => save.mutate()}>
            {user ? "Save access" : "Create user"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
