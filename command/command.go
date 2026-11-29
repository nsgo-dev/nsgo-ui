// Package command is a headless command palette: a search Input over an
// always-open List of Items, optionally in Groups, that the query filters by
// label and keywords. Focus stays in the input while Up, Down, Home and End
// move a highlighted item, and Enter or a press runs it.
//
//	command.Root{View: core.View{Label: "Commands", Children: []core.Node{
//		command.Input{View: core.Input{Placeholder: "Type a command"}},
//		command.List{View: core.View{Children: []core.Node{
//			command.Empty{View: core.View{Children: text("No results")}},
//			command.Group{View: core.View{Label: "File", Children: []core.Node{
//				core.Text{Content: "File"},
//				command.Item{OnSelect: newFile, Keywords: []string{"create"}, View: core.View{Label: "New file", ...}},
//				command.Item{OnSelect: open, View: core.View{Label: "Open…", ...}},
//			}}},
//		}}},
//	}}}
//
// Items that do not match the query, and Groups left with no matching item,
// stay mounted but hidden; Empty shows while nothing matches. Typing
// highlights the first enabled match, disabled items are skipped and never
// run. Dialog puts a Root in a modal dialog opened by a keyboard shortcut,
// Mod+K by default, which closes after running a command.
//
// Agents see a "command" component whose items are every command, filtered
// out or not, its "query" and highlighted "value" states, and a "run" action
// taking a command's value, its label or "Group > Label". Inside a Dialog the
// component stays visible while the dialog is closed, so "run" works without
// typing a query or opening the dialog.
package command

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type entry struct {
	ref      *core.Ref
	value    string
	label    func() string
	keywords []string
	disabled func() bool
	group    *group
	onSelect func(string, *primitive.Details)
}

type group struct {
	label func() string
}

type root struct {
	cx       *core.Scope
	comp     *primitive.Component
	disabled func() bool
	query    *primitive.State[string]
	value    *primitive.State[string]
	filter   *behavior.Filter
	entries  []*entry
	version  *core.Signal[int]
	inputRef *core.Ref
	focused  *core.Signal[bool]
	onSelect func(string, *primitive.Details)
	dlg      *dialogCtx
}

var rootKey = core.NewKey[*root]("nsgo-ui/command.root", nil)
var groupKey = core.NewKey[*group]("nsgo-ui/command.group", nil)

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("command: " + part + " must be inside a command.Root")
	}
	return r
}

// Root holds the query, the highlighted item and the commands, and registers
// a "command" component with the active agent.Bridge. Its View is the
// element holding the parts; View.Label names the palette for agents and its
// input and list, and View.Disabled disables every command.
type Root struct {
	View core.View
	// Value makes the highlighted item's value controlled; OnValueChange
	// must store accepted values. Empty highlights nothing.
	Value func() string
	// DefaultValue is the item highlighted at first when Value is nil; the
	// first enabled match when empty.
	DefaultValue string
	// OnValueChange runs before the highlight moves; Details.Cancel keeps it.
	OnValueChange func(value string, details *primitive.Details)
	// Query makes the search text controlled; OnQueryChange must store
	// accepted text.
	Query func() string
	// DefaultQuery is the initial search text when Query is nil.
	DefaultQuery string
	// OnQueryChange runs before each change of the search text.
	OnQueryChange func(query string, details *primitive.Details)
	// FilterMode chooses how the query matches labels and keywords.
	FilterMode behavior.FilterMode
	// OnSelect runs for every command run after the item's own OnSelect
	// unless that canceled it.
	OnSelect func(value string, details *primitive.Details)
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	r := &root{
		cx:       cx,
		dlg:      dialogKey.Use(cx),
		version:  core.NewSignal(cx, 0),
		inputRef: new(core.Ref),
		focused:  core.NewSignal(cx, false),
		onSelect: c.OnSelect,
	}
	spec := primitive.Spec{
		Kind:      "command",
		Label:     c.View.Label,
		LabelFunc: c.View.LabelFunc,
		Ref:       primitive.RefOr(c.View.Ref),
		Disabled:  c.View.Disabled,
	}
	reg := cx
	if r.dlg != nil {
		// Register outside the dialog's content, whose closed Region hides
		// its components, so agents run commands without opening it.
		r.dlg.cx.Run(func() { reg = r.dlg.cx.Child() })
		cx.Cleanup(reg.Dispose)
		spec.Visible = func() bool { return true }
		r.dlg.input = r.inputRef
	}
	reg.Run(func() { r.comp = primitive.New(reg, spec) })
	r.disabled = r.comp.Disabled
	r.query = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    c.Query,
		Default:  c.DefaultQuery,
		Disabled: r.disabled,
		OnChange: c.OnQueryChange,
	})
	r.value = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    c.Value,
		Default:  c.DefaultValue,
		OnChange: c.OnValueChange,
	})
	r.filter = behavior.NewFilter(cx, behavior.FilterOptions{
		Query: r.query.Get,
		Count: func() int {
			r.version.Get()
			return len(r.entries)
		},
		Label:    func(i int) string { return r.entries[i].label() },
		Keywords: func(i int) []string { return r.entries[i].keywords },
		Mode:     c.FilterMode,
	})
	rootKey.Provide(cx, r)
	r.followList()

	primitive.Expose(r.comp, "query", r.query)
	primitive.Expose(r.comp, "value", r.value)
	r.comp.SetItems(r.agentItems)
	r.comp.Action("run", func(args []any) (any, error) {
		var e *entry
		if len(args) == 0 {
			e = r.highlighted()
			if e == nil {
				return nil, fmt.Errorf("no command is highlighted")
			}
		} else {
			want, err := primitive.ArgString(args, "run")
			if err != nil {
				return nil, err
			}
			if e, err = r.find(want); err != nil {
				return nil, err
			}
		}
		if err := r.run(e, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return e.value, nil
	})

	v := c.View
	v.Ref = r.comp.Ref()
	v.Children = append(slices.Clip(v.Children), r.keys())
	return r.comp.Root(v)
}

