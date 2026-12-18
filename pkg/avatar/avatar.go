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
// The Image is laid over the avatar, in a view as large as it showing the
// part's slot and states, which a core.Image does not take; the Fallback is
// as large as the avatar unless its style says otherwise. Every part shows
// its slot ("avatar", "avatar-image", "avatar-fallback").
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
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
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
	// onStatus is the Image's OnStatusChange.
	onStatus func(Status)
}

// setStatus sets the status, telling onStatus of a change: a picture shows
// once one has loaded, stays while a new one loads and goes when one fails
// or there is none.
func (r *rootCtx) setStatus(next Status) {
	switch next {
	case StatusLoaded:
		r.shown.Set(true)
	case StatusIdle, StatusError:
		r.shown.Set(false)
	}
	if r.status.GetUntracked() == next {
		return
	}
	r.status.Set(next)
	if r.onStatus != nil {
		r.onStatus(next)
	}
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
	named := v.Label != "" || v.LabelFunc != nil
	if named {
		// One image for assistive technology, named for the person.
		v.Accessible = true
	} else if v.ImportantForAccessibility == core.ImportantAuto {
		v.ImportantForAccessibility = core.ImportantNoHideDescendants
	}
	v = comp.Root(v)
	return primitive.Part{PartStates: r.states}.Bind(v)
}

// Image is the avatar's picture, laid over the avatar. Its View is the
// core.Image the caller styles, with its Source or SourceFunc, which may be
// any source a core.Image takes, and its loading handlers; it shows once its
// source has loaded. While a new source loads, the picture loaded before
// stays in its place. The pictures sit in a view as large as the avatar,
// which shows the part's slot and states.
type Image struct {
	View core.Image
	// OnStatusChange runs as the loading status changes.
	OnStatusChange func(status Status)
}

// Render implements core.Node.
func (i Image) Render(cx *core.Scope) core.Node {
	r := use(cx, "Image")
	r.onStatus = i.OnStatusChange
	v := i.View
	src := func() core.ImageSource {
		if v.SourceFunc != nil {
			return v.SourceFunc()
		}
		return v.Source
	}
	source := core.NewMemoFunc(cx, src, core.ImageSource.Same)
	statusOf := func(s core.ImageSource) Status {
		switch {
		case s.Empty():
			return StatusIdle
		case s.Pixels != nil || s.Offscreen != nil:
			// Pixels and drawings load nothing and fire no events.
			return StatusLoaded
		}
		return StatusLoading
	}
	// previous is the picture kept while a new one loads, none when empty;
	// shown is the one on screen.
	previous := core.NewSignalFunc(cx, core.ImageSource{}, func(a, b core.ImageSource) bool { return a.Same(b) })
	shown := core.ImageSource{}
	set := func(next Status) {
		switch next {
		case StatusLoaded:
			shown = core.Untracked(cx, src)
			previous.Set(core.ImageSource{})
		case StatusError, StatusIdle:
			shown = core.ImageSource{}
			previous.Set(core.ImageSource{})
		}
		r.setStatus(next)
	}
	cx.Effect(func() {
		next := statusOf(source.Get())
		cx.Untrack(func() {
			if next == StatusLoading && !shown.Empty() {
				previous.Set(shown)
				r.shown.Set(true)
			}
			set(next)
		})
	})
	inset := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	image := func(source func() core.ImageSource, opacity func() float32, events bool) core.Image {
		img := v
		img.Source, img.SourceFunc = core.Untracked(cx, source), nil
		img.ElementsHidden = true
		// Over the avatar, the new picture over the one kept.
		img.Style = inset.Merge(v.Style)
		own := v.StyleFunc
		img.StyleFunc = func() core.Style {
			var s core.Style
			if own != nil {
				s = own()
			}
			return s.Merge(core.Style{Opacity: core.Alpha(opacity())})
		}
		if !events {
			img.Ref, img.TestID = nil, ""
			img.OnLoadStart, img.OnProgress, img.OnLoad, img.OnError, img.OnLoadEnd = nil, nil, nil, nil, nil
			return img
		}
		onLoadStart, onLoad, onError := v.OnLoadStart, v.OnLoad, v.OnError
		img.OnLoadStart = func() {
			set(StatusLoading)
			if onLoadStart != nil {
				onLoadStart()
			}
		}
		img.OnLoad = func(pixels core.Size) {
			set(StatusLoaded)
			if onLoad != nil {
				onLoad(pixels)
			}
		}
		img.OnError = func(err error) {
			set(StatusError)
			if onError != nil {
				onError(err)
			}
		}
		return img
	}
	kept := core.Dynamic(func(*core.Scope) core.Node {
		// The previous picture, under the new one until it has loaded.
		p := previous.Get()
		if p.Empty() {
			return nil
		}
		return image(func() core.ImageSource { return p }, func() float32 { return 1 }, false)
	})
	current := core.Dynamic(func(*core.Scope) core.Node {
		// An image of its own for each source, so a late event of the old
		// one is not heard as the new one's.
		if source.Get().Empty() {
			return nil
		}
		return image(src, func() float32 {
			if r.status.Get() == StatusLoaded {
				return 1
			}
			return 0
		}, true)
	})
	return core.Show{
		When: func() bool { return !source.Get().Empty() || !previous.Get().Empty() },
		Then: func(*core.Scope) core.Node {
			return primitive.Part{
				Slot:       primitive.Slot("avatar", "image"),
				NoFocus:    true,
				Hidden:     func() bool { return true },
				PartStates: r.states,
			}.Bind(core.View{Style: inset, Children: []core.Node{kept, current}})
		},
	}
}

// Fallback is what the avatar shows while no picture is: initials or an
// icon. It is hidden from assistive technology, which hears Root's label.
// It is as large as the avatar unless its style says otherwise.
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
	v := f.View
	v.Style = core.Style{Width: core.Pct(100), Height: core.Pct(100)}.Merge(v.Style)
	v = primitive.Part{
		Slot:       primitive.Slot("avatar", "fallback"),
		Hidden:     func() bool { return true },
		PartStates: r.states,
	}.Bind(v)
	return core.Show{
		When: func() bool { return waited.Get() && !r.shown.Get() },
		Then: func(*core.Scope) core.Node { return v },
	}
}
