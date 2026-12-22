import { Job, Site } from "../../../api";
import { Row } from "../../../components/ui";
import { useCanEdit, useIsAdmin } from "../../../session";
import Staging, { hasStaging } from "../Staging";
import { Configuration, History } from "./Configuration";
import { DeleteSite } from "./DeleteSite";
import { HTTPS } from "./HTTPS";
import { PHPLimits } from "./PHPLimits";
import { Settings } from "./Settings";

/** A website's settings: its addresses and PHP, HTTPS, configuration, staging, recent changes and deletion. */
export default function SettingsTab({ site, jobs, onJob }: { site: Site; jobs: Job[]; onJob: (id: string) => void }) {
  const canEdit = useCanEdit();
  const admin = useIsAdmin();
  const php = site.kind === "php" && !!site.php_settings;
  const staging = admin && (site.state === "active" || site.state === "error") && hasStaging(site);
  return (
    <>
      {canEdit && (
        <Row className="xl:grid-cols-12">
          <Settings
            key={`${site.php}-${site.www}-${site.aliases.join()}-${site.web_folder}`}
            site={site}
            onJob={onJob}
            className={php ? "xl:col-span-7" : "xl:col-span-12"}
          />
          {php && <PHPLimits key={JSON.stringify(site.php_settings)} site={site} onJob={onJob} />}
        </Row>
      )}
      <Row>
        <HTTPS site={site} onJob={onJob} readOnly={!canEdit} />
      </Row>
      {canEdit && (
        <Row className={staging ? "xl:grid-cols-2" : ""}>
          <Configuration site={site} onJob={onJob} highlight={!staging} />
          {staging && <Staging site={site} onJob={onJob} />}
        </Row>
      )}
      <Row>
        <History jobs={jobs} />
      </Row>
      {admin && (
        <Row>
          <DeleteSite site={site} onJob={onJob} />
        </Row>
      )}
    </>
  );
}
