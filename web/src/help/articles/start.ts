import type { Article } from "../types";

export const start: Article[] = [
  {
    id: "what-is-the-panel",
    title: "What this panel does",
    category: "Getting started",
    summary:
      "A plain-language tour of what you can manage here and how the pieces fit together.",
    keywords: [
      "intro",
      "introduction",
      "basics",
      "beginner",
      "overview",
      "start",
      "control panel",
      "what is",
    ],
    body: [
      {
        p: "This panel runs on your own server and lets you manage it from the browser, without typing commands. Everything you do here is applied to the server straight away, and recorded in the activity log.",
      },
      { h: "What you can do" },
      {
        list: [
          "**Websites**: add sites, point domains at them, turn on HTTPS, pick the PHP version and limits.",
          "**WordPress**: install it in one click, sign in to wp-admin without a password, keep it updated.",
          "**Files, databases, cron jobs and SSH/SFTP access** for each website.",
          "**Backups**: scheduled, encrypted copies of your websites, and restoring them.",
          "**Security**: firewall, blocking password guessers, SSH settings, malware scans and a security score.",
          "**Monitoring and alerts**: live and historical CPU, memory, disk and network, with email or chat alerts.",
          "**Users**: give a developer access to just one website.",
        ],
      },
      { h: "How a website is kept separate" },
      {
        p: "Each website gets its own Linux user, its own folder and its own PHP. If one website is hacked or misbehaves, it cannot read or change the others.",
      },
      {
        tip: "Not sure where something is? Type it into the search bar at the bottom of any page, or press the \\ key to jump to it.",
      },
    ],
    related: ["navigating-the-panel", "add-website", "roles"],
  },
  {
    id: "navigating-the-panel",
    title: "Find your way around",
    category: "Getting started",
    summary:
      "What each item in the left-hand menu is for, and where to find your account settings.",
    keywords: [
      "menu",
      "sidebar",
      "navigation",
      "where is",
      "pages",
      "layout",
      "icons",
    ],
    body: [
      {
        p: "The column of icons on the left (at the top on a phone) is the main menu. Hover over an icon to see its name.",
      },
      {
        list: [
          "**Overview**: server health at a glance and the things that need your attention.",
          "**Websites**: all your sites. Open one to manage its files, databases, WordPress and more.",
          "**Monitoring**: charts of CPU, memory, disk and network, up to two years back.",
          "**Logs**: system and service messages, searchable.",
          "**Alerts**: rules that warn you about problems, and where the warnings go.",
          "**Security**: score, firewall, blocked attackers, SSH settings and malware scans.",
          "**Backups**: plans, destinations and restores.",
          "**Users**: who can sign in and what they can reach.",
          "**Activity log**: every sign-in and change, with who made it.",
            "**Updates**: the panel's own version and update settings.",
          "**Help**: all the guides.",
        ],
      },
      {
        p: "The icon at the bottom of the menu opens **Account security** (your password, two-step login and signed-in devices). At the top right, the terminal icon opens a root command line for the server (owners and admins) and the bell shows active alerts. Your initials in the top-right corner open the account menu, where you sign out.",
      },
      {
        tip: "Site managers and viewers only see the menu items that apply to them.",
      },
    ],
    related: ["what-is-the-panel", "overview-page"],
  },
  {
    id: "first-sign-in",
    title: "Claim the server and sign in for the first time",
    category: "Getting started",
    admin: true,
    summary:
      "How the first owner account is created with the claim code or root password, and how to sign in afterwards.",
    keywords: [
      "claim",
      "first time",
      "setup",
      "owner",
      "claim code",
      "root password",
      "welcome",
      "sign in",
      "login",
    ],
    body: [
      {
        p: "A new server must be claimed before anyone can use the panel. Claiming proves you own the server and creates the owner account.",
      },
      {
        steps: [
          "Open the panel's address (for example `https://your-server-ip:8443`). Your browser may warn that the certificate is not trusted: the panel starts with its own certificate, so continue to the site.",
          "Enter the **claim code** (shown when you log in to the server over SSH, or with the command `skpanel claim-token`) or the server's **root password**.",
          "Scan the QR code with an authenticator app (Google Authenticator, Microsoft Authenticator, 1Password, Authy…) and type the 6-digit code it shows.",
          "Enter your email and choose a strong password.",
          "Save the **recovery codes** somewhere safe. Each one lets you sign in once if you lose your phone.",
        ],
      },
      {
        p: "From then on, sign in with your email, password and the 6-digit code from your authenticator app.",
      },
      {
        warn: "Once claimed, the claim page is switched off for good. Keep your recovery codes: they are the easiest way back in if you lose your phone.",
      },
    ],
    related: ["two-step-login", "recovery-codes", "locked-out"],
  },
  {
    id: "two-step-login",
    title: "Two-step login (authenticator codes)",
    category: "Getting started",
    summary:
      "Why the panel asks for a 6-digit code, how to set it up, and what to do with a new phone.",
    keywords: [
      "2fa",
      "two factor",
      "totp",
      "authenticator",
      "code",
      "6 digit",
      "google authenticator",
      "new phone",
      "mfa",
    ],
    body: [
      {
        p: "Two-step login means a password alone is not enough: you also type a 6-digit code from an app on your phone. Even if someone learns your password, they cannot sign in without your phone.",
      },
      {
        p: "Owners and admins must use two-step login. Site managers and viewers can turn it on in [Account security](/settings/security).",
      },
      { h: "Set it up" },
      {
        steps: [
          "Install an authenticator app on your phone (Google Authenticator, Microsoft Authenticator, 1Password, Authy or similar).",
          "In [Account security](/settings/security), start two-step login and scan the QR code with the app.",
          "Type the 6-digit code the app shows to confirm.",
          "Save the recovery codes it gives you.",
        ],
      },
      { h: "Getting a new phone" },
      {
        p: "Move your authenticator app to the new phone before you reset the old one (most apps have a transfer option). If the old phone is already gone, sign in with a recovery code, then ask an admin to use **Reset two-step** on the [Users](/users) page, or set it up again yourself.",
      },
      {
        tip: "The codes change every 30 seconds. If a code is refused, check that your phone's clock is set automatically.",
      },
    ],
    related: ["recovery-codes", "locked-out", "account-password"],
  },
  {
    id: "confirm-password",
    title: "Why the panel asks for your password again",
    category: "Getting started",
    summary:
      "Risky actions need your password if you have not entered it in the last 10 minutes.",
    keywords: [
      "confirm it's you",
      "password again",
      "sudo",
      "re-enter",
      "sensitive",
      "asks password",
      "confirm",
    ],
    body: [
      {
        p: "Some actions can do real damage, so the panel shows a **Confirm it's you** box before them if you have not entered your password in the last 10 minutes. Signing in counts, so you are not asked right after signing in.",
      },
      { h: "Actions that ask" },
      {
        list: [
          "Deleting a website or a database, restoring a backup, removing WordPress.",
          "Adding, changing or removing users, resetting their password or two-step login.",
          "Changing the firewall or the SSH settings, applying security fixes.",
          "Showing a backup's password, installing panel updates, downloading a support file.",
        ],
      },
      {
        p: "Enter your password and press **Continue**; the action carries on by itself. You will not be asked again for 10 minutes.",
      },
      {
        tip: "This protects your server if someone else gets hold of a browser where you are still signed in. Wrong passwords count as failed sign-ins and are blocked after a few tries.",
      },
    ],
    related: ["account-password", "signed-in-devices"],
  },
  {
    id: "roles",
    title: "Roles: owner, admin, site manager and viewer",
    category: "Getting started",
    summary: "What each kind of account can see and change.",
    keywords: [
      "role",
      "permissions",
      "access level",
      "owner",
      "admin",
      "site manager",
      "viewer",
      "developer",
      "client",
    ],
    body: [
      {
        list: [
          "**Owner**: the person who claimed the server. Can do everything, and cannot be removed.",
          "**Admin**: can do everything the owner can, except manage the owner.",
          "**Site manager**: can work on the websites they were given (files, databases, WordPress, cron, SSH keys, backups of those sites) and nothing else. Good for a developer or a client.",
          "**Viewer**: can look at the websites they were given but not change anything.",
        ],
      },
      {
        p: "Site managers and viewers never see the server-wide pages such as Security, Backups, Users or Monitoring.",
      },
    ],
    related: ["add-user", "user-reset"],
  },
];
