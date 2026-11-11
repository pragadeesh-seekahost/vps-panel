import { useEffect, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { RotateCcw } from "lucide-react";
import { Button } from "./ui";

// xterm adds its own <style> elements. The panel's content security policy
// only accepts style elements carrying this page's nonce, so give it to them.
const cspNonce =
  document.querySelector<HTMLMetaElement>('meta[name="csp-nonce"]')?.content ??
  "";
const flagged = window as unknown as { __skpStyleNonce?: boolean };
if (cspNonce && !flagged.__skpStyleNonce) {
  flagged.__skpStyleNonce = true;
  const create = document.createElement.bind(document);
  document.createElement = ((tag: string, options?: ElementCreationOptions) => {
    const el = create(tag, options);
    if (tag.toLowerCase() === "style") el.nonce = cspNonce;
    return el;
  }) as typeof document.createElement;
}

type State =
  | { kind: "connecting" }
  | { kind: "open" }
  | { kind: "ended"; text: string; tone: "muted" | "bad" };

function token(name: string): string {
  const v = getComputedStyle(document.documentElement)
    .getPropertyValue(`--${name}`)
    .trim();
  return v ? `rgb(${v.split(/\s+/).join(", ")})` : "";
}

/**
 * TerminalView connects a terminal to a shell on the server over a
 * WebSocket at path. It is loaded only when a terminal is opened.
 */
export default function TerminalView({
  path,
  label,
}: {
  path: string;
  label: string;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [state, setState] = useState<State>({ kind: "connecting" });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const term = new Terminal({
      cursorBlink: true,
      fontFamily:
        'ui-monospace, "SFMono-Regular", "Cascadia Mono", Menlo, Consolas, monospace',
      fontSize: 14,
      lineHeight: 1.25,
      scrollback: 5000,
      allowProposedApi: false,
      theme: {
        background: token("surface-sunken"),
        foreground: token("ink"),
        cursor: token("accent"),
        cursorAccent: token("surface-sunken"),
        selectionBackground: "rgba(33, 150, 243, 0.35)",
      },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(el);
    fit.fit();
    term.focus();

    const scheme = location.protocol === "https:" ? "wss" : "ws";
    const ws = new WebSocket(
      `${scheme}://${location.host}${path}?cols=${term.cols}&rows=${term.rows}`,
    );
    ws.binaryType = "arraybuffer";
    const enc = new TextEncoder();
    let ended = false;
    const end = (text: string, tone: "muted" | "bad") => {
      if (ended) return;
      ended = true;
      setState({ kind: "ended", text, tone });
      term.options.cursorBlink = false;
    };

    ws.onopen = () => setState({ kind: "open" });
    ws.onmessage = (e) => {
      if (e.data instanceof ArrayBuffer) {
        term.write(new Uint8Array(e.data));
        return;
      }
      try {
        const m = JSON.parse(e.data as string) as {
          type: string;
          code?: number;
          message?: string;
          reason?: string;
        };
        if (m.type === "exit")
          end(
            m.code
              ? `The shell ended (exit code ${m.code}).`
              : "The shell ended.",
            "muted",
          );
        else if (m.type === "error")
          end(m.message ?? "The terminal could not start.", "bad");
        else if (m.type === "closed" && m.reason === "idle")
          end("Closed after 30 minutes without typing.", "muted");
        else if (m.type === "closed" && m.reason === "signed_out")
          end(
            "Closed: you were signed out, or your account may no longer use this terminal.",
            "bad",
          );
      } catch {
        // not a control message
      }
    };
    ws.onclose = () => end("Disconnected.", "muted");
    ws.onerror = () =>
      end(
        "Could not connect to the terminal. Check that you are still signed in, then reconnect.",
        "bad",
      );

    const data = term.onData(
      (d) => ws.readyState === WebSocket.OPEN && ws.send(enc.encode(d)),
    );
    const sendSize = () => {
      try {
        fit.fit();
      } catch {
        return;
      }
      if (ws.readyState === WebSocket.OPEN)
        ws.send(
          JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }),
        );
    };
    const ro = new ResizeObserver(sendSize);
    ro.observe(el);

    return () => {
      ro.disconnect();
      data.dispose();
      ended = true;
      ws.close();
      term.dispose();
    };
  }, [path, attempt]);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 text-sm text-ink-muted">
          <span
            className={`h-2 w-2 rounded-full ${state.kind === "open" ? "bg-good" : state.kind === "connecting" ? "bg-warn" : "bg-ink-faint"}`}
            aria-hidden
          />
          {state.kind === "open"
            ? `Connected as ${label}`
            : state.kind === "connecting"
              ? "Connecting…"
              : "Not connected"}
        </div>
        {state.kind === "ended" && (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setAttempt((a) => a + 1)}
          >
            <RotateCcw size={14} aria-hidden /> Reconnect
          </Button>
        )}
      </div>
      {state.kind === "ended" && (
        <p
          role="status"
          className={`text-sm ${state.tone === "bad" ? "text-bad" : "text-ink-muted"}`}
        >
          {state.text}
        </p>
      )}
      <div className="overflow-hidden rounded-control border border-line bg-surface-sunken p-3">
        <div ref={box} className="h-[60vh] min-h-[320px] w-full" />
      </div>
    </div>
  );
}
