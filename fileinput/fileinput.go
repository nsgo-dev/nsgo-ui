// Package fileinput is a headless file input: files chosen with the
// system's picker, dropped from another app or pasted, checked against
// what the input accepts, and listed for the user to review and remove.
//
// A Root holds the files and registers a "fileinput" component with the
// active agent.Bridge. Its parts are a Trigger opening the picker (or the
// camera), a Dropzone taking dropped and pasted files, and a List rendering
// a Row per file, each with an Item and an optional ItemRemove button:
//
//	fileinput.Root{
//		Multiple: true,
//		Accept:   []string{"image/*", ".pdf"},
//		MaxSize:  10 << 20,
//		View: core.View{Label: "Attachments", Children: []core.Node{
//			fileinput.Dropzone{View: core.View{Children: []core.Node{
//				fileinput.Trigger{View: core.View{Children: text("Choose files")}},
//			}}},
//			fileinput.List{Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
//				return fileinput.Item{View: core.View{Children: []core.Node{
//					core.Text{ContentFunc: func() string { return fileinput.RelativePath(file()) }},
//					fileinput.ItemRemove{View: core.View{Label: "Remove", ...}},
//				}}}
//			}},
//		}},
//	}
//
// Files come from Scope.PickFiles (Accept becoming the picker's types),
// Scope.PickDirectories with Directory, which reads the picked folders
// through, skipping system files such as .DS_Store, a Trigger with Capture
// taking a photo where Env.CanTakePhoto, files and folders dropped on a
// Dropzone and, on a Dropzone with Paste, files or an image pasted with
// Mod+V. Each file is checked against Accept (media types, families such
// as "image/*", or extensions), MinSize, MaxSize and Validate; files past
// MaxFiles (one without Multiple, where a new file replaces the old) are
// refused as too many. Refused files go to OnReject with their reasons and
// the files accepted are added in one change, whose reason says where they
// came from: ReasonPicker, ReasonDrop, behavior.ReasonPaste,
// ReasonRemovePress, behavior.ReasonKeyboard, behavior.ReasonReset or
// behavior.ReasonImperative.
//
// The checks trust the size and media type a file arrives with: the input
// never opens or stats a picked, dropped or pasted file again, so a
// core.File the platform reported (nsgo filling in what it can from the
// disk) or one given to Controller.Add is checked as given. Only a file
// with no media type, or "application/octet-stream", is typed by its
// name's extension; a file read from a folder takes its size from the
// folder's listing.
//
// The List is one Tab stop (behavior.Listbox): Up and Down (Left and Right
// with Horizontal, mirrored in RTL), Home and End move between the files,
// and Delete or Backspace removes the focused one, the focus going to the
// next. Additions, removals and refusals are announced politely. A
// Dropzone shows the "dragging" state while files are dragged over it,
// with "accept" or "reject" saying whether the input can take more, and
// "rejected" after files were refused. Inside a form.Root the files are
// submitted under Name, a required field misses an empty list, and a reset
// empties it; inside a field.Root the Trigger takes the field's label,
// description and states.
//
// Every part shows its slot as data-slot: "file-input", then
// "file-input-trigger", "file-input-dropzone", "file-input-list"
// (with "orientation=vertical" or "orientation=horizontal"),
// "file-input-item" (with "selected" and "disabled") and
// "file-input-item-remove". The Trigger and ItemRemove are pressable
// buttons on core.
//
// Desktops deliver dropped files only at the drop, so while they are
// dragged "accept" and "reject" say whether the input can take more (it is
// not full or read-only), never whether these files fit: their types,
// sizes and count are checked once they drop, and refused files show
// "rejected". A folder dropped or pasted on an input without Directory is
// refused as RejectFileType. Pasted images arrive as "image.png" (macOS's
// TIFF copies converted). On Windows, nsgo's announcements do not reach
// screen readers yet: a change there is said by nothing but the List and
// the app's own text.
//
// Agents read "value", the files' relative paths, and the files as Items,
// and act with "remove" (one path or several) and "clear". They cannot add
// files: only a person chooses what leaves their disk.
package fileinput

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// The reasons of the changes a file input makes, alongside
// behavior.ReasonPaste, behavior.ReasonKeyboard (Delete or Backspace in the
// List), behavior.ReasonReset and behavior.ReasonImperative.
var (
	// ReasonPicker is files chosen with the system's file or folder picker,
	// or a photo taken with the camera.
	ReasonPicker = behavior.NewReason("picker")
	// ReasonDrop is files or folders dropped on a Dropzone.
	ReasonDrop = behavior.NewReason("drop")
	// ReasonRemovePress is a press on an ItemRemove button.
	ReasonRemovePress = behavior.NewReason("removePress")
)

