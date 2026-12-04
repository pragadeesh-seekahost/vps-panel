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

// phpMyAdmin is installed from its official release, pinned by version and
// SHA-256 (the same pin phpMyAdmin's own Docker image uses), and runs in a
// PHP-FPM pool of its own as the unprivileged user skpanel-pma. Only the
// panel's user may connect to that pool's socket: the panel serves
// phpMyAdmin under /pma/ to signed-in users and hands it a temporary
// MariaDB login that can reach one site's databases. Nginx is not involved,
// so the customer's websites are never touched.
const (
	PMAVersion = "5.2.3"
	PMASHA256  = "57881348297c4412f86c410547cf76b4d8a236574dd2c6b7d6a2beebe7fc44e3"

	pmaBase     = "/usr/local/lib/skpanel/phpmyadmin"
	pmaApp      = pmaBase + "/pma" // served as /pma/
	pmaSignon   = pmaBase + "/skpanel-signon.php"
	pmaVersionF = pmaApp + "/.skpanel-version"
	pmaState    = "/var/lib/skpanel-pma"
	pmaUser     = "skpanel-pma"
	pmaMaxSize  = 64 << 20
	pmaMaxPHP   = "8.4" // newest PHP this phpMyAdmin release supports
)

func pmaURL() string {
	return fmt.Sprintf("https://files.phpmyadmin.net/phpMyAdmin/%s/phpMyAdmin-%s-all-languages.tar.xz", PMAVersion, PMAVersion)
}

// pmaPoolName names phpMyAdmin's PHP-FPM pool, socket and pool file.
const pmaPoolName = "skpanel-pma"

func (p *PMAOps) poolFile(php string) string { return p.Stack.OS.PHP.PoolFile(php, pmaPoolName) }
func (p *PMAOps) socket() string             { return p.Stack.OS.PHP.Socket(pmaPoolName) }

// Temporary logins are named skppma_<expiry unix time>_<random>, so expired
// ones can be found and dropped without keeping any state.
var pmaUserRe = regexp.MustCompile(`^skppma_([0-9]{10})_[0-9a-f]{8}$`)

// PMAOps installs phpMyAdmin and manages its temporary logins.
type PMAOps struct {
	Stack *WebStack
	DB    *DBOps
	// PanelUser owns the pool's socket.
	PanelUser string
	// Now is the clock; tests replace it.
	Now func() time.Time
	// SHA256 overrides the pinned checksum (tests).
	SHA256 string

	mu sync.Mutex // install
}

func (p *PMAOps) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// php picks the newest installed PHP version phpMyAdmin supports.
func (p *PMAOps) php() string {
	for _, v := range slices.Backward(stack.PHPVersions) {
		if v <= pmaMaxPHP && p.Stack.phpInstalled(v) {
			return v
		}
	}
	return ""
}

// poolPHP returns the PHP version whose pool directory holds the pool file.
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

func (p *PMAOps) Status() agentproto.PMAStatus {
	st := agentproto.PMAStatus{Latest: PMAVersion, Version: p.installedVersion()}
	if st.Version == "" {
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
		st.Socket, st.Root = p.socket(), pmaApp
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

// Login creates a MariaDB user that can use every database of the site
// (names "<slug>_…") and nothing else, valid for p.Minutes.
func (p *PMAOps) Login(ctx context.Context, lp agentproto.PMALoginParams) (agentproto.PMALoginResult, error) {
	if _, err := p.Sweep(ctx); err != nil {
		return agentproto.PMALoginResult{}, err
	}
	expires := p.now().Add(time.Duration(lp.Minutes) * time.Minute).Truncate(time.Second)
	res := agentproto.PMALoginResult{
		User:     fmt.Sprintf("skppma_%d_%s", expires.Unix(), randomHex(4)),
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

// Sweep drops expired temporary logins. Without a running MariaDB there is
// nothing to drop.
func (p *PMAOps) Sweep(ctx context.Context) (agentproto.PMASweepResult, error) {
	if !p.DB.installed() {
		return agentproto.PMASweepResult{}, nil
	}
	rows, err := p.DB.sql(ctx, `SELECT User FROM mysql.user WHERE User LIKE 'skppma\_%';`)
	if err != nil {
		return agentproto.PMASweepResult{}, err
	}
	return p.drop(ctx, rows, func(name string) bool {
		m := pmaUserRe.FindStringSubmatch(name)
		if m == nil {
			return false // not ours: leave it alone
		}
		exp, _ := strconv.ParseInt(m[1], 10, 64)
		return !time.Unix(exp, 0).After(p.now())
	})
}

// dropPMALogins drops every temporary phpMyAdmin login that can reach a
// site's databases (the site is being deleted; its name may be reused).
func (d *DBOps) dropPMALogins(ctx context.Context, slug string) error {
	rows, err := d.sql(ctx, fmt.Sprintf(`SELECT User FROM mysql.db WHERE User LIKE 'skppma\_%%' AND Db = '%s';`, strings.ReplaceAll(likePrefix(slug), `\`, `\\`)))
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
	s.Register(Op{Name: agentproto.OpPMAStatus, Handle: Typed(func(_ context.Context, _ NoParams) (agentproto.PMAStatus, error) {
		return p.Status(), nil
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
