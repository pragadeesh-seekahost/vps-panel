package stack

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// MaxAliases caps the extra host names one site can serve.
const MaxAliases = 50

// ValidateSite checks a site spec completely. Every value that reaches a
// template passes through here first, so the templates never see anything
// but [a-z0-9.-] host names, slugs and known keywords.
func ValidateSite(s agentproto.SiteSpec) error {
	if err := ValidSlug(s.Slug); err != nil {
		return err
	}
	if err := ValidDomain(s.Domain); err != nil {
		return err
	}
	if strings.HasPrefix(s.Domain, "www.") && s.WWW != "off" {
		return Invalid("enter the domain without www.; choose how www is handled separately")
	}
	switch s.Kind {
	case "php":
		if err := ValidPHP(s.PHP); err != nil {
			return err
		}
	case "static":
		if s.PHP != "" {
			return Invalid("a static site has no PHP version")
		}
	default:
		return Invalid("site type must be php or static")
	}
	switch s.WWW {
	case "apex", "www", "off":
	default:
		return Invalid("www handling must be apex, www or off")
	}
	if s.ForceHTTPS && !s.TLS {
		return Invalid("HTTPS can only be forced once the site has a certificate")
	}
	if len(s.Aliases) > MaxAliases {
		return Invalid(fmt.Sprintf("a site can have at most %d extra domains", MaxAliases))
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
			return Invalid(fmt.Sprintf("%s is already served by this site", a))
		}
		seen[a] = true
	}
	return nil
}

// CanonicalHost is the name the site redirects to.
func CanonicalHost(s agentproto.SiteSpec) string {
	if s.WWW == "www" {
		return "www." + s.Domain
	}
	return s.Domain
}

// RedirectHost is the www/apex counterpart that redirects to the canonical
// host, or "" when www handling is off.
func RedirectHost(s agentproto.SiteSpec) string {
	switch s.WWW {
	case "apex":
		return "www." + s.Domain
	case "www":
		return s.Domain
	}
	return ""
}

// PrimaryHosts are the domain and its www counterpart (if handled).
func PrimaryHosts(s agentproto.SiteSpec) []string {
	h := []string{CanonicalHost(s)}
	if r := RedirectHost(s); r != "" {
		h = append(h, r)
	}
	return h
}

// CertHosts are all names a certificate for the site must cover.
func CertHosts(s agentproto.SiteSpec) []string {
	return slices.Concat(PrimaryHosts(s), s.Aliases)
}

// Host describes the server a config is rendered for.
type Host struct {
	// IPv6 is false on servers booted with IPv6 disabled, where Nginx
	// refuses to start if asked to listen on [::].
	IPv6 bool
}

type vhostData struct {
	agentproto.SiteSpec
	Host
	Canonical string
	Redirect  string
	Names     string // canonical host and aliases
	DocRoot   string
	Socket    string
	Cert, Key string
	ACME      string
	LogDir    string
}

var vhostTmpl = template.Must(template.New("vhost").Parse(`# Managed by skpanel for site {{.Slug}}. Changes here are overwritten.
{{- define "body"}}
    root {{.DocRoot}};
    index{{if eq .Kind "php"}} index.php{{end}} index.html index.htm;
    access_log {{.LogDir}}/skp-{{.Slug}}.access.log skpanel;
    error_log {{.LogDir}}/skp-{{.Slug}}.error.log;
    client_max_body_size 128m;
    # Serve a symlink only when it and its target have the same owner, so a
    # link cannot expose another site's files through Nginx.
    disable_symlinks if_not_owner from=$document_root;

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
        fastcgi_read_timeout 300s;
        fastcgi_pass unix:{{.Socket}};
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
    include {{.ACME}};
    location / {
        return 301 {{if .ForceHTTPS}}https{{else}}$scheme{{end}}://{{.Canonical}}$request_uri;
    }
}
{{- if .TLS}}

server {
{{- template "tls" .}}
    server_name {{.Redirect}};
    location / {
        return 301 https://{{.Canonical}}$request_uri;
    }
}
{{- end}}
{{- end}}
`))

