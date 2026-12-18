package primitive_test

import (
	"math"
	"regexp"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type grab struct{ f **primitive.FieldContext }

func (g grab) Render(cx *core.Scope) core.Node {
	*g.f = primitive.FieldOf(cx)
	return nil
}

func TestConstraintsReportValidityKeys(t *testing.T) {
	yes := func() bool { return true }
	cases := []struct {
		name  string
		root  field.Root
		value any
		want  []primitive.ValidityKey
	}{
		{"required empty", field.Root{Required: yes}, "", []primitive.ValidityKey{primitive.ValueMissing}},
		{"required unchecked", field.Root{Required: yes}, false, []primitive.ValidityKey{primitive.ValueMissing}},
		{"required NaN", field.Root{Required: yes}, math.NaN(), []primitive.ValidityKey{primitive.ValueMissing}},
		{"required no keys", field.Root{Required: yes}, []string{}, []primitive.ValidityKey{primitive.ValueMissing}},
		{"empty skips the rest", field.Root{Type: "email", MinLength: 3}, "", nil},
		{"email", field.Root{Type: "email"}, "a@b.co", nil},
		{"not email", field.Root{Type: "email"}, "a@", []primitive.ValidityKey{primitive.TypeMismatch}},
		{"url", field.Root{Type: "url"}, "https://example.com/x", nil},
		{"not url", field.Root{Type: "url"}, "example.com", []primitive.ValidityKey{primitive.TypeMismatch}},
		{"number text", field.Root{Type: "number", Min: 1, Max: 5}, "7", []primitive.ValidityKey{primitive.RangeOverflow}},
		{"not a number", field.Root{Type: "number"}, "seven", []primitive.ValidityKey{primitive.TypeMismatch}},
		{"pattern whole", field.Root{Pattern: regexp.MustCompile(`[a-z]+`)}, "abc1", []primitive.ValidityKey{primitive.PatternMismatch}},
		{"runes", field.Root{MinLength: 3, MaxLength: 4}, "日本", []primitive.ValidityKey{primitive.TooShort}},
		{"too long", field.Root{MaxLength: 2}, "abc", []primitive.ValidityKey{primitive.TooLong}},
		{"count", field.Root{MaxLength: 1}, []string{"a", "b"}, []primitive.ValidityKey{primitive.TooLong}},
		{"under", field.Root{Min: 2, Max: 9}, 1.0, []primitive.ValidityKey{primitive.RangeUnderflow}},
		{"open max", field.Root{Min: 2, Max: math.Inf(1)}, 1e9, nil},
		{"step from min", field.Root{Min: 1, Max: 10, Step: 2}, 4.0, []primitive.ValidityKey{primitive.StepMismatch}},
		{"on step", field.Root{Step: 0.1}, 0.3, nil},
		{"custom", field.Root{Validate: func(v any, _ primitive.FormValues) string {
			if v == "x" {
				return "no x"
			}
			return ""
		}}, "x", []primitive.ValidityKey{primitive.CustomError}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var f *primitive.FieldContext
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				r := c.root
				r.Label = "Field"
				r.View = core.View{Children: []core.Node{
					grab{&f},
					field.Control{Value: func() any { return c.value }, View: core.View{TestID: "c"}},
				}}
				return r
			}, contract.Desktop)
			var v primitive.Validity
			app.Post(func() { v = f.Validity() })
			app.Settle()
			if !slices.Equal(v.Keys, c.want) {
				t.Fatalf("keys = %v, want %v", v.Keys, c.want)
			}
			if c.name == "custom" && v.Message != "no x" {
				t.Fatalf("message = %q", v.Message)
			}
			if !v.Valid() && f.IsInvalid() {
				t.Fatal("outside a form validity never shows")
			}
		})
	}
}

func TestFormValuesHelpers(t *testing.T) {
	v := primitive.FormValues{{Name: "a", Value: "x"}, {Name: "n", Value: 2.5}, {Name: "a", Value: "y"}, {Name: "k", Value: 3}}
	if v.Get("a") != "x" || !slices.Equal(v.All("a"), []any{"x", "y"}) || v.String("n") != "2.5" || v.String("k") != "3" ||
		v.String("none") != "" || !v.Has("k") || v.Has("none") {
		t.Fatalf("helpers on %v", v)
	}
}

func TestStateResetPassesReadOnly(t *testing.T) {
	var (
		s       *primitive.State[string]
		reasons []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s = primitive.NewState(cx, primitive.StateOptions[string]{Default: "a", ReadOnly: func() bool { return true },
			OnChange: func(_ string, d *primitive.Details) { reasons = append(reasons, d.Reason.String()) }})
		return nil
	}, contract.Desktop)
	app.Post(func() {
		if !s.Set("b", 0) || s.Reset() != true || s.Peek() != "a" || s.Reset() || s.Default() != "a" {
			t.Errorf("reset = %q %v", s.Peek(), reasons)
		}
	})
	app.Settle()
	if !slices.Equal(reasons, []string{"programmatic", "reset"}) {
		t.Fatalf("reasons = %v", reasons)
	}
}
