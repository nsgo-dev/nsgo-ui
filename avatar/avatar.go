// Package avatar is a headless, unstyled avatar: a Root naming a person, an
// Image showing their picture once it has loaded and a Fallback, such as
// their initials, shown until then or when it fails.
//
//	avatar.Root{View: core.View{Label: "Ada Lovelace", Style: ...,
//		Children: []core.Node{
//			avatar.Image{View: core.Image{SourceFunc: photo.Get, Style: ...}},
//			avatar.Fallback{Delay: 600 * time.Millisecond, View: core.View{
//				Children: []core.Node{core.Text{Content: "AL"}}}},
//		}}}
//
// The Image's loading Status is StatusIdle without a source, StatusLoading
// while it loads, StatusLoaded once it has and StatusError when it failed.
// While a new source loads, the picture loaded before stays shown in its
// place, so the avatar never flashes back to its Fallback; a new source that
// fails drops it. The Fallback shows while no picture is shown, after its
// Delay, so a picture that loads quickly never flashes the Fallback.
//
// Root renders base.Avatar with its parts placed by the app, which gives
// it its role, label, hooks and whether assistive technology hears it, and
// the Fallback base.AvatarFallback, as large as the avatar unless its
// style says otherwise. The Image stays nsgo-ui's: base.AvatarImage loads
// only the root's source by URI and takes no image handlers. Every part
// shows its slot ("avatar", "avatar-image", "avatar-fallback").
//
// Root is one image for assistive technology, named by its View.Label; the
// pictures and the Fallback inside it are hidden from it. Root registers an
// "avatar" component with the active agent.Bridge exposing its "status"
// ("idle", "loading", "loaded" or "error") and whether a picture is
// "shown", without actions. Root and parts show the status as a data state
// (data-loaded: classes, ...). StateOf gives parts inside Root the status and
// whether a picture is shown.
package avatar

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Status is how far an avatar's picture has loaded.
type Status uint8

const (
	// StatusIdle is an avatar without a source.
	StatusIdle Status = iota
	// StatusLoading is a source loading.
	StatusLoading
	// StatusLoaded is a source loaded and shown.
	StatusLoaded
	// StatusError is a source that failed to load.
	StatusError
)

// String returns "idle", "loading", "loaded" or "error".
func (s Status) String() string {
	switch s {
	case StatusLoading:
		return "loading"
	case StatusLoaded:
		return "loaded"
	case StatusError:
		return "error"
	}
	return "idle"
}

// State is what an avatar's parts read of it, each method tracked inside
// reactive computations.
type State interface {
	// Status returns the loading status of the Image's current source.
	Status() Status
	// Shown reports whether a picture is shown: the current source once
	// loaded, or the one loaded before while a new one loads.
	Shown() bool
}

type rootCtx struct {
	status *core.Signal[Status]
	shown  *core.Signal[bool]
}

func (r *rootCtx) Status() Status { return r.status.Get() }
func (r *rootCtx) Shown() bool    { return r.shown.Get() }

func (r *rootCtx) states() core.PartStates {
	return core.PartStates{Data: []string{r.status.Get().String()}}
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/avatar.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("avatar." + part + " must be rendered inside avatar.Root")
	}
	return r
}

// StateOf returns the state of the avatar cx renders in. Call it inside
// the Root.
func StateOf(cx *core.Scope) State { return use(cx, "StateOf") }

// Root is the avatar. Its View defaults to RoleImage; View.Label names the
// person for assistive technology and agents.
type Root struct {
	View core.View
}

