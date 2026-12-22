//go:build !windows

package main

import (
	"context"
	"os"
	"time"
)

const parentPoll = 5 * time.Second

// waitForParent returns when the program that started this one ends (another
// process becomes the parent) or with ctx.
func waitForParent(ctx context.Context) {
	parent := os.Getppid()
	ticker := time.NewTicker(parentPoll)
	defer ticker.Stop()
	for os.Getppid() == parent {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