// RejectReason says why a file was refused.
type RejectReason string

// The reasons the input itself refuses a file for; Validate returns its own.
const (
	// RejectFileType is a file Accept does not match, or a folder dropped
	// or pasted on an input without Directory.
	RejectFileType RejectReason = "file-type"
	// RejectTooLarge is a file over MaxSize bytes.
	RejectTooLarge RejectReason = "file-too-large"
	// RejectTooSmall is a file under MinSize bytes.
	RejectTooSmall RejectReason = "file-too-small"
	// RejectTooMany is a file past MaxFiles, or past the first without
	// Multiple.
	RejectTooMany RejectReason = "too-many-files"
)

// Rejection is a file the input refused and every reason it refused it for.
type Rejection struct {
	File    File
	Reasons []RejectReason
}

// Announcement describes one change for Root.Announce: the files it added
// and removed and those it refused.
type Announcement struct {
	Added    []File
	Removed  []File
	Rejected []Rejection
}

var rootKey = core.NewKey[*root]("nsgo-ui/fileinput.root", nil)

// Root is a file input. Its View is the element holding the parts;
// View.Label names the input for agents and assistive technology (the
// enclosing field's label when empty) and View.Disabled disables every
// part.
type Root struct {
	View core.View
	// Value makes the files controlled; OnValueChange must store accepted
	// lists.
	Value func() []File
	// DefaultValue is the initial list when Value is nil, and what a form
	// reset goes back to.
	DefaultValue []File
	// OnValueChange runs before each change; Details.Cancel keeps the list.
	OnValueChange func(files []File, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(files []File, details *primitive.Details)
	// Controller, when set, reads and changes the files from outside, and
	// lets a Dropzone outside the Root drop into it.
	Controller *Controller
	// Name is what an enclosing form.Root submits each File under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps the files as they are: nothing is added or removed.
	ReadOnly func() bool
	// Accept lists the files the input takes: media types ("image/png"),
	// families ("image/*") and extensions (".pdf"); none takes every file.
	Accept []string
	// Multiple keeps several files; without it a new file replaces the
	// one held.
	Multiple bool
	// Directory makes the Trigger pick folders, whose files are read
	// through, and dropped folders be read through too; system files are
	// skipped.
	Directory bool
	// MaxFiles caps the number of files with Multiple; 0 sets no cap.
	MaxFiles int
	// MaxSize and MinSize bound a file's size in bytes; 0 sets no bound.
	MaxSize, MinSize int64
	// Validate returns why file cannot join files, the list it would join,
	// or "" to accept it.
	Validate func(file File, files []File) RejectReason
	// OnReject receives the files refused by one pick, drop, paste or
	// controller call, with their reasons.
	OnReject func(rejections []Rejection, details *primitive.Details)
	// Announce formats what is said politely as files are added, removed
	// or refused; nil says it in English ("Added a.png", "Removed 2 files",
	// "Rejected b.exe"). Return "" to say nothing.
	Announce func(Announcement) string
	// Picker holds the hints the file or folder picker shows: Title,
	// Button, Start and TypesName.
	Picker core.PickFilesOptions
}

type root struct {
	cx    *core.Scope
	comp  *primitive.Component
	state *primitive.State[[]File]
	opts  Root
	// dragging counts the Dropzones files are dragged over.
	dragging *core.Signal[int]
	// loading counts the folders being read.
	loading  *core.Signal[int]
	rejected *core.Signal[[]Rejection]
	keys     *core.Memo[[]string]
	lb       *behavior.Listbox[string]
	// trigger, list and zone are the parts focus moves into, while
	// mounted.
	trigger, list, zone *core.Ref
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("fileinput." + part + " must be rendered inside fileinput.Root")
	}
	return r
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "fileinput",
		Slot:      primitive.Slot("file-input", ""),
		Label:     t.View.Label,
		LabelFunc: t.View.LabelFunc,
		Ref:       primitive.RefOr(t.View.Ref),
		Role:      core.RoleGroup,
		Disabled:  t.View.Disabled,
		ReadOnly:  t.ReadOnly,
	})
	r := &root{
		cx:       cx,
		comp:     comp,
		opts:     t,
		dragging: core.NewSignal(cx, 0),
		loading:  core.NewSignal(cx, 0),
		rejected: core.NewSignalFunc[[]Rejection](cx, nil, func(a, b []Rejection) bool { return len(a) == 0 && len(b) == 0 }),
		state: primitive.NewStateFunc(cx, primitive.StateOptions[[]File]{
			Value:    t.Value,
			Default:  slices.Clone(t.DefaultValue),
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: t.OnValueChange,
			OnCommit: t.OnValueCommit,
		}, sameFiles),
	}
	r.keys = core.NewMemoFunc(cx, func() []string { return keys(r.state.Get()) }, slices.Equal[[]string])
	t.Controller.attach(cx, r)
	primitive.RegisterState(comp, r.state, primitive.FormValue{
		Name: t.Name,
		Reset: func() bool {
			r.rejected.Set(nil)
			before := slices.Clone(r.state.Peek())
			if !r.state.Reset() {
				return false
			}
			after := r.state.Peek()
			r.announce(Announcement{Added: diff(after, before), Removed: diff(before, after)})
			return true
		},
		Focus: r.focus,
	})
	rootKey.Provide(cx, r)
	r.register()
	v := t.View
	v.Ref = comp.Ref()
	v.Busy = primitive.Any(func() bool { return r.loading.Get() > 0 }, v.Busy)
	v.PartStates = primitive.MergeStates(func() core.PartStates { return r.states(r.dragging.Get() > 0) }, v.PartStates)
	return comp.Root(v)
}

