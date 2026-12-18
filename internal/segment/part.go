package segment

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// State is what a segment shows.
type State struct {
	// Kind is what it holds; Literal for the text between segments.
	Kind Kind
	// Text is its value as it shows, its placeholder while empty, or a
	// literal's text.
	Text string
	// Placeholder reports an empty segment.
	Placeholder bool
	// Focused reports the segment with the focus.
	Focused bool
}

var pieceKey = core.NewKey[*Piece]("nsgo-ui/segment.piece", nil)

// Segments renders v holding a segment for each piece, as make returns it
// in the piece's scope, segment's when factory is nil.
func (f *Field) Segments(v core.View, slot string, factory, segment func(cx *core.Scope) core.Node) core.View {
	if factory == nil {
		factory = segment
	}
	kids := make([]core.Node, 0, len(f.ed.Pieces))
	for i := range f.ed.Pieces {
		p := f.ed.Pieces[i]
		kids = append(kids, core.Func(func(cx *core.Scope) core.Node {
			pieceKey.Provide(cx, &p)
			return factory(cx)
		}))
	}
	v.Children = append(kids, v.Children...)
	return primitive.Part{Slot: slot, PartStates: f.groupStates}.Bind(v)
}

// groupStates are the root's states, which the box around the segments
// shows too.
func (f *Field) groupStates() core.PartStates {
	var data []string
	if f.comp.Disabled() {
		data = append(data, primitive.DataDisabled)
	}
	if f.comp.ReadOnly() {
		data = append(data, primitive.DataReadOnly)
	}
	if f.Invalid() {
		data = append(data, primitive.DataInvalid)
	}
	if f.focus.Get() != Literal {
		data = append(data, primitive.DataFocused)
	}
	return core.PartStates{Data: data}
}

// StateOf reads the segment cx renders in.
func StateOf(cx *core.Scope, kind string) func() State {
	f, p := Of(cx, kind, "Segment"), pieceKey.Use(cx)
	if p == nil {
		panic(kind + ".StateOf must be called inside a Segments' segment")
	}
	return func() State { return f.state(*p) }
}

func (f *Field) state(p Piece) State {
	if p.Kind == Literal {
		return State{Kind: Literal, Text: p.Text}
	}
	f.rev.Get()
	t, empty := f.ed.Text(p.Kind, f.locale)
	return State{Kind: p.Kind, Text: t, Placeholder: empty, Focused: f.focus.Get() == p.Kind}
}

// Segment binds v as the segment cx renders in: a spin button for a
// segment, hidden text for a literal. With no children it shows its text.
func (f *Field) Segment(cx *core.Scope, v core.View, slot string) core.View {
	p := pieceKey.Use(cx)
	if p == nil {
		panic(f.kind + ".Segment must be rendered by " + f.kind + ".Segments")
	}
	piece := *p
	st := func() State { return f.state(piece) }
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{ContentFunc: func() string { return st().Text }}}
	}
	data := func() core.PartStates {
		s := st()
		out := []string{primitive.DataValue("type", s.Kind.String())}
		if s.Placeholder {
			out = append(out, primitive.DataPlaceholder)
		}
		if s.Focused {
			out = append(out, primitive.DataFocused)
		}
		if piece.Kind != Literal {
			if f.comp.Disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if f.Invalid() {
				out = append(out, primitive.DataInvalid)
			}
		}
		return core.PartStates{Data: out}
	}
	if piece.Kind == Literal {
		v.AccessibilityElementsHidden = func() bool { return true }
		v.NoFocus = true
		return primitive.Part{Slot: slot, PartStates: data}.Bind(v)
	}
	k := piece.Kind
	ref := f.refs[k]
	if v.Ref != nil {
		f.refs[k] = v.Ref
		ref = v.Ref
	}
	if v.Focusable == nil {
		v.Focusable = func() bool { return !f.comp.Disabled() }
	}
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			f.rev.Get()
			lo, hi := f.ed.Bounds(k)
			s := st()
			if s.Placeholder {
				return core.AccessibilityValue{Min: float32(lo), Max: float32(hi), NoNow: true, Text: "Empty"}
			}
			return core.AccessibilityValue{Min: float32(lo), Max: float32(hi), Now: float32(f.ed.F[k]), Text: s.Text}
		}
	}
	if v.AccessibilityActions == nil && v.AccessibilityActionsFunc == nil {
		v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	}
	v.OnAccessibilityAction = primitive.Chain(func(name string) {
		agent.WithSource(cx, agent.SourceVirtual, func() {
			switch name {
			case core.ActionIncrement:
				f.step(k, 1, behavior.ReasonIncrementPress)
			case core.ActionDecrement:
				f.step(k, -1, behavior.ReasonDecrementPress)
			}
		})
	}, v.OnAccessibilityAction)
	p2 := primitive.Part{
		Slot:       slot,
		Scope:      cx,
		Ref:        ref,
		Role:       core.RoleSpinButton,
		LabelFunc:  func() string { return k.Name() },
		Disabled:   f.comp.Disabled,
		ReadOnly:   f.comp.ReadOnly,
		Invalid:    f.Invalid,
		PartStates: data,
		OnFocus:    func() { f.focus.Set(k) },
		OnBlur: func() {
			if f.ed.Pending() {
				f.ed.EndTyping()
				f.commit(behavior.ReasonBlur)
			}
			f.ed.EndTyping()
			if core.Untracked(cx, f.focus.Get) == k {
				f.focus.Set(Literal)
			}
		},
		OnPress: func(core.PressEvent) { ref.Focus() },
	}
	if fc := f.comp.Field(); fc != nil {
		p2.Description = fc.DescriptionText
	}
	return p2.Bind(v)
}

