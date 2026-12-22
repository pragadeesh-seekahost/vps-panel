package stack

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

const MaxAliases = 50

// Every value that reaches a template passes here first.
func ValidateSite(s agentproto.SiteSpec) error {
	if err := ValidSlug(s.Slug); err != nil {
		return err
	}
	if err := ValidDomain(s.Domain); err != nil {
		return err
	}
	if strings.HasPrefix(s.Domain, "www.") && s.WWW != "off" {
		return fault.Invalid("enter the domain without www.; choose how www is handled separately")
	}
	if err := validKind(s); err != nil {
		return err
	}
	switch s.WWW {
	case "apex", "www", "off":
	default:
		return fault.Invalid("www handling must be apex, www or off")
	}
	if s.ForceHTTPS && !s.TLS {
		return fault.Invalid("HTTPS can only be forced once the site has a certificate")
	}
	if err := ValidRedirects(s.Redirects, s.NoIndex); err != nil {
		return err
	}
	if s.WebFolder != "" && IsAppKind(s.Kind) {
		return fault.Invalid("only PHP and static sites have a web folder; an app answers every request itself")
	}
	if err := ValidWebFolder(s.WebFolder); err != nil {
		return err
	}
	return validAliases(s)
}

var webFolderRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*){0,2}$`)

// ValidWebFolder checks a site's web folder: the folder inside its files that visitors see, for
// frameworks that keep their code next to it (Laravel's "public"). Empty means the files folder.
func ValidWebFolder(f string) error {
	if f == "" {
		return nil
	}
	if len(f) > 100 || !webFolderRe.MatchString(f) || slices.Contains(strings.Split(f, "/"), "..") {
		return fault.Invalid("enter the web folder as a path inside the website's files, such as public or web/public: letters, digits, . _ and -, up to 3 levels")
	}
	return nil
}

// WebRoot is the folder Nginx serves.
func WebRoot(s agentproto.SiteSpec) string {
	if s.WebFolder == "" {
		return DocRoot(s.Slug)
	}
	return DocRoot(s.Slug) + "/" + s.WebFolder
}

func validKind(s agentproto.SiteSpec) error {
	switch s.Kind {
	case "php":
		if err := ValidPHP(s.PHP); err != nil {
			return err
		}
	case "static", "node", "python":
		if s.PHP != "" {
			return fault.Invalid("only PHP sites have a PHP version")
		}
	default:
		return fault.Invalid("site type must be php, static, node or python")
	}
	switch {
	case IsAppKind(s.Kind) && s.App == nil:
		return fault.Invalid("an app site needs its app settings")
	case IsAppKind(s.Kind):
		if err := ValidApp(s.Kind, *s.App); err != nil {
			return err
		}
	case s.App != nil:
		return fault.Invalid("only Node.js and Python sites run an app")
	}
	if s.PHPSettings == nil {
		return nil
	}
	if s.Kind != "php" {
		return fault.Invalid("only PHP sites have PHP settings")
	}
	return ValidPHPSettings(*s.PHPSettings)
}

func validAliases(s agentproto.SiteSpec) error {
	if len(s.Aliases) > MaxAliases {
		return fault.Invalid(fmt.Sprintf("a site can have at most %d extra domains", MaxAliases))
	}
	seen := map[string]bool{}
	for _, h := range PrimaryHosts(s) {
		seen[h] = true
	}
	for _, a := range s.Aliases {
		if err := ValidDomain(a); err != nil {
			return err
		}
		if seen[a] {
			return fault.Invalid(fmt.Sprintf("%s is already served by this site", a))
		}
		seen[a] = true
	}
	return nil
}

func CanonicalHost(s agentproto.SiteSpec) string {
	if s.WWW == "www" {
		return "www." + s.Domain
	}
	return s.Domain
}

func RedirectHost(s agentproto.SiteSpec) string {
	switch s.WWW {
	case "apex":
		return "www." + s.Domain
	case "www":
		return s.Domain
	}
	return ""
}

func PrimaryHosts(s agentproto.SiteSpec) []string {
	h := []string{CanonicalHost(s)}
	if r := RedirectHost(s); r != "" {
		h = append(h, r)
	}
	return h
}

func CertHosts(s agentproto.SiteSpec) []string {
	return slices.Concat(PrimaryHosts(s), s.Aliases)
}

func DefaultPHPSettings() agentproto.PHPSettings {
	return agentproto.PHPSettings{MemoryMB: 256, UploadMB: 128, MaxExecution: 300, MaxInputVars: 3000}
}

func EffectivePHP(s agentproto.SiteSpec) agentproto.PHPSettings {
	if s.PHPSettings != nil {
		return *s.PHPSettings
	}
	return DefaultPHPSettings()
}

const (
	MinPHPMemoryMB, MaxPHPMemoryMB   = 64, 4096
	MinPHPUploadMB, MaxPHPUploadMB   = 2, 4096
	MinPHPExecution, MaxPHPExecution = 10, 3600
	MinPHPInputVars, MaxPHPInputVars = 1000, 100000
)

func ValidPHPSettings(p agentproto.PHPSettings) error {
	switch {
	case p.MemoryMB < MinPHPMemoryMB || p.MemoryMB > MaxPHPMemoryMB:
		return fault.Invalid(fmt.Sprintf("the memory limit must be between %d MB and %d MB", MinPHPMemoryMB, MaxPHPMemoryMB))
	case p.UploadMB < MinPHPUploadMB || p.UploadMB > MaxPHPUploadMB:
		return fault.Invalid(fmt.Sprintf("the upload size must be between %d MB and %d MB", MinPHPUploadMB, MaxPHPUploadMB))
	case p.MaxExecution < MinPHPExecution || p.MaxExecution > MaxPHPExecution:
		return fault.Invalid(fmt.Sprintf("the execution time must be between %d and %d seconds", MinPHPExecution, MaxPHPExecution))
	case p.MaxInputVars < MinPHPInputVars || p.MaxInputVars > MaxPHPInputVars:
		return fault.Invalid(fmt.Sprintf("max input vars must be between %d and %d", MinPHPInputVars, MaxPHPInputVars))
	}
	return nil
}

type Host struct {
	OS *platform.Profile
	// Nginx refuses to start on [::] when the kernel has IPv6 disabled.
	IPv6 bool
}

type vhostData struct {
	agentproto.SiteSpec
	Host
	Canonical string
	Redirect  string
	Names     string
	DocRoot   string
	WebRoot   string
	AppDir    string
	Socket    string
	Cert, Key string
	ACME      string
	LogDir    string
	BodyMB    int
	Timeout   int
	Rules     []redirectRule
}

var vhostTmpl = template.Must(template.New("vhost").Parse(`# Managed by skpanel for site {{.Slug}}. Changes here are overwritten.
{{- define "body"}}
    root {{.WebRoot}};
    index{{if eq .Kind "php"}} index.php{{end}} index.html index.htm;
    access_log {{.LogDir}}/skp-{{.Slug}}.access.log skpanel;
    error_log {{.LogDir}}/skp-{{.Slug}}.error.log;
    client_max_body_size {{.BodyMB}}m;
    # Serve a symlink only when it and its target have the same owner, so a
    # link cannot expose another site's files through Nginx. Checked from the
    # site's files on, so a web folder that is a link is caught too.
    disable_symlinks if_not_owner from={{.DocRoot}};
{{- if .Rules}}
    # Redirects set in the panel (exact paths; checked before anything else).
{{- range .Rules}}{{$r := .}}{{range .Paths}}
    location = "{{.}}" {
        return {{$r.Code}} "{{$r.To}}";
    }
{{- end}}{{end}}
{{- end}}
{{- if .NoIndex}}
    # A staging copy: search engines must not list it.
    add_header X-Robots-Tag "noindex, nofollow" always;
    location = /robots.txt {
        default_type text/plain;
        return 200 "User-agent: *\nDisallow: /\n";
    }
{{- end}}

    location ~ /\.(?!well-known/) {
        deny all;
    }
{{- if eq .Kind "php"}}
    # Uploaded files never run as code (a common way WordPress sites are hacked).
    location ~* ^/wp-content/uploads/.*\.(php|phtml|phar)$ {
        deny all;
    }
    location / {
        try_files $uri $uri/ /index.php?$args;
    }
    location ~ \.php$ {
        try_files $fastcgi_script_name =404;
        fastcgi_split_path_info ^(.+\.php)(/.*)$;
        include fastcgi_params;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        fastcgi_param PATH_INFO $fastcgi_path_info;
        fastcgi_param HTTP_PROXY "";
        fastcgi_read_timeout {{.Timeout}}s;
        fastcgi_pass unix:{{.Socket}};
    }
{{- else if .App}}
{{- range .App.Static}}
    # Files Nginx serves itself, without asking the app (hidden files never).
    location ^~ {{.Path}} {
        alias {{$.AppDir}}/{{.Folder}}/;
        location ~ /\. {
            deny all;
        }
    }
{{- end}}
    # The app answers every request; Nginx adds HTTPS and forwards.
    location / {
        proxy_pass http://127.0.0.1:{{.App.Port}};
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $skp_connection_upgrade;
        proxy_read_timeout {{.Timeout}}s;
        proxy_send_timeout {{.Timeout}}s;
    }
{{- else}}
    location / {
        try_files $uri $uri/ =404;
    }
{{- end}}
{{- end}}
{{- define "tls"}}
    listen 443 ssl http2;
{{- if .IPv6}}
    listen [::]:443 ssl http2;
{{- end}}
    ssl_certificate {{.Cert}};
    ssl_certificate_key {{.Key}};
{{- end}}