// states are the data states the Root and its Dropzones show, dragging
// while files are over the part.
func (r *root) states(dragging bool) core.PartStates {
	var st core.PartStates
	if dragging {
		st.Data = append(st.Data, primitive.DataDragging)
		if r.full() || r.comp.ReadOnly() {
			st.Data = append(st.Data, "reject")
		} else {
			st.Data = append(st.Data, "accept")
		}
	}
	if len(r.rejected.Get()) > 0 {
		st.Data = append(st.Data, "rejected")
	}
	if r.loading.Get() > 0 {
		st.Data = append(st.Data, primitive.DataLoading)
	}
	if len(r.state.Get()) == 0 {
		st.Data = append(st.Data, primitive.DataEmpty)
	}
	return st
}

// limit is how many files the input holds; 0 for no cap.
func (r *root) limit() int {
	if !r.opts.Multiple {
		return 1
	}
	return max(r.opts.MaxFiles, 0)
}

// full reports whether no file can be added; a single input replaces its
// file, so it is never full. Tracked.
func (r *root) full() bool {
	return r.opts.Multiple && r.opts.MaxFiles > 0 && len(r.state.Get()) >= r.opts.MaxFiles
}

func (r *root) blocked() bool {
	return core.Untracked(r.cx, r.comp.Disabled) || core.Untracked(r.cx, r.comp.ReadOnly)
}

// focus moves the keyboard focus into the input: the Trigger, the List or
// the Dropzone, the first that shows.
func (r *root) focus() {
	for _, ref := range []*core.Ref{r.trigger, r.list, r.zone} {
		if ref == nil {
			continue
		}
		if ref == r.list {
			if ks := r.keys.GetUntracked(); len(ks) > 0 {
				r.lb.Focus(ks[0])
				return
			}
			continue
		}
		ref.Focus()
		return
	}
}

