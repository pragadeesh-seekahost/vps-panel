package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrBootDiskUnknown: GRUB's saved boot disk is gone and the disk the server starts from cannot be
// told for certain (RAID, LVM, several disks), so only a person can answer GRUB's question.
var ErrBootDiskUnknown = errors.New("the disk this server starts from could not be told for certain")

const grubCoreImage = "/boot/grub/i386-pc/core.img"

var plainDisk = regexp.MustCompile(`^/dev/(sd[a-z]+|vd[a-z]+|xvd[a-z]+|hd[a-z]+|nvme[0-9]+n[0-9]+)$`)

// RepairBootDisk gives GRUB the disk the server starts from when the one it saved no longer exists,
// which happens when a VPS is made from a template. GRUB would otherwise stop every update of
// itself at a question, and an unattended one fails halfway. The answer is the one a person gives
// at that question: the whole disk holding /boot, by its stable name.
func (a *apt) RepairBootDisk(ctx context.Context, step Step) error {
	if !a.unpacked(ctx, "grub-pc") {
		return nil
	}
	if _, err := os.Stat(a.path(grubCoreImage)); err != nil {
		return nil
	}
	saved, ok := a.grubInstallDevices(ctx)
	if !ok || a.allExist(saved) {
		return nil
	}
	out, err := a.run(ctx, "grub-probe", "--target=disk", "/boot")
	disk := strings.TrimSpace(string(out))
	if err != nil || !plainDisk.MatchString(disk) {
		return ErrBootDiskUnknown
	}
	return a.Preseed(ctx, step, []string{"grub-pc grub-pc/install_devices multiselect " + a.stableName(disk)})
}

// unpacked reports whether dpkg has the package's files, set up or not: a GRUB update that failed
// at its question leaves grub-pc half set up, and that is when its disk needs repairing.
func (a *apt) unpacked(ctx context.Context, name string) bool {
	out, _ := a.run(ctx, "dpkg-query", "-W", "-f", "${Package}|${db:Status-Abbrev}\n", name)
	for line := range strings.SplitSeq(string(out), "\n") {
		if pkg, st, ok := strings.Cut(line, "|"); ok && pkg == name && len(st) >= 2 {
			return !strings.ContainsRune("nc", rune(st[1]))
		}
	}
	return false
}

// grubInstallDevices reads the saved answer; ok is false when debconf could not be read, as while
// another install holds it.
func (a *apt) grubInstallDevices(ctx context.Context) ([]string, bool) {
	out, err := a.run(ctx, "debconf-show", "grub-pc")
	if err != nil {
		return nil, false
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimLeft(line, "* ")
		if v, found := strings.CutPrefix(line, "grub-pc/install_devices:"); found {
			var devs []string
			for d := range strings.SplitSeq(v, ",") {
				if d = strings.TrimSpace(d); d != "" {
					devs = append(devs, d)
				}
			}
			return devs, true
		}
	}
	return nil, true
}

func (a *apt) allExist(devs []string) bool {
	if len(devs) == 0 {
		return false
	}
	for _, d := range devs {
		if _, err := os.Stat(a.path(d)); err != nil {
			return false
		}
	}
	return true
}

// stableName is the disk's /dev/disk/by-id link, which survives a device renaming, as GRUB itself
// saves it; the plain name when there is none.
func (a *apt) stableName(disk string) string {
	links, _ := filepath.Glob(a.path("/dev/disk/by-id/*"))
	for _, l := range links {
		if strings.Contains(filepath.Base(l), "-part") {
			continue
		}
		if target, err := filepath.EvalSymlinks(l); err == nil && target == a.path(disk) {
			return "/dev/disk/by-id/" + filepath.Base(l)
		}
	}
	return disk
}
