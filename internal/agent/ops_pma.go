package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Pinned by version and SHA-256; runs in its own PHP-FPM pool as skpanel-pma, whose socket only the
// panel's user may open. Browsers never see a database password.
const (
	PMAVersion = "5.2.3"
	PMASHA256  = "57881348297c4412f86c410547cf76b4d8a236574dd2c6b7d6a2beebe7fc44e3"

	pmaBase     = "/usr/local/lib/skpanel/phpmyadmin"
	pmaApp      = pmaBase + "/pma"
	pmaSignon   = pmaBase + "/skpanel-signon.php"
	pmaVersionF = pmaApp + "/.skpanel-version"
	pmaState    = "/var/lib/skpanel-pma"
	pmaUser     = "skpanel-pma"
	pmaMaxSize  = 64 << 20
	pmaMaxPHP   = "8.4"
)

func pmaURL() string {
	return fmt.Sprintf("https://files.phpmyadmin.net/phpMyAdmin/%s/phpMyAdmin-%s-all-languages.tar.xz", PMAVersion, PMAVersion)
}

const pmaPoolName = "skpanel-pma"

func (p *PMAOps) poolFile(php string) string { return p.Stack.OS.PHP.PoolFile(php, pmaPoolName) }
func (p *PMAOps) socket(php string) string   { return p.Stack.OS.PHP.Socket(php, pmaPoolName) }

var pmaUserRe = regexp.MustCompile(`^` + stack.PMALoginPrefix + `([0-9]{10})_[0-9a-f]{8}$`)

type PMAOps struct {
	Stack     *WebStack
	DB        *DBOps
	PanelUser string
	Now       func() time.Time
	SHA256    string

	mu sync.Mutex
}

func (p *PMAOps) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *PMAOps) php() string {
	for _, v := range slices.Backward(stack.PHPVersions) {
		if v <= pmaMaxPHP && p.Stack.phpInstalled(v) {
			return v
		}
	}
	return ""
}

func (p *PMAOps) poolPHP() string {
	for _, v := range stack.PHPVersions {
		if _, err := os.Stat(p.Stack.path(p.poolFile(v))); err == nil {
			return v
		}
	}
	return ""
}