// add enrolls e until cx is cleaned up.
func (r *root) add(cx *core.Scope, e *entry) {
	r.entries = append(r.entries, e)
	r.bump()
	cx.Cleanup(func() {
		r.entries = slices.DeleteFunc(r.entries, func(x *entry) bool { return x == e })
		r.bump()
	})
}

func (r *root) bump() {
	if !r.cx.Disposed() {
		r.cx.Untrack(func() { r.version.Update(func(n int) int { return n + 1 }) })
	}
}

// matched reports whether e matches the query. Tracked.
func (r *root) matched(e *entry) bool {
	r.version.Get()
	return r.filter.Has(slices.Index(r.entries, e))
}

func (r *root) enabled(e *entry) bool {
	return !r.disabled() && (e.disabled == nil || !e.disabled())
}

// sorted returns the commands in tree order.
func (r *root) sorted() []*entry {
	r.version.Get()
	out := slices.Clone(r.entries)
	slices.SortStableFunc(out, func(a, b *entry) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return out
}

// navigable returns the enabled matching commands in tree order. Tracked.
func (r *root) navigable() []*entry {
	return slices.DeleteFunc(r.sorted(), func(e *entry) bool { return !r.matched(e) || !r.enabled(e) })
}

func (r *root) highlighted() *entry {
	v := r.value.Peek()
	if v == "" {
		return nil
	}
	for _, e := range core.Untracked(r.cx, r.navigable) {
		if e.value == v {
			return e
		}
	}
	return nil
}

func first(list []*entry) string {
	if len(list) == 0 {
		return ""
	}
	return list[0].value
}

// followList keeps the highlight on an enabled matching command, moving it
// to the first one when the highlighted one stops matching or goes away.
func (r *root) followList() {
	r.cx.Effect(func() {
		list := r.navigable()
		cur := r.value.Get()
		r.cx.Untrack(func() {
			if cur != "" && slices.ContainsFunc(list, func(e *entry) bool { return e.value == cur }) {
				return
			}
			if next := first(list); next != cur {
				r.value.Set(next, behavior.ReasonProgrammatic)
			}
		})
	})
}

// move highlights the command delta places away, wrapping around, or the
// first (to -1) or last (to 1) one.
func (r *root) move(delta, to int) {
	list := core.Untracked(r.cx, r.navigable)
	if len(list) == 0 {
		return
	}
	i := slices.IndexFunc(list, func(e *entry) bool { return e.value == r.value.Peek() })
	switch {
	case to < 0:
		i = 0
	case to > 0:
		i = len(list) - 1
	case i < 0 && delta > 0:
		i = 0
	case i < 0:
		i = len(list) - 1
	default:
		i = (i + delta + len(list)) % len(list)
	}
	r.value.Set(list[i].value, behavior.ReasonListNavigation)
}

// keys binds the navigation keys and Enter while the input has the focus.
func (r *root) keys() core.Node {
	return core.Show{
		When: func() bool { return r.focused.Get() && !r.disabled() },
		Then: func(cx *core.Scope) core.Node {
			bind := func(key string, repeat bool, fn func()) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: repeat}, primitive.KeyHandler(cx, fn))
			}
			bind("down", true, func() { r.move(1, 0) })
			bind("up", true, func() { r.move(-1, 0) })
			bind("home", false, func() { r.move(0, -1) })
			bind("end", false, func() { r.move(0, 1) })
			bind("enter", false, func() {
				if e := r.highlighted(); e != nil {
					_ = r.run(e, behavior.ReasonItemPress)
				}
			})
			return nil
		},
	}
}

