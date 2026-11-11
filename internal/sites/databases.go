package sites

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"math/big"
	"regexp"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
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
		return "", Invalid("use 1-32 lowercase letters, digits or _")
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

// Databases lists the site's databases and users.
func (svc *Service) Databases(ctx context.Context, site Site) (agentproto.DBListResult, error) {
	var res agentproto.DBListResult
	err := svc.agent.Call(ctx, agentproto.OpDBList, agentproto.DBSiteParams{Slug: site.Slug}, &res)
	return res, err
}

func (svc *Service) CreateDatabase(ctx context.Context, site Site, suffix string) (string, error) {
	name, err := DBName(site, suffix)
	if err != nil {
		return "", err
	}
	return name, svc.agent.Call(ctx, agentproto.OpDBCreate, agentproto.DBNameParams{Slug: site.Slug, Name: name}, nil)
}

// DropDatabase deletes a database the site's WordPress does not use.
func (svc *Service) DropDatabase(ctx context.Context, site Site, name string) error {
	if err := svc.notWordPressDB(ctx, site, name, ""); err != nil {
		return err
	}
	return svc.dropDatabase(ctx, site, name)
}

func (svc *Service) dropDatabase(ctx context.Context, site Site, name string) error {
	return svc.agent.Call(ctx, agentproto.OpDBDrop, agentproto.DBNameParams{Slug: site.Slug, Name: name}, nil)
}

// notWordPressDB refuses to change what the site's WordPress connects with:
// its database (db) or its user (user). wp-config.php holds them, so the
// site would go down; removing WordPress removes both.
func (svc *Service) notWordPressDB(ctx context.Context, site Site, db, user string) error {
	app, err := svc.app(ctx, site.ID)
	if err != nil || app == nil {
		return err
	}
	switch {
	case db != "" && db == app.DBName:
		return Invalid("WordPress on this site uses " + db + "; deleting it would take the site down. To remove both, remove WordPress (WordPress tab)")
	case user != "" && user == app.DBUser:
		return Invalid("WordPress on this site signs in to MariaDB as " + user + " (the password is in wp-config.php); changing or deleting this user would take the site down")
	}
	return nil
}

// ApplyDatabaseUser creates or updates a database user. generate makes a new
// password, which is returned (the only time it can be seen).
func (svc *Service) ApplyDatabaseUser(ctx context.Context, site Site, name, password string, generate bool, dbs []string) (string, error) {
	if err := svc.notWordPressDB(ctx, site, "", name); err != nil {
		return "", err
	}
	return svc.applyDatabaseUser(ctx, site, name, password, generate, dbs)
}

func (svc *Service) applyDatabaseUser(ctx context.Context, site Site, name, password string, generate bool, dbs []string) (string, error) {
	if generate {
		password = GeneratePassword()
	}
	if dbs == nil {
		dbs = []string{}
	}
	err := svc.agent.Call(ctx, agentproto.OpDBUserApply, agentproto.DBUserApplyParams{Slug: site.Slug, Name: name, Password: password, DBs: dbs}, nil)
	if err != nil {
		return "", err
	}
	if generate {
		return password, nil
	}
	return "", nil
}

// DropDatabaseUser deletes a database user the site's WordPress does not use.
func (svc *Service) DropDatabaseUser(ctx context.Context, site Site, name string) error {
	if err := svc.notWordPressDB(ctx, site, "", name); err != nil {
		return err
	}
	return svc.dropDatabaseUser(ctx, site, name)
}

func (svc *Service) dropDatabaseUser(ctx context.Context, site Site, name string) error {
	return svc.agent.Call(ctx, agentproto.OpDBUserDrop, agentproto.DBNameParams{Slug: site.Slug, Name: name}, nil)
}

func (svc *Service) ExportDatabase(ctx context.Context, site Site, name string, w io.Writer) error {
	sa, err := svc.streamAgent()
	if err != nil {
		return err
	}
	return sa.Download(ctx, agentproto.OpDBExport, agentproto.DBNameParams{Slug: site.Slug, Name: name}, w, nil)
}

// size is the upload's length when known (-1 or 0 when not).
func (svc *Service) ImportDatabase(ctx context.Context, site Site, name string, size int64, r io.Reader) (agentproto.DBImportResult, error) {
	var res agentproto.DBImportResult
	sa, err := svc.streamAgent()
	if err != nil {
		return res, err
	}
	err = sa.Upload(ctx, agentproto.OpDBImport, agentproto.DBNameParams{Slug: site.Slug, Name: name, Size: max(size, 0)}, r, &res)
	return res, err
}
