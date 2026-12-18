package avatar_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/avatar"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type fixture struct {
	app      *nsgotest.App
	bridge   *agent.Bridge
	src      *core.Signal[string]
	statuses []avatar.Status
	state    avatar.State
}

func start(t *testing.T, initial string, delay time.Duration) *fixture {
	f := &fixture{}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.bridge = agent.New(cx, agent.Options{})
		f.src = core.NewSignal(cx, initial)
		size := core.Style{Width: core.Pt(40), Height: core.Pt(40)}
		return core.View{Children: []core.Node{
			avatar.Root{View: core.View{TestID: "ada", Label: "Ada Lovelace", Style: size, Class: "data-loaded:opacity-50", Children: []core.Node{
				avatar.Image{
					View: core.Image{TestID: "photo", Style: size, SourceFunc: func() core.ImageSource {
						if f.src.Get() == "" {
							return core.ImageSource{}
						}
						return core.Src(f.src.Get())
					}},
					OnStatusChange: func(s avatar.Status) { f.statuses = append(f.statuses, s) },
				},
				avatar.Fallback{Delay: delay, View: core.View{TestID: "initials", Children: []core.Node{
					core.Text{Content: "AL"},
				}}},
				core.Func(func(cx *core.Scope) core.Node { f.state = avatar.StateOf(cx); return nil }),
			}}},
		}}
	}, contract.Desktop)
	return f
}

// images counts the pictures in the avatar: two while a previous one stays
// under a new one that loads.
func (f *fixture) images() int {
	n := 0
	var walk func(v *nsgotest.View)
	walk = func(v *nsgotest.View) {
		if v.Kind == nsgotest.KindImage {
			n++
		}
		for _, c := range v.Children {
			walk(c)
		}
	}
	walk(f.app.Find("ada"))
	return n
}

func (f *fixture) status(t *testing.T, want avatar.Status) {
	t.Helper()
	var got avatar.Status
	f.app.Post(func() { got = f.state.Status() })
	f.app.Settle()
	if got != want {
		t.Fatalf("status = %v, want %v", got, want)
	}
}

func TestAvatarLoadsAndKeepsThePreviousPicture(t *testing.T) {
	f := start(t, "", 0)
	app := f.app
	f.status(t, avatar.StatusIdle)
	if !app.Exists("initials") || app.Exists("photo") {
		t.Fatalf("idle avatar: initials %v photo %v", app.Exists("initials"), app.Exists("photo"))
	}
	if v := app.Find("ada"); v.Props.Role != core.RoleImage || v.Props.Label != "Ada Lovelace" {
		t.Fatalf("root props = %+v", v.Props)
	}
	if !app.Find("initials").Props.ElementsHidden {
		t.Fatal("the fallback must be hidden from assistive technology")
	}

	app.Post(func() { f.src.Set("https://example.com/a.png") })
	app.Settle()
	f.status(t, avatar.StatusLoading)
	if !app.Exists("initials") {
		t.Fatal("the fallback must show while the first picture loads")
	}
	app.Load("photo", core.Size{Width: 80, Height: 80})
	f.status(t, avatar.StatusLoaded)
	if app.Exists("initials") {
		t.Fatal("the fallback must hide once the picture loaded")
	}
	if op := app.Find("ada").Style.Opacity; op != 0.5 {
		t.Fatalf("root opacity = %v, want the data-loaded style", op)
	}

	// A new source keeps the loaded picture until it loads.
	app.Post(func() { f.src.Set("https://example.com/b.png") })
	app.Settle()
	f.status(t, avatar.StatusLoading)
	if app.Exists("initials") || f.images() != 2 {
		t.Fatalf("while b loads: initials %v pictures %v", app.Exists("initials"), f.images())
	}
	app.Load("photo", core.Size{Width: 80, Height: 80})
	f.status(t, avatar.StatusLoaded)
	if f.images() != 1 {
		t.Fatal("the previous picture must go once the new one loaded")
	}

	// A failing source drops the picture for the fallback.
	app.Post(func() { f.src.Set("https://example.com/missing.png") })
	app.Settle()
	app.Report(nsgotest.Event{Kind: nsgotest.EventError, ID: app.Find("photo").ID, Text: "404"})
	f.status(t, avatar.StatusError)
	if !app.Exists("initials") || f.images() > 1 {
		t.Fatalf("after an error: initials %v pictures %v", app.Exists("initials"), f.images())
	}

	want := []avatar.Status{avatar.StatusLoading, avatar.StatusLoaded, avatar.StatusLoading, avatar.StatusLoaded, avatar.StatusLoading, avatar.StatusError}
	if !slices.Equal(f.statuses, want) {
		t.Fatalf("status changes = %v, want %v", f.statuses, want)
	}

	contract.CheckAgentReady(t, app, f.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Ada Lovelace", Kind: "avatar", Actions: []string{}, State: map[string]any{"status": "error", "shown": false}},
		},
	})
}

func TestAvatarFallbackDelay(t *testing.T) {
	f := start(t, "https://example.com/a.png", 500*time.Millisecond)
	app := f.app
	if app.Exists("initials") {
		t.Fatal("the fallback must wait for its delay")
	}
	app.Advance(500 * time.Millisecond)
	if !app.Exists("initials") {
		t.Fatal("the fallback must show after its delay while the picture loads")
	}
	app.Load("photo", core.Size{Width: 80, Height: 80})
	if app.Exists("initials") {
		t.Fatal("the fallback must hide once the picture loaded")
	}
}

func TestAvatarDataSourceLoads(t *testing.T) {
	var state avatar.State
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return avatar.Root{View: core.View{Label: "Me", Children: []core.Node{
			avatar.Image{View: core.Image{Source: core.ImageSource{Data: []byte{1}}}},
			core.Func(func(cx *core.Scope) core.Node { state = avatar.StateOf(cx); return nil }),
		}}}
	}, contract.Desktop)
	var got avatar.Status
	app.Post(func() { got = state.Status() })
	app.Settle()
	if got != avatar.StatusLoading {
		t.Errorf("data source status = %v, want loading", got)
	}
}

func TestStatusString(t *testing.T) {
	for s, want := range map[avatar.Status]string{
		avatar.StatusIdle: "idle", avatar.StatusLoading: "loading", avatar.StatusLoaded: "loaded", avatar.StatusError: "error",
	} {
		if s.String() != want {
			t.Errorf("%d.String() = %q, want %q", s, s.String(), want)
		}
	}
}
