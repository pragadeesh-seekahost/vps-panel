package sites

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"math/big"
	"regexp"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// StreamAgent is the agent client with streaming operations.
type StreamAgent interface {
	Agent
	Upload(ctx context.Context, op string, params any, r io.Reader, result any) error
	Download(ctx context.Context, op string, params any, w io.Writer, result any) error
}

var dbSuffixRe = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// DBName builds a database or database-user name from the part a person
// types: the site's slug, "_" and the suffix.
func DBName(site Site, suffix string) (string, error) {
	if !dbSuffixRe.MatchString(suffix) {
		return "", fault.Invalid("use 1-32 lowercase letters, digits or _")
	}
	return site.Slug + "_" + suffix, nil
}

// GeneratePassword returns a strong password that MariaDB, PHP config files
// and shells all accept without quoting.
func GeneratePassword() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789-_"
	b := make([]byte, 24)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[n.Int64()]
	}
	return string(b)
}

func (svc *Service) streamAgent() (StreamAgent, error) {
	sa, ok := svc.agent.(StreamAgent)
	if !ok {
		return nil, fmt.Errorf("agent client does not support streaming")
	}
	return sa, nil
}

// Engines are the database servers a site can use: MariaDB ("") and
// PostgreSQL ("postgres").
func ValidEngine(e string) error {
	if e != agentproto.EngineMariaDB && e != agentproto.EnginePostgres {
		return fault.Invalid("unknown database engine")
	}
	return nil
}

// DBs is a site's databases on one engine.
type DBs struct {
	svc    *Service
	engine string
}

// DBs returns the database operations for an engine ("" is MariaDB).
func (svc *Service) DBs(engine string) DBs { return DBs{svc: svc, engine: engine} }

// Databases lists the site's databases and users (MariaDB).
func (svc *Service) Databases(ctx context.Context, site Site) (agentproto.DBListResult, error) {
	return svc.DBs("").List(ctx, site)
}

func (svc *Service) CreateDatabase(ctx context.Context, site Site, suffix string) (string, error) {
	return svc.DBs("").Create(ctx, site, suffix)
}

// DropDatabase deletes a MariaDB database the site's WordPress does not use.
func (svc *Service) DropDatabase(ctx context.Context, site Site, name string) error {
	return svc.DBs("").Drop(ctx, site, name)
}

func (svc *Service) dropDatabase(ctx context.Context, site Site, name string) error {
	return svc.DBs("").drop(ctx, site, name)
}

// ApplyDatabaseUser creates or updates a MariaDB user.
func (svc *Service) ApplyDatabaseUser(ctx context.Context, site Site, name, password string, generate bool, dbs []string) (string, error) {
	return svc.DBs("").ApplyUser(ctx, site, name, password, generate, dbs)
}

func (svc *Service) applyDatabaseUser(ctx context.Context, site Site, name, password string, generate bool, dbs []string) (string, error) {
	return svc.DBs("").applyUser(ctx, site, name, password, generate, dbs)
}

// DropDatabaseUser deletes a MariaDB user the site's WordPress does not use.
func (svc *Service) DropDatabaseUser(ctx context.Context, site Site, name string) error {
	return svc.DBs("").DropUser(ctx, site, name)
}

func (svc *Service) dropDatabaseUser(ctx context.Context, site Site, name string) error {
	return svc.DBs("").dropUser(ctx, site, name)
}

// List returns the site's databases and users on this engine.
func (d DBs) List(ctx context.Context, site Site) (agentproto.DBListResult, error) {
	var res agentproto.DBListResult
	err := d.svc.agent.Call(ctx, agentproto.OpDBList, agentproto.DBSiteParams{Slug: site.Slug, Engine: d.engine}, &res)
	return res, err
}

func (d DBs) Create(ctx context.Context, site Site, suffix string) (string, error) {
	name, err := DBName(site, suffix)
	if err != nil {
		return "", err
	}
	return name, d.svc.agent.Call(ctx, agentproto.OpDBCreate, agentproto.DBNameParams{Slug: site.Slug, Name: name, Engine: d.engine}, nil)
}

