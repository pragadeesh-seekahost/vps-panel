package agent

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestSSHParams(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	sp, _ := ssh.NewPublicKey(pub)
	key := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp)))
	if err := (sshApplyParams{Slug: "shop", Mode: "sftp", Keys: []string{key}}).Validate(); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]sshApplyParams{
		"mode":        {Slug: "shop", Mode: "root"},
		"bad key":     {Slug: "shop", Mode: "sftp", Keys: []string{"ssh-ed25519 AAAA nope"}},
		"options":     {Slug: "shop", Mode: "sftp", Keys: []string{`command="sh" ` + key}},
		"two lines":   {Slug: "shop", Mode: "sftp", Keys: []string{key + "\n" + key}},
		"pw colon":    {Slug: "shop", Mode: "sftp", Password: "abc:defghijklmn"},
		"pw short":    {Slug: "shop", Mode: "sftp", Password: "short"},
		"slug escape": {Slug: "../root", Mode: "none"},
	} {
		if p.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if !strings.Contains(string(SSHDConfig(agentproto.SSHDSettings{})), "ChrootDirectory %h") {
		t.Error("SFTP users are not chrooted")
	}
}

func newTestKey(t *testing.T, dir string) (privPath, authorized string) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	privPath = filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(privPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	sp, _ := ssh.NewPublicKey(pub)
	return privPath, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " test@ci"
}

func sshdEffective(t *testing.T, user string) string {
	t.Helper()
	out, err := exec.Command("sshd", "-T", "-C", "user="+user+",host=client.example,addr=127.0.0.1").CombinedOutput()
	if err != nil {
		t.Fatalf("sshd -T: %s %v", out, err)
	}
	return string(out)
}

// TestSSHReal applies access for a real site user and logs in over SFTP and
// SSH against a private sshd on port 2222:
//
//	SKPANEL_TEST_SSHD=1 SKPANEL_TEST_SITE=<slug> go test -run TestSSHReal ./internal/agent/  (as root)
func TestSSHReal(t *testing.T) {
	slug := os.Getenv("SKPANEL_TEST_SITE")
	if os.Getenv("SKPANEL_TEST_SSHD") == "" || slug == "" || os.Geteuid() != 0 {
		t.Skip("needs root, openssh-server and SKPANEL_TEST_SITE")
	}
	user := "s_" + slug
	w := &WebStack{OS: testOS}
	ctx := context.Background()
	dir := t.TempDir()
	privPath, authorized := newTestKey(t, dir)
	// sshd's runtime directory exists only while ssh.service runs; the agent
	// creates it itself.
	_ = os.RemoveAll("/run/sshd")
	if info := w.SSHInfo(ctx); !info.Installed || info.Port == 0 {
		t.Fatalf("ssh info %+v", info)
	}
	if st, err := os.Stat("/run/sshd"); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("/run/sshd not prepared: %v", err)
	}
	rootBefore := sshdEffective(t, "root")

	if err := w.ApplySSH(ctx, agentproto.SSHApplyParams{Slug: slug, Mode: "sftp", Keys: []string{authorized}}); err != nil {
		t.Fatal(err)
	}
	eff := sshdEffective(t, user)
	for _, want := range []string{"chrootdirectory %h", "authorizedkeysfile /etc/ssh/skpanel_keys/%u.keys", "forcecommand internal-sftp -d /public", "passwordauthentication no", "allowtcpforwarding no"} {
		if !strings.Contains(eff, want) {
			t.Errorf("site user missing %q", want)
		}
	}
	if rootAfter := sshdEffective(t, "root"); rootAfter != rootBefore {
		t.Error("the panel's sshd settings changed root's settings")
	}

	if err := os.MkdirAll("/run/sshd", 0o755); err != nil {
		t.Fatal(err)
	}
	sshd := exec.Command("/usr/sbin/sshd", "-D", "-e", "-p", "2222", "-o", "PidFile="+filepath.Join(dir, "sshd.pid"))
	var sshdLog strings.Builder
	sshd.Stderr = &sshdLog
	if err := sshd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sshd.Process.Kill(); _ = sshd.Wait() })
	time.Sleep(500 * time.Millisecond)

	clientOpts := []string{"-i", privPath, "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "BatchMode=yes", "-o", "LogLevel=ERROR"}
	sftp := func(script string) (string, error) {
		cmd := exec.Command("sftp", append(append([]string{}, clientOpts...), "-P", "2222", "-b", "-", user+"@127.0.0.1")...)
		cmd.Stdin = strings.NewReader(script)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	local := filepath.Join(dir, "hello.txt")
	os.WriteFile(local, []byte("uploaded over sftp"), 0o644)
	out, err := sftp("pwd\nput " + local + " hello.txt\nls\n")
	if err != nil || !strings.Contains(out, "/public") || !strings.Contains(out, "hello.txt") {
		t.Fatalf("sftp: %v\n%s\nsshd: %s", err, out, sshdLog.String())
	}
	if b, _ := os.ReadFile("/home/" + user + "/public/hello.txt"); string(b) != "uploaded over sftp" {
		t.Error("uploaded file not in the site's public folder")
	}
	out, _ = sftp("cd /etc\nls\n")
	if strings.Contains(out, "passwd") {
		t.Fatalf("SFTP user escaped the chroot:\n%s", out)
	}
	// Shell commands are refused in SFTP mode.
	sh := exec.Command("ssh", append(append([]string{}, clientOpts...), "-p", "2222", user+"@127.0.0.1", "id")...)
	if out, err := sh.CombinedOutput(); err == nil && strings.Contains(string(out), "uid=") {
		t.Fatalf("SFTP-only user ran a shell command: %s", out)
	}

	// Shell mode: commands run as the site user, without the chroot.
	if err := w.ApplySSH(ctx, agentproto.SSHApplyParams{Slug: slug, Mode: "shell", Keys: []string{authorized}}); err != nil {
		t.Fatal(err)
	}
	sh = exec.Command("ssh", append(append([]string{}, clientOpts...), "-p", "2222", user+"@127.0.0.1", "id -un; cat /etc/shadow 2>&1 | head -1")...)
	out2, err := sh.CombinedOutput()
	if err != nil || !strings.Contains(string(out2), user) || !strings.Contains(string(out2), "Permission denied") {
		t.Fatalf("shell login: %v %s", err, out2)
	}

	// Password logins are off unless switched on.
	if err := w.ApplySSH(ctx, agentproto.SSHApplyParams{Slug: slug, Mode: "sftp", Keys: []string{authorized}, Password: "Long-Test-Password-1", PasswordAuth: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sshdEffective(t, user), "passwordauthentication yes") {
		t.Error("password logins not enabled")
	}

	// No access: the key no longer works.
	if err := w.ApplySSH(ctx, agentproto.SSHApplyParams{Slug: slug, Mode: "none"}); err != nil {
		t.Fatal(err)
	}
	if out, err := sftp("pwd\n"); err == nil {
		t.Fatalf("login still works after access was removed: %s", out)
	}
}
