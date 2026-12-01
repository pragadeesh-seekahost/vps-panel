package agent

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// ManagedUnits are the services the panel shows and may control on this
// system, in display order. Anything else is refused, including the
// panel's own units. Firewall units are not listed: ufw.service only loads
// the rules at boot and shows "inactive" while the firewall works; the
// firewall is managed in Security > Firewall, which reads its real state.
func ManagedUnits(p *platform.Profile) []string {
	if p == nil {
		return nil
	}
	s := p.Services
	units := []string{s.WebServer}
	for _, v := range stack.PHPVersions {
		units = append(units, p.PHP.FPMUnit(v))
	}
	return append(units, s.Database, s.PostgreSQL, s.Redis, s.Fail2ban, s.SSH, s.Cron, s.ClamDaemon, s.FreshClam)
}

// protectedUnit reports whether stopping the unit would cut the customer
// off the server.
func protectedUnit(p *platform.Profile, u string) bool { return u == p.Services.SSH }

var serviceActions = []string{"start", "stop", "restart", "reload"}

// unitNameRe is the form of a unit name; whether the panel manages the unit
// is checked against the system's profile when the operation runs.
var unitNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9@._-]{0,63}$`)

func validUnitName(u string) error {
	if !unitNameRe.MatchString(u) {
		return fmt.Errorf("invalid unit name %q", u)
	}
	return nil
}

// managedUnit refuses units the panel does not manage on this system.
func managedUnit(p *platform.Profile, u string) error {
	if slices.Contains(ManagedUnits(p), u) {
		return nil
	}
	return &agentproto.Error{Code: agentproto.CodeForbidden, Message: fmt.Sprintf("service %q is not managed by the panel", u)}
}

type serviceParams agentproto.ServiceParams

func (p serviceParams) Validate() error { return validUnitName(p.Unit) }

type serviceActionParams agentproto.ServiceActionParams

func (p serviceActionParams) Validate() error {
	if err := validUnitName(p.Unit); err != nil {
		return err
	}
	if !slices.Contains(serviceActions, p.Action) {
		return fmt.Errorf("action %q: want one of %v", p.Action, serviceActions)
	}
	return nil
}

// ErrUnitNotFound is returned by a ServiceManager when the unit is not installed.
var ErrUnitNotFound = errors.New("unit not found")

// ServiceManager abstracts systemd so the operations can be tested.
type ServiceManager interface {
	Status(ctx context.Context, unit string) (agentproto.ServiceStatus, error)
	Action(ctx context.Context, action, unit string) error
}

func registerServiceOps(s *Server, sm ServiceManager, os *platform.Profile) {
	status := func(ctx context.Context, u string) (agentproto.ServiceStatus, error) {
		st, err := sm.Status(ctx, u)
		st.Protected = protectedUnit(os, u)
		return st, err
	}
	s.Register(Op{
		Name: agentproto.OpServiceList,
		Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.ServiceListResult, error) {
			res := agentproto.ServiceListResult{Services: []agentproto.ServiceStatus{}}
			for _, u := range ManagedUnits(os) {
				st, err := status(ctx, u)
				if errors.Is(err, ErrUnitNotFound) {
					continue // not installed on this server
				}
				if err != nil {
					return res, err
				}
				res.Services = append(res.Services, st)
			}
			return res, nil
		}),
	})
	s.Register(Op{
		Name: agentproto.OpServiceStatus,
		Handle: Typed(func(ctx context.Context, p serviceParams) (agentproto.ServiceStatus, error) {
			if err := managedUnit(os, p.Unit); err != nil {
				return agentproto.ServiceStatus{}, err
			}
			st, err := status(ctx, p.Unit)
			if errors.Is(err, ErrUnitNotFound) {
				return st, &agentproto.Error{Code: agentproto.CodeNotFound, Message: fmt.Sprintf("service %s is not installed", p.Unit)}
			}
			return st, err
		}),
	})
	s.Register(Op{
		Name:    agentproto.OpServiceAction,
		Timeout: 2 * time.Minute,
		Handle: Typed(func(ctx context.Context, p serviceActionParams) (agentproto.ServiceStatus, error) {
			if err := managedUnit(os, p.Unit); err != nil {
				return agentproto.ServiceStatus{}, err
			}
			if p.Action == "stop" && protectedUnit(os, p.Unit) {
				return agentproto.ServiceStatus{}, &agentproto.Error{Code: agentproto.CodeForbidden, Message: fmt.Sprintf("stopping %s would lock you out of the server", p.Unit)}
			}
			if err := sm.Action(ctx, p.Action, p.Unit); err != nil {
				if errors.Is(err, ErrUnitNotFound) {
					return agentproto.ServiceStatus{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: fmt.Sprintf("service %s is not installed", p.Unit)}
				}
				return agentproto.ServiceStatus{}, err
			}
			return status(ctx, p.Unit)
		}),
	})
}

// Deps are the system integrations the agent's operations use; tests
// substitute fakes.
type Deps struct {
	// OS is the system's profile; nil on a system skpanel does not support,
	// where OSError says why and only operations that need no profile run.
	OS           *platform.Profile
	OSError      error
	Services     ServiceManager
	RootPassword *RootPassword
	Update       *UpdateOps
	Journal      *Journal
	Stack        *WebStack
	// Security needs Stack; its Stack and Files are filled in when unset.
	Security *SecurityOps
	// PanelUser is the panel's system user (owner of phpMyAdmin's socket).
	PanelUser string
	// Support builds support bundles.
	Support *SupportOps
}

// RegisterDefaultOps installs every operation.
func RegisterDefaultOps(s *Server, d Deps) {
	if d.Stack != nil && d.Stack.OS == nil {
		d.Stack.OS = d.OS
	}
	registerSystemOps(s)
	registerServiceOps(s, d.Services, d.OS)
	if d.RootPassword == nil {
		d.RootPassword = &RootPassword{}
	}
	registerRootPasswordOps(s, d.RootPassword)
	if d.Update != nil {
		registerUpdateOps(s, d.Update)
	}
	if d.Journal == nil {
		d.Journal = &Journal{}
	}
	registerLogOps(s, d.Journal, d.OS)
	if d.Support != nil {
		registerSupportOps(s, d.Support)
	}
	if d.Stack != nil {
		registerStackOps(s, d.Stack)
		if d.Stack.DB == nil {
			d.Stack.DB = &DBOps{Stack: d.Stack}
		}
		registerDBOps(s, d.Stack.DB)
		registerCronOps(s, d.Stack)
		registerSSHOps(s, d.Stack)
		files := &FileOps{Stack: d.Stack}
		registerFileOps(s, files)
		registerWPOps(s, &WPOps{Stack: d.Stack})
		registerPMAOps(s, &PMAOps{Stack: d.Stack, DB: d.Stack.DB, PanelUser: d.PanelUser})
		registerTerminalOps(s, &TerminalOps{Stack: d.Stack})
		if d.Security != nil {
			if d.Security.Stack == nil {
				d.Security.Stack = d.Stack
			}
			if d.Security.Files == nil {
				d.Security.Files = files
			}
			if d.Security.PanelUser == "" {
				d.Security.PanelUser = d.PanelUser
			}
			registerSecurityOps(s, d.Security)
			registerBackupOps(s, &BackupOps{Stack: d.Stack, Files: files, DB: d.Stack.DB, StateDir: d.Security.StateDir})
		}
	}
	if d.OS == nil {
		err := d.OSError
		if err == nil {
			err = errors.New("this system is not supported")
		}
		s.requireProfile(err)
	}
}