// step moves segment k by delta for reason.
func (f *Field) step(k Kind, delta int, reason behavior.Reason) {
	if !core.Untracked(f.cx, f.editable) {
		return
	}
	from := f.placeholder(k, delta)
	f.ed.Step(k, delta, from)
	f.commit(reason)
}

// placeholder is the value an empty segment k takes when stepped by delta:
// the placeholder value's, else its lowest going up and its highest going
// down.
func (f *Field) placeholder(k Kind, delta int) int {
	lo, hi := f.ed.Bounds(k)
	pv := f.place()
	switch {
	case k == Year && !pv.Date.IsZero():
		return pv.Date.Year
	case k == Month && !pv.Date.IsZero():
		return int(pv.Date.Month)
	case k == Day && !pv.Date.IsZero():
		return pv.Date.Day
	}
	if delta < 0 {
		return hi
	}
	return lo
}

// move focuses the segment by segments after k, before it when negative,
// and reports whether there is one.
func (f *Field) move(k Kind, by int) bool {
	for i, o := range f.order {
		if o == k {
			if j := i + by; j >= 0 && j < len(f.order) {
				f.FocusSegment(f.order[j])
				return true
			}
			return false
		}
	}
	return false
}

// keys binds the segments' keys while one has the focus: a key goes to
// the segment with the focus.
func (f *Field) keys() core.Node {
	return core.Show{
		When: func() bool { return f.focus.Get() != Literal && !f.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			bind := func(combo string, ev core.KeyEvent, repeat bool) {
				cx.OnKeyWith(combo, core.KeyOptions{When: core.KeyNotEditing, Repeat: repeat}, primitive.KeyHandler(cx, func() {
					if k := f.focus.GetUntracked(); k != Literal {
						f.key(cx, k, ev)
					}
				}))
			}
			for _, key := range []string{"left", "right", "up", "down", "pageup", "pagedown", "backspace", "delete"} {
				bind(key, core.KeyEvent{Key: key}, true)
			}
			for _, key := range []string{"home", "end"} {
				bind(key, core.KeyEvent{Key: key}, false)
			}
			for d := '0'; d <= '9'; d++ {
				bind(string(d), core.KeyEvent{Key: string(d)}, false)
			}
			for _, key := range []string{"a", "p"} {
				bind(key, core.KeyEvent{Key: key}, false)
				bind("shift+"+key, core.KeyEvent{Key: key, Modifiers: core.Modifiers{Shift: true}}, false)
			}
			bind("mod+v", core.KeyEvent{Key: "v"}, false)
			return nil
		},
	}
}

// key runs key on segment k: ev.Key "v" pastes.
func (f *Field) key(cx *core.Scope, k Kind, ev core.KeyEvent) {
	if f.comp.Disabled() {
		return
	}
	switch ev.Key {
	case "left", "right":
		by := 1
		if (ev.Key == "left") != core.Untracked(cx, cx.Env().RTL) {
			by = -1
		}
		f.move(k, by)
		return
	case "v":
		if !f.editable() {
			return
		}
		cx.ReadClipboard(func(text string) {
			agent.WithSource(cx, agent.SourceKeyboard, func() {
				if f.fill(text, behavior.ReasonPaste) {
					if t, ok := f.lastFilled(); ok {
						f.FocusSegment(t)
					}
				}
			})
		})
		return
	}
	if !f.editable() {
		return
	}
	lo, hi := f.ed.Bounds(k)
	switch key := ev.Key; {
	case key == "up" || key == "down":
		d := 1
		if key == "down" {
			d = -1
		}
		f.step(k, d, behavior.ReasonStepKey)
	case key == "pageup" || key == "pagedown":
		d := LargeStep(k)
		if key == "pagedown" {
			d = -d
		}
		f.step(k, d, behavior.ReasonStepKey)
	case key == "home" || key == "end":
		v := lo
		if key == "end" {
			v = hi
		}
		f.ed.SetTo(k, v)
		f.commit(behavior.ReasonStepKey)
	case key == "backspace" || key == "delete":
		if f.ed.Erase(k) {
			f.commit(behavior.ReasonInputChange)
		} else if key == "backspace" {
			f.move(k, -1)
		}
	case len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		done := f.ed.Digit(k, int(key[0]-'0'))
		f.commit(behavior.ReasonInputChange)
		if done {
			f.move(k, 1)
		}
	case key == "a" || key == "p":
		if !f.ed.SetPeriod(key == "p") {
			return
		}
		f.commit(behavior.ReasonInputChange)
		if k == Period {
			f.move(k, 1)
		}
	}
}

// lastFilled is the last segment, once a paste filled them all.
func (f *Field) lastFilled() (Kind, bool) {
	if len(f.order) == 0 {
		return Literal, false
	}
	return f.order[len(f.order)-1], true
}
