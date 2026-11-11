import type { Article } from "../types";

export const troubleshoot: Article[] = [
  {
    id: "site-not-loading",
    title: "My website does not open",
    category: "Troubleshooting",
    summary:
      "Work through the usual causes: DNS, HTTPS, the web server and the site itself.",
    keywords: [
      "site down",
      "not loading",
      "can't reach",
      "this site can't be reached",
      "dns_probe",
      "timed out",
      "website not working",
      "offline",
    ],
    body: [
      {
        steps: [
          "**Check DNS.** The domain's A record must point to this server's IP address. Changes can take a few hours. See [Point your domain to this server](#point-domain).",
          "**Check the address.** If you chose `www` or not, the other address should redirect. Try both.",
          "**Check HTTPS.** If `https://` fails but `http://` works, turn on HTTPS for the site.",
          "**Check the web server.** On the [Overview](/) page, **nginx** should be running. Restart it if not.",
          "**Check the firewall.** Ports 80 and 443 must be allowed (the **Websites (80, 443)** preset).",
          "**Check the site.** Open the website in the panel: an error state explains what failed.",
        ],
      },
      {
        tip: "If only you cannot reach it, your own address may have been blocked by Fail2ban. Try from your phone's mobile data.",
      },
    ],
    related: ["point-domain", "services", "fail2ban"],
  },
  {
    id: "ssl-fails",
    title: "Getting an HTTPS certificate fails",
    category: "Troubleshooting",
    summary: "Fix the common reasons Let's Encrypt cannot issue a certificate.",
    keywords: [
      "ssl error",
      "certificate failed",
      "lets encrypt error",
      "challenge failed",
      "acme",
      "https not working",
      "not secure",
    ],
    body: [
      {
        list: [
          "**DNS does not point here yet.** Every name on the site (including `www` and extra domains) must point to this server. Wait for DNS, then try again.",
          "**Port 80 is closed.** Let's Encrypt checks over port 80. Allow **Websites (80, 443)** in the firewall, and check your hosting provider's firewall too.",
          '**A proxy or CDN in front.** With Cloudflare, set the records to "DNS only" while getting the certificate.',
          "**Too many attempts.** Let's Encrypt limits retries for a while; wait an hour and try again.",
        ],
      },
      {
        p: "The error shown on the website page usually names the domain that failed.",
      },
    ],
    related: ["https-free", "point-domain", "firewall"],
  },
  {
    id: "502-error",
    title: "502 Bad Gateway or 504 Gateway Timeout",
    category: "Troubleshooting",
    summary: "The web server could not get an answer from PHP in time.",
    keywords: [
      "502",
      "504",
      "bad gateway",
      "gateway timeout",
      "php-fpm",
      "timeout",
      "site slow error",
    ],
    body: [
      {
        list: [
          "**502**: PHP for that site is not running. Restart the matching **php…-fpm** service on the [Overview](/) page.",
          "**504**: a page took longer than allowed. Raise **Max execution time** in the site's **PHP settings**, or find out why the page is slow (a heavy plugin, a slow external service).",
          "If it happens under heavy traffic, the server may be short of memory: check [Monitoring](/monitoring).",
        ],
      },
    ],
    related: ["services", "php-settings", "slow-site"],
  },
  {
    id: "upload-too-large",
    title: '"File too large" or uploads fail',
    category: "Troubleshooting",
    summary: "Raise the upload limit for a website.",
    keywords: [
      "upload limit",
      "413",
      "request entity too large",
      "file too large",
      "exceeds upload_max_filesize",
      "maximum upload",
      "post_max_size",
    ],
    body: [
      {
        steps: [
          "Open the website and go to the **PHP settings** card.",
          "Raise **Max upload size** above the size of your file.",
          "Choose **Save PHP settings**. The web server's limit follows automatically.",
        ],
      },
      {
        tip: "For files of several gigabytes, upload with SFTP instead of the browser.",
      },
    ],
    related: ["php-settings", "sftp-connect"],
  },
  {
    id: "db-error",
    title: '"Error establishing a database connection"',
    category: "Troubleshooting",
    summary: "WordPress or your app cannot reach its database.",
    keywords: [
      "database connection error",
      "error establishing",
      "access denied for user",
      "can't connect to mysql",
      "mariadb down",
    ],
    body: [
      {
        steps: [
          "On the [Overview](/) page, check that **mariadb** is running; restart it if not.",
          "Check the app's settings match the **Databases** tab: host `localhost`, database name, user and password (for WordPress, in `wp-config.php`).",
          "If you are unsure of the password, use **New password** for the database user and put the new one in the app's settings.",
          "Check the disk is not full (the Disk tile on the Overview).",
        ],
      },
    ],
    related: ["db-connect-app", "services", "disk-full"],
  },
  {
    id: "wp-white-screen",
    title: 'WordPress shows a blank page or "critical error"',
    category: "Troubleshooting",
    summary:
      "Find the plugin or theme that broke the site, and roll back if needed.",
    keywords: [
      "white screen",
      "blank page",
      "critical error",
      "there has been a critical error",
      "wordpress broken",
      "500 error",
      "internal server error",
    ],
    body: [
      {
        steps: [
          "Turn on **Show PHP errors on the page** in the site's **PHP settings**, reload the site and read the error. It usually names a plugin or theme folder.",
          "In the file manager, rename that plugin's folder (in `public/wp-content/plugins`) to switch it off.",
          "Turn **Show PHP errors** off again.",
          "If you cannot find the cause, restore the site from the backup before the problem started.",
        ],
      },
      {
        tip: "The **Memory limit** may also be too low for heavy plugins; try 512 MB.",
      },
    ],
    related: ["php-settings", "restore-website", "wp-updates"],
  },
  {
    id: "slow-site",
    title: "My website is slow",
    category: "Troubleshooting",
    summary: "Find out whether the server or the site is the bottleneck.",
    keywords: [
      "slow",
      "performance",
      "speed",
      "high load",
      "high cpu",
      "out of memory",
      "optimise",
      "cache",
    ],
    body: [
      {
        list: [
          "Look at [Monitoring](/monitoring): constantly high CPU, memory full with lots of swap, or high **iowait** mean the server needs more resources or a busy site needs tuning.",
          "Only one site slow? It is usually that site: a heavy plugin, a page builder, missing caching, or slow external calls. A caching plugin helps most WordPress sites.",
          "Keep PHP up to date: newer PHP versions are noticeably faster.",
          "Check for malware: hacked sites often send spam and use a lot of CPU.",
        ],
      },
    ],
    related: ["monitoring", "php-version", "malware-scan"],
  },
  {
    id: "disk-full",
    title: "The disk is full",
    category: "Troubleshooting",
    summary: "Free up space before websites and databases stop working.",
    keywords: [
      "disk full",
      "no space",
      "storage full",
      "out of space",
      "disk usage",
      "clean up",
    ],
    body: [
      {
        p: "When the disk is full, databases stop saving, uploads fail and sites may go down.",
      },
      {
        list: [
          "Delete old backups, zips and unused files in websites with the file manager.",
          "Backups on **This server** take space too: keep fewer snapshots, or move them to S3 or SFTP storage.",
          "Large log files can be cleared from a website's **logs** folder.",
          "If the server simply needs more room, upgrade the disk with your hosting plan.",
        ],
      },
    ],
    related: ["backup-plan", "files-delete"],
  },
  {
    id: "locked-out",
    title: "I can't sign in to the panel",
    category: "Troubleshooting",
    summary:
      "Forgotten password, lost phone or a blocked address: how to get back in.",
    keywords: [
      "locked out",
      "can't sign in",
      "cannot login",
      "forgot password",
      "lost phone",
      "2fa lost",
      "too many attempts",
      "account locked",
    ],
    body: [
      {
        list: [
          "**Too many attempts**: the account or your address is paused for a few minutes after repeated wrong passwords. Wait and try again.",
          "**Lost phone**: use one of your recovery codes instead of the 6-digit code.",
          "**Site manager or viewer**: ask the server's owner or an admin to reset your password or two-step login on the Users page.",
          "**Owner**: log in to the server as root (SSH or the VNC console) and run `skpanel admin reset-password` or `skpanel admin disable-2fa`.",
        ],
      },
    ],
    related: ["cli-commands", "recovery-codes", "panel-unreachable"],
  },
  {
    id: "panel-unreachable",
    title: "The panel page does not open",
    category: "Troubleshooting",
    summary: "The browser cannot reach the panel at all.",
    keywords: [
      "panel down",
      "can't open panel",
      "8443",
      "connection refused",
      "timed out",
      "panel not loading",
    ],
    body: [
      {
        steps: [
          "Use the right address: `https://` with the server's IP and the panel port, for example `https://51.79.225.130:8443`.",
          "Try another network (for example your phone's mobile data): your address may be blocked by Fail2ban after failed sign-ins.",
          "Log in to the server as root over SSH or the VNC console and run `skpanel doctor`. It checks the panel and suggests fixes.",
          "If the firewall blocks the panel port, the doctor tells you; allow the port again.",
        ],
      },
    ],
    related: ["cli-commands", "fail2ban", "firewall"],
  },
  {
    id: "email-not-sending",
    title: "My website cannot send email",
    category: "Troubleshooting",
    summary:
      "Why contact forms and password resets may not arrive, and how to fix it.",
    keywords: [
      "email",
      "mail",
      "smtp",
      "contact form",
      "password reset email",
      "wp mail",
      "not receiving email",
      "spam",
    ],
    body: [
      {
        p: "This panel does not host mailboxes, and many hosting networks block sending mail directly from a server to stop spam. Mail sent straight from a website often never arrives or lands in spam.",
      },
      {
        steps: [
          "Use an email sending service (for example your email provider's SMTP, Brevo, Mailgun, Amazon SES or Postmark).",
          "In WordPress, install an SMTP plugin (such as WP Mail SMTP) and enter the service's SMTP details.",
          "Set up the SPF and DKIM records the service gives you in your domain's DNS, so mail is trusted.",
        ],
      },
    ],
    related: ["alert-channels", "point-domain"],
  },
  {
    id: "repair",
    title: "Repair a website or the whole server",
    category: "Troubleshooting",
    summary: "Put a site's configuration back when it was changed by hand, partly deleted, or written by an older panel.",
    keywords: ["repair", "fix", "broken", "configuration", "changed outside the panel", "drift", "reset config", "try again", "needs repair"],
    body: [
      {
        p: "The panel keeps every website's settings in its own database and writes the server's configuration from them: the web server, PHP or the app, cron jobs and SSH access. **Repair** writes them again and reloads only what changed.",
      },
      {
        h: "One website",
      },
      {
        steps: [
          "Open the website. The **Configuration** card on its Overview says **In order** or **Needs repair** and lists what is different.",
          "Choose **Repair**. The progress shows each step.",
        ],
      },
      {
        h: "Everything",
      },
      {
        p: "On [Websites](/sites), owners and admins find **Repair everything**: it puts back the shared web server settings, MariaDB's memory settings, SSH, Fail2ban and phpMyAdmin, then every website. A website that cannot be repaired does not stop the others; the result names it.",
      },
      {
        tip: "After every panel update, the panel repairs everything by itself once, so improvements reach websites that already exist. The result is on the Websites page.",
      },
      {
        warn: "Edits made by hand to files the panel manages are replaced; such files say so at the top. Your website's own files and databases are never touched. If HTTPS is on but the certificate files are gone, issue or upload the certificate again: a repair cannot recreate it.",
      },
    ],
    related: ["add-website"],
  },
];
