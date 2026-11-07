package agent

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// managedUnits are the services the panel shows and may control, in display
// order. Anything else is refused, including the panel's own units.
var managedUnits = []string{
	"nginx",
	"php8.1-fpm", "php8.2-fpm", "php8.3-fpm", "php8.4-fpm",
	"mariadb",
	"redis-server",
	"fail2ban",
	// Not ufw: ufw.service only loads the rules at boot and shows
	// "inactive" while the firewall works; the firewall is managed in
	// Security > Firewall, which reads UFW's real state.
	"ssh",
	"cron",
	"clamav-daemon",
	"clamav-freshclam",
}

var phpFPMUnit = regexp.MustCompile(`^php8\.[0-9]-fpm$`)

// neverStop lists units whose stop would cut the customer off the server.
var neverStop = map[string]bool{"ssh": true}

var serviceActions = []string{"start", "stop", "restart", "reload"}

func validUnit(u string) error {
	if slices.Contains(managedUnits, u) || phpFPMUnit.MatchString(u) {
		return nil
	}
	return &agentproto.Error{Code: agentproto.CodeForbidden, Message: fmt.Sprintf("service %q is not managed by the panel", u)}
}

type serviceParams agentproto.ServiceParams

func (p serviceParams) Validate() error { return validUnit(p.Unit) }

type serviceActionParams agentproto.ServiceActionParams

func (p serviceActionParams) Validate() error {
	if err := validUnit(p.Unit); err != nil {
		return err
	}
	if !slices.Contains(serviceActions, p.Action) {
		return fmt.Errorf("action %q: want one of %v", p.Action, serviceActions)
	}
	if p.Action == "stop" && neverStop[p.Unit] {
		return &agentproto.Error{Code: agentproto.CodeForbidden, Message: fmt.Sprintf("stopping %s would lock you out of the server", p.Unit)}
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

func registerServiceOps(s *Server, sm ServiceManager) {
	s.Register(Op{
		Name: agentproto.OpServiceList,
		Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.ServiceListResult, error) {
			res := agentproto.ServiceListResult{Services: []agentproto.ServiceStatus{}}
			for _, u := range managedUnits {
				st, err := sm.Status(ctx, u)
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
			st, err := sm.Status(ctx, p.Unit)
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
			if err := sm.Action(ctx, p.Action, p.Unit); err != nil {
				if errors.Is(err, ErrUnitNotFound) {
					return agentproto.ServiceStatus{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: fmt.Sprintf("service %s is not installed", p.Unit)}
				}
				return agentproto.ServiceStatus{}, err
			}
			return sm.Status(ctx, p.Unit)
		}),
	})
}

// Deps are the system integrations the agent's operations use; tests
// substitute fakes.
type Deps struct {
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
	registerSystemOps(s)
	registerServiceOps(s, d.Services)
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
	registerLogOps(s, d.Journal)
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
			registerSecurityOps(s, d.Security)
			registerBackupOps(s, &BackupOps{Stack: d.Stack, Files: files, DB: d.Stack.DB, StateDir: d.Security.StateDir})
		}
	}
}
