import { useEffect, useState } from "react";
import { Check, Copy, Download } from "lucide-react";
import { Button } from "./buttons";

// Browsers give no clipboard API on plain HTTP, and may refuse it on HTTPS too.
function copyText(text: string): Promise<void> {
  const clip = navigator.clipboard as Clipboard | undefined;
  return clip ? clip.writeText(text) : Promise.reject(new Error("The clipboard is not available."));
}

const blockedHint = "Your browser did not allow copying. Select the text and copy it.";

/** Copies text and says, for a moment, whether it worked. */
function useCopy() {
  const [state, setState] = useState<"idle" | "copied" | "blocked">("idle");
  useEffect(() => {
    if (state === "idle") return;
    const t = setTimeout(() => setState("idle"), 2500);
    return () => clearTimeout(t);
  }, [state]);
  const copy = (text: string) =>
    void copyText(text).then(
      () => setState("copied"),
      () => setState("blocked"),
    );
  return { state, copy };
}

export function CopyButton({ text, label = "Copy" }: { text: string; label?: string }) {
  const { state, copy } = useCopy();
  return (
    <Button
      size="sm"
      variant="secondary"
      onClick={() => copy(text)}
      title={state === "blocked" ? blockedHint : undefined}
    >
      {state === "copied" ? <Check size={14} aria-hidden /> : <Copy size={14} aria-hidden />}
      {state === "copied" ? "Copied" : state === "blocked" ? "Copy blocked" : label}
    </Button>
  );
}

function CopyIcon({ text, label }: { text: string; label: string }) {
  const { state, copy } = useCopy();
  const title = state === "copied" ? "Copied" : state === "blocked" ? blockedHint : `Copy ${label}`;
  return (
    <button
      type="button"
      aria-label={title}
      title={title}
      className="shrink-0 text-ink-faint hover:text-ink"
      onClick={() => copy(text)}
    >
      {state === "copied" ? <Check size={14} aria-hidden /> : <Copy size={14} aria-hidden />}
    </button>
  );
}

export function RecoveryCodes({ codes }: { codes: string[] }) {
  const text = codes.join("\n");
  const download = () => {
    const blob = new Blob([`SeekaDock recovery codes\nEach code works once.\n\n${text}\n`], { type: "text/plain" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "seekadock-recovery-codes.txt";
    a.click();
    URL.revokeObjectURL(a.href);
  };
  return (
    <div className="space-y-3">
      <ul className="grid grid-cols-2 gap-2 rounded-xl border border-line bg-surface-muted p-4 font-mono text-sm text-ink">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      <div className="flex gap-2">
        <CopyButton text={text} />
        <Button variant="secondary" size="sm" onClick={download}>
          <Download size={14} aria-hidden /> Download
        </Button>
      </div>
    </div>
  );
}

export type ShownSecrets = { title: string; items: { label: string; value: string; secret?: boolean }[] };

export function Secrets({ title, items, onDismiss }: ShownSecrets & { onDismiss: () => void }) {
  const all = items.map((i) => `${i.label}: ${i.value}`).join("\n");
  return (
    <div className="rounded-xl border border-green/25 bg-green-soft/50 p-4" role="status">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="text-sm font-medium text-green">{title}</div>
          <p className="mt-1 text-xs text-ink-muted">
            Copy the password now. For your security it is not stored and won't be shown again.
          </p>
        </div>
        <div className="flex gap-2">
          <CopyButton text={all} label="Copy all" />
          <Button size="sm" variant="ghost" onClick={onDismiss}>
            Done
          </Button>
        </div>
      </div>
      <dl className="mt-3 grid gap-2 sm:grid-cols-2">
        {items.map((i) => (
          <div key={i.label} className="rounded-control border border-line bg-surface px-3 py-2">
            <dt className="text-xs text-ink-faint">{i.label}</dt>
            <dd className="mt-0.5 flex items-center justify-between gap-2">
              <span className="break-all font-mono text-sm text-ink">{i.value}</span>
              <CopyIcon text={i.value} label={i.label} />
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
