package main

import (
	"fmt"

	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

func runPlatform() error {
	p, err := platform.Detect("/")
	if err != nil {
		return err
	}
	fmt.Printf("%s (%s)\n", p.Key, p.Name)
	return nil
}
