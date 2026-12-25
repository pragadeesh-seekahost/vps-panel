import { Card, Row, Steps, StepsStyle } from "../ui";
import { DeploySteps } from "./website/Deploy";

const guide: [string, string][] = [
  ["Open Websites", "Choose Add website at the top of the page."],
  ["Enter the domain", "For example example.com. The www name is added for you."],
  ["Choose what it runs", "WordPress, PHP, Node.js, Python or a static site."],
];

const looks: { look: StepsStyle; name: string }[] = [
  { look: "plain", name: "A. Blue number, no circle" },
  { look: "line", name: "B. Line and dots" },
  { look: "label", name: "C. Step label above" },
];

/** The three looks on trial for steps, each on the Deploy card and on a help guide's steps. */
export default function StepsStyles() {
  return (
    <>
      <h1 className="mb-2 text-xl font-medium">Steps: three looks</h1>
      <p className="text-sm text-ink-muted">Top: the Deploy tab's side card. Below: steps in a help guide.</p>
      <Row className="xl:grid-cols-3">
        {looks.map((l) => (
          <div key={l.look} className="flex flex-col">
            <div className="mb-3 text-sm font-medium">{l.name}</div>
            <DeploySteps look={l.look} className="flex-1" follow={false} />
          </div>
        ))}
      </Row>
      <Row className="xl:grid-cols-3">
        {looks.map((l) => (
          <Card key={l.look} title="Add a website">
            <Steps items={guide} look={l.look} />
          </Card>
        ))}
      </Row>
    </>
  );
}
