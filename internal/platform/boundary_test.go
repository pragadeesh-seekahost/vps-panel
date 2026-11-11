package platform

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// distroWords are names only a distribution profile may know. Features
// that spell them out would break on the next distribution.
var distroWords = []string{
	"apt-get", "dpkg", "add-apt-repository", "ondrej", "unattended-upgrades",
	"www-data", "/etc/php/", "/run/php/", "-fpm", "/usr/bin/php", "/usr/share/php",
	"ssh.service", "ssh.socket", "mariadb.service", "/etc/mysql/", "mariadb-server",
	"sites-enabled", "redis-server", "clamav-freshclam", "clamav-daemon",
	"python3-venv", "python3-pip", "/usr/sbin/nologin", "/usr/sbin/nginx",
	"/var/run/reboot-required", "VERSION_CODENAME",
}

// TestNoDistributionKnowledgeOutsidePlatform reads every string literal in
// the panel's Go code (tests excluded) and fails on distribution names.
func TestNoDistributionKnowledgeOutsidePlatform(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "web", ".git", "testdata", "platform", "test":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		checked++
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				s = lit.Value
			}
			for _, w := range distroWords {
				if strings.Contains(s, w) {
					t.Errorf("%s: %q names %q; ask the platform profile instead", fset.Position(lit.Pos()), truncate(s), w)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Fatalf("only %d files checked; is the walk rooted at the repository?", checked)
	}
}

func truncate(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