func (r *root) register() {
	primitive.ExposeAs(r.comp, "value", r.state, func(files []File) any {
		out := make([]string, len(files))
		for i, f := range files {
			out[i] = RelativePath(f)
		}
		return out
	})
	r.comp.SetItems(func() []agent.Item {
		files := r.state.Get()
		out := make([]agent.Item, len(files))
		for i, f := range files {
			out[i] = agent.Item{Value: RelativePath(f), Label: f.Name + " (" + FormatFileSize(f.Size) + ")"}
		}
		return out
	})
	r.comp.SetState(func() map[string]any {
		st := map[string]any{}
		if rej := core.Untracked(r.cx, r.rejected.Get); len(rej) > 0 {
			out := make([]string, len(rej))
			for i, x := range rej {
				out[i] = RelativePath(x.File) + ": " + joinReasons(x.Reasons)
			}
			st["rejected"] = out
		}
		if core.Untracked(r.cx, r.loading.Get) > 0 {
			st["loading"] = true
		}
		if len(st) == 0 {
			return nil
		}
		return st
	})
	r.comp.Action("remove", func(args []any) (any, error) {
		names, err := primitive.ArgStrings(args, "remove")
		if err != nil {
			return nil, err
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("remove requires a file")
		}
		next := slices.Clone(r.state.Peek())
		for _, name := range names {
			i := slices.IndexFunc(next, func(f File) bool { return RelativePath(f) == strings.TrimSpace(name) })
			if i < 0 {
				return nil, fmt.Errorf("%s %q has no file %q", r.comp.Kind(), r.comp.Label(), name)
			}
			next = slices.Delete(next, i, i+1)
		}
		r.rejected.Set(nil)
		return names, r.set(next, behavior.ReasonImperative)
	})
	r.comp.Action("clear", func([]any) (any, error) {
		r.rejected.Set(nil)
		return nil, r.set([]File{}, behavior.ReasonImperative)
	})
}

func joinReasons(reasons []RejectReason) string {
	out := make([]string, len(reasons))
	for i, x := range reasons {
		out[i] = string(x)
	}
	return strings.Join(out, ", ")
}

// set requests next for reason, announces what changed and reports why it
// did not take.
func (r *root) set(next []File, reason behavior.Reason) error {
	return r.change(next, nil, reason)
}

// change requests next for reason, announcing it along with rejected.
func (r *root) change(next []File, rejected []Rejection, reason behavior.Reason) error {
	before := slices.Clone(r.state.Peek())
	if !r.state.Set(next, reason) {
		if sameFiles(r.state.Peek(), next) {
			r.announce(Announcement{Rejected: rejected})
			return nil
		}
		if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
			return err
		}
		return primitive.ErrCanceled
	}
	after := r.state.Peek()
	a := Announcement{Rejected: rejected}
	a.Added, a.Removed = diff(after, before), diff(before, after)
	r.announce(a)
	return nil
}

// diff returns the files of more that less does not hold.
func diff(more, less []File) []File {
	km, kl := keys(more), keys(less)
	var out []File
	for i, k := range km {
		if !slices.Contains(kl, k) {
			out = append(out, more[i])
		}
	}
	return out
}

func (r *root) announce(a Announcement) {
	if len(a.Added) == 0 && len(a.Removed) == 0 && len(a.Rejected) == 0 {
		return
	}
	var msg string
	if r.opts.Announce != nil {
		msg = r.opts.Announce(a)
	} else {
		msg = defaultAnnounce(a)
	}
	behavior.Announce(r.cx, msg, behavior.Polite)
}

func defaultAnnounce(a Announcement) string {
	count := func(verb string, files []File) string {
		if len(files) == 1 {
			return verb + " " + RelativePath(files[0])
		}
		return fmt.Sprintf("%s %d files", verb, len(files))
	}
	var parts []string
	if len(a.Added) > 0 {
		parts = append(parts, count("Added", a.Added))
	}
	if len(a.Removed) > 0 {
		parts = append(parts, count("Removed", a.Removed))
	}
	if len(a.Rejected) > 0 {
		files := make([]File, len(a.Rejected))
		for i, x := range a.Rejected {
			files[i] = x.File
		}
		parts = append(parts, count("Rejected", files))
	}
	return strings.Join(parts, ". ")
}

// check returns why f cannot join files.
func (r *root) check(f File, files []File) []RejectReason {
	var out []RejectReason
	if !accepts(r.opts.Accept, f) {
		out = append(out, RejectFileType)
	}
	if r.opts.MaxSize > 0 && f.Size > r.opts.MaxSize {
		out = append(out, RejectTooLarge)
	}
	if r.opts.MinSize > 0 && f.Size < r.opts.MinSize {
		out = append(out, RejectTooSmall)
	}
	if r.opts.Validate != nil {
		if why := r.opts.Validate(f, slices.Clone(files)); why != "" {
			out = append(out, why)
		}
	}
	return out
}

