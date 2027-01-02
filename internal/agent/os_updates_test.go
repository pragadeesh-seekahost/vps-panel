package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// osUpdateServer plays a server during a system update: which packages dpkg has left half done,
// which services run, and what each update step changes.
type osUpdateServer struct {
	mu         sync.Mutex
	cmds       []string
	unfinished string
	stopped    map[string]bool
	onUpgrade  func(*osUpdateServer)
	onFinish   func(*osUpdateServer)
}

func (o *osUpdateServer) run(_ context.Context, name string, args ...string) ([]byte, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	line := strings.Join(append([]string{name}, args...), " ")
	o.cmds = append(o.cmds, line)
	switch {
	case name == "dpkg-query" && !strings.Contains(line, "${Version}"):
		return []byte(o.unfinished), nil
	case name == "systemctl" && len(args) == 3 && args[0] == "is-active":
		if o.stopped[strings.TrimSuffix(args[2], ".service")] {
			return nil, errors.New("exit status 3")
		}
	case strings.HasSuffix(line, " dist-upgrade") && o.onUpgrade != nil:
		o.onUpgrade(o)
		if o.unfinished != "" {
			return nil, errors.New("exit status 100")
		}
	case strings.HasSuffix(line, "--configure -a") && o.onFinish != nil:
		o.onFinish(o)
	}
	return nil, nil
}

func (o *osUpdateServer) index(part string) int {
	for i, c := range o.cmds {
		if strings.Contains(c, part) {
			return i
		}
	}
	return -1
}

func newOSUpdateTest(t *testing.T, free map[string]uint64) (*SecurityOps, *osUpdateServer) {
	t.Helper()
	w, _ := newTestStack(t)
	o := &osUpdateServer{stopped: map[string]bool{}}
	w.Run = o.run
	w.FreeBytes = func(path string) (uint64, error) {
		if n, ok := free[path]; ok {
			return n, nil
		}
		return 50 << 30, nil
	}
	serviceReturnWait = 0
	t.Cleanup(func() { serviceReturnWait = defaultServiceReturnWait })
	return &SecurityOps{Stack: w}, o
}

func code(err error) string {
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestUpdateThatStopsAtAQuestionIsLeftForAPerson(t *testing.T) {
	sec, o := newOSUpdateTest(t, nil)
	o.onUpgrade = func(o *osUpdateServer) { o.unfinished = "grub-pc|iF \nnginx|ii \n" }
	_, err := sec.Updates(context.Background(), "install")
	if code(err) != agentproto.CodeConflict || !strings.Contains(err.Error(), "(grub-pc)") || !strings.Contains(err.Error(), "Finish in terminal") {
		t.Fatalf("err %v", err)
	}
	if got := sec.Audit(context.Background()).UnfinishedUpdates; len(got) != 1 || got[0] != "grub-pc" {
		t.Fatalf("audit %v", got)
	}
}

func TestEarlierUnfinishedInstallIsFinishedFirst(t *testing.T) {
	sec, o := newOSUpdateTest(t, nil)
	o.unfinished = "libfoo|iU \n"
	o.onFinish = func(o *osUpdateServer) { o.unfinished = "" }
	if _, err := sec.Updates(context.Background(), "install"); err != nil {
		t.Fatal(err)
	}
	finish, refresh, upgrade := o.index("--configure -a"), o.index("apt-get -q -o DPkg::Lock::Timeout=600 -o Acquire::Retries=5 update"), o.index(" dist-upgrade")
	if finish < 0 || finish > refresh || refresh > upgrade {
		t.Fatalf("order finish %d, refresh %d, upgrade %d:\n%s", finish, refresh, upgrade, strings.Join(o.cmds, "\n"))
	}
}

func TestUnfinishedInstallThatNeedsAnAnswerStopsBeforeTheUpdate(t *testing.T) {
	sec, o := newOSUpdateTest(t, nil)
	o.unfinished = "grub-pc|iF \n"
	_, err := sec.Updates(context.Background(), "install")
	if code(err) != agentproto.CodeConflict || o.index(" dist-upgrade") >= 0 {
		t.Fatalf("err %v, commands:\n%s", err, strings.Join(o.cmds, "\n"))
	}
}

func TestServicesThatDoNotComeBackAreNamed(t *testing.T) {
	sec, o := newOSUpdateTest(t, nil)
	o.onUpgrade = func(o *osUpdateServer) { o.stopped[sec.Stack.OS.Services.WebServer] = true }
	o.stopped[sec.Stack.OS.Services.Redis] = true
	_, err := sec.Updates(context.Background(), "install")
	if err == nil || !strings.Contains(err.Error(), "stopped and did not start again: "+sec.Stack.OS.Services.WebServer+".") {
		t.Fatalf("err %v", err)
	}
}

func TestFullDiskOrBootAreaStopsBeforeAnything(t *testing.T) {
	for path, free := range map[string]uint64{"/": 1 << 30, "/boot": 150 << 20} {
		sec, o := newOSUpdateTest(t, map[string]uint64{path: free})
		_, err := sec.Updates(context.Background(), "install")
		if code(err) != agentproto.CodeNoSpace || o.index("systemd-run") >= 0 {
			t.Fatalf("%s: err %v, commands:\n%s", path, err, strings.Join(o.cmds, "\n"))
		}
	}
}

func TestPrepareOnlyRepairsTheBootDisk(t *testing.T) {
	sec, o := newOSUpdateTest(t, nil)
	if _, err := sec.Updates(context.Background(), "prepare"); err != nil {
		t.Fatal(err)
	}
	if o.index("systemd-run") >= 0 {
		t.Fatalf("prepare installed something:\n%s", strings.Join(o.cmds, "\n"))
	}
}
