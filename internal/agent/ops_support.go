package agent

import (
	"context"
	"io"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/support"
)

// SupportOps builds support bundles (secrets removed) for the panel.
type SupportOps struct {
	Cfg        config.Config
	ConfigPath string
}

func registerSupportOps(s *Server, o *SupportOps) {
	s.Register(Op{Name: agentproto.OpSupportBundle, Timeout: 3 * time.Minute, Download: TypedDownload(func(ctx context.Context, _ NoParams, w io.Writer) (struct{}, error) {
		env := support.DefaultEnv(o.Cfg, o.ConfigPath)
		return struct{}{}, support.Write(ctx, env, w)
	})})
}