// add checks files and adds those the input takes for reason, in one
// change, reporting the others to OnReject. A file already held at the same
// path is skipped.
func (r *root) add(files []File, reason behavior.Reason) error {
	return r.addRefusing(files, nil, reason)
}

// addRefusing is add with refused, files the input refused before checking
// them, reported along with the others.
func (r *root) addRefusing(files []File, refused []Rejection, reason behavior.Reason) error {
	if len(files) == 0 && len(refused) == 0 {
		return nil
	}
	if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
		return err
	}
	var base []File
	if r.opts.Multiple {
		base = slices.Clone(r.state.Peek())
	}
	limit := r.limit()
	rejected := slices.Clone(refused)
	for _, f := range files {
		if f.Path != "" && slices.ContainsFunc(base, func(g File) bool { return g.Path == f.Path && g.RelativePath == f.RelativePath }) {
			continue
		}
		why := r.check(f, base)
		if len(why) == 0 && limit > 0 && len(base) >= limit {
			why = append(why, RejectTooMany)
		}
		if len(why) > 0 {
			rejected = append(rejected, Rejection{File: f, Reasons: why})
			continue
		}
		base = append(base, f)
	}
	r.rejected.Set(rejected)
	if len(rejected) > 0 && r.opts.OnReject != nil {
		r.opts.OnReject(slices.Clone(rejected), primitive.NewDetails(r.cx, reason))
	}
	if !r.opts.Multiple && len(base) == 0 {
		r.announce(Announcement{Rejected: rejected})
		return nil
	}
	return r.change(base, rejected, reason)
}

// removeAt removes the file at i for reason.
func (r *root) removeAt(i int, reason behavior.Reason) error {
	list := r.state.Peek()
	if i < 0 || i >= len(list) {
		return fmt.Errorf("%s %q has no file at %d", r.comp.Kind(), r.comp.Label(), i)
	}
	r.rejected.Set(nil)
	return r.set(slices.Delete(slices.Clone(list), i, i+1), reason)
}

// read reads dirs and paths, folders, off the UI goroutine and adds their
// files after files for reason, reporting refused with the files refused.
func (r *root) read(files []File, refused []Rejection, dirs []core.Directory, paths []string, reason behavior.Reason) {
	if len(dirs) == 0 && len(paths) == 0 {
		_ = r.addRefusing(files, refused, reason)
		return
	}
	r.loading.Set(r.loading.GetUntracked() + 1)
	src := agent.Source(r.cx)
	go func() {
		var found []File
		for _, d := range dirs {
			found = append(found, walkDirectory(d)...)
		}
		for _, p := range paths {
			found = append(found, walkPath(p)...)
		}
		r.cx.Post(func() {
			agent.WithSource(r.cx, src, func() {
				r.loading.Set(r.loading.GetUntracked() - 1)
				_ = r.addRefusing(append(files, found...), refused, reason)
			})
		})
	}()
}

// drop takes the URLs of files and folders dropped on a Dropzone; without
// Directory, folders are refused as RejectFileType.
func (r *root) drop(uris []string, reason behavior.Reason) {
	var (
		files   []File
		refused []Rejection
		dirs    []string
	)
	for _, u := range uris {
		f, err := core.FileFromURL(u)
		if err == nil {
			files = append(files, File{File: f})
			continue
		}
		p := localPath(u)
		if p == "" || !isDir(p) {
			continue
		}
		if r.opts.Directory {
			dirs = append(dirs, p)
			continue
		}
		dir := File{File: core.File{Name: filepath.Base(p), Path: p}}
		refused = append(refused, Rejection{File: dir, Reasons: []RejectReason{RejectFileType}})
	}
	r.read(files, refused, nil, dirs, reason)
}

// paste adds the files on the clipboard, or else its image, for
// behavior.ReasonPaste.
func (r *root) paste(cx *core.Scope) {
	if r.blocked() {
		return
	}
	src := agent.Source(cx)
	cx.ReadClipboardFiles(func(uris []string) {
		if len(uris) > 0 {
			agent.WithSource(r.cx, src, func() { r.drop(uris, behavior.ReasonPaste) })
			return
		}
		cx.ReadClipboardImage(func(img core.ClipboardImage, ok bool, err error) {
			if !ok || err != nil {
				return
			}
			agent.WithSource(r.cx, src, func() {
				_ = r.add([]File{dataFile("image.png", "image/png", img.PNG, time.Now())}, behavior.ReasonPaste)
			})
		})
	})
}

