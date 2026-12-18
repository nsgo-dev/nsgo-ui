package primitive_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

func TestFieldContextNilAndControl(t *testing.T) {
	var none *primitive.FieldContext
	own := []*core.Ref{new(core.Ref)}
	if none.LabelText() != "" || none.IsInvalid() || none.IsDisabled() || none.AnyDisabled(nil) != nil ||
		!slices.Equal(none.LabelledBy(own, false), own) || none.State(nil) != nil || none.ClaimRef(nil, nil) == nil {
		t.Fatal("a nil FieldContext must leave controls unchanged")
	}

	invalid := false
	f := &primitive.FieldContext{
		LabelRef:    new(core.Ref),
		Label:       func() string { return " Name " },
		Description: func() string { return "Help" },
		Error:       func() string { return "Bad" },
		Invalid:     func() bool { return invalid },
		Required:    func() bool { return true },
	}
	if f.LabelText() != "Name" || f.DescriptionText() != "Help" || f.ErrorText() != "" {
		t.Fatalf("texts = %q %q %q", f.LabelText(), f.DescriptionText(), f.ErrorText())
	}
	invalid = true
	if f.DescriptionText() != "Help\nBad" || f.State(nil)["invalid"] != true || f.State(nil)["required"] != true {
		t.Fatalf("invalid texts = %q state=%v", f.DescriptionText(), f.State(nil))
	}
	p := f.Control(primitive.Part{})
	if len(p.LabelledBy) != 1 || p.LabelledBy[0] != f.LabelRef || !p.Invalid() || p.Description() != "Help\nBad" {
		t.Fatalf("Control part = %+v", p)
	}
	if p := f.Control(primitive.Part{Label: "Own"}); len(p.LabelledBy) != 0 {
		t.Fatal("a labelled part must keep its own name")
	}
	v := primitive.Part{Invalid: func() bool { return true }, Description: func() string { return "d" }}.Bind(core.View{AccessibilityDescription: "mine"})
	if !v.Invalid() || v.AccessibilityDescriptionFunc != nil {
		t.Fatal("Part Invalid should combine and Description should yield to the caller's")
	}
}