// typed applies text the user typed and highlights the first match.
func (r *root) typed(text string) {
	if r.query.Set(text, behavior.ReasonInputChange) {
		next := first(core.Untracked(r.cx, r.navigable))
		r.value.Set(next, behavior.ReasonInputChange)
	}
}

func (r *root) qualified(e *entry) string {
	l := strings.TrimSpace(core.Untracked(r.cx, e.label))
	if e.group != nil {
		if g := strings.TrimSpace(core.Untracked(r.cx, e.group.label)); g != "" {
			return g + " > " + l
		}
	}
	return l
}

func (r *root) agentItems() []agent.Item {
	all := r.sorted()
	out := make([]agent.Item, len(all))
	for i, e := range all {
		out[i] = agent.Item{Value: e.value, Label: r.qualified(e), Disabled: !r.enabled(e)}
	}
	return out
}

// normalize folds want's case and the spaces around ">".
func normalize(s string) string {
	parts := strings.Split(s, ">")
	for i, p := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(p))
	}
	return strings.Join(parts, ">")
}

// find returns the enabled command whose value, "Group > Label" or label is
// want, refusing a label several groups share.
func (r *root) find(want string) (*entry, error) {
	var found *entry
	err := func() error {
		all := core.Untracked(r.cx, r.sorted)
		if i := slices.IndexFunc(all, func(e *entry) bool { return e.value == want }); i >= 0 {
			found = all[i]
			return nil
		}
		norm := normalize(want)
		if i := slices.IndexFunc(all, func(e *entry) bool { return normalize(r.qualified(e)) == norm }); i >= 0 {
			found = all[i]
			return nil
		}
		var named []*entry
		for _, e := range all {
			if normalize(core.Untracked(r.cx, e.label)) == norm || strings.EqualFold(e.value, strings.TrimSpace(want)) {
				named = append(named, e)
			}
		}
		switch len(named) {
		case 0:
			return fmt.Errorf("unknown command %q", want)
		case 1:
			found = named[0]
			return nil
		}
		names := make([]string, len(named))
		for i, e := range named {
			names[i] = fmt.Sprintf("%q", r.qualified(e))
		}
		return fmt.Errorf("command %q is ambiguous: %s", want, strings.Join(names, ", "))
	}()
	if err != nil {
		return nil, err
	}
	if !core.Untracked(r.cx, func() bool { return r.enabled(found) }) {
		return nil, fmt.Errorf("command %q is disabled", r.qualified(found))
	}
	return found, nil
}

// run runs e's OnSelect and the Root's, then closes the Dialog holding the
// palette unless one of them canceled.
func (r *root) run(e *entry, reason behavior.Reason) error {
	if !core.Untracked(r.cx, func() bool { return r.enabled(e) }) {
		return fmt.Errorf("command %q is disabled", r.qualified(e))
	}
	var d *primitive.Details
	if !primitive.Dispatch(r.cx, reason, func(dd *primitive.Details) {
		d = dd
		if e.onSelect != nil {
			e.onSelect(e.value, d)
		}
		if !d.Canceled() && r.onSelect != nil {
			r.onSelect(e.value, d)
		}
	}) {
		return nil
	}
	r.comp.Emit("ran", nil, e.value, d)
	if r.dlg != nil && !r.dlg.noClose {
		r.dlg.open.Set(false, reason)
	}
	return nil
}

