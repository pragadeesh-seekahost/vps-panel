import { PHPStatus } from "../../api";
import { formatDate } from "../../format";

// Warnings start this many days before a version's security fixes end.
const soonDays = 183;

const dayFromNow = (days: number) => new Date(Date.now() + days * 864e5).toISOString().slice(0, 10);

/** The version no longer gets security fixes from PHP's developers. */
export const phpEnded = (p: PHPStatus) => dayFromNow(0) > p.security_until;

/** A version picker's label, marked when the version no longer gets security fixes. */
export const phpLabel = (p: PHPStatus) => (phpEnded(p) ? `${p.version} (no security fixes)` : p.version);

/** The version a new site starts with: the server's own PHP, unless it no longer gets security fixes. */
export function preferredPHP(installed: PHPStatus[]): string {
  const fixed = installed.filter((p) => !phpEnded(p));
  const pick = fixed.find((p) => p.native) ?? fixed[fixed.length - 1] ?? installed.find((p) => p.native);
  return (pick ?? installed[installed.length - 1])?.version ?? "";
}

/** Under a PHP version picker: when the chosen version's security fixes have ended, or end soon. */
export function PHPSupportNote({ php, installed }: { php?: PHPStatus; installed: PHPStatus[] }) {
  if (!php) return null;
  const until = formatDate(php.security_until);
  if (phpEnded(php)) {
    // Versions are listed oldest first.
    const newer = installed.slice(installed.findIndex((p) => p.version === php.version) + 1).some((p) => !phpEnded(p));
    return (
      <p className="mt-2 text-xs text-amber">
        PHP {php.version} stopped getting security fixes on {until}.{" "}
        {newer
          ? "Choose a newer version."
          : "Add a newer one from the Web stack card on the Websites page, then choose it here."}
      </p>
    );
  }
  if (dayFromNow(soonDays) > php.security_until) {
    return (
      <p className="mt-2 text-xs text-ink-muted">
        PHP {php.version} gets security fixes until {until}. Plan a move to a newer version.
      </p>
    );
  }
  return null;
}
