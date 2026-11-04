//go:build linux

package main

import (
	"bufio"
	"errors"
	"flag"
	"os"
	"syscall"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fsworker"
)

// runFSWorker serves one file request for the agent. The agent starts it
// with the site user's uid and gid; it refuses to run as root.
func runFSWorker(args []string) error {
	fs := flag.NewFlagSet("fs-worker", flag.ContinueOnError)
	root := fs.String("root", "", "site home directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *root == "" {
		return errors.New("fs-worker: --root is required")
	}
	if os.Geteuid() == 0 && os.Getenv("SKPANEL_FSWORKER_ALLOW_ROOT") != "1" {
		return errors.New("fs-worker must not run as root")
	}
	syscall.Umask(0o022)
	w, err := fsworker.Open(*root)
	if err != nil {
		return err
	}
	defer w.Close()
	out := bufio.NewWriterSize(os.Stdout, 256<<10)
	serveErr := w.Serve(bufio.NewReaderSize(os.Stdin, 256<<10), out)
	if err := out.Flush(); serveErr == nil {
		serveErr = err
	}
	return serveErr
}
