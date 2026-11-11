package support

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/doctor"
)

func TestRedact(t *testing.T) {
	in := `password = "hunter2"
db_pass: s3cret
"api_key": "abc123",
SMTP_PASSWORD=topsecret
Authorization: Bearer eyJhbGciOi
Cookie: __Host-skp_session=deadbeef
repo sftp://backup:pa55word@host/path
-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAA
-----END OPENSSH PRIVATE KEY-----
listen = "0.0.0.0:8443"`
	out := Redact(in)
	for _, leak := range []string{"hunter2", "topsecret", "abc123", "eyJhbGciOi", "deadbeef", "pa55word", "b3BlbnNzaC1rZXktdjEAAAAA"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q survived:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, `listen = "0.0.0.0:8443"`) {
		t.Errorf("harmless line changed:\n%s", out)
	}
}

// writeBundle builds a bundle on a fake server with the given os-release.
func writeBundle(t *testing.T, osRelease string) (map[string]string, []string) {
	t.Helper()
	root := t.TempDir()
	for path, body := range map[string]string{
		"etc/os-release":           osRelease,
		"var/log/nginx/error.log":  strings.Repeat("old line\n", 2000) + "newest error\n",
		"var/log/skpanel/auth.log": "failed login for x@example.com\n",
		config.DefaultPath[1:]:     "listen = \"0.0.0.0:8443\"\nsmtp_password = \"leak-me\"\n",
	} {
		p := filepath.Join(root, path)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.LogDir = "/var/log/skpanel"
	var cmds []string
	env := Env{
		Cfg: cfg, Root: root, Now: time.Unix(1_800_000_000, 0),
		Doctor: doctor.Env{Cfg: cfg, Root: root, HTTP: http.DefaultClient, Now: time.Unix(1_800_000_000, 0),
			Command: func(context.Context, string, ...string) (string, error) { return "", nil }},
		Command: func(_ context.Context, name string, args ...string) ([]byte, error) {
			cmds = append(cmds, name+" "+strings.Join(args, " "))
			return []byte(name + " output token=abc\n"), nil
		},
	}
	var buf bytes.Buffer
	if err := Write(context.Background(), env, &buf); err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	files := map[string]string{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		files[strings.TrimPrefix(h.Name, "skpanel-support/")] = string(b)
	}
	return files, cmds
}

func TestWrite(t *testing.T) {
	files, cmds := writeBundle(t, "ID=ubuntu\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n")
	if !strings.Contains(files["system/platform.txt"], "ubuntu-24.04") || !strings.Contains(strings.Join(cmds, "\n"), "dpkg-query") {
		t.Errorf("platform parts: %q %v", files["system/platform.txt"], cmds)
	}
	for _, want := range []string{"README.txt", "doctor.json", "system/os-release", "system/services.txt", "logs/panel.txt", "logs/nginx-error.txt", "logs/panel-sign-in-failures.txt"} {
		if _, ok := files[want]; !ok {
			t.Errorf("missing %s", want)
		}
	}
	all := strings.Join(func() []string {
		var v []string
		for _, s := range files {
			v = append(v, s)
		}
		return v
	}(), "\n")
	if strings.Contains(all, "token=abc") || strings.Contains(all, "leak-me") {
		t.Error("a secret reached the bundle")
	}
	if n := strings.Count(files["logs/nginx-error.txt"], "\n"); n > 1001 || !strings.Contains(files["logs/nginx-error.txt"], "newest error") {
		t.Errorf("nginx log not tailed: %d lines", n)
	}
	if !strings.Contains(files["README.txt"], "never") {
		t.Error("README missing")
	}
}

// On a system skpanel does not support, the bundle says so and leaves out
// the parts that need a profile instead of failing.
func TestWriteUnsupported(t *testing.T) {
	files, cmds := writeBundle(t, "ID=rocky\nVERSION_ID=\"9.4\"\nPRETTY_NAME=\"Rocky Linux 9.4\"\n")
	if !strings.Contains(files["system/unsupported.txt"], "Rocky Linux 9.4") || files["system/services.txt"] != "" {
		t.Errorf("unsupported bundle: %v", files)
	}
	for _, c := range cmds {
		if strings.HasPrefix(c, "dpkg-query") || strings.HasPrefix(c, "ufw") {
			t.Errorf("ran %q on an unsupported system", c)
		}
	}
	if files["logs/panel.txt"] == "" || files["doctor.json"] == "" {
		t.Error("the panel's own logs and checks are missing")
	}
}
