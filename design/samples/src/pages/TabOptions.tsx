import { SiteHeader } from "./Website";
import { TabStyle } from "../ui";

const options: { name: string; note: string; look: TabStyle }[] = [
  { name: "A", note: "Solid blue pill, the same as the selected item in the menu.", look: "pill" },
  { name: "B", note: "A grey track across the card; the open section is a raised white button with blue text.", look: "segment" },
  { name: "C", note: "The open section sits on a soft blue tile with blue text, calmer than A.", look: "soft" },
];

/** Three designs for the website's section menu, one under another, to pick from. */
export default function TabOptions() {
  return (
    <div className="space-y-10">
      {options.map((o) => (
        <div key={o.name}>
          <p className="mb-3 text-sm text-ink-muted">
            <span className="mr-2 font-semibold text-ink">Option {o.name}</span>
            {o.note}
          </p>
          <SiteHeader look={o.look} />
        </div>
      ))}
    </div>
  );
}
