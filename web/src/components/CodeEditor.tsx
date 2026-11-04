// CodeEditor wraps CodeMirror 6. It is loaded lazily (only when a file is
// opened) so the main bundle stays small.
import { useEffect, useRef } from "react";
import { basicSetup } from "codemirror";
import { EditorState, Extension } from "@codemirror/state";
import { EditorView, keymap } from "@codemirror/view";
import { indentWithTab } from "@codemirror/commands";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { tags as t } from "@lezer/highlight";
import { javascript } from "@codemirror/lang-javascript";
import { php } from "@codemirror/lang-php";
import { html } from "@codemirror/lang-html";
import { css } from "@codemirror/lang-css";
import { json } from "@codemirror/lang-json";
import { markdown } from "@codemirror/lang-markdown";
import { xml } from "@codemirror/lang-xml";
import { sql } from "@codemirror/lang-sql";
import { python } from "@codemirror/lang-python";

function language(name: string): Extension[] {
  const ext = name.toLowerCase().split(".").pop() ?? "";
  switch (ext) {
    case "js":
    case "mjs":
    case "cjs":
      return [javascript()];
    case "jsx":
      return [javascript({ jsx: true })];
    case "ts":
      return [javascript({ typescript: true })];
    case "tsx":
      return [javascript({ typescript: true, jsx: true })];
    case "php":
    case "phtml":
      return [php()];
    case "html":
    case "htm":
      return [html()];
    case "css":
    case "scss":
      return [css()];
    case "json":
      return [json()];
    case "md":
    case "markdown":
      return [markdown()];
    case "xml":
    case "svg":
      return [xml()];
    case "sql":
      return [sql()];
    case "py":
      return [python()];
  }
  return [];
}

// Colours follow the panel's dark theme and #2196F3 accent.
const theme = EditorView.theme(
  {
    "&": { backgroundColor: "rgb(var(--surface-sunken))", color: "rgb(var(--ink))", height: "100%", fontSize: "13px" },
    ".cm-scroller": { fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace", lineHeight: "1.6" },
    ".cm-content": { caretColor: "rgb(var(--accent))", padding: "12px 0" },
    ".cm-cursor, .cm-dropCursor": { borderLeftColor: "rgb(var(--accent))" },
    "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": { backgroundColor: "rgb(33 150 243 / 0.28) !important" },
    ".cm-gutters": { backgroundColor: "rgb(var(--surface-sunken))", color: "rgb(var(--ink-faint))", border: "none", borderRight: "1px solid rgb(var(--line))" },
    ".cm-activeLine": { backgroundColor: "rgb(255 255 255 / 0.03)" },
    ".cm-activeLineGutter": { backgroundColor: "transparent", color: "rgb(var(--ink-muted))" },
    ".cm-searchMatch": { backgroundColor: "rgb(33 150 243 / 0.25)", outline: "1px solid rgb(33 150 243 / 0.5)" },
    ".cm-panels": { backgroundColor: "rgb(var(--surface-raised))", color: "rgb(var(--ink))", borderColor: "rgb(var(--line))" },
    ".cm-panel input, .cm-panel button": { fontSize: "12px" },
    ".cm-tooltip": { backgroundColor: "rgb(var(--surface-raised))", border: "1px solid rgb(var(--line))" },
    ".cm-foldPlaceholder": { backgroundColor: "rgb(var(--surface-raised))", border: "none", color: "rgb(var(--ink-muted))" },
  },
  { dark: true },
);

const highlight = HighlightStyle.define([
  { tag: [t.keyword, t.modifier, t.operatorKeyword], color: "#c792ea" },
  { tag: [t.string, t.special(t.string), t.regexp], color: "#a5d6a7" },
  { tag: [t.number, t.bool, t.null, t.atom], color: "#f78c6c" },
  { tag: [t.comment, t.lineComment, t.blockComment], color: "#6b7a8f", fontStyle: "italic" },
  { tag: [t.function(t.variableName), t.function(t.propertyName)], color: "#82aaff" },
  { tag: [t.typeName, t.className, t.namespace], color: "#ffcb6b" },
  { tag: [t.tagName], color: "#64b5f6" },
  { tag: [t.attributeName, t.propertyName], color: "#90caf9" },
  { tag: [t.variableName, t.self], color: "#e6e8eb" },
  { tag: [t.heading], color: "#64b5f6", fontWeight: "600" },
  { tag: [t.link, t.url], color: "#64b5f6", textDecoration: "underline" },
  { tag: t.invalid, color: "#ff6b6b" },
]);

// The page's CSP allows the editor's <style> element through this nonce.
const cspNonce = document.querySelector<HTMLMetaElement>('meta[name="csp-nonce"]')?.content ?? "";

export default function CodeEditor({ name, value, onChange, onSave }: { name: string; value: string; onChange: (v: string) => void; onSave: () => void }) {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView>();
  const handlers = useRef({ onChange, onSave });
  handlers.current = { onChange, onSave };

  useEffect(() => {
    if (!host.current) return;
    const v = new EditorView({
      parent: host.current,
      state: EditorState.create({
        doc: value,
        extensions: [
          EditorView.cspNonce.of(cspNonce),
          basicSetup,
          keymap.of([
            indentWithTab,
            {
              key: "Mod-s",
              preventDefault: true,
              run: () => {
                handlers.current.onSave();
                return true;
              },
            },
          ]),
          theme,
          syntaxHighlighting(highlight),
          EditorView.lineWrapping,
          ...language(name),
          EditorView.updateListener.of((u) => u.docChanged && handlers.current.onChange(u.state.doc.toString())),
        ],
      }),
    });
    view.current = v;
    v.focus();
    return () => v.destroy();
    // The document is set once; later edits come from the editor itself.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [name]);

  return <div ref={host} className="h-full overflow-hidden rounded-control border border-line" />;
}
