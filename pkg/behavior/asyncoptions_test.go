package behavior_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestAsyncOptionsDebounceMinLengthCancelAndPages(t *testing.T) {
	var (
		mu    sync.Mutex
		calls []string
		block = make(chan struct{})
		query *core.Signal[string]
		a     *behavior.AsyncOptions[string]
	)
	load := func(ctx context.Context, q string, page int) ([]string, bool, error) {
		mu.Lock()
		calls = append(calls, fmt.Sprintf("%s#%d", q, page))
		mu.Unlock()
		if q == "slow" {
			select {
			case <-block:
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}
		if q == "fail" {
			return nil, false, errors.New("offline")
		}
		return []string{fmt.Sprintf("%s-%d", q, page)}, page < 1, nil
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		query = core.NewSignal(cx, "")
		a = behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[string]{
			Query:     query.Get,
			Load:      load,
			MinLength: 2,
		})
		return core.Text{ContentFunc: func() string { return a.Status().String() + ":" + strings.Join(a.Items(), ",") }}
	}, desktopEnv)
	called := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(calls)
	}
	set := func(q string) {
		app.Post(func() { query.Set(q) })
		app.Settle()
	}
	if a.Status() != behavior.AsyncIdle {
		t.Fatalf("blank query status = %v", a.Status())
	}
	set("a")
	app.Advance(time.Second)
	if a.Status() != behavior.AsyncIdle || len(called()) != 0 {
		t.Fatalf("a query under MinLength loaded: %v %v", a.Status(), called())
	}
	// Typing fast loads once, for the last query.
	set("ap")
	app.Advance(100 * time.Millisecond)
	set("app")
	if a.Status() != behavior.AsyncLoading {
		t.Fatalf("status while debouncing = %v", a.Status())
	}
	app.Advance(behavior.DefaultAsyncDebounce)
	app.WaitUntil(time.Second, func() bool { return a.Status() == behavior.AsyncLoaded })
	if got := called(); !slices.Equal(got, []string{"app#0"}) || !slices.Equal(a.Items(), []string{"app-0"}) || !a.More() {
		t.Fatalf("calls = %v items = %v", got, a.Items())
	}
	app.Post(a.LoadMore)
	app.WaitUntil(time.Second, func() bool { return a.Status() == behavior.AsyncLoaded })
	if !slices.Equal(a.Items(), []string{"app-0", "app-1"}) || a.More() {
		t.Fatalf("after LoadMore items = %v more = %v", a.Items(), a.More())
	}
	// A newer query cancels the slow load; its result never lands.
	set("slow")
	app.Advance(behavior.DefaultAsyncDebounce)
	app.WaitUntil(time.Second, func() bool { return slices.Contains(called(), "slow#0") })
	set("fail")
	close(block)
	app.Advance(behavior.DefaultAsyncDebounce)
	app.WaitUntil(time.Second, func() bool { return a.Status() == behavior.AsyncFailed })
	if a.Err() == nil || a.Err().Error() != "offline" || slices.Contains(a.Items(), "slow-0") {
		t.Fatalf("err = %v items = %v", a.Err(), a.Items())
	}
	set("x")
	if a.Status() != behavior.AsyncIdle || len(a.Items()) != 0 {
		t.Fatalf("short query kept %v %v", a.Status(), a.Items())
	}
}