// Drop deletes a database the site's WordPress does not use.
func (d DBs) Drop(ctx context.Context, site Site, name string) error {
	if err := d.notWordPressDB(ctx, site, name, ""); err != nil {
		return err
	}
	return d.drop(ctx, site, name)
}

func (d DBs) drop(ctx context.Context, site Site, name string) error {
	return d.svc.agent.Call(ctx, agentproto.OpDBDrop, agentproto.DBNameParams{Slug: site.Slug, Name: name, Engine: d.engine}, nil)
}

// notWordPressDB refuses to change what the site's WordPress connects with:
// its database (db) or its user (user). wp-config.php holds them, so the
// site would go down; removing WordPress removes both. WordPress uses
// MariaDB only.
func (d DBs) notWordPressDB(ctx context.Context, site Site, db, user string) error {
	if d.engine != agentproto.EngineMariaDB {
		return nil
	}
	app, err := d.svc.app(ctx, site.ID)
	if err != nil || app == nil {
		return err
	}
	switch {
	case db != "" && db == app.DBName:
		return fault.Invalid("WordPress on this site uses " + db + "; deleting it would take the site down. To remove both, remove WordPress (WordPress tab)")
	case user != "" && user == app.DBUser:
		return fault.Invalid("WordPress on this site signs in to MariaDB as " + user + " (the password is in wp-config.php); changing or deleting this user would take the site down")
	}
	return nil
}

// ApplyUser creates or updates a database user. generate makes a new
// password, which is returned (the only time it can be seen).
func (d DBs) ApplyUser(ctx context.Context, site Site, name, password string, generate bool, dbs []string) (string, error) {
	if err := d.notWordPressDB(ctx, site, "", name); err != nil {
		return "", err
	}
	return d.applyUser(ctx, site, name, password, generate, dbs)
}

func (d DBs) applyUser(ctx context.Context, site Site, name, password string, generate bool, dbs []string) (string, error) {
	if generate {
		password = GeneratePassword()
	}
	if dbs == nil {
		dbs = []string{}
	}
	err := d.svc.agent.Call(ctx, agentproto.OpDBUserApply, agentproto.DBUserApplyParams{Engine: d.engine, Slug: site.Slug, Name: name, Password: password, DBs: dbs}, nil)
	if err != nil {
		return "", err
	}
	if generate {
		return password, nil
	}
	return "", nil
}

// DropUser deletes a database user the site's WordPress does not use.
func (d DBs) DropUser(ctx context.Context, site Site, name string) error {
	if err := d.notWordPressDB(ctx, site, "", name); err != nil {
		return err
	}
	return d.dropUser(ctx, site, name)
}

func (d DBs) dropUser(ctx context.Context, site Site, name string) error {
	return d.svc.agent.Call(ctx, agentproto.OpDBUserDrop, agentproto.DBNameParams{Slug: site.Slug, Name: name, Engine: d.engine}, nil)
}

func (d DBs) Export(ctx context.Context, site Site, name string, w io.Writer) error {
	sa, err := d.svc.streamAgent()
	if err != nil {
		return err
	}
	return sa.Download(ctx, agentproto.OpDBExport, agentproto.DBNameParams{Slug: site.Slug, Name: name, Engine: d.engine}, w, nil)
}

// Import loads a dump; size is the upload's length when known (-1 or 0
// when not).
func (d DBs) Import(ctx context.Context, site Site, name string, size int64, r io.Reader) (agentproto.DBImportResult, error) {
	var res agentproto.DBImportResult
	sa, err := d.svc.streamAgent()
	if err != nil {
		return res, err
	}
	err = sa.Upload(ctx, agentproto.OpDBImport, agentproto.DBNameParams{Slug: site.Slug, Name: name, Size: max(size, 0), Engine: d.engine}, r, &res)
	return res, err
}
