import { lazy, Suspense } from "react";
import { Site } from "../../api";
import { Card } from "../../components/ui";
import { useCanEdit } from "../../session";

const TerminalView = lazy(() => import("../../components/TerminalView"));

/** A command line as the website's own user, in the browser. */
export default function TerminalTab({ site }: { site: Site }) {
  const canEdit = useCanEdit();
  if (!canEdit) {
    return (
      <Card title="Terminal">
        <p className="text-sm text-ink-muted">
          Your account can view this site but not change it, so it cannot open a
          terminal.
        </p>
      </Card>
    );
  }
  return (
    <Card
      title="Terminal"
      description={`A command line as ${site.system_user}, the website's own user. It starts in the website's home folder; your files are in public. It cannot see other websites.`}
    >
      <Suspense
        fallback={
          <p className="text-sm text-ink-muted">Loading the terminal…</p>
        }
      >
        <TerminalView
          path={`/api/v1/sites/${site.id}/terminal`}
          label={site.system_user}
        />
      </Suspense>
      <p className="mt-3 text-xs text-ink-muted">
        Useful commands: <code className="font-mono">wp plugin list</code>,{" "}
        <code className="font-mono">git pull</code>,{" "}
        <code className="font-mono">composer install</code>,{" "}
        <code className="font-mono">php -v</code>. Type{" "}
        <code className="font-mono">exit</code> to close it. It closes by itself
        after 30 minutes without typing.
      </p>
    </Card>
  );
}
