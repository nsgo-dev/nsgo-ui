package main

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// serverDelay waits d, as a server's answer would take, or until ctx is
// done. It may run on any goroutine. It waits on cx's clock rather than
// the system's, so tests move their clock instead of sleeping.
func serverDelay(ctx context.Context, cx *core.Scope, d time.Duration) error {
	fired := make(chan struct{})
	cx.Post(func() { cx.AfterFunc(d, func() { close(fired) }) })
	select {
	case <-fired:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
