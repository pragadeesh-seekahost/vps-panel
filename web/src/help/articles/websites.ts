import type { Article } from "../types";

export const websites: Article[] = [
  {
    id: "web-stack",
    title: "Set up the web server (Nginx, PHP and MariaDB)",
    category: "Websites",
    admin: true,
    summary: "Install the software your websites run on before adding the first site.",
    keywords: ["install", "nginx", "php", "mariadb", "mysql", "web server", "stack", "software", "php version install"],
    body: [
      {
        p: "Websites need three pieces of software: **Nginx** (the web server that answers visitors), **PHP** (runs WordPress, Laravel and other PHP apps) and **MariaDB** (stores databases). The panel installs and configures them for you.",
      },
      {
        steps: [
          "Open [Websites](/sites). If nothing is installed yet you will see **Set up the web server**.",
          "Pick what the server will host: **WordPress and PHP sites** (recommended), **Apps only** for Node.js, Python and static sites, or **Everything**.",
          "To choose other PHP versions or databases, open **Change versions and databases**. Then choose **Install web server**.",
          "Wait a few minutes while the panel installs everything. You can watch the progress.",
          "To add more PHP versions later, use the PHP buttons in the **Web stack** card.",
        ],
      },
      {
        tip: "You can install several PHP versions side by side; each website chooses its own.",
      },
    ],
    related: ["add-website", "php-version"],
  },
  {
    id: "add-website",
    title: "Add a website",
    category: "Websites",
    admin: true,
    summary: "Create a site for your domain; it is ready to receive files or WordPress in seconds.",
    keywords: ["new site", "create site", "add site", "domain", "website", "host", "new website", "add domain"],
    body: [
      {
        steps: [
          "Open [Websites](/sites) and choose **Add site**.",
          "Type the **Domain**, for example `example.com` (without `http://` or `www`).",
          "Pick the **Site type**: **PHP** for WordPress, Laravel or any PHP app, **Static HTML** for plain HTML files, or **Node.js app** / **Python app** for your own program ([see how](#app-create)).",
          "Pick the **PHP version** (the newest is usually right).",
          "Choose the **www address**: whether visitors land on `example.com` or `www.example.com` (the other redirects), or only `example.com`.",
          "Add **Extra domains** if other names should show the same site, one per line.",
          'Choose **Add site**. In a few seconds the site shows a "Your site is ready" page.',
        ],
      },
      {
        p: "Next, point your domain at the server so visitors can reach it, then turn on HTTPS.",
      },
      {
        tip: "Each website gets its own system user (named after the site), its own files folder and its own PHP, so websites cannot touch each other.",
      },
    ],
    related: ["point-domain", "https-free", "wp-install", "files-upload"],
  },
  {
    id: "point-domain",
    title: "Point your domain to this server (DNS)",
    category: "Websites",
    summary: "Create an A record at your domain company so the domain opens your site here.",
    keywords: [
      "dns",
      "a record",
      "aaaa",
      "nameserver",
      "domain not working",
      "point domain",
      "ip address",
      "propagation",
      "godaddy",
      "namecheap",
      "cloudflare",
    ],
    body: [
      {
        p: "A domain name works like a phone book entry: DNS tells browsers which server's address to go to. You set it where you bought the domain (GoDaddy, Namecheap, Cloudflare and so on), not in this panel.",
      },
      {
        steps: [
          "Find your server's IP address: it is the address in your SeekaHost client area, and the numbers you type to open this panel (for example `203.0.113.10`).",
          "Sign in to the company where you bought the domain and open its **DNS** settings.",
          "Add (or change) an **A record**: name `@` (meaning the domain itself), value your server's IP address.",
          "Add another **A record** with name `www` and the same IP address.",
          "If your server has an IPv6 address, add **AAAA records** for `@` and `www` with that address too.",
          "Save, then wait. Most changes work within minutes; some take a few hours.",
        ],
      },
      {
        p: 'When the domain opens the "Your site is ready" page (or your own site), DNS is working and you can turn on HTTPS.',
      },
      {
        warn: "Remove any old A or AAAA records for the same names that point elsewhere, or some visitors will reach the old server.",
      },
      {
        tip: 'Using Cloudflare? Set the records to "DNS only" (grey cloud) until HTTPS is working here, then you can turn the proxy on.',
      },
    ],
    related: ["https-free", "site-not-loading"],
  },
  {
    id: "www-and-extra-domains",
    title: "www address and extra domains",
    category: "Websites",
    summary: "Choose between example.com and www.example.com, and show the same site on other names.",
    keywords: [
      "www",
      "redirect",
      "alias",
      "aliases",
      "extra domain",
      "parked domain",
      "second domain",
      "apex",
      "subdomain",
    ],
    body: [
      { p: "Open the website and find the **Settings** card." },
      {
        list: [
          "**www address**: pick where visitors end up. The other address redirects there, so search engines see one site. Choose **Only example.com** if you never want `www`.",
          "**Extra domains**: other names that show the same site, one per line, for example an old domain or a country domain.",
        ],
      },
      {
        p: "Save, then make sure each new name has DNS records pointing here.",
      },
      {
        warn: "New names are only covered by HTTPS once their certificate includes them. After their DNS points here, renew the certificate from the **HTTPS** card.",
      },
    ],
    related: ["point-domain", "https-free"],
  },
  {
    id: "https-free",
    title: "Turn on HTTPS (free SSL certificate)",
    category: "Websites",
    summary: "Get a free Let's Encrypt certificate so your site shows the padlock; it renews by itself.",
    keywords: [
      "ssl",
      "https",
      "certificate",
      "lets encrypt",
      "let's encrypt",
      "padlock",
      "secure",
      "tls",
      "not secure",
    ],
    body: [
      {
        p: "HTTPS encrypts the connection between visitors and your site and shows the padlock in the browser. The panel gets free certificates from Let's Encrypt and renews them automatically before they expire.",
      },
      {
        steps: [
          "Make sure the domain (and `www`, if you use it) already opens your site here. See [Point your domain to this server](#point-domain).",
          "Open the website and, in the **HTTPS** card, choose **Get free certificate**.",
          "Wait about a minute. The card then shows the certificate and its expiry date.",
          "Tick **Always use HTTPS** so visitors typing `http://` are moved to the secure address.",
        ],
      },
      {
        p: "If you use WordPress, also choose **Switch WordPress to HTTPS** on the WordPress tab so its links use `https://`.",
      },
      {
        warn: "If getting the certificate fails, the most common reason is DNS that does not point here yet, or a firewall closing port 80. See [Getting an HTTPS certificate fails](#ssl-fails).",
      },
    ],
    related: ["https-own-cert", "ssl-fails", "wp-switch-https"],
  },
  {
    id: "https-own-cert",
    title: "Use your own SSL certificate",
    category: "Websites",
    summary: "Install a certificate you bought elsewhere, and renew it yourself before it expires.",
    keywords: [
      "custom ssl",
      "upload certificate",
      "own certificate",
      "paid ssl",
      "ev",
      "ov",
      "comodo",
      "sectigo",
      "digicert",
      "ca bundle",
      "private key",
      "crt",
      "pem",
    ],
    body: [
      {
        p: 'If you bought a certificate (for example an organisation-validated one), the company that sold it sends you files: the certificate, sometimes intermediate certificates (a "CA bundle"), and you kept the private key when you created the request.',
      },
      {
        steps: [
          "Open the website and, in the **HTTPS** card, choose **Upload your own**.",
          "Paste or choose the files: **Certificate** (starts with `-----BEGIN CERTIFICATE-----`), **Private key** (starts with `-----BEGIN PRIVATE KEY-----` or `RSA`/`EC PRIVATE KEY`) and, if you have it, the **Intermediate certificates (CA bundle)**.",
          "Choose **Check and install**. The panel checks that the key matches, that the certificate covers the domain and has not expired, and that browsers trust it.",
        ],
      },
      {
        list: [
          "The panel warns if some of the site's names are not covered by the certificate.",
          "A self-signed or private certificate is refused unless you tick that it is self-signed; browsers will then show a warning.",
          "Your own certificate is **not** renewed automatically. Before it expires, buy the renewal and use **Upload renewed certificate**. The panel warns you on the Overview page when it is close.",
          "**Switch to Let's Encrypt** goes back to free, automatic certificates at any time.",
        ],
      },
      { tip: "The private key never leaves your server." },
    ],
    related: ["https-free", "ssl-fails"],
  },
  {
    id: "web-folder",
    title: "Serve a subfolder (Laravel, Symfony)",
    category: "Websites",
    summary: "Show visitors only the public part of an app that keeps its code next to it.",
    keywords: [
      "web folder",
      "document root",
      "docroot",
      "web root",
      "laravel",
      "symfony",
      "public folder",
      "subfolder",
    ],
    body: [
      {
        p: "Some PHP apps, such as Laravel and Symfony, keep their code and settings (like `.env`) next to a folder meant for visitors. Upload the whole app into the website's `public` folder, then tell the panel which part to show.",
      },
      {
        steps: [
          "Open the website and find **Web folder** in the **Settings** card.",
          "Enter the folder inside `public` that visitors should see: `public` for Laravel and Symfony, `webroot` for CakePHP.",
          "Save. Visitors now see `public/public`, and everything else, such as `.env`, cannot be opened from the web.",
        ],
      },
      {
        p: "Leave it empty for WordPress and most other sites. If the folder does not exist yet, visitors see an error page until you upload it; the **Settings** card warns you.",
      },
      {
        tip: "Cron jobs and the terminal still start in `public`, where Laravel's `artisan` is, so `php artisan schedule:run` works as it is.",
      },
    ],
    related: ["php-version", "cron-create"],
  },
  {
    id: "php-version",
    title: "Change a website's PHP version",
    category: "Websites",
    summary: "Move a site to a newer (or older) PHP without downtime.",
    keywords: [
      "php version",
      "upgrade php",
      "php 8.3",
      "php 8.2",
      "php 8.1",
      "php 8.4",
      "php 8.5",
      "change php",
      "end of life",
    ],
    body: [
      {
        steps: [
          "Open the website and find **PHP version** in the **Settings** card.",
          "Pick the version and save. The switch takes effect without downtime.",
          "Open your site and check it still works. If not, switch back.",
        ],
      },
      {
        p: "The website's terminal and cron jobs switch too: `php` there runs the version you picked.",
      },
      {
        p: "Only installed versions are listed. Owners and admins can install more from the **Web stack** card on the [Websites](/sites) page.",
      },
      {
        warn: "Each PHP version gets security fixes for a few years. The panel marks a version **no security fixes** once they end, says when they end in the last six months before, and the security score warns when a site uses an old one. Before upgrading WordPress or another app, update its plugins first; very old plugins may not support new PHP.",
      },
    ],
    related: ["php-settings", "web-stack"],
  },
  {
    id: "php-settings",
    title: "PHP settings: memory, upload size, time limit",
    category: "Websites",
    summary: "Raise a site's memory or upload limit, give long tasks more time, or show errors while fixing a problem.",
    keywords: [
      "php settings",
      "memory limit",
      "upload limit",
      "upload_max_filesize",
      "post_max_size",
      "max execution time",
      "max input vars",
      "display errors",
      "php.ini",
      "timeout",
    ],
    body: [
      {
        p: "Open the website and find the **PHP settings** card. Each website has its own settings.",
      },
      {
        list: [
          "**Memory limit**: how much memory one page load may use. WordPress needs 256 MB or more; big shops or page builders may need 512 MB.",
          "**Max upload size**: the largest file a visitor or admin can upload, for example a theme, plugin or video.",
          "**Max execution time**: how long one request may run before it is stopped. Raise it for slow imports or backups run from inside an app.",
          "**Max input vars**: how many form fields one page may send. Raise it if long WordPress menus or big forms do not save.",
          "**Show PHP errors on the page**: shows errors to visitors. Turn it on only while fixing a problem, then off again.",
        ],
      },
      {
        p: "Choose **Save PHP settings**. The web server's own upload limit and timeouts follow these values, so you do not need to change anything else.",
      },
      {
        tip: "Higher limits are not faster. Raise a limit only when something needs it.",
      },
    ],
    related: ["upload-too-large", "php-version"],
  },
  {
    id: "redirects",
    title: "Redirect an old address to a new one",
    category: "Websites",
    summary: "Send visitors from an old page of your site, such as /old-page, to a new page or another website.",
    keywords: ["redirect", "301", "302", "moved", "forward", "old url", "seo"],
    body: [
      {
        steps: [
          "Open the website and go to the **Redirects** tab.",
          "Choose **Add redirect**.",
          "In **From**, type the path on this site, such as `/old-page`.",
          "In **To**, type a path on this site, such as `/new-page`, or a full address, such as `https://example.com/page`.",
          "Choose **301 permanent** for a page that moved for good (search engines move to the new address), or **302 temporary** for a short time.",
          "Choose **Save redirects**.",
        ],
      },
      {
        list: [
          "The path matches with or without a trailing slash: `/old-page` also covers `/old-page/`.",
          "Only that exact path is redirected, not the pages under it.",
          "The visitor's `?query` is kept, unless the **To** address has its own.",
          "Redirects work on every address of the site, with and without www.",
          "The web server checks the change before it is used; if it is rejected, nothing changes.",
        ],
      },
      {
        tip: "Write a space as `%20` in the **To** address. A path with special letters, such as `/café`, can be typed as it is.",
      },
    ],
    related: ["www-and-extra-domains", "staging-copy", "visitor-stats"],
  },
  {
    id: "visitor-stats",
    title: "See how many people visit a website",
    category: "Websites",
    summary:
      "Visitors, page views, top pages, where visitors came from, their countries and missing pages, without adding any tracking code to your site.",
    keywords: [
      "stats",
      "statistics",
      "analytics",
      "visitors",
      "traffic",
      "page views",
      "referrer",
      "country",
      "404",
      "bandwidth",
    ],
    body: [
      {
        steps: [
          "Open the website and go to the **Stats** tab.",
          "Choose the period: **Today**, **7 days**, **30 days** or **12 months**.",
          "Switch the chart between **Visitors**, **Page views** and **Requests**, and point at a bar to see its numbers.",
        ],
      },
      {
        list: [
          "The numbers come from the site's own web server log, read every few minutes. Nothing is added to your pages, so there is no cookie banner to show for it.",
          "No visitor's address is stored. A visitor is told apart by a code that changes every day and is deleted when the day is over, so a visitor is counted once a day.",
          "**Page views** are pages people opened, not images, scripts or WordPress admin calls.",
          "Search engines, uptime monitors and other bots are counted apart, under **Bots**.",
          "**Came from** lists the other websites that linked to yours. Visitors who typed the address or used a bookmark or an app are not listed.",
          "**Pages not found** lists addresses that answered 404: fix a broken link, or add a redirect for an old page.",
          "Stats are kept for 12 months; daily top lists for 5 weeks, then by month.",
        ],
      },
      {
        tip: "Countries need the free DB-IP country database, which the server downloads once a month. If the server has no internet access, everything else still works.",
      },
    ],
    related: ["redirects", "disk-usage"],
  },
  {
    id: "disk-usage",
    title: "See how much space a website takes",
    category: "Websites",
    summary:
      "The space a website's files, databases and backups take, its largest folders and files, and how it grew over the last year.",
    keywords: ["disk usage", "disk space", "storage", "size", "quota", "largest files", "full disk", "space"],
    body: [
      {
        steps: [
          "Open the website and go to the **Disk usage** tab.",
          "**On this server** is the space the site takes here: its files, its databases and the backups kept on this server. Backups on S3 or SFTP are shown apart, because they do not use this server's disk.",
          "Look at **Largest folders** and **Largest files** to see where the space goes.",
          "Click **Measure now** to measure again after you deleted or uploaded files.",
        ],
      },
      {
        list: [
          "Every website is measured every 6 hours. The **Websites** list shows each site's size.",
          "Sizes are the space used on disk. A file with several names (a hard link) is counted once, and shortcuts (symbolic links) are not followed.",
          "The chart keeps one point a day for a year.",
          "When a website's files and databases grow by more than 1 GB and by half in a day, you get a **Website growing fast** notice on your alert channels.",
          "Backups only store what changed since the last one, so a site's backups are the space its snapshots added.",
        ],
      },
      {
        tip: "Large `.zip` or `.sql` files left in the website folder are often old backups. Download them if you need them, then delete them in the **Files** tab. Old log files and caches are other common causes.",
      },
    ],
    related: ["visitor-stats"],
  },
  {
    id: "staging-copy",
    title: "Try changes on a staging copy",
    category: "Websites",
    summary:
      "Copy a site to a private address such as staging.example.com, try changes there, then push them back to the live site.",
    keywords: ["staging", "test site", "copy", "clone", "duplicate", "push to live", "development"],
    body: [
      {
        p: "A staging copy is a full copy of a PHP or static website: its files and its MariaDB and PostgreSQL databases. It runs as a separate website with its own system user and databases, so a mistake there cannot touch the live site.",
      },
      {
        h: "Make a copy",
      },
      {
        steps: [
          "Point the copy's address (for example `staging.example.com`) at this server in your DNS, like the site's own address. See [Point your domain to this server](#point-domain).",
          "Open the live website. On its **Overview** tab, under **Staging copy**, choose **Create staging copy**.",
          "Keep the suggested address or type another, then choose **Create copy**. The copy opens and shows its progress.",
          "Get a free certificate for the copy on its **Overview** tab if you want HTTPS there.",
        ],
      },
      {
        list: [
          "WordPress is moved to the copy's address and its own database user automatically.",
          "Search engines are asked not to index the copy (a `noindex` header, a closed `robots.txt` and WordPress's own setting).",
          "Other code that names its databases (a `.env` or config file) still names the live ones: change them in the copy's settings and make users on its **Databases** tab.",
          "Cron jobs are not copied, except WordPress's own scheduled tasks.",
        ],
      },
      {
        h: "Push the changes to live",
      },
      {
        steps: [
          "Open the staging copy and choose **Push to live** under **Staging copy**.",
          "Choose **Website files**, **Databases** or both, and where the safety backup of the live site goes.",
          "Tick **I understand** and choose **Push to live**.",
        ],
      },
      {
        list: [
          "A safety backup of the live site is made first; if it fails, nothing is changed. Restore it to undo the push. See [Restore a website](#restore-website).",
          "Each database replaces the live database of the same name. The live site keeps its own `wp-config.php` and database passwords.",
          "WordPress's address and search engine setting are put back to the live site's.",
        ],
      },
      {
        warn: "Pushing databases replaces everything that changed on the live site since the copy was made: orders, comments, sign-ups. For a shop, push files only, or push at a quiet time.",
      },
      {
        tip: "Delete the copy when you are done (Overview → Delete site). The live site cannot be deleted while it has a staging copy.",
      },
    ],
    related: ["add-website", "backups-explained", "restore-website"],
  },
  {
    id: "delete-website",
    title: "Delete a website",
    category: "Websites",
    admin: true,
    summary: "Remove a site with all its files, databases, users and certificate.",
    keywords: ["delete site", "remove site", "remove website", "close site", "delete domain"],
    body: [
      {
        warn: "Deleting a website removes its files, databases, database users, cron jobs, SSH keys and certificate. It cannot be undone. Make a backup first if you might need anything.",
      },
      {
        steps: [
          "Open the website and choose **Delete site…** at the bottom of the page.",
          "Type the domain to confirm. The panel may ask for your password.",
          "The site is removed in the background; it disappears from the list when done.",
        ],
      },
      {
        tip: "Backups of the site are not deleted. You can still restore files or databases from them later.",
      },
    ],
    related: ["backup-now", "restore-website"],
  },
  {
    id: "site-change-failed",
    title: '"The last change did not complete"',
    category: "Websites",
    summary: "What it means when a website shows an error state, and how to fix it.",
    keywords: ["error", "failed", "did not complete", "try again", "site error", "change failed", "stuck"],
    body: [
      {
        p: "Every change to a website (creating it, changing PHP, renewing HTTPS) runs as a background job. If one fails, the website page shows **The last change did not complete** with the reason, and the site keeps its previous working configuration.",
      },
      {
        steps: [
          "Read the message: it usually says what went wrong (for example a domain that does not point here, or a PHP version that is not installed).",
          "Fix the cause, then choose **Try again**.",
          "Open **Recent changes** on the website page to see the details of each job.",
        ],
      },
      {
        tip: "If you cannot tell what is wrong, download a support file from the Overview page and send it to SeekaHost support.",
      },
    ],
    related: ["support-file", "ssl-fails"],
  },
];
