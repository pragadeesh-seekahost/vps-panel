// Package version holds build metadata injected at link time via -ldflags.
package version

var (
	Version = "0.0.0-dev"
	Commit  = "unknown"
	Date    = "unknown"
)