// RenderVhost renders the Nginx config for a validated site.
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
		Socket:    PoolSocket(s.Slug),
		Cert:      CertFile(s.Slug),
		Key:       KeyFile(s.Slug),
		ACME:      ACMESnippet,
		LogDir:    NginxLogDir,
	}
	var b bytes.Buffer
	if err := vhostTmpl.Execute(&b, d); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// DisabledFunctions are switched off in every site's PHP: they run programs
// on the server, which most sites never need and most web shells rely on.
var DisabledFunctions = []string{
	"exec", "passthru", "shell_exec", "system", "proc_open", "popen",
	"pcntl_exec", "show_source", "dl",
}

type poolData struct {
	Name, User, Home, Socket string
	MaxChildren              int
	Disabled                 string
}

var poolTmpl = template.Must(template.New("pool").Parse(`; Managed by skpanel. Changes here are overwritten.
[{{.Name}}]
user = {{.User}}
group = {{.User}}
listen = {{.Socket}}
listen.owner = www-data
listen.group = www-data
listen.mode = 0660

pm = ondemand
pm.max_children = {{.MaxChildren}}
pm.process_idle_timeout = 20s
pm.max_requests = 500
request_terminate_timeout = 300s

chdir = /
security.limit_extensions = .php
catch_workers_output = no

php_admin_value[open_basedir] = {{.Home}}/:/usr/share/php/
php_admin_value[upload_tmp_dir] = {{.Home}}/tmp
php_admin_value[sys_temp_dir] = {{.Home}}/tmp
php_admin_value[session.save_path] = {{.Home}}/sessions
php_admin_value[error_log] = {{.Home}}/logs/php-error.log
php_admin_flag[log_errors] = on
php_admin_value[disable_functions] = {{.Disabled}}
php_admin_flag[allow_url_include] = off
php_value[upload_max_filesize] = 128M
php_value[post_max_size] = 128M
php_value[memory_limit] = 256M
php_value[max_execution_time] = 300
`))

// MaxChildren sizes a site's PHP worker limit from the server's memory:
// roughly a quarter of RAM at ~64 MB per worker, between 2 and 20.
func MaxChildren(memBytes uint64) int {
	n := int(memBytes / 4 / (64 << 20))
	return max(2, min(n, 20))
}

// RenderPool renders a site's PHP-FPM pool.
func RenderPool(slug string, memBytes uint64) ([]byte, error) {
	if err := ValidSlug(slug); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err := poolTmpl.Execute(&b, poolData{
		Name: PoolName(slug), User: SystemUser(slug), Home: HomeDir(slug),
		Socket: PoolSocket(slug), MaxChildren: MaxChildren(memBytes),
		Disabled: strings.Join(DisabledFunctions, ","),
	})
	return b.Bytes(), err
}

// PanelNginxConf is the panel's http-level config: the access log format
// the panel parses, a few safe defaults and the include of all site vhosts.
func PanelNginxConf() []byte {
	return []byte(`# Managed by skpanel. Changes here are overwritten.
log_format skpanel escape=json '{"t":"$time_iso8601","ip":"$remote_addr","host":"$host",'
    '"m":"$request_method","u":"$request_uri","s":$status,"b":$body_bytes_sent,'
    '"rt":$request_time,"ref":"$http_referer","ua":"$http_user_agent"}';
server_tokens off;
server_names_hash_bucket_size 128;
include ` + DefaultSite + `;
include ` + SitesDir + `/*.conf;
`)
}

// ACMESnippetConf serves HTTP-01 challenge responses from ACMERoot.
func ACMESnippetConf() []byte {
	return []byte(`# Managed by skpanel. Serves Let's Encrypt HTTP-01 challenges.
location ^~ /.well-known/acme-challenge/ {
    root ` + ACMERoot + `;
    default_type text/plain;
    try_files $uri =404;
}
`)
}

// DefaultSiteConf answers HTTP requests for host names no site claims,
// while still serving ACME challenges, so a stray DNS record never shows
// another customer's site.
func DefaultSiteConf(h Host) []byte {
	v6 := ""
	if h.IPv6 {
		v6 = "\n    listen [::]:80 default_server;"
	}
	return []byte(`# Managed by skpanel. Requests for unknown host names end here.
server {
    listen 80 default_server;` + v6 + `
    server_name _;
    include ` + ACMESnippet + `;
    location / {
        return 404;
    }
}
`)
}