func (p *PMAOps) installedVersion() string {
	b, err := os.ReadFile(p.Stack.path(pmaVersionF))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// blocked says why phpMyAdmin cannot be set up: no PHP it runs on is installed, and none can be.
func (p *PMAOps) blocked(ctx context.Context) string {
	if p.php() != "" {
		return ""
	}
	for _, v := range stack.PHPVersions {
		if v <= pmaMaxPHP && p.Stack.phpAvailable(ctx, v) {
			return ""
		}
	}
	return "phpMyAdmin " + PMAVersion + " runs on PHP 8.1 to " + pmaMaxPHP + ", and none of them can be installed on " +
		p.Stack.OS.Name + " yet. It can be set up once " + p.Stack.OS.PHP.Extra.Name + " publishes them, or once the panel moves to a phpMyAdmin release that supports PHP " + p.Stack.OS.PHP.Native
}

func (p *PMAOps) Status(ctx context.Context) agentproto.PMAStatus {
	st := agentproto.PMAStatus{Latest: PMAVersion, Version: p.installedVersion()}
	if st.Version == "" {
		st.Blocked = p.blocked(ctx)
		return st
	}
	st.Installed = true
	st.PHP = p.poolPHP()
	switch {
	case st.PHP == "":
		st.Problem = "phpMyAdmin has no PHP pool; set it up again to repair it"
	case !p.Stack.phpInstalled(st.PHP):
		st.Problem = "PHP " + st.PHP + " that phpMyAdmin ran on is no longer installed; set it up again to repair it"
	case !p.DB.installed():
		st.Problem = "MariaDB is not installed"
	default:
		st.Socket, st.Root = p.socket(st.PHP), pmaApp
	}
	return st
}

type pmaLoginParams agentproto.PMALoginParams

func (p pmaLoginParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if p.Minutes < 5 || p.Minutes > 720 {
		return errors.New("minutes must be 5-720")
	}
	return nil
}

type pmaLogoutParams agentproto.PMALogoutParams

func (p pmaLogoutParams) Validate() error {
	if !pmaUserRe.MatchString(p.User) {
		return errors.New("not a phpMyAdmin login")
	}
	return nil
}

func (p *PMAOps) Login(ctx context.Context, lp agentproto.PMALoginParams) (agentproto.PMALoginResult, error) {
	if _, err := p.Sweep(ctx); err != nil {
		return agentproto.PMALoginResult{}, err
	}
	expires := p.now().Add(time.Duration(lp.Minutes) * time.Minute).Truncate(time.Second)
	res := agentproto.PMALoginResult{
		User:     fmt.Sprintf("%s%d_%s", stack.PMALoginPrefix, expires.Unix(), randomHex(4)),
		Password: randomHex(20),
		Expires:  expires,
	}
	_, err := p.DB.sql(ctx, fmt.Sprintf("CREATE USER '%s'@'localhost' IDENTIFIED BY '%s' WITH MAX_USER_CONNECTIONS 20;\nGRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'localhost';\n",
		res.User, res.Password, likePrefix(lp.Slug), res.User))
	return res, err
}

func (p *PMAOps) Logout(ctx context.Context, name string) error {
	_, err := p.DB.sql(ctx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'localhost';", name))
	return err
}

func (p *PMAOps) Sweep(ctx context.Context) (agentproto.PMASweepResult, error) {
	if !p.DB.installed() {
		return agentproto.PMASweepResult{}, nil
	}
	rows, err := p.DB.sql(ctx, fmt.Sprintf(`SELECT User FROM mysql.user WHERE User LIKE '%s%%';`, likeLiteral(stack.PMALoginPrefix)))
	if err != nil {
		return agentproto.PMASweepResult{}, err
	}
	return p.drop(ctx, rows, func(name string) bool {
		m := pmaUserRe.FindStringSubmatch(name)
		if m == nil {
			return false
		}
		exp, _ := strconv.ParseInt(m[1], 10, 64)
		return !time.Unix(exp, 0).After(p.now())
	})
}

func (d *DBOps) dropPMALogins(ctx context.Context, slug string) error {
	rows, err := d.sql(ctx, fmt.Sprintf(`SELECT User FROM mysql.db WHERE User LIKE '%s%%' AND Db = '%s';`, likeLiteral(stack.PMALoginPrefix), strings.ReplaceAll(likePrefix(slug), `\`, `\\`)))
	if err != nil {
		return err
	}
	_, err = dropUsers(ctx, d, rows, pmaUserRe.MatchString)
	return err
}

func (p *PMAOps) drop(ctx context.Context, rows [][]string, want func(string) bool) (agentproto.PMASweepResult, error) {
	return dropUsers(ctx, p.DB, rows, want)
}

func dropUsers(ctx context.Context, d *DBOps, rows [][]string, want func(string) bool) (agentproto.PMASweepResult, error) {
	var b strings.Builder
	n := 0
	for _, r := range rows {
		if len(r) == 0 || !want(r[0]) {
			continue
		}
		fmt.Fprintf(&b, "DROP USER IF EXISTS '%s'@'localhost';\n", r[0])
		n++
	}
	if n == 0 {
		return agentproto.PMASweepResult{}, nil
	}
	_, err := d.sql(ctx, b.String())
	return agentproto.PMASweepResult{Dropped: n}, err
}

func registerPMAOps(s *Server, p *PMAOps) {
	s.Register(Op{Name: agentproto.OpPMAStatus, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.PMAStatus, error) {
		return p.Status(ctx), nil
	})})
	s.Register(Op{Name: agentproto.OpPMAInstall, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.CommandOutput, error) {
		return p.Install(ctx)
	})})
	s.Register(Op{Name: agentproto.OpPMALogin, Handle: Typed(func(ctx context.Context, lp pmaLoginParams) (agentproto.PMALoginResult, error) {
		return p.Login(ctx, agentproto.PMALoginParams(lp))
	})})
	s.Register(Op{Name: agentproto.OpPMALogout, Handle: Typed(func(ctx context.Context, lp pmaLogoutParams) (struct{}, error) {
		return struct{}{}, p.Logout(ctx, lp.User)
	})})
	s.Register(Op{Name: agentproto.OpPMASweep, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.PMASweepResult, error) {
		return p.Sweep(ctx)
	})})
}
