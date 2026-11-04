//go:build !linux

package main

import "errors"

func runFSWorker([]string) error { return errors.New("fs-worker needs Linux") }
