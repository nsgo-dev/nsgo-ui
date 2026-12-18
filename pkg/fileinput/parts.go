package fileinput

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Status is what a file input is doing, for parts of an app's own: read
// it inside a Root with StatusOf. Its methods are tracked.
type Status struct{ r *root }

// StatusOf returns the Status of the enclosing Root.
func StatusOf(cx *core.Scope) Status { return Status{use(cx, "StatusOf")} }

// Dragging reports whether files are dragged over one of the Root's
// Dropzones.
func (s Status) Dragging() bool { return s.r.dragging.Get() > 0 }

// Full reports whether the input holds MaxFiles files and takes no more.
func (s Status) Full() bool { return s.r.full() }

// Loading reports whether folders are being read.
func (s Status) Loading() bool { return s.r.loading.Get() > 0 }

// Rejections returns the files the last pick, drop or paste refused, until
// the next one or a removal.
func (s Status) Rejections() []Rejection { return slices.Clone(s.r.rejected.Get()) }

// Trigger is the button opening the system's file picker, the folder
// picker with Root.Directory, or with Capture the camera. It takes the
// enclosing field's label, description and states, and is what a form
// focuses when the input is invalid.
type Trigger struct {
	View core.View
	// Capture takes a photo with the camera where Env.CanTakePhoto, and
	// opens the file picker elsewhere.
	Capture bool
	// Photo prepares the photo Capture takes.
	Photo core.PhotoOptions
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	ref := r.comp.Field().ClaimRef(cx, t.View.Ref)
	if !t.Capture {
		r.trigger = ref
		cx.Cleanup(func() {
			if r.trigger == ref {
				r.trigger = nil
			}
		})
	}
	v := t.View
	v.Ref = ref
	return r.comp.Field().Control(primitive.Part{
		Slot:     primitive.Slot("file-input", "trigger"),
		Scope:    cx,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		Invalid:  r.comp.Invalid,
		OnPress:  func(core.PressEvent) { r.open(cx, t.Capture, t.Photo) },
	}).Bind(primitive.Pressable(v))
}

// Dropzone is a view taking files and folders dropped on it from another
// app, on desktops and the web, for ReasonDrop. With Paste it is also a
// Tab stop, which a click focuses too, taking files, or an image, pasted
// with Mod+V for behavior.ReasonPaste. It shows the data states: "dragging" while files
// are over it, with "accept" or "reject" saying whether the input
// can take more, "rejected" after files were refused, "loading" while
// folders are read, "empty", and with Paste "focused".
//
// Target, a Root's Controller, makes it drop into that Root from outside
// it: rendered as the window's outermost view around the app's content, it
// takes files dropped anywhere in the window, Dropzones inside it taking
// those dropped over them first.
type Dropzone struct {
	View core.View
	// Target is the Root the files go to; the enclosing one when nil.
	Target *Controller
	// Paste makes it a Tab stop taking pasted files.
	Paste bool
}

