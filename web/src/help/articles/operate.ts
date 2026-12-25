import type { Article } from "../types";

export const operate: Article[] = [
  {
    id: "overview-page",
    title: "The Overview page",
    category: "Monitoring & alerts",
    admin: true,
    summary: "Server health at a glance, and the list of things that need your attention.",
    keywords: ["overview", "dashboard", "home", "needs attention", "uptime", "cpu load", "memory", "disk", "status"],
    body: [
      {
        list: [
          "The four tiles show **Uptime**, **CPU load**, **Memory** and **Disk**. The bars turn orange and red as they fill.",
          "The chart shows memory or CPU for the last few minutes. **See full history** opens Monitoring.",
          "**Needs attention** lists everything that wants an action, worst first: alerts, failed backups, expiring certificates, security problems, waiting updates. Click an item to go where it is fixed.",
          "**Services** shows the server's programs (web server, PHP, database…) and lets you start, stop or restart them.",
          "**Protection** shows the security score and the last backup.",
        ],
      },
    ],
    related: ["services", "monitoring", "alert-rules"],
  },
  {
    id: "services",
    title: "Start, stop or restart a service",
    category: "Monitoring & alerts",
    admin: true,
    summary: "Restart the web server, PHP or the database when something is stuck.",
    keywords: [
      "service",
      "restart",
      "restart nginx",
      "restart php",
      "restart mysql",
      "restart mariadb",
      "stopped",
      "failed service",
      "systemd",
    ],
    body: [
      {
        steps: [
          "On the [Overview](/) page, find the service in **Services**. A green dot means running; red means failed.",
          "Choose **Restart** (or **Start** if it is stopped) and confirm.",
        ],
      },
      {
        list: [
          "**nginx**: the web server. Restart it if no website loads.",
          '**php…-fpm**: runs PHP for the websites using that version. Restart it for "502 Bad Gateway" errors.',
          '**mariadb**: the databases. Restart it for "Error establishing a database connection".',
        ],
      },
      {
        tip: "If a service keeps failing, check [Logs](/logs) for its messages, or send a support file.",
      },
    ],
    related: ["logs", "502-error", "db-error"],
  },
  {
    id: "monitoring",
    title: "Monitoring charts",
    category: "Monitoring & alerts",
    admin: true,
    summary: "See CPU, memory, disk and network over time, up to two years back.",
    keywords: [
      "monitoring",
      "graphs",
      "charts",
      "cpu",
      "ram",
      "memory usage",
      "network traffic",
      "bandwidth",
      "history",
      "load average",
      "iowait",
      "steal",
    ],
    body: [
      {
        p: "[Monitoring](/monitoring) keeps a reading every 10 seconds and keeps history for up to two years (older readings are averaged).",
      },
      {
        list: [
          "Pick a **Time range** from 15 minutes to 1 year.",
          "**CPU**: how busy the processors are. **Waiting for disk (iowait)** means the disk is the bottleneck; **Taken by host (steal)** means other virtual machines on the same host are busy.",
          "**Load average**: how many tasks want the CPU. Compare it with the number of cores.",
          "**Memory**: in use and swap. Lots of swap means the server is short of memory.",
          "**Disk space** and **Disk activity**, **Network** in and out.",
        ],
      },
    ],
    related: ["alert-rules", "slow-site"],
  },
  {
    id: "logs",
    title: "Read the logs",
    category: "Monitoring & alerts",
    admin: true,
    summary: "Search system, service and panel messages to find out what went wrong.",
    keywords: ["logs", "error log", "journal", "nginx log", "php error", "syslog", "messages", "debug"],
    body: [
      {
        list: [
          "On [Logs](/logs), pick a source: the web server, PHP, the database, SSH, the panel and more.",
          "Narrow by level (**Errors**, **Warnings and errors**…) and time (**Last hour**, **Last 24 hours**…).",
          "Type in **Search** to find a word, for example a domain or an error message.",
        ],
      },
      {
        tip: "A website's own access and error logs are also in its **logs** folder in the file manager.",
      },
    ],
    related: ["services", "support-file"],
  },
  {
    id: "alert-rules",
    title: "Alert rules",
    category: "Monitoring & alerts",
    admin: true,
    summary: "Get warned when CPU, memory or disk runs high, or a service stops.",
    keywords: ["alerts", "alert rules", "threshold", "notification", "warning", "disk full alert", "cpu alert"],
    body: [
      {
        p: "[Alerts](/alerts) watches the server and raises an alert when something crosses a line for long enough. The defaults:",
      },
      {
        list: [
          "**High CPU usage**: over 90% for 10 minutes.",
          "**High memory usage**: over 90% for 5 minutes.",
          "**Swap heavily used**: over 80% for 10 minutes.",
          "**Disk almost full** at 85%, **Disk full** at 95%, **Running out of inodes** at 90%.",
          "**Service stopped**: a service is down for 2 minutes.",
        ],
      },
      {
        p: "Change a rule's threshold or switch it off under **Alert rules**. Alerts appear under **Active alerts**, on the bell at the top of the page, and on the Overview; they resolve by themselves when the problem goes away.",
      },
    ],
    related: ["alert-channels"],
  },
  {
    id: "alert-channels",
    title: "Get alerts by email, Slack, Discord, Telegram or webhook",
    category: "Monitoring & alerts",
    admin: true,
    summary: "Send alerts to where you will see them.",
    keywords: [
      "email alerts",
      "smtp",
      "slack",
      "discord",
      "telegram",
      "webhook",
      "notification channel",
      "notify",
      "gmail",
    ],
    body: [
      {
        p: "On [Alerts](/alerts), choose **Add channel** and pick a type. Your channels are listed under **Send alerts to**.",
      },
      {
        list: [
          "**Email**: needs an outgoing mail server (SMTP), for example your email provider's: **SMTP server**, **Port** (usually 587), **Username**, **Password**, **From address** and **Send to**.",
          "**Slack** or **Discord**: create an incoming webhook in that app and paste its **Webhook URL**.",
          "**Telegram**: create a bot with @BotFather, then enter its **Bot token** and your **Chat ID**.",
          "**Webhook**: any address that should receive alerts as JSON.",
        ],
      },
      {
        p: "Use **Send test** to check that messages arrive. Alerts go only to channels whose switch is on: switch one off to pause it without deleting it.",
      },
      {
        tip: 'Gmail and Microsoft 365 need an "app password" for SMTP, not your normal password.',
      },
    ],
    related: ["alert-rules", "email-not-sending"],
  },
  {
    id: "add-user",
    title: "Add a user (for example a developer)",
    category: "Users & account",
    admin: true,
    summary: "Give someone their own sign-in, limited to the websites they work on.",
    keywords: ["add user", "invite", "developer access", "team", "give access", "client access", "new user", "staff"],
    body: [
      {
        steps: [
          "Go to [Users](/users) and choose **Add user**.",
          "Enter their **Email** and choose a **Role**: **Site manager** (can change the websites you tick), **Viewer** (can only look) or **Admin** (the whole server).",
          "Tick the websites they may reach.",
          "Choose **Add user**. Send them the panel address and the temporary password shown, privately.",
        ],
      },
      { p: "They choose their own password when they first sign in." },
      {
        tip: "Each person should have their own account. That way the activity log shows who did what, and you can remove one person without affecting others.",
      },
    ],
    related: ["roles", "user-reset"],
  },
  {
    id: "user-reset",
    title: "Change, reset or remove a user",
    category: "Users & account",
    admin: true,
    summary: "Change someone's role or websites, give them a new password, or remove them.",
    keywords: [
      "edit user",
      "remove user",
      "delete user",
      "reset password",
      "reset two-step",
      "lost phone",
      "change role",
    ],
    body: [
      {
        list: [
          "**Edit**: change their role and websites.",
          "**New password**: gives them a new temporary password; they choose their own at the next sign-in.",
          "**Reset two-step**: turns off their authenticator so they can set it up again on a new phone.",
          "Removing a user signs them out everywhere at once.",
        ],
      },
      { p: "These actions may ask for your password." },
    ],
    related: ["add-user", "two-step-login"],
  },
  {
    id: "account-password",
    title: "Change your password",
    category: "Users & account",
    summary: "Choose a new password for your account.",
    keywords: ["change password", "new password", "my password", "password", "strong password"],
    body: [
      {
        steps: [
          "Open [Account security](/settings/security) (the icon at the bottom of the menu).",
          "Under **Password**, enter your **Current password** and the **New password** twice.",
          "Save. Your other signed-in devices are signed out.",
        ],
      },
      {
        tip: "Use a long passphrase of several unrelated words, or let a password manager create one. The panel refuses passwords known from data breaches.",
      },
    ],
    related: ["recovery-codes", "signed-in-devices"],
  },
  {
    id: "recovery-codes",
    title: "Recovery codes",
    category: "Users & account",
    summary: "One-time codes that let you sign in if you lose your phone.",
    keywords: ["recovery codes", "backup codes", "lost phone", "can't sign in", "emergency codes"],
    body: [
      {
        p: "You get 10 recovery codes when you set up two-step login. Each one works once, in place of the 6-digit code.",
      },
      {
        list: [
          "Keep them somewhere safe and separate from your phone, for example a password manager or printed in a drawer.",
          "When you are running low, create new ones in [Account security](/settings/security). The old ones stop working.",
          "The Overview page warns you when only a few are left.",
        ],
      },
    ],
    related: ["two-step-login", "locked-out"],
  },
  {
    id: "signed-in-devices",
    title: "Signed-in devices",
    category: "Users & account",
    summary: "See where you are signed in and sign out devices you do not recognise.",
    keywords: ["sessions", "devices", "sign out", "log out", "other devices", "active sessions", "stolen laptop"],
    body: [
      {
        p: "In [Account security](/settings/security), **Signed-in devices** lists each browser where you are signed in, with its address and when it was last used. Sign out any you do not recognise.",
      },
      {
        p: "Sessions end after 30 minutes without activity, and after 12 hours at most.",
      },
      {
        warn: "If you see a device you do not recognise, sign it out and change your password straight away.",
      },
    ],
    related: ["account-password", "activity-log"],
  },
  {
    id: "activity-log",
    title: "The activity log",
    category: "Users & account",
    admin: true,
    summary: "Every sign-in and change, with who made it, when and from where.",
    keywords: ["activity log", "audit log", "history", "who did", "changes", "audit", "tampered"],
    body: [
      {
        p: "The [Activity log](/activity) records every sign-in (and failed attempt) and every change made through the panel: who, what, when, from which address, and whether it worked.",
      },
      {
        p: "Each entry is chained to the one before it, so changing or deleting an entry afterwards is detected. The page shows whether the log is intact.",
      },
    ],
    related: ["signed-in-devices"],
  },
  {
    id: "panel-updates",
    title: "Panel updates",
    category: "Panel",
    admin: true,
    summary: "How the panel updates itself safely, and the settings that control it.",
    keywords: ["panel update", "new version", "upgrade panel", "auto update", "channel", "rollback", "version"],
    body: [
      {
        p: "Every panel update is signed by SeekaHost and checked on this server before it is installed. If the new version does not start correctly, the panel goes back to the previous version by itself.",
      },
      {
        list: [
          "[Updates](/updates) shows the version you run and the latest available.",
          "**Install updates automatically**: updates install during the hours you choose (**Window starts** / **Window ends**).",
          "**Channel**: **Stable** for everyone, **Beta** to try new features early.",
          "Required security updates always install, whatever the settings say.",
        ],
      },
    ],
    related: ["system-updates"],
  },
  {
    id: "support-file",
    title: "Get help from SeekaHost support",
    category: "Panel",
    summary: "Send support a file that shows what is going on, with your secrets removed.",
    keywords: ["support", "help", "ticket", "support file", "support bundle", "diagnostics", "contact"],
    body: [
      {
        steps: [
          "On the [Overview](/) page, choose **Download support file** in **Need help?**. The panel may ask for your password.",
          "Attach the file to your support ticket and describe what you were doing when the problem happened.",
        ],
      },
      {
        p: "The file holds health checks, service states, versions and recent logs. Passwords, keys and tokens are removed, and your website files, databases and backups are never included.",
      },
      { p: "On the server you can make the same file with:" },
      { code: "skpanel support-bundle" },
    ],
    related: ["cli-commands"],
  },
  {
    id: "terminal-root",
    title: "The server terminal (root)",
    category: "Panel",
    admin: true,
    summary: "A root command line for the whole server, in the browser.",
    keywords: [
      "root terminal",
      "server terminal",
      "terminal",
      "root",
      "command line",
      "shell",
      "console",
      "ssh in browser",
      "apt",
    ],
    body: [
      {
        steps: [
          "Click the terminal icon at the top right of any page, to the left of the bell.",
          "Choose **Open root terminal** and enter your password when asked.",
          "Type commands as root, for example `apt update`, `df -h` or `systemctl status nginx`.",
          "Type `exit` to close it.",
        ],
      },
      {
        warn: "Root can change or delete anything on the server, including every website. For work on one website, use that website's **Terminal** tab instead: it cannot touch the others.",
      },
      {
        list: [
          "Only owners and admins can open it, and only after entering their password.",
          "Every session is recorded in the activity log, with how long it lasted.",
          "It closes after 30 minutes without typing.",
        ],
      },
    ],
    related: ["terminal-website", "cli-commands"],
  },
  {
    id: "cli-commands",
    title: "Commands for root (SSH or VNC console)",
    category: "Panel",
    admin: true,
    summary: "Recover access and check the panel from the server's command line.",
    keywords: ["command line", "cli", "ssh commands", "skpanel", "terminal", "root", "doctor", "reset password"],
    body: [
      {
        p: "Log in to the server as root (over SSH, or the VNC console in your VPS control panel), then:",
      },
      {
        code: "skpanel doctor                  check that the panel is healthy\nskpanel admin reset-password    new password for the owner\nskpanel admin disable-2fa       turn off two-step login to set it up again\nskpanel claim-token             show the claim code (before claiming)\nskpanel support-bundle          make a support file\nskpanel update status           panel update status",
      },
    ],
    related: ["locked-out", "support-file"],
  },
  {
    id: "website-email",
    title: "Website email: make websites' emails arrive",
    category: "Websites",
    admin: true,
    summary:
      "Send every website's emails (password resets, contact forms, orders) through an email service such as Gmail or Brevo.",
    keywords: [
      "email",
      "mail",
      "smtp",
      "send email",
      "emails not arriving",
      "contact form",
      "password reset email",
      "wp_mail",
      "php mail",
      "postfix",
      "relay",
      "gmail",
      "brevo",
      "amazon ses",
      "mailgun",
      "sendgrid",
    ],
    body: [
      {
        p: "Websites send emails on their own: WordPress password resets, contact forms, shop orders. A new server has no way to deliver them, and email sent straight from a server is usually treated as spam. Website email hands every one of them to an email service you already have, which delivers it.",
      },
      { h: "Turn it on" },
      {
        steps: [
          "Open [Website email](/email).",
          "Choose your email service. The panel fills in its server and port; pick **Other** for any service not listed.",
          "Enter the username and password the service gives you for SMTP. For Gmail, use an app password, not your normal one.",
          "Enter the **Send-from address**: an address your email service lets you send from, such as noreply@yourdomain.com.",
          "Choose **Check and turn on**. The panel signs in to the service first; if that fails it says why and nothing changes.",
          "Choose **Send test email** and check that it arrives.",
        ],
      },
      {
        list: [
          "PHP websites (WordPress, Laravel, contact forms) need no change: PHP's mail() goes through the email service.",
          "Node.js and Python apps send to **localhost**, port **25**, with no login and no encryption. Only this server can use that port.",
          "Emails that name no sender go out from the send-from address. Notices about emails that could not be delivered come back to it.",
        ],
      },
      { h: "Recent emails" },
      {
        list: [
          "**Sent**: your email service accepted the email. Delivery to the inbox is then up to it; its own dashboard shows the rest.",
          "**Waiting**: the email service or the receiving side asked to try later. The panel retries for two days; **Retry waiting emails now** tries at once.",
          "**Failed**: it was refused for good. The reason under it says why, for example an address that does not exist.",
        ],
      },
      {
        tip: 'If every email fails with "could not be reached", your server provider may block outgoing email ports. Try port 465 with TLS, or ask the provider to open port 587.',
      },
      {
        p: "**Turn off website email** (under Change settings) makes the server refuse websites' emails, with a reason in the list. Your settings are kept for turning it on again.",
      },
    ],
    related: ["services"],
  },
];
