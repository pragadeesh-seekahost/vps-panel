package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func rollbackErr(cause, undo error) error {
	if undo == nil {
		return cause
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: cause.Error() + "; putting the previous files back also failed (" + undo.Error() + "), so the site may be half restored: restore again, or use the safety backup taken before this restore"}
}

func (b *BackupOps) Restore(ctx context.Context, p agentproto.BackupRestoreParams) (agentproto.BackupRestoreResult, error) {
	r, err := b.newRestore(ctx, p)
	if err != nil {
		return agentproto.BackupRestoreResult{DBs: []string{}}, err
	}
	defer os.RemoveAll(r.stage) // RemoveAll never follows symlinks.
	if err := r.extract(ctx); err != nil {
		return r.res, err
	}
	if err := r.databases(ctx); err != nil {
		return r.res, err
	}
	switch {
	case !p.Files:
	case len(p.Paths) == 0:
		err = r.swapWholeSite(ctx)
	default:
		err = r.moveChosen(ctx)
	}
	return r.res, err
}

type restore struct {
	b          *BackupOps
	p          agentproto.BackupRestoreParams
	snapID     string
	uid, gid   int
	homeRel    string
	home       string
	stageName  string
	stage      string
	stagedRoot string
	res        agentproto.BackupRestoreResult
}

// Inside the site's root-owned home: the site cannot interfere while restic writes as root.
func (b *BackupOps) newRestore(ctx context.Context, p agentproto.BackupRestoreParams) (*restore, error) {
	uid, gid, err := b.Stack.siteUser(p.Slug)
	if err != nil {
		return nil, err
	}
	snap, err := b.siteSnapshot(ctx, p.Repo, p.Snapshot, p.Slug)
	if err != nil {
		return nil, err
	}
	r := &restore{b: b, p: p, snapID: snap.ID, uid: uid, gid: gid, homeRel: stack.HomeDir(p.Slug),
		stageName: restorePrefix + randomHex(6), res: agentproto.BackupRestoreResult{DBs: []string{}}}
	r.home = b.Stack.path(r.homeRel)
	r.stage = filepath.Join(r.home, r.stageName)
	cleanStaleRestores(r.home)
	if p.Files && len(p.Paths) == 0 && snap.Bytes > 0 {
		if err := b.Stack.requireFree(r.homeRel, uint64(snap.Bytes), "restore this backup"); err != nil {
			return nil, err
		}
	}
	if err := os.Mkdir(r.stage, 0o700); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *restore) dumpDir() string {
	return path.Join(r.b.StateDir, backupStaging, r.p.Slug, "databases")
}

func (r *restore) publicInSnapshot() string { return path.Join(r.homeRel, "public") }

func (r *restore) extract(ctx context.Context) error {
	var includes []string
	if r.p.Files && len(r.p.Paths) == 0 {
		includes = append(includes, r.b.Stack.path(r.publicInSnapshot()), r.b.Stack.path(path.Join(r.homeRel, "app")))
	}
	if r.p.Files {
		for _, x := range r.p.Paths {
			c, _ := relInPublic(x)
			includes = append(includes, r.b.Stack.path(path.Join(r.publicInSnapshot(), c)))
		}
	}
	for _, db := range r.p.DBs {
		includes = append(includes, r.b.Stack.path(path.Join(r.dumpDir(), dumpFile(db))))
	}
	args := []string{"restore", r.snapID, "--target", r.stage}
	for _, inc := range includes {
		args = append(args, "--include", inc)
	}
	if run, err := r.b.restic(ctx, r.p.Repo, nil, args...); err != nil {
		return resticError("restoring from the snapshot", run, err)
	}
	r.stagedRoot = filepath.Join(r.stage, r.b.Stack.Root)
	return nil
}

func (r *restore) databases(ctx context.Context) error {
	for _, db := range r.p.DBs {
		f, err := os.Open(filepath.Join(r.stagedRoot, r.dumpDir(), dumpFile(db)))
		if err != nil {
			return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the snapshot has no dump of database " + db}
		}
		err = r.b.restoreDatabase(ctx, r.p.Slug, db, f)
		f.Close()
		if err != nil {
			return err
		}
		r.res.DBs = append(r.res.DBs, db)
	}
	_ = os.RemoveAll(filepath.Join(r.stagedRoot, strings.TrimPrefix(r.b.StateDir, "/")))
	return nil
}

