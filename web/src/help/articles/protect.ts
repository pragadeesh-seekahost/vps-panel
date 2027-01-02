import type { Article } from "../types";

export const protect: Article[] = [
  {
    id: "backups-explained",
    title: "How backups work",
    category: "Backups",
    admin: true,
    summary: "What is backed up, where it goes, and how the pieces (destinations, plans, snapshots) fit together.",
    keywords: ["backup", "backups", "how backups work", "snapshot", "restic", "encrypted", "offsite", "copy"],
    body: [
      {
        p: "A backup is a copy of a website's files and databases from one moment, called a **snapshot**. Snapshots are compressed, encrypted and stored so only the changes since last time take up new space.",
      },
      {
        list: [
          "A **destination** is where backups are stored: this server, S3-compatible storage, or another server over SFTP.",
          "A **plan** says which websites to back up, when, to which destination, and how many snapshots to keep.",
          "**Snapshots** can be browsed and restored, whole or in part.",
        ],
      },
      {
        p: "Each website's backup includes its files and a copy of each of its databases. Plans can also back up the panel's own settings (users, sites, certificates) so a whole server can be rebuilt.",
      },
      {
        warn: "A backup on the same server is lost if the server is lost. Keep at least one destination somewhere else.",
      },
    ],
    related: ["backup-destination", "backup-plan", "restore-website"],
  },
  {
    id: "backup-destination",
    title: "Add a backup destination",
    category: "Backups",
    admin: true,
    summary: "Choose where backups are stored: this server, S3-compatible storage or an SFTP server.",
    keywords: [
      "destination",
      "s3",
      "wasabi",
      "backblaze",
      "b2",
      "aws",
      "minio",
      "sftp backup",
      "remote backup",
      "offsite",
      "storage",
      "bucket",
    ],
    body: [
      {
        p: "Go to [Backups](/backups/destinations) and choose **Add destination**, then pick a type.",
      },
      { h: "This server" },
      {
        p: "Stores backups in a folder here (by default `/var/backups/skpanel`). Quick to restore, but lost if the server is lost. Good as a second copy.",
      },
      { h: "S3-compatible storage" },
      {
        p: "Amazon S3, Wasabi, Backblaze B2, Cloudflare R2, MinIO and similar. Create a bucket and an access key at your storage provider, then fill in the **Endpoint** (for example `s3.eu-central-1.wasabisys.com`), **Bucket**, **Access key**, **Secret key** and, if asked, the **Region**.",
      },
      { h: "SFTP server" },
      {
        p: "Another server you can log in to over SSH. Fill in the **Server**, **Port**, **User** and **Folder on the server**. The panel shows a public key: add it to `~/.ssh/authorized_keys` of that user on the other server, so the panel can log in without a password.",
      },
      { h: "The repository password" },
      {
        p: "Every destination gets a **repository password** that encrypts its backups. The panel shows it after adding the destination, and owners and admins can view it again later.",
      },
      {
        warn: "Save the repository password somewhere outside this server (a password manager). Without it, the backups cannot be opened on a new server if this one is lost.",
      },
      {
        tip: "Connecting a destination that already holds backups from the panel? Tick that it already holds backups and enter its repository password.",
      },
    ],
    related: ["backup-password", "backup-plan", "disaster-recovery"],
  },
  {
    id: "backup-password",
    title: "The repository password: keep it, find it, start over",
    category: "Backups",
    admin: true,
    summary:
      "Where to see the backup password again, what to do when a destination already holds backups, and how to start over with a new password.",
    keywords: [
      "repository password",
      "backup password",
      "forgot backup password",
      "lost backup password",
      "already holds backups",
      "password is wrong",
      "start over",
      "new backup password",
      "change backup password",
      "change storage keys",
    ],
    body: [
      { h: "See it again" },
      {
        steps: [
          "Go to [Destinations](/backups/destinations) and choose **Show password** next to the destination.",
          "Enter your panel password when asked.",
          "Choose **Download** and keep the file somewhere outside this server, such as your computer or a password manager.",
        ],
      },
      {
        warn: "If this server is lost and no copy of the password was kept, nobody can open those backups. That is what the encryption is for, so keep a copy.",
      },
      { h: "When the destination already holds backups" },
      {
        p: "Adding a destination where the panel has stored backups before, for example after removing it, says it **already holds backups from the panel**. New backups are not started on top of them. Choose one:",
      },
      {
        list: [
          "**Use the old backups**: tick **This destination already holds backups from the panel** and enter their repository password.",
          "**Start fresh**: choose another folder (or another path in the bucket or on the SFTP server) for the new backups.",
        ],
      },
      {
        p: "To start fresh in the same folder of this server instead, delete the old backups first in the [Terminal](/terminal), then add the destination again:",
      },
      { code: "rm -rf /var/backups/skpanel" },
      { warn: "This deletes the old backups in that folder for good. Do it only if you will never need them." },
      { h: "Start over with a new password" },
      {
        p: "The password cannot be changed in place. To use a new one:",
      },
      {
        steps: [
          "In [Plans](/backups), delete the plans that use the destination, or point them to another one.",
          "In [Destinations](/backups/destinations), choose **Remove**. The backups stored there are kept.",
          "Add the destination again with a new folder or path. The panel makes a new password.",
          "Create the plans again.",
        ],
      },
      {
        tip: "New keys for your storage (for example a new access key at the provider)? Follow the same steps, but in step 3 keep the same folder or path, tick that it already holds backups and enter the old repository password, so the old backups stay in use.",
      },
    ],
    related: ["backup-destination", "disaster-recovery", "locked-out"],
  },
  {
    id: "backup-plan",
    title: "Schedule backups with a plan",
    category: "Backups",
    admin: true,
    summary: "Back up websites automatically every day or week, and keep a sensible number of copies.",
    keywords: [
      "backup plan",
      "schedule backup",
      "daily backup",
      "automatic backup",
      "retention",
      "keep",
      "how many backups",
    ],
    body: [
      {
        steps: [
          "Go to [Backups](/backups) and choose **New plan**.",
          "Pick the **Destination** and which websites: **Every website** (new sites are included automatically) or **Chosen websites**.",
          "Choose **How often** (**Every day** or **Once a week**) and the hour. Pick a quiet time such as the early morning.",
          "Choose how many to keep: for example 7 daily, 4 weekly and 6 monthly snapshots. Older ones are removed automatically.",
          "Leave **Also back up the panel's own settings** ticked so the server can be rebuilt.",
          "Save. **Run now** makes the first backup straight away.",
        ],
      },
      {
        p: "Each week the panel also checks a part of the stored data, to catch damaged backups early. The Overview page warns you if a backup fails.",
      },
    ],
    related: ["backup-now", "restore-website"],
  },
  {
    id: "backup-now",
    title: "Back up a website now",
    category: "Backups",
    summary: "Make an extra backup before an update or a big change.",
    keywords: ["back up now", "manual backup", "backup before update", "snapshot now"],
    body: [
      {
        steps: [
          "Open the website and go to its **Backups** tab.",
          "Pick the **Destination** and choose **Back up now**.",
          "Wait for it to finish; the new snapshot appears in the list.",
        ],
      },
      {
        tip: "Making a backup before updating WordPress, plugins or PHP takes a minute and can save hours.",
      },
    ],
    related: ["restore-website", "wp-updates"],
  },
  {
    id: "restore-website",
    title: "Restore a website from a backup",
    category: "Backups",
    summary: "Put a whole website, or just its databases, back the way it was.",
    keywords: [
      "restore",
      "restore website",
      "roll back",
      "undo",
      "go back",
      "recover site",
      "hacked restore",
      "broken site",
    ],
    body: [
      {
        steps: [
          "Open the website and go to its **Backups** tab.",
          "Pick the snapshot from before the problem started, and choose restore.",
          "Under **What to restore**, choose the files, the databases or both.",
          "Tick that you understand newer files and changes will be replaced, then confirm. The panel may ask for your password.",
        ],
      },
      {
        p: "Before restoring, the panel makes a **safety backup** of the website as it is now. If the restore was a mistake, restore that safety backup to undo it.",
      },
      {
        tip: "Only restoring a database (for example after a bad plugin update) leaves files alone, and the other way round.",
      },
    ],
    related: ["restore-files", "backup-now"],
  },
  {
    id: "restore-files",
    title: "Restore single files or folders",
    category: "Backups",
    summary: "Bring back a deleted or broken file without touching the rest of the site.",
    keywords: ["restore file", "deleted file", "recover file", "single file", "folder restore", "accidentally deleted"],
    body: [
      {
        steps: [
          "Open the website's **Backups** tab and choose the snapshot.",
          "Browse into the folder and tick the files or folders you want back.",
          "Restore them. Only the items you chose are replaced; everything else stays as it is.",
        ],
      },
    ],
    related: ["restore-website"],
  },
  {
    id: "disaster-recovery",
    title: "If the whole server is lost",
    category: "Backups",
    admin: true,
    summary: "How to bring your websites back on a new server from an offsite backup.",
    keywords: ["disaster", "server lost", "server died", "migrate server", "new server", "rebuild", "recovery"],
    body: [
      {
        p: "This works when backups went to S3 or SFTP storage (not only this server) and you kept the repository password.",
      },
      {
        steps: [
          "Get a new server with the panel and claim it.",
          "Install the web stack (same PHP versions as before).",
          "In [Backups](/backups/destinations), add the same destination and tick that it already holds backups; enter the repository password.",
          "Recreate each website with the same domain, then restore it from its latest snapshot (files and databases).",
          "Point DNS to the new server's IP address and turn on HTTPS.",
        ],
      },
      {
        tip: "SeekaHost support can help with this; send them a support file from the new server.",
      },
    ],
    related: ["backup-destination", "point-domain"],
  },
  {
    id: "security-score",
    title: "The security score",
    category: "Security",
    admin: true,
    summary: "What the score means, and how to raise it with the one-click fixes.",
    keywords: ["security score", "score", "hardening", "checks", "fix", "secure server", "red", "warnings"],
    body: [
      {
        p: "[Security](/security) gives the server a score out of 100 from a list of checks, each worth more or less depending on how much it matters.",
      },
      {
        list: [
          "Red checks are problems; fix them first. They are ordered by importance.",
          "Many checks have a fix button that does it for you, for example turning on the firewall, installing Fail2ban or turning on automatic security updates.",
          "Some checks need a decision from you, for example closing a port or upgrading an old PHP version; the check explains what to do.",
        ],
      },
      {
        p: "Aim for 90 or more. The score updates as soon as a fix is applied.",
      },
    ],
    related: ["firewall", "fail2ban", "system-updates"],
  },
  {
    id: "firewall",
    title: "The firewall",
    category: "Security",
    admin: true,
    summary: "Close every port except the ones you need, without risk of locking yourself out.",
    keywords: ["firewall", "ufw", "port", "open port", "close port", "block ip", "allow ip", "iptables"],
    body: [
      {
        p: "A firewall decides which network ports anyone on the internet can reach. With it on, only the services you choose are reachable.",
      },
      {
        steps: [
          "Go to [Security → Firewall](/security/firewall).",
          "Choose **Turn on**. The panel first adds the rules you need to keep your access (SSH and the panel itself).",
          "Add more rules with **Add a rule**: choose **Allow**, **Allow, rate-limited** or **Block**, a port or preset (for example **Websites (80, 443)**), the protocol and who it applies to (**Anywhere** or one address or network).",
        ],
      },
      { h: "You cannot lock yourself out by mistake" },
      {
        p: "A change that could cut off your connection must be confirmed within 60 seconds. If it cut you off, you cannot confirm it, so it is undone automatically.",
      },
      {
        tip: "To block one attacker's address, add a **Block** rule for that address. Blocks come before every allow, so they always win; confirm the change within the time shown or it undoes itself. Fail2ban blocks password guessers automatically.",
      },
    ],
    related: ["fail2ban", "panel-unreachable"],
  },
  {
    id: "fail2ban",
    title: "Blocking password guessers (Fail2ban)",
    category: "Security",
    admin: true,
    summary: "Automatically block addresses that keep failing to log in, and unblock someone by mistake.",
    keywords: [
      "fail2ban",
      "brute force",
      "banned",
      "blocked",
      "unban",
      "whitelist",
      "password guessing",
      "attack",
      "jail",
    ],
    body: [
      {
        p: "Fail2ban watches logins to SSH, this panel and WordPress. When one address fails too often, it is blocked at the firewall for a while.",
      },
      {
        list: [
          "[Security → Fail2ban](/security/fail2ban) shows each watched service, who is banned now and how many failures were seen.",
          "Unban an address from the list if it was someone you know.",
          "**Settings**: the **Ban time**, the **Counting window** and the **Failed attempts before a ban**.",
          "**Never ban**: addresses that are never blocked, such as your office's fixed IP address.",
        ],
      },
      {
        tip: "Locked yourself out after mistyping your password? Wait for the ban time to pass, or connect from another network and unban your address.",
      },
    ],
    related: ["firewall", "locked-out"],
  },
  {
    id: "ssh-settings",
    title: "SSH settings for the server",
    category: "Security",
    admin: true,
    summary: "Change the SSH port and how root and other accounts may log in.",
    keywords: ["ssh", "ssh port", "root login", "password login", "disable root", "key only", "change port", "sshd"],
    body: [
      {
        p: "[Security → SSH](/security/ssh) controls SSH for the whole server (not the website logins).",
      },
      {
        list: [
          "**Port**: the port SSH listens on. The firewall is updated to match.",
          "**Root can log in with**: **Key only (recommended)**, **Password or key**, or **Not allowed**.",
          "**Password login for other accounts**: **Keys only (recommended)** or allowed.",
          "**Who is connected** shows the current SSH sessions.",
        ],
      },
      {
        warn: "Before switching root to keys only, add your SSH key for root and check that it works. The panel refuses changes that would lock everyone out unless you confirm you have another way in, such as the VNC console of your VPS.",
      },
    ],
    related: ["ssh-keys", "firewall", "locked-out"],
  },
  {
    id: "malware-scan",
    title: "Scan for malware",
    category: "Security",
    admin: true,
    summary: "Look for hacked files and backdoors in your websites, by hand or every night.",
    keywords: ["malware", "virus", "scan", "clamav", "hacked", "backdoor", "infected", "webshell", "suspicious"],
    body: [
      {
        steps: [
          "Go to [Security → Malware](/security/malware). If the scanner is not installed yet, choose to install it.",
          "Under **Scan for malware**, choose **What to scan** (**Every website** or one website) and start the scan.",
          "Results appear under **Findings**.",
        ],
      },
      {
        list: [
          "**Nightly scan**: tick **Scan every website each night**. It runs at low priority so visitors do not notice.",
          "**Recently changed PHP files** lists PHP files changed in the last few days. Changes nobody made are a common sign of a break-in.",
        ],
      },
    ],
    related: ["malware-findings", "wp-security-check"],
  },
  {
    id: "malware-findings",
    title: "What to do with a malware finding",
    category: "Security",
    admin: true,
    summary: "Quarantine, delete or ignore a suspicious file, and restore one if it was a mistake.",
    keywords: ["quarantine", "finding", "infected file", "delete malware", "false positive", "restore file", "ignore"],
    body: [
      {
        list: [
          "**Quarantine** (recommended): the file is moved out of the website into a safe place. If the site breaks, you can **Restore** it.",
          "**Delete**: the file is removed for good. Only do this if you are sure.",
          "**Ignore**: later scans do not report this file again unless it changes. Use it for files you know are safe (false positives).",
        ],
      },
      {
        p: "After dealing with a finding, find out how it got in: update WordPress and plugins, change passwords and check other sites on the server.",
      },
      {
        warn: "Restoring a quarantined file puts it back exactly as it was. Only do this if you are sure it is safe.",
      },
    ],
    related: ["malware-scan", "wp-updates"],
  },
  {
    id: "system-updates",
    title: "Server updates (security fixes for the system)",
    category: "Security",
    admin: true,
    summary: "Keep the operating system patched automatically, and install waiting updates.",
    keywords: [
      "updates",
      "ubuntu updates",
      "security updates",
      "apt",
      "patches",
      "unattended upgrades",
      "reboot",
      "restart required",
      "grub",
      "dpkg",
      "update stuck",
      "finish in terminal",
    ],
    body: [
      {
        p: "Your server's operating system (for example Ubuntu) regularly releases fixes for security problems. The security score shows how many are waiting.",
      },
      {
        list: [
          "Use the fix button to turn on automatic security updates. They install every day by themselves.",
          "Use the install button to install all waiting updates now.",
          "Some updates (such as a new kernel) need a restart. The score tells you when; restart the server from your VPS control panel at a quiet time.",
        ],
      },
      { h: "What the panel checks" },
      {
        list: [
          "Before installing, it makes sure there is enough free space, including the small boot area, and finishes any update that was cut off earlier.",
          "It keeps the disk GRUB starts the server from right, so a new GRUB never stops to ask which disk to use.",
          "Settings files you changed yourself, such as the SSH settings, are kept.",
          "After installing, it checks that every update finished and that your web server, PHP, databases and apps are running again.",
        ],
      },
      { h: "When an update stops at a question" },
      {
        p: "Rarely, an update asks something only you can answer. The security score then shows **No update is stuck** as failed. Use **Finish in terminal**: the update goes on from where it stopped and shows the question. Closing the page does not stop it; open it again to see where it is.",
      },
      {
        tip: "These are updates for the operating system. The panel's own updates are on the [Updates](/updates) page.",
      },
    ],
    related: ["security-score", "panel-updates"],
  },
];
