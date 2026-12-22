package main

import (
	"context"
	"os"
)

// waitForParent returns when the program that started this one ends. When it
// cannot be watched it returns only with ctx.
func waitForParent(ctx context.Context) {
	parent, err := os.FindProcess(os.Getppid())
	if err == nil {
		if _, err = parent.Wait(); err == nil {
			return
		}
	}
	<-ctx.Done()
}
