package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Removing phpMyAdmin drops only the logins it made, its pool, files and user.
func TestPMARemove(t *testing.T) {
	p, sys, db := newTestPMA(t)
	sys.users[pmaUser] = true
	for _, f := range []string{p.poolFile("8.3"), pmaVersionF, pmaState + "/php-error.log"} {
		mustWrite(t, filepath.Join(p.Stack.Root, f), "x")
	}
	db.rows["SELECT User FROM mysql.user"] = "skppma_1799999999_aabbccdd\nskppma_custom\nshop_wp\n"
	if err := p.Remove(context.Background()); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(db.sql, "\n")
	if !strings.Contains(all, "DROP USER IF EXISTS 'skppma_1799999999_aabbccdd'") || strings.Contains(all, "'skppma_custom'") || strings.Contains(all, "'shop_wp'") {
		t.Fatalf("logins dropped: %s", all)
	}
	for _, gone := range []string{p.poolFile("8.3"), pmaBase, pmaState} {
		if _, err := os.Stat(filepath.Join(p.Stack.Root, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still there", gone)
		}
	}
	if !sys.ran("userdel " + pmaUser) {
		t.Fatalf("user not removed: %v", sys.cmds)
	}
}