server {
    listen 80;
{{- if .IPv6}}
    listen [::]:80;
{{- end}}
    server_name {{.Names}};
    server_tokens off;
    include {{.ACME}};
{{- if .ForceHTTPS}}
    location / {
        return 301 https://$host$request_uri;
    }
{{- else}}
{{- template "body" .}}
{{- end}}
}
{{- if .TLS}}

server {
{{- template "tls" .}}
    server_name {{.Names}};
    server_tokens off;
{{- if .ForceHTTPS}}
    add_header Strict-Transport-Security "max-age=31536000" always;
{{- end}}
{{- template "body" .}}
}
{{- end}}
{{- if .Redirect}}

server {
    listen 80;
{{- if .IPv6}}
    listen [::]:80;
{{- end}}
    server_name {{.Redirect}};
    server_tokens off;
    include {{.ACME}};
    location / {
        return 301 {{if .ForceHTTPS}}https{{else}}$scheme{{end}}://{{.Canonical}}$request_uri;
    }
}
{{- if .TLS}}

server {
{{- template "tls" .}}
    server_name {{.Redirect}};
    server_tokens off;
    location / {
        return 301 https://{{.Canonical}}$request_uri;
    }
}
{{- end}}
{{- end}}
`))

func RenderVhost(s agentproto.SiteSpec, h Host) ([]byte, error) {
	if err := ValidateSite(s); err != nil {
		return nil, err
	}
	d := vhostData{
		SiteSpec:  s,
		Host:      h,
		Canonical: CanonicalHost(s),
		Redirect:  RedirectHost(s),
		Names:     strings.Join(slices.Concat([]string{CanonicalHost(s)}, s.Aliases), " "),
		DocRoot:   DocRoot(s.Slug),
		WebRoot:   WebRoot(s),
		AppDir:    AppDir(s.Slug),
		Socket:    h.OS.PHP.Socket(s.PHP, PoolName(s.Slug)),
		Cert:      CertFile(s.Slug),
		Key:       KeyFile(s.Slug),
		ACME:      ACMESnippet,
		LogDir:    NginxLogDir,
		BodyMB:    128,
		Timeout:   300,
		Rules:     redirectRules(s.Redirects),
	}
	if s.Kind == "php" {
		php := EffectivePHP(s)
		// Room over PHP's limit, so PHP (not Nginx) reports a too-big upload.
		d.BodyMB = php.UploadMB + 1
		d.Timeout = max(60, php.MaxExecution+30)
	}
	var b bytes.Buffer
	if err := vhostTmpl.Execute(&b, d); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// They run programs on the server: most sites never need them, most web shells rely on them.
var DisabledFunctions = []string{
	"exec", "passthru", "shell_exec", "system", "proc_open", "popen",
	"pcntl_exec", "show_source", "dl",
}

type poolData struct {
	Name, User, Home, Socket string
	WebUser, WebGroup        string
	SharedPHP                string
	MaxChildren              int
	Disabled                 string
	PHP                      agentproto.PHPSettings
	Terminate                int
}

var poolTmpl = template.Must(template.New("pool").Parse(`; Managed by skpanel. Changes here are overwritten.
[{{.Name}}]
user = {{.User}}
group = {{.User}}
listen = {{.Socket}}
listen.owner = {{.WebUser}}
listen.group = {{.WebGroup}}
listen.mode = 0660

