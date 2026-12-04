package agent

import (
	"errors"
	"fmt"
	"net"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// forbiddenLocal are folders a local repository may not live in.
var forbiddenLocal = []string{"/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/tmp", "/usr", "/var/lib", "/var/log", "/var/www", "/var/cache", "/opt/skpanel"}

func validRepo(r agentproto.BackupRepo) error {
	if len(r.Password) < 16 || len(r.Password) > 256 || strings.ContainsAny(r.Password, "\x00\n\r") {
		return errors.New("the repository password must have 16 to 256 characters")
	}
	switch r.Kind {
	case "local":
		return validLocalRepo(r.Path)
	case "s3":
		return validS3Repo(r)
	case "sftp":
		return validSFTPRepo(r)
	}
	return errors.New("the destination type must be local, s3 or sftp")
}

func validLocalRepo(path string) error {
	p := filepath.Clean(path)
	if !filepath.IsAbs(path) || p != strings.TrimSuffix(path, "/") || len(p) > 200 || strings.ContainsAny(p, "\x00\n\r:") {
		return errors.New("the folder must be an absolute path such as /var/backups/skpanel")
	}
	if p == "/" || p == "/var" || p == "/opt" || p == "/mnt" || p == "/srv" {
		return errors.New("choose a folder of its own, such as /var/backups/skpanel")
	}
	for _, f := range forbiddenLocal {
		if p == f || strings.HasPrefix(p, f+"/") {
			return fmt.Errorf("backups cannot be kept in %s; use /var/backups or a mounted disk", f)
		}
	}
	return nil
}

var (
	endpointHostRe = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
	sftpHostRe     = regexp.MustCompile(`^[A-Za-z0-9.:-]+$`)
)

func validS3Repo(r agentproto.BackupRepo) error {
	host, port, err := net.SplitHostPort(r.Endpoint)
	if err != nil {
		host, port = r.Endpoint, ""
	}
	if host == "" || len(host) > 253 || strings.ContainsAny(host, "/ \x00@") || !endpointHostRe.MatchString(host) {
		return errors.New("the endpoint must be a host name such as s3.amazonaws.com")
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return errors.New("invalid endpoint port")
		}
	}
	if !bucketRe.MatchString(r.Bucket) {
		return errors.New("invalid bucket name")
	}
	if !regionRe.MatchString(r.Region) {
		return errors.New("invalid region")
	}
	if !accessKeyRe.MatchString(r.AccessKey) || len(r.SecretKey) < 8 || len(r.SecretKey) > 256 || strings.ContainsAny(r.SecretKey, "\x00\n\r") {
		return errors.New("the access key and secret key are required")
	}
	return validRemotePath(r.Path, false)
}

func validSFTPRepo(r agentproto.BackupRepo) error {
	if r.Host == "" || len(r.Host) > 253 || !sftpHostRe.MatchString(r.Host) || strings.HasPrefix(r.Host, "-") {
		return errors.New("invalid SFTP host")
	}
	if r.Port < 0 || r.Port > 65535 {
		return errors.New("invalid SFTP port")
	}
	if !userRe.MatchString(r.User) {
		return errors.New("invalid SFTP user name")
	}
	return validRemotePath(r.Path, true)
}

func validRemotePath(p string, required bool) error {
	if p == "" {
		if required {
			return errors.New("the folder on the server is required")
		}
		return nil
	}
	if len(p) > 200 || strings.ContainsAny(p, "\x00\n\r ") || strings.Contains(p, "..") || !regexp.MustCompile(`^[A-Za-z0-9/._~-]+$`).MatchString(p) {
		return errors.New("the folder may use letters, digits and / . _ ~ -")
	}
	return nil
}

// relInPublic checks a path inside a site's public folder.
func relInPublic(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	c := path.Clean("/" + p)[1:]
	if c != strings.Trim(p, "/") || strings.HasPrefix(c, "..") || len(c) > 1024 || strings.ContainsAny(c, "\x00\n\r") {
		return "", errors.New("invalid path")
	}
	return c, nil
}

type backupRepoParams agentproto.BackupRepoParams

func (p backupRepoParams) Validate() error { return validRepo(p.Repo) }

type backupRunParams agentproto.BackupRunParams

func (p backupRunParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.System == (p.Slug != "") {
		return errors.New("back up either a site or the system configuration")
	}
	if p.Slug != "" {
		if err := stack.ValidSlug(p.Slug); err != nil {
			return err
		}
	}
	if len(p.DBs) > 100 {
		return errors.New("too many databases")
	}
	for _, db := range p.DBs {
		if p.System {
			return errors.New("the system snapshot has no databases")
		}
		if err := validDBName(p.Slug, strings.TrimPrefix(db, pgPrefix)); err != nil {
			return err
		}
	}
	for _, t := range p.Tags {
		if !backupTagRe.MatchString(t) || t == "system" || strings.HasPrefix(t, "site:") {
			return fmt.Errorf("invalid tag %q", t)
		}
	}
	return nil
}

type backupForgetParams agentproto.BackupForgetParams

func (p backupForgetParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.Tag != "system" && !(strings.HasPrefix(p.Tag, "site:") && stack.ValidSlug(strings.TrimPrefix(p.Tag, "site:")) == nil) {
		return errors.New("retention applies to site:<slug> or system")
	}
	for _, n := range []int{p.KeepLast, p.KeepDaily, p.KeepWeekly, p.KeepMonthly} {
		if n < 0 || n > 1000 {
			return errors.New("keep counts must be between 0 and 1000")
		}
	}
	if p.KeepLast+p.KeepDaily+p.KeepWeekly+p.KeepMonthly == 0 {
		return errors.New("keep at least one snapshot")
	}
	return nil
}

type backupCheckParams agentproto.BackupCheckParams

func (p backupCheckParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.ReadSubset < 0 || p.ReadSubset > 100 {
		return errors.New("the read subset is a percentage")
	}
	return nil
}

type backupSnapshotsParams agentproto.BackupSnapshotsParams

func (p backupSnapshotsParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.Tag != "" && !backupTagRe.MatchString(p.Tag) {
		return errors.New("invalid tag")
	}
	return nil
}

type backupLsParams agentproto.BackupLsParams

func (p backupLsParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if !snapshotIDRe.MatchString(p.Snapshot) {
		return errors.New("invalid snapshot id")
	}
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	_, err := relInPublic(p.Path)
	return err
}

type backupRestoreParams agentproto.BackupRestoreParams

func (p backupRestoreParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if !snapshotIDRe.MatchString(p.Snapshot) {
		return errors.New("invalid snapshot id")
	}
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if !p.Files && len(p.DBs) == 0 {
		return errors.New("choose files, databases or both")
	}
	if !p.Files && len(p.Paths) > 0 {
		return errors.New("paths need files")
	}
	if len(p.Paths) > 200 || len(p.DBs) > 100 {
		return errors.New("too many items")
	}
	for _, x := range p.Paths {
		if c, err := relInPublic(x); err != nil || c == "" {
			return errors.New("invalid path")
		}
	}
	for _, db := range p.DBs {
		if err := validDBName(p.Slug, strings.TrimPrefix(db, pgPrefix)); err != nil {
			return err
		}
	}
	return nil
}
