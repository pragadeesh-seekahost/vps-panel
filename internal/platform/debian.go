package platform

func debianBase() Profile {
	return Profile{
		Family: FamilyDebian,
		PHP: PHP{
			SocketDir: "/run/php",
			SharedDir: "/usr/share/php",
			confRoot:  "/etc/php",
			unit:      "php%s-fpm",
			binary:    "/usr/sbin/php-fpm%s",
			cli:       "/usr/bin/php%s",
			pkg:       "php%s-%s",
			extensions: []string{"fpm", "cli", "common", "mysql", "curl", "gd", "mbstring", "xml", "zip",
				"intl", "bcmath", "opcache", "readline", "pgsql", "sqlite3"},
		},
		Web: WebServer{
			User: "www-data", Group: "www-data",
			Binary:      "/usr/sbin/nginx",
			PIDFile:     "/run/nginx.pid",
			StockSite:   "/etc/nginx/sites-enabled/default",
			LogsRotated: true,
		},
		Database: Database{
			TuningFile: "/etc/mysql/mariadb.conf.d/90-skpanel.cnf",
			Client:     "/usr/bin/mariadb",
			DataDir:    "/var/lib/mysql",
		},
		SSH: SSH{
			Daemon:     "/usr/sbin/sshd",
			DropInDir:  "/etc/ssh/sshd_config.d",
			RuntimeDir: "/run/sshd",
			NoLogin:    "/usr/sbin/nologin",
		},
		Services: Services{
			WebServer:  "nginx",
			Database:   "mariadb",
			SSH:        "ssh",
			Cron:       "cron",
			Fail2ban:   "fail2ban",
			Redis:      "redis-server",
			ClamDaemon: "clamav-daemon",
			FreshClam:  "clamav-freshclam",
			Mail:       "postfix",
		},
		Firewall:     "ufw",
		LogrotateDir: "/etc/logrotate.d",
		packages: map[Component][]string{
			CompNginx:       {"nginx"},
			CompMariaDB:     {"mariadb-server", "mariadb-client"},
			CompPythonApps:  {"python3", "python3-venv", "python3-pip", "python3-dev"},
			CompFirewall:    {"ufw"},
			CompFail2ban:    {"fail2ban", "python3-systemd", "whois"},
			CompClamAV:      {"clamav", "clamav-freshclam"},
			CompAutoUpdates: {"unattended-upgrades"},
			CompOpenSSH:     {"openssh-server"},
			CompAppGuard:    {"nftables"},
			CompPostgreSQL:  {"postgresql"},
			// SASL PLAIN and LOGIN, which email services sign in with, are in libsasl2-modules,
			// a recommendation apt would skip.
			CompMailRelay: {"postfix", "libsasl2-modules", "ca-certificates"},
		},
		preseed: map[Component][]string{
			CompMailRelay: {"postfix postfix/main_mailer_type select No configuration"},
		},
	}
}

func ubuntu(version, name, nativePHP, postgres string) Profile {
	p := debianBase()
	p.Key = "ubuntu-" + version
	p.Name = name
	p.PHP.Native = nativePHP
	p.Postgres = PostgreSQL{Version: postgres}
	p.Services.PostgreSQL = "postgresql@" + postgres + "-main"
	p.PHP.Extra = Repo{Name: "ppa:ondrej/php", Marker: "/etc/apt/sources.list.d/ondrej-ubuntu-php*",
		Index: "https://ppa.launchpadcontent.net/ondrej/php/ubuntu/dists/%s/main/binary-%s/Packages.gz"}
	p.match = func(o OS) bool { return o.ID == "ubuntu" && o.VersionID == version }
	return p
}
