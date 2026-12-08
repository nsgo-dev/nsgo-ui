package behavior

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

// AsyncStatus is where an AsyncOptions load stands.
type AsyncStatus uint8

const (
	// AsyncIdle is no load: the query is shorter than MinLength, or none
	// ran yet.
	AsyncIdle AsyncStatus = iota
	// AsyncLoading is a load waiting out its debounce or running.
	AsyncLoading
	// AsyncLoaded is the last load finished; Items holds what it found.
	AsyncLoaded
	// AsyncFailed is the last load finished with an error.
	AsyncFailed
)

func (s AsyncStatus) String() string {
	switch s {
	case AsyncLoading:
		return "loading"
	case AsyncLoaded:
		return "loaded"
	case AsyncFailed:
		return "error"
	}
	return "idle"
}

// DefaultAsyncDebounce is how long AsyncOptions waits after the query last
// changed before it loads, unless AsyncOptionsConfig.Debounce says
// otherwise.
const DefaultAsyncDebounce = 250 * time.Millisecond

// AsyncLoad loads the options for query, page 0 first and the next page
// as AsyncOptions.LoadMore asks; more reports that another page follows.
// It runs on a goroutine of its own and must not touch the UI; ctx is
// canceled as the query changes again or the owner goes, and what a
// canceled load returns is dropped.
type AsyncLoad[T any] func(ctx context.Context, query string, page int) (items []T, more bool, err error)

// AsyncOptionsConfig configures an AsyncOptions.
type AsyncOptionsConfig[T any] struct {
	// Query returns the text to load options for, as a combobox's input.
	// Tracked: each change starts a new load after Debounce.
	Query func() string
	// Load loads a page of options.
	Load AsyncLoad[T]
	// Debounce is how long the query has to stay the same before a load
	// starts; DefaultAsyncDebounce when 0, none when negative.
	Debounce time.Duration
	// MinLength is how many characters the trimmed query needs before
	// anything loads; shorter queries leave no items and AsyncIdle.
	MinLength int
	// ClearOnLoad empties Items as a new query starts loading; by
	// default the last items stay until the new ones arrive.
	ClearOnLoad bool
}

// AsyncOptions loads a list's options for a query as it changes, the
// shared shape of a combobox, command palette or select fed by a server:
// it waits for the typing to pause (Debounce), skips queries shorter than
// MinLength, cancels the load a newer query replaces and drops its
// result, and pages with LoadMore. Its state is tracked, so Items and
// Status drive the list and its status part.
type AsyncOptions[T any] struct {
	cx     *core.Scope
	opts   AsyncOptionsConfig[T]
	items  *core.Signal[[]T]
	status *core.Signal[AsyncStatus]
	err    *core.Signal[error]
	more   *core.Signal[bool]
	// gen counts the loads started, so a finished load that another
	// replaced is dropped; cancel stops the running one, stop its timer.
	gen    int
	cancel context.CancelFunc
	stop   func() bool
	query  string
	page   int
}

// NewAsyncOptions creates an AsyncOptions owned by cx; it loads for the
// query Query returns now, after Debounce.
func NewAsyncOptions[T any](cx *core.Scope, opts AsyncOptionsConfig[T]) *AsyncOptions[T] {
	if opts.Debounce == 0 {
		opts.Debounce = DefaultAsyncDebounce
	}
	never := func(a, b []T) bool { return false }
	a := &AsyncOptions[T]{
		cx:     cx,
		opts:   opts,
		items:  core.NewSignalFunc(cx, []T(nil), never),
		status: core.NewSignal(cx, AsyncIdle),
		err:    core.NewSignalFunc[error](cx, nil, func(x, y error) bool { return x == y }),
		more:   core.NewSignal(cx, false),
	}
	cx.Cleanup(a.halt)
	cx.Effect(func() {
		q := ""
		if opts.Query != nil {
			q = opts.Query()
		}
		cx.Untrack(func() { a.request(q) })
	})
	return a
}

// halt cancels the waiting or running load.
func (a *AsyncOptions[T]) halt() {
	a.gen++
	if a.stop != nil {
		a.stop()
		a.stop = nil
	}
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
}

// request starts loading page 0 for q after the debounce.
func (a *AsyncOptions[T]) request(q string) {
	a.halt()
	a.query, a.page = q, 0
	a.more.Set(false)
	a.err.Set(nil)
	if utf8.RuneCountInString(strings.TrimSpace(q)) < a.opts.MinLength {
		a.items.Set(nil)
		a.status.Set(AsyncIdle)
		return
	}
	if a.opts.ClearOnLoad {
		a.items.Set(nil)
	}
	a.status.Set(AsyncLoading)
	gen := a.gen
	if a.opts.Debounce < 0 {
		a.start(gen, q, 0)
		return
	}
	a.stop = a.cx.AfterFunc(a.opts.Debounce, func() {
		a.stop = nil
		if a.gen == gen {
			a.start(gen, q, 0)
		}
	})
}

// start runs the load of page for q on a goroutine of its own.
func (a *AsyncOptions[T]) start(gen int, q string, page int) {
	if a.opts.Load == nil {
		a.items.Set(nil)
		a.status.Set(AsyncLoaded)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	load := a.opts.Load
	go func() {
		items, more, err := load(ctx, q, page)
		if ctx.Err() != nil {
			return
		}
		a.cx.Post(func() { a.finish(gen, page, items, more, err) })
	}()
}

func (a *AsyncOptions[T]) finish(gen, page int, items []T, more bool, err error) {
	if gen != a.gen {
		return
	}
	a.cancel = nil
	if err != nil {
		a.err.Set(err)
		a.status.Set(AsyncFailed)
		return
	}
	if page > 0 {
		items = append(append([]T(nil), a.items.GetUntracked()...), items...)
	}
	a.page = page
	a.items.Set(items)
	a.more.Set(more)
	a.status.Set(AsyncLoaded)
}

// Items returns the options loaded for the query, every page so far.
// Tracked.
func (a *AsyncOptions[T]) Items() []T { return a.items.Get() }

// Status returns where the load stands. Tracked.
func (a *AsyncOptions[T]) Status() AsyncStatus { return a.status.Get() }

// Loading reports AsyncLoading. Tracked.
func (a *AsyncOptions[T]) Loading() bool { return a.status.Get() == AsyncLoading }

// Err returns the error the last load failed with, or nil. Tracked.
func (a *AsyncOptions[T]) Err() error { return a.err.Get() }

// More reports that another page follows the loaded ones. Tracked.
func (a *AsyncOptions[T]) More() bool { return a.more.Get() }

// LoadMore loads the next page, as a list scrolled near its end asks
// (a Listbox's OnEnd, a combobox's OnLoadMore), unless no page follows or
// a load is running. The page loads at once, without the debounce.
func (a *AsyncOptions[T]) LoadMore() {
	if !a.more.GetUntracked() || a.status.GetUntracked() == AsyncLoading {
		return
	}
	a.halt()
	a.more.Set(false)
	a.status.Set(AsyncLoading)
	a.start(a.gen, a.query, a.page+1)
}

// Reload loads the query again from its first page, at once, as a retry
// after an error does.
func (a *AsyncOptions[T]) Reload() {
	a.halt()
	if utf8.RuneCountInString(strings.TrimSpace(a.query)) < a.opts.MinLength {
		return
	}
	a.err.Set(nil)
	a.status.Set(AsyncLoading)
	a.start(a.gen, a.query, 0)
}