pm = ondemand
pm.max_children = {{.MaxChildren}}
pm.process_idle_timeout = 20s
pm.max_requests = 500
request_terminate_timeout = {{.Terminate}}s

chdir = /
security.limit_extensions = .php
catch_workers_output = no

php_admin_value[open_basedir] = {{.Home}}/:{{.SharedPHP}}/
php_admin_value[upload_tmp_dir] = {{.Home}}/tmp
php_admin_value[sys_temp_dir] = {{.Home}}/tmp
php_admin_value[session.save_path] = {{.Home}}/sessions
php_admin_value[error_log] = {{.Home}}/logs/php-error.log
php_admin_flag[log_errors] = on
php_admin_value[disable_functions] = {{.Disabled}}
php_admin_flag[allow_url_include] = off
php_value[upload_max_filesize] = {{.PHP.UploadMB}}M
php_value[post_max_size] = {{.PHP.UploadMB}}M
php_value[memory_limit] = {{.PHP.MemoryMB}}M
php_value[max_execution_time] = {{.PHP.MaxExecution}}
php_value[max_input_time] = {{.PHP.MaxExecution}}
php_value[max_input_vars] = {{.PHP.MaxInputVars}}
php_flag[display_errors] = {{if .PHP.DisplayErrors}}on{{else}}off{{end}}
`))

func MaxChildren(memBytes uint64) int {
	n := int(memBytes / 4 / (64 << 20))
	return max(2, min(n, 20))
}

func RenderPool(s agentproto.SiteSpec, h Host, memBytes uint64) ([]byte, error) {
	if err := ValidSlug(s.Slug); err != nil {
		return nil, err
	}
	php := EffectivePHP(s)
	if err := ValidPHPSettings(php); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err := poolTmpl.Execute(&b, poolData{
		Name: PoolName(s.Slug), User: SystemUser(s.Slug), Home: HomeDir(s.Slug),
		Socket: h.OS.PHP.Socket(s.PHP, PoolName(s.Slug)), MaxChildren: MaxChildren(memBytes),
		WebUser: h.OS.Web.User, WebGroup: h.OS.Web.Group, SharedPHP: h.OS.PHP.SharedDir,
		Disabled: strings.Join(DisabledFunctions, ","),
		PHP:      php, Terminate: max(60, php.MaxExecution+30),
	})
	return b.Bytes(), err
}

func PanelNginxConf() []byte {
	return []byte(`# Managed by skpanel. Changes here are overwritten.
