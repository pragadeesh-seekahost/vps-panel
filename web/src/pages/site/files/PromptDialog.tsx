import { type FormEvent, useState } from "react";
import { errorMessage } from "../../../api";
import { Alert, Button, Field, Modal } from "../../../components/ui";

/** PromptDialog asks for one value (a name or a path). */
export function PromptDialog({
  title,
  label,
  initial,
  submitLabel,
  hint,
  onSubmit,
  onClose,
}: {
  title: string;
  label: string;
  initial: string;
  submitLabel: string;
  hint?: string;
  onSubmit: (v: string) => Promise<unknown>;
  onClose: () => void;
}) {
  const [value, setValue] = useState(initial);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      await onSubmit(value.trim());
      onClose();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal title={title} onClose={onClose}>
      <form onSubmit={(e) => void submit(e)} className="space-y-4">
        <Field
          label={label}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          autoFocus
          hint={hint}
          spellCheck={false}
        />
        {error && <Alert>{error}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!value.trim() || busy}>
            {submitLabel}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
