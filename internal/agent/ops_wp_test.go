package agent

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestWPRunParams(t *testing.T) {
	ok := []agentproto.WPRunParams{
		{Slug: "shop", PHP: "8.3", Args: []string{"core", "version"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"plugin", "update", "--all"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"config", "create", "--dbname=shop_wp", "--prompt=dbpass"}, Stdin: "secret\n"},
		{Slug: "shop", PHP: "8.3", Args: []string{"search-replace", "http://a.com", "https://a.com", "--skip-columns=guid"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"core", "install", "--url=https://a.com", "--title=T", "--prompt=admin_password"}},
	}
	for _, p := range ok {
		if err := wpRunParams(p).Validate(); err != nil {
			t.Errorf("%v rejected: %v", p.Args, err)
		}
	}
	bad := []agentproto.WPRunParams{
		{Slug: "shop", PHP: "8.3", Args: []string{"eval", "system('id');"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"shell"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"db", "query", "DROP DATABASE x"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"core", "version", "--require=/tmp/x.php"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"core", "version", "--path=/home/s_other/public"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"core", "version", "--exec=phpinfo();"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"plugin"}},
		{Slug: "shop", PHP: "8.3", Args: []string{"plugin", "list", "--url=other.example"}},
		{Slug: "shop", PHP: "7.4", Args: []string{"core", "version"}},
		{Slug: "../x", PHP: "8.3", Args: []string{"core", "version"}},
		{Slug: "shop", PHP: "8.3"},
	}
	for _, p := range bad {
		if wpRunParams(p).Validate() == nil {
			t.Errorf("%v accepted", p.Args)
		}
	}
}

func TestWPCLIChecksum(t *testing.T) {
	w, _ := newTestStack(t)
	calls := 0
	w.Fetch = func(context.Context, string) ([]byte, error) {
		calls++
		return []byte("not the real phar"), nil
	}
	o := &WPOps{Stack: w}
	_, err := o.ensureWPCLI(context.Background())
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampered WP-CLI accepted: %v", err)
	}
	if _, err := os.Stat(w.path(wpcliPath())); err == nil {
		t.Fatal("tampered WP-CLI written to disk")
	}
	if calls != 1 {
		t.Errorf("fetch calls %d", calls)
	}
}