// hide adds DisplayNone to style while hidden reports true.
func hide(style func() core.Style, hidden func() bool) func() core.Style {
	return func() core.Style {
		var s core.Style
		if style != nil {
			s = style()
		}
		if hidden() {
			s.Display = core.DisplayNone
		}
		return s
	}
}

// Input is the palette's search field. It keeps the focus while the
// navigation keys move the highlight; the Root owns its Value and OnChange
// runs after the Root has taken the text.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	if in.Ref != nil {
		r.inputRef = in.Ref
		if r.dlg != nil {
			r.dlg.input = in.Ref
		}
	}
	in = primitive.Part{
		Ref:       r.inputRef,
		Role:      core.RoleCombobox,
		LabelFunc: r.comp.Label,
		Disabled:  r.disabled,
		Expanded:  func() bool { return true },
		OnFocus:   func() { r.focused.Set(true) },
		OnBlur:    func() { r.focused.Set(false) },
	}.BindInput(in)
	in.Value = r.query.Get
	in.OnChange = primitive.Chain(r.typed, in.OnChange)
	return in
}

// List is the listbox holding the Groups and Items.
type List struct {
	View core.View
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	return primitive.Part{Role: core.RoleListbox, LabelFunc: r.comp.Label}.Bind(l.View)
}

// Group holds related Items and hides while none of them matches the query.
// View.Label names it for screen readers and for agents, which can run its
// items as "Group > Label".
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	r := use(cx, "Group")
	gr := &group{label: primitive.LabelOf(g.View, "")}
	groupKey.Provide(cx, gr)
	hidden := func() bool {
		for _, e := range r.sorted() {
			if e.group == gr && r.matched(e) {
				return false
			}
		}
		return true
	}
	v := primitive.Part{Role: core.RoleGroup, Hidden: hidden}.Bind(g.View)
	v.StyleFunc = hide(v.StyleFunc, hidden)
	return v
}

// Item is one command. View.Label names it for the filter, agents and screen
// readers, and View.Disabled keeps it from being highlighted or run. It is
// styled Focused, with the "highlighted" data attribute, while highlighted,
// and hidden while it does not match the query.
type Item struct {
	View core.View
	// Value identifies the command to OnSelect, the highlight and agents;
	// its label, or "Group > Label" inside a labelled Group, when empty.
	// Values must be unique within a Root.
	Value string
	// Keywords are more words the query matches the command by.
	Keywords []string
	// OnSelect runs when the command runs; Details.Cancel skips
	// Root.OnSelect and keeps a Dialog open.
	OnSelect func(value string, details *primitive.Details)
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	r := use(cx, "Item")
	v := i.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	e := &entry{
		ref:      v.Ref,
		value:    i.Value,
		label:    primitive.LabelOf(v, i.Value),
		keywords: i.Keywords,
		group:    groupKey.Use(cx),
		onSelect: i.OnSelect,
	}
	if e.value == "" {
		e.value = r.qualified(e)
	}
	highlighted := func() bool {
		cur := r.value.Get()
		return cur != "" && cur == e.value
	}
	hidden := func() bool { return !r.matched(e) }
	v = primitive.Part{
		Scope:         cx,
		Role:          core.RoleOption,
		LabelFunc:     e.label,
		Disabled:      r.disabled,
		Hidden:        hidden,
		Selected:      highlighted,
		SelectionItem: func() bool { return true },
		NoFocus:       true,
		PartStates: func() core.PartStates {
			if !highlighted() {
				return core.PartStates{}
			}
			return core.PartStates{Focused: true, Data: []string{"highlighted"}}
		},
		OnPress: func(core.PressEvent) { _ = r.run(e, behavior.ReasonItemPress) },
	}.Bind(v)
	v.StyleFunc = hide(v.StyleFunc, hidden)
	e.disabled = v.Disabled
	r.add(cx, e)
	return v
}

// Empty is shown while no command matches the query.
type Empty struct {
	View core.View
}

// Render implements core.Node.
func (e Empty) Render(cx *core.Scope) core.Node {
	r := use(cx, "Empty")
	return core.Show{
		When: r.filter.Empty,
		Then: func(*core.Scope) core.Node {
			return primitive.Part{Role: core.RoleStatus}.Bind(e.View)
		},
	}
}
