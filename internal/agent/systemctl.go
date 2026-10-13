package agent

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Systemctl implements ServiceManager by running systemctl with a fixed argv.
// Unit names reach it only after validUnit has accepted them.
type Systemctl struct {
	Path string // defaults to "systemctl"
}

func (s Systemctl) bin() string {
	if s.Path != "" {
		return s.Path
	}
	return "systemctl"
}

func (s Systemctl) Status(ctx context.Context, unit string) (agentproto.ServiceStatus, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, s.bin(), "show", "--no-pager",
		"--property=Id,Description,LoadState,ActiveState,SubState,UnitFileState,MainPID,ActiveEnterTimestamp",
		"--", unit+".service")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if isNoSystemd(stderr.String()) {
			return agentproto.ServiceStatus{}, errNoSystemd
		}
		return agentproto.ServiceStatus{}, fmt.Errorf("systemctl show %s: %w: %s", unit, err, strings.TrimSpace(stderr.String()))
	}
	st := parseShow(unit, out)
	if st.LoadState == "not-found" {
		return st, ErrUnitNotFound
	}
	return st, nil
}

func (s Systemctl) Action(ctx context.Context, action, unit string) error {
	if _, err := s.Status(ctx, unit); err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, s.bin(), action, "--no-ask-password", "--", unit+".service")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl %s %s: %w: %s", action, unit, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

var errNoSystemd = &agentproto.Error{Code: agentproto.CodeInternal, Message: "systemd is not running on this server"}

func isNoSystemd(stderr string) bool {
	return strings.Contains(stderr, "not been booted with systemd") || strings.Contains(stderr, "Failed to connect to bus")
}

func parseShow(unit string, out []byte) agentproto.ServiceStatus {
	st := agentproto.ServiceStatus{Unit: unit}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "Description":
			st.Description = v
		case "LoadState":
			st.LoadState = v
		case "ActiveState":
			st.ActiveState = v
		case "SubState":
			st.SubState = v
		case "UnitFileState":
			st.UnitFileState = v
		case "MainPID":
			st.MainPID, _ = strconv.Atoi(v)
		case "ActiveEnterTimestamp":
			st.ActiveSince = v
		}
	}
	return st
}
