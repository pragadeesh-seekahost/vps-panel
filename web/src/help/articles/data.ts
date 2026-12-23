import type { Article } from "../types";

export const data: Article[] = [
  {
    id: "db-create",
    title: "Create a database",
    category: "Databases",
    summary: "Make a MariaDB database (and a user for it) for an app such as WordPress or Laravel.",
    keywords: ["database", "mysql", "mariadb", "create database", "new database", "db", "sql"],
    body: [
      {
        steps: [
          "Open the website and go to the **Databases** tab.",
          "Choose **New database** and type a name. Every name starts with the site's ID (shown in front of the box) so databases of different sites never clash.",
          "Leave the option on to create a user with the same name at the same time.",
          "Copy the database name, user name and password it shows. The password is shown only once.",
        ],
      },
      {
        p: "Your app connects with host `localhost`, that database name, user and password.",
      },
      {
        tip: "WordPress installs from the panel create their own database; you do not need to do this for them.",
      },
    ],
    related: ["db-users", "db-connect-app", "phpmyadmin"],
  },
  {
    id: "db-postgres",
    title: "Use a PostgreSQL database",
    category: "Databases",
    summary: "Add PostgreSQL to the server and give a site its own PostgreSQL databases and users.",
    keywords: ["postgresql", "postgres", "psql", "pg_dump", "django", "rails", "database"],
    body: [
      {
        steps: [
          "On the **Websites** page, under **Web stack**, choose **PostgreSQL** to install it (once per server). It answers on this server only.",
          "Open the website, go to the **Databases** tab and switch to **PostgreSQL** at the top.",
          "Choose **New database**; a user with the same name is made with it. Copy the password: it is shown only once.",
        ],
      },
      {
        p: "Your app connects with host `127.0.0.1`, port `5432`, that database name, user and password.",
      },
      {
        list: [
          "Every user you give a database shares its tables: what one creates, the others can use.",
          "Other websites on the server cannot connect to this site's databases.",
          "Imports take a `.sql` or `.sql.gz` file. Dumps made with `pg_dump --no-owner --no-privileges` load best; that is what **Export** makes.",
          "Backups of the site include its PostgreSQL databases, and you can restore them on their own.",
        ],
      },
    ],
    related: ["db-create", "db-users", "db-import"],
  },
  {
    id: "db-users",
    title: "Database users and passwords",
    category: "Databases",
    summary: "Create users, choose which databases they can use, and reset their passwords.",
    keywords: [
      "database user",
      "db user",
      "grant",
      "privileges",
      "database password",
      "reset database password",
      "access denied",
    ],
    body: [
      {
        p: "Apps sign in to MariaDB with a database user. The **Database users** card on the **Databases** tab lists them.",
      },
      {
        list: [
          "**New user**: create a user and tick the databases it may use.",
          "**Access**: change which databases a user may use.",
          "**New password**: give a user a new password. Apps that use the old one stop working until you update their settings (for WordPress, `wp-config.php`).",
          "Deleting a user keeps the databases themselves.",
        ],
      },
      {
        tip: "Use one user per app. If one app leaks its password, the others stay safe.",
      },
    ],
    related: ["db-create", "db-connect-app"],
  },
  {
    id: "db-connect-app",
    title: "Connect an app to its database",
    category: "Databases",
    summary: "The four settings every app needs: host, database name, user and password.",
    keywords: [
      "connect database",
      "db host",
      "localhost",
      "wp-config",
      ".env",
      "laravel database",
      "database connection error",
      "error establishing",
    ],
    body: [
      {
        list: [
          "**Host**: `localhost`",
          "**Port**: `3306` (most apps use it without asking)",
          "**Database name** and **user**: as shown on the **Databases** tab, including the site prefix.",
          "**Password**: the one shown when you created the user (use **New password** if you lost it).",
        ],
      },
      { h: "Examples" },
      {
        code: "WordPress (wp-config.php):\ndefine('DB_NAME', 'shop_wp');\ndefine('DB_USER', 'shop_wp');\ndefine('DB_PASSWORD', '…');\ndefine('DB_HOST', 'localhost');",
      },
      {
        code: "Laravel (.env):\nDB_HOST=localhost\nDB_DATABASE=shop_app\nDB_USERNAME=shop_app\nDB_PASSWORD=…",
      },
      {
        warn: "Databases only accept connections from this server. Apps running elsewhere cannot connect directly; this keeps them safe from the internet.",
      },
    ],
    related: ["db-users", "db-error"],
  },
  {
    id: "db-import",
    title: "Import a database (.sql file)",
    category: "Databases",
    summary: "Load a database dump from another host or a backup into a database here.",
    keywords: ["import", "restore database", "sql file", "sql.gz", "upload database", "migrate database", "dump"],
    body: [
      {
        steps: [
          "Create an empty database first (or pick an existing one; the import adds to it).",
          "On the **Databases** tab, choose **Import** next to the database.",
          "Choose your `.sql` or `.sql.gz` file and start. Big files can take a while.",
        ],
      },
      {
        list: [
          "Files up to 8 GB are accepted. Compressed `.sql.gz` files upload faster.",
          "The import can only touch that one database, even if the file mentions others.",
          "For very large imports, phpMyAdmin is not needed: this is faster.",
        ],
      },
      {
        warn: "If the file contains tables that already exist, it may replace them. Export the database first if you are unsure.",
      },
    ],
    related: ["db-export", "db-create"],
  },
  {
    id: "db-export",
    title: "Export (download) a database",
    category: "Databases",
    summary: "Download a compressed copy of a database to keep or move elsewhere.",
    keywords: ["export", "download database", "backup database", "dump", "sql.gz", "mysqldump", "move site"],
    body: [
      {
        p: "On the **Databases** tab, choose **Export** next to the database. Your browser downloads a `.sql.gz` file you can import here or on any other host.",
      },
      {
        tip: "For regular copies, set up [scheduled backups](/backups) instead: they include databases automatically.",
      },
    ],
    related: ["db-import", "backup-plan"],
  },
  {
    id: "phpmyadmin",
    title: "phpMyAdmin: browse and edit databases",
    category: "Databases",
    summary: "Open phpMyAdmin already signed in, with access to only this website's databases.",
    keywords: ["phpmyadmin", "pma", "browse tables", "edit rows", "run sql", "query", "database manager", "adminer"],
    body: [
      {
        p: "phpMyAdmin is a database manager in your browser: see tables, edit rows, run SQL, import and export.",
      },
      { h: "First time (owners and admins)" },
      {
        p: "On any website's **Databases** tab, choose **Set up phpMyAdmin** once. The panel downloads the official release, checks its fingerprint and runs it in its own locked-down PHP.",
      },
      { h: "Open it" },
      {
        list: [
          "**Open phpMyAdmin** opens it in a new tab, already signed in.",
          "**Browse** next to a database opens phpMyAdmin straight on that database.",
        ],
      },
      {
        p: "You never type a password: the panel creates a temporary login that can reach only this website's databases. It is removed when you sign out of phpMyAdmin or the panel, and expires on its own.",
      },
      {
        tip: "If it says it needs a repair (for example after removing a PHP version), choose **Repair phpMyAdmin**. It runs on PHP 8.1 to 8.4: on Ubuntu 26.04, which comes with PHP 8.5, it can be set up once one of those versions is published for it.",
      },
    ],
    related: ["db-import", "db-export"],
  },
  {
    id: "cron-create",
    title: "Run a task on a schedule (cron jobs)",
    category: "Cron jobs",
    summary: "Run a command every few minutes, hourly, daily or monthly, as the website's user.",
    keywords: [
      "cron",
      "cron job",
      "schedule",
      "scheduled task",
      "every minute",
      "wp-cron",
      "laravel scheduler",
      "automate",
      "crontab",
    ],
    body: [
      {
        steps: [
          "Open the website and go to the **Cron jobs** tab.",
          "Choose **New job**.",
          "Pick a preset (for example **WordPress cron** or **Laravel scheduler**) or type your own **Command**.",
          "Choose the **Schedule**: a preset like **Every 5 minutes** or **Daily at 03:00**, or your own cron expression. The panel shows in plain words when it will run.",
          "Save. Use **Run now** to try it straight away and see its output.",
        ],
      },
      {
        p: "Jobs run as the website's user, inside its own folder, never as root. They use the website's own PHP version, or its app's Node.js or Python environment, the same as its terminal.",
      },
    ],
    related: ["cron-schedule", "cron-output"],
  },
  {
    id: "cron-schedule",
    title: "Cron schedule expressions explained",
    category: "Cron jobs",
    summary: "How to read and write the five fields of a schedule like */5 * * * *.",
    keywords: [
      "cron expression",
      "cron syntax",
      "asterisk",
      "*/5",
      "minute hour day month weekday",
      "every hour",
      "every day",
    ],
    body: [
      {
        p: 'A schedule has five fields, separated by spaces: **minute**, **hour**, **day of month**, **month**, **day of week**. A `*` means "every".',
      },
      {
        code: "*/5 * * * *     every 5 minutes\n0 * * * *       every hour, on the hour\n0 3 * * *       every day at 03:00\n30 2 * * 1      every Monday at 02:30\n0 4 1 * *       on the 1st of every month at 04:00",
      },
      {
        p: "Times use the server's time zone. The panel shows your schedule in plain words before you save, so you can check it.",
      },
      {
        tip: "Avoid running heavy jobs every minute. Every 5 or 15 minutes is enough for most tasks.",
      },
    ],
    related: ["cron-create"],
  },
  {
    id: "cron-output",
    title: "See what a cron job did",
    category: "Cron jobs",
    summary: "Check a job's last output, or run it now to test it.",
    keywords: ["cron output", "cron log", "cron not running", "run now", "cron failed", "last run"],
    body: [
      {
        list: [
          "**Run now** runs the job immediately and shows its output and exit code.",
          "**Last output** shows what the job printed the last time it ran on schedule.",
          "Switch a job off with its **On** switch without deleting it.",
        ],
      },
      {
        tip: "If a job works with Run now but not on schedule, check the schedule expression and use full paths in the command (for example `/usr/bin/php`).",
      },
    ],
    related: ["cron-create", "cron-schedule"],
  },
  {
    id: "terminal-website",
    title: "Use the terminal in the browser (a website)",
    category: "SSH & SFTP",
    summary: "Type commands as the website's own user, without SSH keys or extra programs.",
    keywords: [
      "terminal",
      "command line",
      "shell",
      "console",
      "bash",
      "web terminal",
      "wp-cli",
      "composer",
      "git",
      "run command",
      "cmd",
    ],
    body: [
      {
        steps: [
          "Open the website and go to the **Terminal** tab. It connects straight away.",
          "Type commands and press Enter. For example `wp plugin list`, `git pull`, `composer install` or `php -v`.",
          "Type `exit` when you are done, or just leave the page.",
        ],
      },
      {
        list: [
          "It runs as the website's own user and starts in its home folder; the website's files are in `public` (`cd public`).",
          "`php` is the website's own PHP version. For a Node.js or Python app, `node`, `npm`, `python` and `pip` are the app's.",
          "It cannot see or change other websites or the server's system files.",
          "`wp` (WP-CLI) is ready to use for WordPress sites, for example `cd public && wp plugin update --all`.",
          "`composer` is ready for PHP sites, for example `cd public && composer install --no-dev`. Like `wp`, it also works in cron jobs.",
          "It closes by itself after 30 minutes without typing. Choose **Reconnect** to start a new one.",
          "Site managers can use it for their websites; viewers cannot.",
        ],
      },
      {
        tip: "To copy, select text and right-click → Copy. To paste, press Ctrl+V or right-click → Paste. Opening and closing the terminal is recorded in the activity log.",
      },
    ],
    related: ["terminal-root", "login-access", "cron-create"],
  },
  {
    id: "sftp-connect",
    title: "Connect with SFTP (FileZilla or WinSCP)",
    category: "SSH & SFTP",
    summary: "Upload and download a website's files with a desktop program.",
    keywords: ["sftp", "ftp", "filezilla", "winscp", "cyberduck", "connect", "upload files", "file transfer"],
    body: [
      {
        steps: [
          "Open the website and go to the **SSH & SFTP** tab.",
          "Under **Login access**, choose **SFTP only** and save.",
          "Add your computer's SSH key under **SSH keys** (see the guide on SSH keys), or tick **Also allow logging in with a password** and choose **New password**.",
          "In FileZilla or WinSCP, create a connection with the details shown under **Connection details**: protocol **SFTP**, the server address, the port and the user name.",
          "Connect. You start in the site's **public** folder and cannot see other websites.",
        ],
      },
      {
        warn: "Plain FTP is not offered because it sends passwords unencrypted. SFTP works with the same programs.",
      },
    ],
    related: ["ssh-keys", "login-access", "files-basics"],
  },
  {
    id: "ssh-keys",
    title: "SSH keys: create one and add it",
    category: "SSH & SFTP",
    summary: "Log in without a password using a key pair from your computer.",
    keywords: [
      "ssh key",
      "public key",
      "private key",
      "id_ed25519",
      "ssh-keygen",
      "putty",
      "puttygen",
      "key pair",
      "pub",
    ],
    body: [
      {
        p: "A key pair has two parts: a **private key** that stays on your computer, and a **public key** (the `.pub` file) you give to the server. It is safer than a password.",
      },
      { h: "Create a key" },
      {
        p: "On Windows 10/11, macOS or Linux, open a terminal (PowerShell on Windows) and run:",
      },
      { code: "ssh-keygen -t ed25519" },
      {
        p: "Press Enter to accept the file name, and optionally set a passphrase. Your public key is now in `id_ed25519.pub` in the `.ssh` folder of your user folder.",
      },
      { h: "Add it to a website" },
      {
        steps: [
          "Open the website, go to **SSH & SFTP** and choose **Add key**.",
          'Give it a **Name** (for example "My laptop") and paste the whole contents of the `.pub` file into **Public key**.',
          "Save. That computer can now log in as the site.",
        ],
      },
      {
        warn: "Never share or upload the private key (the file without `.pub`). Deleting a key on this tab stops that computer from logging in at once.",
      },
    ],
    related: ["sftp-connect", "login-access"],
  },
  {
    id: "login-access",
    title: "Login access: no access, SFTP only or SSH shell",
    category: "SSH & SFTP",
    summary: "Choose whether people can log in as a website, and what they can do.",
    keywords: [
      "ssh access",
      "shell",
      "terminal",
      "sftp only",
      "no access",
      "command line",
      "git",
      "composer",
      "wp-cli",
    ],
    body: [
      {
        list: [
          "**No access**: nobody can log in as this website. Keys are kept but unused.",
          "**SFTP only**: files only, with FileZilla or WinSCP. Locked to the site's own folder.",
          "**SSH shell**: a command line as the website's user, for git, Composer or WP-CLI. It still cannot read other websites.",
        ],
      },
      {
        p: "Pick one under **Login access** on the **SSH & SFTP** tab and save. People need an SSH key or a password to log in.",
      },
      {
        tip: "Give SSH shell only to people who need commands. SFTP only is enough for uploading files.",
      },
    ],
    related: ["sftp-connect", "ssh-keys"],
  },
];
