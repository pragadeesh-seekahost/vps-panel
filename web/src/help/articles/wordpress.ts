import type { Article } from "../types";

export const wordpress: Article[] = [
  {
    id: "wp-install",
    title: "Install WordPress",
    category: "WordPress",
    summary:
      "Install WordPress on a website in about a minute, with its database created for you.",
    keywords: [
      "wordpress",
      "wp",
      "install wordpress",
      "blog",
      "cms",
      "one click",
      "setup wordpress",
      "new wordpress",
    ],
    body: [
      {
        p: "The website must be a **PHP** site and MariaDB must be installed (the WordPress tab tells you if it is not).",
      },
      {
        steps: [
          "Open the website and go to the **WordPress** tab.",
          'Fill in the **Site title**, an **Admin username** (not "admin": it is the first name attackers try), the **Admin email** and the **Language**.',
          "If the site already has files (for example the welcome page), tick **Replace existing files (they are deleted)**.",
          "Choose **Install WordPress** and wait about a minute. The panel downloads WordPress, checks it, creates the database and its user, and installs it.",
          "Copy the admin password it shows and keep it somewhere safe.",
        ],
      },
      {
        p: "From now on, **Open wp-admin** signs you in to the WordPress dashboard with one click.",
      },
      {
        tip: "For security, the panel turns off theme and plugin file editing inside wp-admin and gives WordPress unique security keys and a random table prefix.",
      },
    ],
    related: ["wp-admin-login", "https-free", "wp-updates"],
  },
  {
    id: "wp-admin-login",
    title: "Sign in to wp-admin with one click",
    category: "WordPress",
    summary: "Open the WordPress dashboard without typing the admin password.",
    keywords: [
      "wp-admin",
      "wordpress login",
      "dashboard",
      "sign in wordpress",
      "auto login",
      "one click login",
      "forgot wordpress password",
    ],
    body: [
      {
        steps: [
          "Open the website and go to the **WordPress** tab.",
          "Choose **Open wp-admin**. A new tab opens, already signed in as the site's administrator.",
        ],
      },
      {
        p: "The sign-in link works once and only for two minutes, so it is safe even if someone sees it.",
      },
      {
        tip: "Forgot the admin password? Use **New admin password** on the same tab to set a new one.",
      },
    ],
    related: ["wp-admin-password", "wp-install"],
  },
  {
    id: "wp-updates",
    title: "Update WordPress, plugins and themes",
    category: "WordPress",
    summary:
      "See what is out of date and update core, plugins and themes from the panel.",
    keywords: [
      "update wordpress",
      "plugin update",
      "theme update",
      "outdated",
      "wordpress version",
      "upgrade wordpress",
      "update all",
    ],
    body: [
      {
        p: "The **WordPress** tab lists WordPress core, every plugin and every theme, with the version installed and any update waiting.",
      },
      {
        steps: [
          "Make a backup first (on the website's **Backups** tab) so you can go back if an update breaks something.",
          "Choose **Update WordPress** to update core, or **Update** next to a plugin or theme.",
          "Open your site and check it still looks and works right.",
        ],
      },
      {
        list: [
          "Tick **Update plugins automatically** to let WordPress keep plugins up to date by itself.",
          "Outdated plugins are the most common way WordPress sites are hacked. Remove plugins you do not use.",
        ],
      },
    ],
    related: ["backup-now", "wp-security-check", "restore-website"],
  },
  {
    id: "wp-security-check",
    title: "WordPress security check (changed files)",
    category: "WordPress",
    summary:
      "Compare WordPress's files with the official ones to spot tampering.",
    keywords: [
      "verify",
      "checksums",
      "hacked wordpress",
      "changed files",
      "modified files",
      "integrity",
      "malware wordpress",
    ],
    body: [
      {
        p: "The **Security check** on the WordPress tab compares every WordPress core file with the official copy for your version.",
      },
      {
        list: [
          "**Changed**: a core file differs from the official one. Unless you edited it on purpose, this is a strong sign of a hack.",
          "**Missing**: a core file was deleted. An update usually puts it back.",
          "**Not on the official list**: extra files in core folders. Check them if you did not add them.",
        ],
      },
      {
        p: "If files were changed, update WordPress (which replaces core files), run a [malware scan](/security/malware), change the admin password and check your plugins.",
      },
      {
        tip: "Plugins and themes are not part of this check; the malware scanner looks at those.",
      },
    ],
    related: ["malware-scan", "wp-updates", "wp-admin-password"],
  },
  {
    id: "wp-maintenance",
    title: "Maintenance mode",
    category: "WordPress",
    summary:
      'Show visitors a short "briefly unavailable" message while you work on the site.',
    keywords: [
      "maintenance",
      "under construction",
      "offline",
      "unavailable",
      "coming soon",
    ],
    body: [
      {
        p: 'On the **WordPress** tab, tick **Maintenance mode**. Visitors see a "briefly unavailable for scheduled maintenance" page while you are signed in to wp-admin as normal.',
      },
      {
        p: "Untick it when you are done. Search engines treat a short maintenance window as harmless.",
      },
    ],
    related: ["wp-updates"],
  },
  {
    id: "wp-admin-password",
    title: "Set a new WordPress admin password",
    category: "WordPress",
    summary:
      "Reset the administrator's password when it is lost or may have leaked.",
    keywords: [
      "wordpress password",
      "reset password",
      "forgot password",
      "admin password",
      "locked out wordpress",
      "new password",
    ],
    body: [
      {
        steps: [
          "Open the website and go to the **WordPress** tab.",
          "Choose **New admin password** and confirm.",
          "Copy the new password shown. The old one stops working at once.",
        ],
      },
      {
        tip: "If you only need to get into the dashboard, **Open wp-admin** signs you in without a password.",
      },
    ],
    related: ["wp-admin-login"],
  },
  {
    id: "wp-switch-https",
    title: "Switch WordPress to HTTPS",
    category: "WordPress",
    summary:
      "Make WordPress use https:// in its address and links after HTTPS is on.",
    keywords: [
      "wordpress https",
      "mixed content",
      "wordpress ssl",
      "padlock missing",
      "site url",
      "home url",
    ],
    body: [
      {
        p: 'After the site has a certificate, WordPress may still think its address is `http://`, which causes "not fully secure" warnings (mixed content).',
      },
      {
        steps: [
          "Turn on HTTPS first (the website's **HTTPS** card).",
          "On the **WordPress** tab, choose **Switch WordPress to HTTPS**.",
          "The panel updates WordPress's address and replaces `http://` links in the database with `https://`.",
        ],
      },
    ],
    related: ["https-free"],
  },
  {
    id: "wp-remove",
    title: "Remove WordPress",
    category: "WordPress",
    summary: "Delete the WordPress files and its database to start over.",
    keywords: [
      "uninstall wordpress",
      "remove wordpress",
      "delete wordpress",
      "start over",
      "reinstall",
    ],
    body: [
      {
        warn: "This deletes the WordPress files and the WordPress database. Posts, pages, users and uploads are gone. Make a backup first if you might need them.",
      },
      {
        steps: [
          "On the **WordPress** tab, choose **Remove WordPress…**.",
          "Confirm. The panel may ask for your password.",
        ],
      },
      {
        p: "The website itself stays, so you can install WordPress again or upload other files.",
      },
    ],
    related: ["backup-now", "wp-install"],
  },
];