log_format skpanel escape=json '{"t":"$time_iso8601","ip":"$remote_addr","host":"$host",'
    '"m":"$request_method","u":"$request_uri","s":$status,"b":$body_bytes_sent,'
    '"rt":$request_time,"ref":"$http_referer","ua":"$http_user_agent"}';
# server_tokens is off in each server block instead: Ubuntu 26.04's nginx.conf sets it at this
# level already, and nginx refuses a directive twice in one block.
server_names_hash_bucket_size 128;
# WebSocket support for Node.js and Python apps.
map $http_upgrade $skp_connection_upgrade {
    default upgrade;
    ''      close;
}
include ` + DefaultSite + `;
include ` + SitesDir + `/*.conf;
`)
}

func ACMESnippetConf() []byte {
	return []byte(`# Managed by skpanel. Serves Let's Encrypt HTTP-01 challenges.
location ^~ /.well-known/acme-challenge/ {
    root ` + ACMERoot + `;
    default_type text/plain;
    try_files $uri =404;
}
`)
}

func DefaultSiteConf(h Host) []byte {
	v6, v6tls := "", ""
	if h.IPv6 {
		v6 = "\n    listen [::]:80 default_server;"
		v6tls = "\n    listen [::]:443 ssl http2 default_server;"
	}
	return []byte(`# Managed by skpanel. Requests for unknown host names end here.
server {
    listen 80 default_server;` + v6 + `
    server_name _;
    server_tokens off;
    include ` + ACMESnippet + `;
    location / {
        return 404;
    }
}

# Without this, HTTPS for a name no site serves would get the first site with a certificate.
server {
    listen 443 ssl http2 default_server;` + v6tls + `
    server_name _;
    server_tokens off;
    ssl_certificate ` + DefaultCertFile + `;
    ssl_certificate_key ` + DefaultKeyFile + `;
    return 444;
}
`)
}