// open shows the file or folder picker, or the camera with capture where
// the platform has one, and adds what the user chose for ReasonPicker.
func (r *root) open(cx *core.Scope, capture bool, photo core.PhotoOptions) {
	if r.blocked() {
		return
	}
	src := agent.Source(cx)
	after := func(fn func()) { agent.WithSource(r.cx, src, fn) }
	switch {
	case capture && core.Untracked(cx, cx.Env().CanTakePhoto):
		cx.TakePhoto(photo, func(p *core.PickedFile, err error) {
			if p == nil || err != nil {
				return
			}
			after(func() { _ = r.add([]File{dataFile(p.Name, p.MIME, p.Data, p.Modified)}, ReasonPicker) })
		})
	case r.opts.Directory:
		cx.PickDirectories(core.PickDirectoriesOptions{
			Multiple: r.opts.Multiple, Title: r.opts.Picker.Title, Button: r.opts.Picker.Button, Start: r.opts.Picker.Start,
		}, func(dirs []core.Directory, err error) {
			if len(dirs) == 0 || err != nil {
				return
			}
			after(func() { r.read(nil, nil, dirs, nil, ReasonPicker) })
		})
	default:
		o := r.opts.Picker
		// No Limit: the picker would drop files past it unseen, where the
		// input reports them as too many.
		o.Multiple, o.Types, o.Limit = r.opts.Multiple, slices.Clone(r.opts.Accept), 0
		cx.PickFiles(o, func(picked []core.File, err error) {
			if len(picked) == 0 || err != nil {
				return
			}
			files := make([]File, len(picked))
			for i, f := range picked {
				files[i] = File{File: f}
			}
			after(func() { _ = r.add(files, ReasonPicker) })
		})
	}
}

// Controller is a handle on a Root for code outside it: pass it in the
// Root's Controller field, and in a Dropzone's Target to drop into the Root
// from outside it. Its calls change the files for ReasonImperative, through
// the Root's checks and callbacks; before the Root mounts, reads return
// nothing and changes primitive.ErrNotMounted.
type Controller struct {
	primitive.Controller[*root]
}

// NewController returns a controller to pass in a Root's Controller field.
func NewController() *Controller { return &Controller{} }

func (c *Controller) attach(cx *core.Scope, r *root) {
	if c != nil {
		c.Attach(cx, r)
	}
}

func (c *Controller) root() (*root, error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	r, ok := c.API()
	if !ok {
		return nil, primitive.ErrNotMounted
	}
	return r, nil
}

// Files returns the files, tracked inside reactive computations.
func (c *Controller) Files() []File {
	if r, err := c.root(); err == nil {
		return r.state.Get()
	}
	return nil
}

// Add checks files and adds those the Root takes, reporting the others to
// OnReject.
func (c *Controller) Add(files ...File) error {
	r, err := c.root()
	if err != nil {
		return err
	}
	var e error
	agent.WithSource(r.cx, agent.SourceProgrammatic, func() { e = r.add(files, behavior.ReasonImperative) })
	return e
}

// Remove removes the file at index i.
func (c *Controller) Remove(i int) error {
	r, err := c.root()
	if err != nil {
		return err
	}
	return r.removeAt(i, behavior.ReasonImperative)
}

// Clear removes every file.
func (c *Controller) Clear() error {
	r, err := c.root()
	if err != nil {
		return err
	}
	r.rejected.Set(nil)
	return r.set([]File{}, behavior.ReasonImperative)
}

// Open shows the Root's file or folder picker.
func (c *Controller) Open() error {
	r, err := c.root()
	if err != nil {
		return err
	}
	r.open(r.cx, false, core.PhotoOptions{})
	return nil
}

// Dragging reports whether files are dragged over one of the Root's
// Dropzones. Tracked.
func (c *Controller) Dragging() bool {
	if r, err := c.root(); err == nil {
		return r.dragging.Get() > 0
	}
	return false
}

// Rejections returns the files the last pick, drop, paste or Add refused,
// until the next one or a removal. Tracked.
func (c *Controller) Rejections() []Rejection {
	if r, err := c.root(); err == nil {
		return slices.Clone(r.rejected.Get())
	}
	return nil
}
