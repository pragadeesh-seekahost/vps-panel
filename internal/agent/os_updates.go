package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

const (
	spaceOSUpdates uint64 = 500 << 20
	spaceBootFree  uint64 = 200 << 20
)

const defaultServiceReturnWait = 60 * time.Second

var serviceReturnWait = defaultServiceReturnWait

// installUpdates installs every waiting system update without a question, between checks: before,
// that it can finish; after, that nothing was left half done and the services that ran still run.
func (s *SecurityOps) installUpdates(ctx context.Context, step platform.Step) error {
	pm := s.Stack.pkgs()
	if err := s.prepareUpdates(ctx, pm, step); err != nil {
		return err
	}
	running := s.runningUnits(ctx)
	err := pm.Refresh(ctx, step)
	if err == nil {
		err = pm.UpgradeAll(ctx, step)
	}
	if left := pm.Unfinished(ctx); len(left) > 0 {
		return needsAnswer(left)
	}
	if err != nil {
		return err
	}
	return s.servicesBack(ctx, running)
}

func (s *SecurityOps) prepareUpdates(ctx context.Context, pm platform.PackageManager, step platform.Step) error {
	w := s.Stack
	if err := w.requireFree("/", spaceOSUpdates, "install the updates"); err != nil {
		return err
	}
	if free, err := w.freeBytes("/boot"); err == nil && free < spaceBootFree {
		return &agentproto.Error{Code: agentproto.CodeNoSpace, Message: fmt.Sprintf(
			"the boot area (/boot) has only %s free and a new kernel needs about %s. Remove old kernels first: in the server terminal, run apt autoremove --purge, then try again",
			format.Bytes(free), format.Bytes(spaceBootFree))}
	}
	err := pm.RepairBootDisk(ctx, step)
	if errors.Is(err, platform.ErrBootDiskUnknown) {
		err = step("GRUB's boot disk", []byte("GRUB's saved boot disk is gone, and "+err.Error()+". If this update includes GRUB, it waits for you to choose the disk."), nil)
	}
	if err != nil {
		return err
	}
	if len(pm.Unfinished(ctx)) == 0 {
		return nil
	}
	err = pm.Finish(ctx, step)
	if left := pm.Unfinished(ctx); len(left) > 0 {
		return needsAnswer(left)
	}
	return err
}

func needsAnswer(pkgs []string) error {
	return &agentproto.Error{Code: agentproto.CodeConflict, Message: "the update stopped at a question it cannot answer by itself (" +
		strings.Join(pkgs, ", ") + "). Nothing is lost: on the Security page, use Finish in terminal to answer it"}
}

func (s *SecurityOps) unfinishedUpdates(ctx context.Context) []string {
	if left := s.Stack.pkgs().Unfinished(ctx); left != nil {
		return left
	}
	return []string{}
}

func (s *SecurityOps) runningUnits(ctx context.Context) []string {
	var running []string
	for _, u := range ManagedUnits(s.Stack.OS) {
		if s.unitActive(ctx, u) {
			running = append(running, u)
		}
	}
	return running
}

func (s *SecurityOps) unitActive(ctx context.Context, u string) bool {
	_, err := s.Stack.run(ctx, "systemctl", "is-active", "--quiet", u+".service")
	return err == nil
}

// servicesBack waits for every service that ran before the update to run again: packages restart
// their own service, which takes a moment for a database.
func (s *SecurityOps) servicesBack(ctx context.Context, units []string) error {
	deadline := time.Now().Add(serviceReturnWait)
	for {
		var down []string
		for _, u := range units {
			if !s.unitActive(ctx, u) {
				down = append(down, u)
			}
		}
		if len(down) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the updates are installed, but these services stopped and did not start again: " +
				strings.Join(down, ", ") + ". Open Services on the Overview page to see their log and start them"}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