// Render implements core.Node.
func (d Dropzone) Render(cx *core.Scope) core.Node {
	own := rootKey.Use(cx)
	if own == nil && d.Target == nil {
		panic("fileinput.Dropzone must be rendered inside fileinput.Root or given a Target")
	}
	target := func() *root {
		if d.Target != nil {
			if r, err := d.Target.root(); err == nil {
				return r
			}
			return nil
		}
		return own
	}
	over := core.NewSignal(cx, false)
	focused := core.NewSignal(cx, false)
	leave := func() {
		if !over.GetUntracked() {
			return
		}
		over.Set(false)
		if r := target(); r != nil {
			r.dragging.Set(max(r.dragging.GetUntracked()-1, 0))
		}
	}
	cx.Cleanup(leave)
	v := d.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	if own != nil && d.Target == nil {
		ref := v.Ref
		own.zone = ref
		cx.Cleanup(func() {
			if own.zone == ref {
				own.zone = nil
			}
		})
	}
	p := primitive.Part{
		Slot:  primitive.Slot("file-input", "dropzone"),
		Scope: cx,
		PartStates: func() core.PartStates {
			r := target()
			if r == nil {
				return core.PartStates{}
			}
			st := r.states(over.Get())
			if focused.Get() {
				st.Focused = true
				st.Data = append(st.Data, primitive.DataFocused)
			}
			return st
		},
	}
	if d.Target == nil {
		// A Dropzone with a Target may hold the whole app, which must stay
		// enabled and unnamed; its drops check the target's state instead.
		p.Role, p.LabelFunc, p.Disabled = core.RoleGroup, own.comp.Label, own.comp.Disabled
	}
	if d.Paste {
		p.OnFocus = func() { focused.Set(true) }
		p.OnBlur = func() { focused.Set(false) }
		v.Focusable = primitive.Any(func() bool { return true }, v.Focusable)
		// A click takes the focus, as the platforms give it only to
		// pressable views, so a person who clicks the zone can paste.
		ref := v.Ref
		v.OnMouseDown = primitive.Chain(func(e core.MouseButtonEvent) {
			if e.Button == core.MouseButtonLeft && !focused.GetUntracked() {
				ref.Focus()
			}
		}, v.OnMouseDown)
	}
	v = p.Bind(v)
	v.OnFileDragEnter = primitive.Chain0(func() {
		if over.GetUntracked() {
			return
		}
		over.Set(true)
		if r := target(); r != nil {
			r.rejected.Set(nil)
			r.dragging.Set(r.dragging.GetUntracked() + 1)
		}
	}, v.OnFileDragEnter)
	v.OnFileDragLeave = primitive.Chain0(leave, v.OnFileDragLeave)
	userDrop := v.OnFileDrop
	v.OnFileDrop = func(uris []string) {
		leave()
		if r := target(); r != nil && !r.blocked() {
			agent.WithSource(cx, agent.SourceMouse, func() { r.drop(uris, ReasonDrop) })
		}
		if userDrop != nil {
			userDrop(uris)
		}
	}
	if !d.Paste {
		return v
	}
	keys := core.Show{
		When: focused.Get,
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("mod+v", core.KeyOptions{When: core.KeyNotEditing}, primitive.KeyHandler(cx, func() {
				if r := target(); r != nil {
					r.paste(cx)
				}
			}))
			return nil
		},
	}
	v.Children = append(slices.Clip(v.Children), keys)
	return v
}

var rowKey = core.NewKey[*row]("nsgo-ui/fileinput.row", nil)

type row struct {
	key   func() string
	index func() int
	file  func() File
}

func useRow(cx *core.Scope, part string) (*root, *row) {
	r := use(cx, part)
	w := rowKey.Use(cx)
	if w == nil {
		panic("fileinput." + part + " must be rendered in a fileinput.List row")
	}
	return r, w
}

// List renders a Row per file after the View's own children. Its Items
// are one Tab stop: Up and Down, or Left and Right with Horizontal
// (mirrored in RTL), Home, End, Page Up and Page Down move between them,
// and Delete or Backspace removes the focused file for
// behavior.ReasonKeyboard, the focus going to the next file, or with none
// left to the Trigger.
type List struct {
	View core.View
	// Horizontal lays the files out in a row, moved through with Left and
	// Right.
	Horizontal bool
	Row        func(cx *core.Scope, file func() File) core.Node
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	r.lb = behavior.NewListbox(cx, behavior.ListboxOptions[string]{
		Items: func() []behavior.ListItem[string] {
			files, ks := r.state.Get(), r.keys.Get()
			out := make([]behavior.ListItem[string], len(files))
			for i, f := range files {
				out[i] = behavior.ListItem[string]{Key: ks[i], Label: f.Name}
			}
			return out
		},
		Horizontal: l.Horizontal,
		KeyHandler: primitive.KeyHandler,
	})
	v := l.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	r.list = ref
	cx.Cleanup(func() {
		if r.list == ref {
			r.list = nil
		}
	})
	orientation := primitive.Vertical
	if l.Horizontal {
		orientation = primitive.Horizontal
	}
	data := []string{primitive.DataValue(primitive.DataOrientation, orientation.String())}
	v = primitive.Part{
		Slot:       primitive.Slot("file-input", "list"),
		Role:       core.RoleListbox,
		LabelFunc:  r.comp.Label,
		PartStates: func() core.PartStates { return core.PartStates{Data: data} },
	}.Bind(v)
	children := append(slices.Clip(v.Children), r.lb.Keys(), r.deleteKeys())
	if l.Row != nil {
		type entry struct {
			key  string
			file File
		}
		entries := func() []entry {
			files, ks := r.state.Get(), r.keys.Get()
			out := make([]entry, len(files))
			for i := range files {
				out[i] = entry{ks[i], files[i]}
			}
			return out
		}
		children = append(children, core.Each(entries,
			func(e entry) string { return e.key },
			func(cx *core.Scope, e func() entry, index func() int) core.Node {
				w := &row{
					key:   func() string { return e().key },
					index: index,
					file:  func() File { return e().file },
				}
				rowKey.Provide(cx, w)
				return l.Row(cx, w.file)
			}))
	}
	v.Children = children
	return v
}