// Render implements core.Node.
func (a Root) Render(cx *core.Scope) core.Node {
	r := &rootCtx{status: core.NewSignal(cx, StatusIdle), shown: core.NewSignal(cx, false)}
	v := a.View
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "avatar",
		Slot:      primitive.Slot("avatar", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleImage,
	})
	comp.SetState(func() map[string]any {
		return map[string]any{"status": r.status.Get().String(), "shown": r.shown.Get()}
	})
	rootKey.Provide(cx, r)
	out := primitive.Adopt(cx, base.Avatar{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Parts: true,
		Label: v.Label, LabelFunc: v.LabelFunc, Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	v = comp.Root(out)
	return primitive.Part{PartStates: r.states}.Bind(v)
}

// Image is the avatar's picture. Its View is the core.Image the caller
// styles, with its Source or SourceFunc; it shows once its source has
// loaded. While a new source loads, the picture loaded before stays in its
// place in a copy of View whose TestID ends in "-previous".
type Image struct {
	View core.Image
	// OnStatusChange runs as the loading status changes.
	OnStatusChange func(status Status)
}

// entry is a source and the key that tells it from others.
type entry struct {
	key string
	src core.ImageSource
}

// keyOf returns a key telling src from other sources, "" for no source.
func keyOf(src core.ImageSource) string {
	switch {
	case src.URI != "":
		return "uri:" + src.URI
	case src.Pixels != nil:
		return fmt.Sprintf("pixels:%p:%d", src.Pixels, src.Version)
	case src.Offscreen != nil:
		return fmt.Sprintf("offscreen:%p:%d", src.Offscreen, src.Version)
	case len(src.Data) > 0:
		return fmt.Sprintf("data:%p:%d", &src.Data[0], len(src.Data))
	}
	return ""
}

// instant reports a source that shows without loading.
func instant(src core.ImageSource) bool { return src.Pixels != nil || src.Offscreen != nil }

// Render implements core.Node.
func (i Image) Render(cx *core.Scope) core.Node {
	r := use(cx, "Image")
	view := i.View
	source := func() core.ImageSource {
		if view.SourceFunc != nil {
			return view.SourceFunc()
		}
		return view.Source
	}
	want := core.NewMemoFunc(cx, func() entry {
		src := source()
		return entry{key: keyOf(src), src: src}
	}, func(a, b entry) bool { return a.key == b.key })
	// shown is the picture on screen: the loaded current source, or the one
	// loaded before while the current one loads.
	shown := core.NewSignalFunc(cx, entry{}, func(a, b entry) bool { return a.key == b.key })
	setStatus := func(s Status) {
		if r.status.GetUntracked() == s {
			return
		}
		r.status.Set(s)
		if i.OnStatusChange != nil {
			i.OnStatusChange(s)
		}
	}
	cx.Effect(func() {
		w := want.Get()
		cx.Untrack(func() {
			switch {
			case w.key == "":
				shown.Set(entry{})
				setStatus(StatusIdle)
			case w.key == shown.GetUntracked().key || instant(w.src):
				shown.Set(w)
				setStatus(StatusLoaded)
			default:
				setStatus(StatusLoading)
			}
			r.shown.Set(shown.GetUntracked().key != "")
		})
	})
	loaded := func() bool { return want.Get().key != "" && want.Get().key == shown.Get().key }
	current := view
	current.Source, current.SourceFunc = core.ImageSource{}, func() core.ImageSource { return want.Get().src }
	current.ElementsHidden = true
	current.PartStates = primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(primitive.Slot("avatar", "image")), r.states), view.PartStates)
	own := view.StyleFunc
	current.StyleFunc = func() core.Style {
		s := view.Style
		if own != nil {
			s = s.Merge(own())
		}
		if loaded() {
			return s
		}
		// Hidden until loaded, over the previous picture when there is one.
		s.Opacity = core.Alpha(0)
		if shown.Get().key != "" {
			s.Position, s.Top, s.Left = core.Absolute, core.Pt(0), core.Pt(0)
		}
		return s
	}
	onLoad, onError := view.OnLoad, view.OnError
	current.OnLoad = func(pixels core.Size) {
		if w := want.GetUntracked(); w.key != "" {
			shown.Set(w)
			r.shown.Set(true)
			setStatus(StatusLoaded)
		}
		if onLoad != nil {
			onLoad(pixels)
		}
	}
	current.OnError = func(err error) {
		if want.GetUntracked().key != "" {
			shown.Set(entry{})
			r.shown.Set(false)
			setStatus(StatusError)
		}
		if onError != nil {
			onError(err)
		}
	}
	previous := view
	previous.Source, previous.SourceFunc = core.ImageSource{}, func() core.ImageSource { return shown.Get().src }
	previous.ElementsHidden = true
	previous.Ref = nil
	previous.OnLoadStart, previous.OnProgress, previous.OnLoad, previous.OnError, previous.OnLoadEnd = nil, nil, nil, nil, nil
	if previous.TestID != "" {
		previous.TestID += "-previous"
	}
	return core.Group{
		core.Show{
			When: func() bool { return shown.Get().key != "" && !loaded() },
			Then: func(*core.Scope) core.Node { return previous },
		},
		core.Show{
			When: func() bool { return want.Get().key != "" && r.status.Get() != StatusError },
			Then: func(*core.Scope) core.Node { return current },
		},
	}
}

// Fallback is what the avatar shows while no picture is: initials or an
// icon. It is hidden from assistive technology, which hears Root's label.
type Fallback struct {
	View core.View
	// Delay waits before showing the Fallback after it mounts, so a picture
	// that loads quickly never flashes it; 0 shows it at once.
	Delay time.Duration
}

// Render implements core.Node.
func (f Fallback) Render(cx *core.Scope) core.Node {
	r := use(cx, "Fallback")
	waited := core.NewSignal(cx, f.Delay <= 0)
	if f.Delay > 0 {
		cx.AfterFunc(f.Delay, func() { waited.Set(true) })
	}
	return core.Show{
		When: func() bool { return waited.Get() && !r.shown.Get() },
		Then: func(cx *core.Scope) core.Node {
			v := f.View
			// base.AvatarFallback shows, through a core.Show, while
			// base.Avatar, which takes no source here, has no picture:
			// always. Its view is what that Show makes, which takes the
			// rest of v, its hooks too, as Adopt does.
			show, ok := base.AvatarFallback{
				Ref:   v.Ref,
				Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children, TestID: v.TestID,
			}.Render(cx).(core.Show)
			if !ok {
				panic("avatar: base.AvatarFallback did not render a core.Show")
			}
			v = primitive.Adopt(cx, core.Func(show.Then), v)
			return primitive.Part{
				Slot:       primitive.Slot("avatar", "fallback"),
				Hidden:     func() bool { return true },
				PartStates: r.states,
			}.Bind(v)
		},
	}
}
