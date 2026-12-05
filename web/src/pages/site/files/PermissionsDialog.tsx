import { useState } from "react";
import { errorMessage, type FileEntry } from "../../../api";
import { Alert, Button, Modal } from "../../../components/ui";

export function PermissionsDialog({
  entry,
  onSubmit,
  onClose,
}: {
  entry: FileEntry;
  onSubmit: (mode: string) => Promise<unknown>;
  onClose: () => void;
}) {
  const [mode, setMode] = useState(parseInt(entry.mode, 8) & 0o777);
  const [error, setError] = useState<string>();
  const who = ["Owner", "Group", "Everyone"];
  const what = ["Read", "Write", "Execute"];
  const bit = (w: number, p: number) => 1 << (8 - (w * 3 + p));
  const octal = mode.toString(8).padStart(3, "0");
  const save = async () => {
    try {
      await onSubmit(octal);
      onClose();
    } catch (e) {
      setError(errorMessage(e));
    }
  };
  return (
    <Modal
      title={`Permissions of ${entry.name}`}
      description="The owner is the site's user; the web server reads files through the group."
      onClose={onClose}
    >
      <div className="space-y-4">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-xs text-ink-muted">
              <th className="py-1 font-medium" />
              {what.map((x) => (
                <th key={x} className="py-1 text-center font-medium">
                  {x}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {who.map((w, wi) => (
              <tr key={w} className="border-t border-line">
                <td className="py-2">{w}</td>
                {what.map((x, pi) => (
                  <td key={x} className="py-2 text-center">
                    <input
                      type="checkbox"
                      aria-label={`${w} ${x}`}
                      className="h-4 w-4 accent-accent"
                      checked={(mode & bit(wi, pi)) !== 0}
                      onChange={(e) => setMode(e.target.checked ? mode | bit(wi, pi) : mode & ~bit(wi, pi))}
                    />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        <div className="flex items-center justify-between rounded-control border border-line bg-surface-sunken px-3 py-2 text-sm">
          <span className="text-ink-muted">Numeric</span>
          <span className="font-mono">{octal}</span>
        </div>
        {(mode & 0o002) !== 0 && <Alert tone="warning">Letting everyone write is rarely needed and unsafe.</Alert>}
        {error && <Alert>{error}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => void save()}>Save</Button>
        </div>
      </div>
    </Modal>
  );
}
