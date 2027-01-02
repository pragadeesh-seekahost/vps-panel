package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type aptScript struct {
	root     string
	cmds     []string
	out      func(cmd string) (string, error)
	preseeds []string
}

func (s *aptScript) run(_ context.Context, name string, args ...string) ([]byte, error) {
	cmd := strings.Join(append([]string{name}, args...), " ")
	s.cmds = append(s.cmds, cmd)
	if name == "debconf-set-selections" {
		b, _ := os.ReadFile(filepath.Join(s.root, args[len(args)-1]))
		s.preseeds = append(s.preseeds, strings.TrimSpace(string(b)))
	}
	out, err := s.out(cmd)
	if name == "systemd-run" {
		for _, a := range args {
			if log, ok := strings.CutPrefix(a, "--property=StandardOutput=file:"); ok {
				_ = os.WriteFile(filepath.Join(s.root, log), []byte(out), 0o600)
			}
		}
		return nil, err
	}
	return []byte(out), err
}

func newAptScript(t *testing.T, out func(cmd string) (string, error)) (*apt, *aptScript) {
	t.Helper()
	s := &aptScript{root: t.TempDir(), out: out}
	if err := os.MkdirAll(filepath.Join(s.root, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, _ := ByKey("ubuntu-24.04")
	return p.PackageManager(s.run, s.root).(*apt), s
}

func noStep(string, []byte, error) error { return nil }

// A package install writes to a file, not to the agent, so it finishes even if the agent stops.
func TestAptOutputComesFromTheUnitsFile(t *testing.T) {
	a, s := newAptScript(t, func(cmd string) (string, error) {
		return "Setting up nginx", errors.New("exit status 100")
	})
	var got string
	err := a.Install(context.Background(), func(_ string, out []byte, err error) error { got = string(out); return err }, "nginx")
	if err == nil || got != "Setting up nginx" {
		t.Fatalf("output %q, err %v", got, err)
	}
	cmd := s.cmds[len(s.cmds)-1]
	for _, want := range []string{"--property=StandardError=inherit", "--setenv=DEBIAN_FRONTEND=noninteractive", "--setenv=UCF_FORCE_CONFFOLD=1", "-- apt-get"} {
		if strings.Contains(cmd, "--pipe") || !strings.Contains(cmd, want) {
			t.Fatalf("command lacks %s: %s", want, cmd)
		}
	}
	if logs, _ := filepath.Glob(filepath.Join(s.root, aptLogDir, "*")); len(logs) != 0 {
		t.Fatalf("logs left: %v", logs)
	}
}

func TestUnfinishedPackages(t *testing.T) {
	a, _ := newAptScript(t, func(cmd string) (string, error) {
		return "grub-pc|iF \nnginx|ii \nlibfoo|iU \nbar|iiR\nold|rc \nkernel|iW \n", nil
	})
	if got := a.Unfinished(context.Background()); !slices.Equal(got, []string{"grub-pc", "libfoo", "bar", "kernel"}) {
		t.Fatalf("unfinished %v", got)
	}
}

func TestFinishKeepsTheOwnersFiles(t *testing.T) {
	a, s := newAptScript(t, func(string) (string, error) { return "", nil })
	if err := a.Finish(context.Background(), noStep); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(s.cmds, "\n")
	if !strings.Contains(all, "-- dpkg --force-confdef --force-confold --configure -a") ||
		!strings.Contains(all, "Dpkg::Options::=--force-confold -f install") {
		t.Fatalf("commands:\n%s", all)
	}
}

func TestRepairBootDisk(t *testing.T) {
	const saved = "* grub-pc/install_devices: /dev/disk/by-id/ata-OLD_DISK\n  grub-pc/install_devices_empty: false\n"
	cases := []struct {
		name, installed, debconf, probe string
		debconfFails                    bool
		want                            string
		err                             error
	}{
		{name: "no GRUB for BIOS", installed: "grub-pc|un |\n", debconf: saved, probe: "/dev/sda"},
		{name: "GRUB removed, settings kept", installed: "grub-pc|rc |2.12\n", debconf: saved, probe: "/dev/sda"},
		{name: "GRUB's update failed at the question", installed: "grub-pc|iF |2.14\n", debconf: saved, probe: "/dev/sda",
			want: "grub-pc grub-pc/install_devices multiselect /dev/disk/by-id/ata-QEMU_HARDDISK_QM00001"},
		{name: "saved disk still there", installed: "grub-pc|ii |2.12\n", debconf: "* grub-pc/install_devices: /dev/sda\n", probe: "/dev/sda"},
		{name: "debconf busy", installed: "grub-pc|ii |2.12\n", debconfFails: true, probe: "/dev/sda"},
		{name: "template disk gone", installed: "grub-pc|ii |2.12\n", debconf: saved, probe: "/dev/sda",
			want: "grub-pc grub-pc/install_devices multiselect /dev/disk/by-id/ata-QEMU_HARDDISK_QM00001"},
		{name: "never saved", installed: "grub-pc|ii |2.12\n", debconf: "  grub-pc/install_devices_empty: false\n", probe: "/dev/vda",
			want: "grub-pc grub-pc/install_devices multiselect /dev/vda"},
		{name: "RAID", installed: "grub-pc|ii |2.12\n", debconf: saved, probe: "/dev/md0", err: ErrBootDiskUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, s := newAptScript(t, func(cmd string) (string, error) {
				switch {
				case strings.HasPrefix(cmd, "dpkg-query"):
					return c.installed, nil
				case strings.HasPrefix(cmd, "debconf-show"):
					if c.debconfFails {
						return "", errors.New("config.dat is locked by another process")
					}
					return c.debconf, nil
				case strings.HasPrefix(cmd, "grub-probe"):
					return c.probe + "\n", nil
				}
				return "", nil
			})
			for _, f := range []string{grubCoreImage, "/dev/sda", "/dev/vda"} {
				mustFile(t, filepath.Join(s.root, f))
			}
			if err := os.MkdirAll(filepath.Join(s.root, "dev/disk/by-id"), 0o755); err != nil {
				t.Fatal(err)
			}
			for link, target := range map[string]string{"ata-QEMU_HARDDISK_QM00001": "../../sda", "ata-QEMU_HARDDISK_QM00001-part1": "../../sda1"} {
				if err := os.Symlink(target, filepath.Join(s.root, "dev/disk/by-id", link)); err != nil {
					t.Fatal(err)
				}
			}
			err := a.RepairBootDisk(context.Background(), noStep)
			if !errors.Is(err, c.err) {
				t.Fatalf("err %v, want %v", err, c.err)
			}
			if got := strings.Join(s.preseeds, "\n"); got != c.want {
				t.Fatalf("answer %q, want %q", got, c.want)
			}
		})
	}
}

func mustFile(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}
