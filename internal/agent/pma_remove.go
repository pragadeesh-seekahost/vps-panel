package agent

import (
	"context"
	"fmt"
	"os"

	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Remove takes phpMyAdmin off the server when the panel goes, since only the panel can open it:
// every database login it made, its PHP-FPM pool, its files and its system user.
func (p *PMAOps) Remove(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.installedVersion() != "" && p.DB.installed() {
		rows, err := p.DB.sql(ctx, fmt.Sprintf(`SELECT User FROM mysql.user WHERE User LIKE '%s%%';`, likeLiteral(stack.PMALoginPrefix)))
		if err != nil {
			return err
		}
		if _, err := p.drop(ctx, rows, pmaUserRe.MatchString); err != nil {
			return err
		}
	}
	if err := p.removePools(ctx, ""); err != nil {
		return err
	}
	for _, dir := range []string{pmaBase, pmaState} {
		if err := os.RemoveAll(p.Stack.path(dir)); err != nil {
			return err
		}
	}
	if _, _, err := p.lookupUser(); err == nil {
		if out, err := p.Stack.run(ctx, "userdel", pmaUser); err != nil {
			return cmdError("removing system user "+pmaUser, out, err)
		}
	}
	return nil
}
