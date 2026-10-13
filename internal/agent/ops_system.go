package agent

import (
	"context"
	"os"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

func registerSystemOps(s *Server) {
	s.Register(Op{
		Name: agentproto.OpPing,
		Handle: Typed(func(context.Context, NoParams) (agentproto.PingResult, error) {
			return agentproto.PingResult{Version: version.Version, PID: os.Getpid()}, nil
		}),
	})
}