// The site cannot rename these itself (its home is root's); a failure puts the previous folders back.
func (r *restore) swapWholeSite(ctx context.Context) error {
	stagedPub := filepath.Join(r.stagedRoot, r.publicInSnapshot())
	if _, err := os.Lstat(stagedPub); err != nil {
		return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the snapshot has no website files"}
	}
	if err := r.swap(stagedPub, filepath.Join(r.home, "public"), "previous-public"); err != nil {
		return err
	}
	r.res.Files = 1
	stagedApp := filepath.Join(r.stagedRoot, r.homeRel, "app")
	if _, err := os.Lstat(stagedApp); err != nil {
		return nil
	}
	if err := r.swap(stagedApp, filepath.Join(r.home, "app"), "previous-app"); err != nil {
		return r.undoPublic(err)
	}
	r.res.Files++
	r.restartApp(ctx)
	return nil
}

func (r *restore) swap(staged, live, keep string) error {
	if err := lchownTree(staged, r.uid, r.gid); err != nil {
		return err
	}
	old := filepath.Join(r.stage, keep)
	if err := os.Rename(live, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staged, live); err != nil {
		return rollbackErr(err, os.Rename(old, live))
	}
	return nil
}

func (r *restore) undoPublic(cause error) error {
	pub := filepath.Join(r.home, "public")
	undo := os.Rename(pub, filepath.Join(r.stage, "failed-public"))
	if undo == nil {
		undo = os.Rename(filepath.Join(r.stage, "previous-public"), pub)
	}
	return rollbackErr(cause, undo)
}

func (r *restore) restartApp(ctx context.Context) {
	if _, err := os.Stat(r.b.Stack.path(stack.AppUnitFile(r.p.Slug))); err != nil {
		return
	}
	if out, err := r.b.Stack.run(ctx, "systemctl", "try-restart", stack.AppUnit(r.p.Slug)+".service"); err != nil {
		r.res.Warning = "the app's code was put back but the app did not restart: " + tail(out, 500, err) + ". Start it from the App tab"
	}
}

func (r *restore) moveChosen(ctx context.Context) error {
	if err := lchownTree(r.stage, r.uid, r.gid); err != nil {
		return err
	}
	stagedPub := filepath.Join(r.stagedRoot, r.publicInSnapshot())
	for i, x := range r.p.Paths {
		c, _ := relInPublic(x)
		src := filepath.Join(stagedPub, c)
		if _, err := os.Lstat(src); err != nil {
			return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the snapshot has no public/" + c}
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(src, r.home), "/")
		if err := r.moveInto(ctx, rel, "public/"+c, fmt.Sprintf("%s/replaced-%d", r.stageName, i)); err != nil {
			return err
		}
		r.res.Files++
	}
	return nil
}

func (r *restore) moveInto(ctx context.Context, src, dst, aside string) error {
	if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "stat", Path: dst}); err == nil {
		if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "rename", Path: dst, To: aside}); err != nil {
			return err
		}
	}
	if parent := path.Dir(dst); parent != "public" {
		if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "stat", Path: parent}); err != nil {
			if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "mkdir", Path: parent}); err != nil {
				return err
			}
		}
	}
	_, err := r.fileOp(ctx, agentproto.FSRequest{Op: "rename", Path: src, To: dst})
	return err
}

func (r *restore) fileOp(ctx context.Context, req agentproto.FSRequest) (agentproto.FSResponse, error) {
	req.Slug = r.p.Slug
	return r.b.Files.call(ctx, req, nil, nil)
}

func cleanStaleRestores(home string) {
	stale, _ := filepath.Glob(filepath.Join(home, restorePrefix+"*"))
	for _, dir := range stale {
		pub := filepath.Join(home, "public")
		if _, err := os.Lstat(pub); errors.Is(err, os.ErrNotExist) {
			_ = os.Rename(filepath.Join(dir, "previous-public"), pub)
		}
		app := filepath.Join(home, "app")
		if _, err := os.Lstat(app); errors.Is(err, os.ErrNotExist) {
			_ = os.Rename(filepath.Join(dir, "previous-app"), app)
		}
		_ = os.RemoveAll(dir)
	}
}

// MariaDB keeps database-level grants when a database is dropped.
func (b *BackupOps) restoreDatabase(ctx context.Context, slug, db string, r io.Reader) error {
	if name, ok := strings.CutPrefix(db, pgPrefix); ok {
		return b.DB.pg().Replace(ctx, slug, name, r)
	}
	return b.DB.Replace(ctx, slug, db, r)
}

func lchownTree(dir string, uid, gid int) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(p, uid, gid)
	})
}
