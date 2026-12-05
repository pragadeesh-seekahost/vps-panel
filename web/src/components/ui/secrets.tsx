import { Copy, Download } from "lucide-react";
import { Button } from "./buttons";

/** copyText puts text on the clipboard (there is none on plain HTTP). */
export function copyText(text: string): Promise<void> {
  const clip = navigator.clipboard as Clipboard | undefined;
  return clip ? clip.writeText(text) : Promise.reject(new Error("The clipboard is not available."));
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
      <ul className="grid grid-cols-2 gap-2 rounded-tile border border-line bg-surface-sunken p-4 font-mono text-sm text-ink">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      <div className="flex gap-2">
        <Button variant="secondary" size="sm" onClick={() => void copyText(text)}>
          <Copy size={14} aria-hidden /> Copy
        </Button>
        <Button variant="secondary" size="sm" onClick={download}>
          <Download size={14} aria-hidden /> Download
        </Button>
      </div>
    </div>
  );
}

/** Secrets shows values that are visible only once, with copy buttons. */
export function Secrets({
  title,
  items,
  onDismiss,
}: {
  title: string;
  items: { label: string; value: string; secret?: boolean }[];
  onDismiss: () => void;
}) {
  const all = items.map((i) => `${i.label}: ${i.value}`).join("\n");
  return (
    <div className="rounded-tile border border-good/25 bg-good/[0.08] p-4" role="status">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="text-sm font-medium text-good-ink">{title}</div>
          <p className="mt-1 text-xs text-ink-muted">
            Copy the password now. For your security it is not stored and won't be shown again.
          </p>
        </div>
        <div className="flex gap-2">
          <Button size="sm" variant="secondary" onClick={() => void copyText(all)}>
            <Copy size={14} aria-hidden /> Copy all
          </Button>
          <Button size="sm" variant="ghost" onClick={onDismiss}>
            Done
          </Button>
        </div>
      </div>
      <dl className="mt-3 grid gap-2 sm:grid-cols-2">
        {items.map((i) => (
          <div key={i.label} className="rounded-control border border-line bg-white px-3 py-2">
            <dt className="text-xs text-ink-faint">{i.label}</dt>
            <dd className="mt-0.5 flex items-center justify-between gap-2">
              <span className={`break-all font-mono text-sm ${i.secret ? "text-ink" : "text-ink"}`}>{i.value}</span>
              <button
                type="button"
                aria-label={`Copy ${i.label}`}
                title={`Copy ${i.label}`}
                className="shrink-0 text-ink-faint hover:text-ink"
                onClick={() => void copyText(i.value)}
              >
                <Copy size={14} aria-hidden />
              </button>
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