// deleteKeys binds Delete and Backspace while the keyboard is in the List.
func (r *root) deleteKeys() core.Node {
	return core.Show{
		When: func() bool { return r.lb.Focused() && !r.comp.Disabled() && !r.comp.ReadOnly() },
		Then: func(cx *core.Scope) core.Node {
			del := func() {
				key, ok := r.lb.Highlighted()
				if !ok {
					return
				}
				i := slices.Index(r.keys.GetUntracked(), key)
				if i < 0 || r.removeAt(i, behavior.ReasonKeyboard) != nil {
					return
				}
				ks := r.keys.GetUntracked()
				switch {
				case len(ks) == 0:
					if r.trigger != nil {
						r.trigger.Focus()
					} else if r.zone != nil {
						r.zone.Focus()
					}
				case i < len(ks):
					r.lb.Focus(ks[i])
				default:
					r.lb.Focus(ks[len(ks)-1])
				}
			}
			opts := core.KeyOptions{When: core.KeyNotEditing}
			cx.OnKeyWith("delete", opts, primitive.KeyHandler(cx, del))
			cx.OnKeyWith("backspace", opts, primitive.KeyHandler(cx, del))
			return nil
		},
	}
}

// Item is the element of a List row's file: an option of the List, which
// is Selected while it is the List's current file. View.Label names it;
// the file's relative path when empty.
type Item struct {
	View core.View
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r, w := useRow(cx, "Item")
	if r.lb == nil {
		panic("fileinput.Item must be rendered in a fileinput.List row")
	}
	key := core.Untracked(cx, w.key)
	v := r.lb.Item(cx, it.View, key)
	own := primitive.LabelOf(it.View, "")
	selected := func() bool { return r.lb.IsHighlighted(key) }
	return primitive.Part{
		Slot:  primitive.Slot("file-input", "item"),
		Scope: cx,
		LabelFunc: func() string {
			if l := own(); l != "" {
				return l
			}
			return RelativePath(w.file())
		},
		Disabled: r.comp.Disabled,
		Selected: selected,
		PartStates: func() core.PartStates {
			var data []string
			if selected() {
				data = append(data, primitive.DataSelected)
			}
			if r.comp.Disabled() {
				data = append(data, primitive.DataDisabled)
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
}

// ItemRemove is a button in a List row removing its file for
// ReasonRemovePress. It takes no keyboard focus, which Delete in the List
// stands for; name it with View.Label.
type ItemRemove struct {
	View core.View
}

// Render implements core.Node.
func (b ItemRemove) Render(cx *core.Scope) core.Node {
	r, w := useRow(cx, "ItemRemove")
	return primitive.Part{
		Slot:     primitive.Slot("file-input", "item-remove"),
		Scope:    cx,
		Disabled: primitive.Any(r.comp.Disabled, r.comp.ReadOnly),
		NoFocus:  true,
		OnPress: func(core.PressEvent) {
			if i := slices.Index(r.keys.GetUntracked(), core.Untracked(cx, w.key)); i >= 0 {
				_ = r.removeAt(i, ReasonRemovePress)
			}
		},
	}.Bind(primitive.Pressable(b.View))
}
