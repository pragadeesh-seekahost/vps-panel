package main

import (
	"fmt"

	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

// runPlatform prints the system's profile, or fails with the supported
// systems. The installer runs it, so the list of supported systems lives
// in one place: package platform.
func runPlatform() error {
	p, err := platform.Detect("/")
	if err != nil {
		return err
	}
	fmt.Printf("%s (%s)\n", p.Key, p.Name)
	return nil
}
