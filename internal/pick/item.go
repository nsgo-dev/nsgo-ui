package pick

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
)

// Item is what the parts inside an option read of it: whether it is
// selected, highlighted and disabled, and the label with the ranges a
// query matched.
type Item struct {
	Selected    func() bool
	Highlighted func() bool
	Disabled    func() bool
	Label       func() string
	Matches     func() []text.Range
}

var itemKey = core.NewKey[*Item]("nsgo-ui/pick.item", nil)

// ProvideItem makes it the option the parts rendered under cx read.
func ProvideItem(cx *core.Scope, it *Item) { itemKey.Provide(cx, it) }

// UseItem returns the option around cx; it panics outside one.
func UseItem(cx *core.Scope, part string) *Item {
	it := itemKey.Use(cx)
	if it == nil {
		panic(part + " must be inside an option")
	}
	return it
}

func call(fn func() bool) bool { return fn != nil && fn() }

// States are the option's states for the parts inside it to style by:
// Selected, Disabled and Focused, and the "selected", "disabled" and
// "highlighted" data states.
func (it *Item) States() core.PartStates {
	s := core.PartStates{Selected: call(it.Selected), Disabled: call(it.Disabled)}
	if s.Selected {
		s.Data = append(s.Data, primitive.DataSelected)
	}
	if s.Disabled {
		s.Data = append(s.Data, primitive.DataDisabled)
	}
	if call(it.Highlighted) {
		s.Focused = true
		s.Data = append(s.Data, primitive.DataHighlighted)
	}
	return s
}

// Indicator binds v as the mark of a selected option, hidden from
// assistive technology, which hears the option's own selected state. It
// renders while the option is selected, or always with keepMounted, when
// it shows the option's states to style it by.
func (it *Item) Indicator(v core.View, keepMounted bool) core.Node {
	v = it.Icon(v)
	if keepMounted {
		return v
	}
	return core.Show{When: it.Selected, Then: func(*core.Scope) core.Node { return v }}
}

// Icon binds v as a decorative picture of the option, hidden from
// assistive technology and styled by the option's states.
func (it *Item) Icon(v core.View) core.View {
	return primitive.Part{
		Hidden:     func() bool { return true },
		NoFocus:    true,
		PartStates: it.States,
	}.Bind(v)
}

// Text renders the option's label as t with the parts the query matched in
// match's style; the whole label in t's style without a query.
func (it *Item) Text(t core.Text, match core.Style) core.Text {
	label := it.Label
	if t.Content != "" || t.ContentFunc != nil {
		own := t
		label = func() string {
			if own.ContentFunc != nil {
				return own.ContentFunc()
			}
			return own.Content
		}
	}
	t.Content, t.ContentFunc = "", nil
	t.SpansFunc = func() []core.Span {
		var ranges []text.Range
		if it.Matches != nil {
			ranges = it.Matches()
		}
		l := ""
		if label != nil {
			l = label()
		}
		segs := text.MatchSegments(l, ranges)
		spans := make([]core.Span, 0, len(segs))
		for _, s := range segs {
			sp := core.Span{Content: s.Text}
			if s.Match {
				sp.Style = match
			}
			spans = append(spans, sp)
		}
		return slices.Clip(spans)
	}
	return t
}
