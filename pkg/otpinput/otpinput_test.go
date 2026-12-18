package otpinput_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/otpinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type harness struct {
	app      *nsgotest.App
	bridge   *agent.Bridge
	value    *core.Signal[string]
	complete []string
	changes  []agent.Change
}

func slots(n int) []core.Node {
	out := make([]core.Node, n)
	for i := range out {
		out[i] = otpinput.Slot{Index: i, View: core.Input{TestID: fmt.Sprint("s", i), Style: core.Style{Width: core.Pt(40)}}}
	}
	return out
}

func start(t *testing.T, o otpinput.Root) *harness {
	t.Helper()
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		h.bridge.Observe(func(c agent.Change) { h.changes = append(h.changes, c) })
		h.value = core.NewSignal(cx, o.DefaultValue)
		o.Value = h.value.Get
		o.OnValueChange = func(v string, _ *primitive.Details) { h.value.Set(v) }
		o.OnComplete = func(v string) { h.complete = append(h.complete, v) }
		if o.View.Label == "" {
			o.View.Label = "Code"
		}
		o.View.Children = slots(max(o.Length, 4))
		return o
	}, contract.Desktop)
	return h
}

func (h *harness) code() string {
	var v string
	h.app.Post(func() { v = h.value.GetUntracked() })
	h.app.Settle()
	return v
}

func (h *harness) focused() int {
	for i := 0; ; i++ {
		sel := fmt.Sprint("id:s", i)
		if !h.app.Exists(sel) {
			return -1
		}
		if h.app.Find(sel).Focused {
			return i
		}
	}
}

func (h *harness) shown() string {
	var b strings.Builder
	for i := 0; h.app.Exists(fmt.Sprint("id:s", i)); i++ {
		t := h.app.Find(fmt.Sprint("id:s", i)).Text
		if t == "" {
			t = "_"
		}
		b.WriteString(t)
	}
	return b.String()
}

func TestTypingAdvancesAndCompletes(t *testing.T) {
	h := start(t, otpinput.Root{Length: 4})
	app := h.app
	// Focusing past the end lands on the first empty slot.
	app.Focus("id:s2")
	if h.focused() != 0 {
		t.Fatalf("focus went to slot %d", h.focused())
	}
	app.Type("id:s0", "1")
	if h.code() != "1" || h.focused() != 1 {
		t.Fatalf("code %q focus %d", h.code(), h.focused())
	}
	app.Type("id:s1", "a")
	if h.code() != "1" || h.shown() != "1___" || h.focused() != 1 {
		t.Fatalf("a letter should be refused: %q %q", h.code(), h.shown())
	}
	app.Type("id:s1", "2")
	app.Type("id:s2", "3")
	if len(h.complete) != 0 {
		t.Fatal("completed early")
	}
	app.Type("id:s3", "4")
	if h.code() != "1234" || h.shown() != "1234" || len(h.complete) != 1 || h.complete[0] != "1234" {
		t.Fatalf("code %q shown %q complete %v", h.code(), h.shown(), h.complete)
	}
	if h.focused() != 3 {
		t.Fatalf("the last slot should keep the focus, got %d", h.focused())
	}
	// Typing into a filled slot replaces its character.
	app.Focus("id:s1")
	app.Type("id:s1", "9")
	if h.code() != "1934" || h.shown() != "1934" || h.focused() != 2 || len(h.complete) != 2 {
		t.Fatalf("overwrite: %q %q focus %d complete %v", h.code(), h.shown(), h.focused(), h.complete)
	}
}

func TestBackspaceAndArrows(t *testing.T) {
	h := start(t, otpinput.Root{Length: 4, DefaultValue: "123"})
	app := h.app
	app.Focus("id:s3")
	if h.focused() != 3 {
		t.Fatalf("focus %d", h.focused())
	}
	// Backspace on the empty slot clears the one before and moves back.
	app.KeyPress("id:s3", "Backspace")
	if h.code() != "12" || h.focused() != 2 {
		t.Fatalf("backspace on empty: %q focus %d", h.code(), h.focused())
	}
	app.KeyPress("id:s2", "Backspace")
	if h.code() != "1" || h.focused() != 1 {
		t.Fatalf("backspace again: %q focus %d", h.code(), h.focused())
	}
	app.Type("id:s1", "5")
	app.Type("id:s2", "6")
	// Backspace on a filled slot clears it in place.
	app.Focus("id:s2")
	app.KeyPress("id:s2", "Backspace")
	if h.code() != "15" || h.focused() != 2 {
		t.Fatalf("backspace on filled: %q focus %d", h.code(), h.focused())
	}
	app.Key("left")
	app.Key("left")
	if h.focused() != 0 {
		t.Fatalf("left: %d", h.focused())
	}
	app.Key("left")
	if h.focused() != 0 {
		t.Fatalf("left at the start: %d", h.focused())
	}
	app.Key("right")
	app.Key("right")
	app.Key("right")
	if h.focused() != 2 {
		t.Fatalf("right stops at the first empty slot: %d", h.focused())
	}
}

func TestPasteDistributes(t *testing.T) {
	h := start(t, otpinput.Root{Length: 6})
	app := h.app
	app.Focus("id:s0")
	app.Paste("id:s0", core.PasteEvent{Text: "12-3 4"})
	if h.code() != "1234" || h.shown() != "1234__" || h.focused() != 4 {
		t.Fatalf("paste: %q %q focus %d", h.code(), h.shown(), h.focused())
	}
	app.Paste("id:s4", core.PasteEvent{Text: "Your code is 99"})
	if h.code() != "1234" {
		t.Fatalf("a paste with letters should be ignored: %q", h.code())
	}
	app.Paste("id:s4", core.PasteEvent{Text: "567"})
	if h.code() != "123456" || len(h.complete) != 1 {
		t.Fatalf("paste truncates at Length: %q complete %v", h.code(), h.complete)
	}
	// A full code replaces the whole value wherever it is pasted.
	app.Focus("id:s3")
	app.Paste("id:s3", core.PasteEvent{Text: "987654"})
	if h.code() != "987654" || len(h.complete) != 2 {
		t.Fatalf("full paste: %q", h.code())
	}
	if app.Find("id:s0").Input.AutoComplete != core.AutoCompleteOneTimeCode {
		t.Fatal("the first slot should ask for one-time code autofill")
	}
}

func TestPattern(t *testing.T) {
	h := start(t, otpinput.Root{Length: 4, Accept: func(r rune) bool { return unicode.IsUpper(r) || unicode.IsDigit(r) }})
	h.app.Focus("id:s0")
	h.app.Type("id:s0", "A")
	h.app.Type("id:s1", "b")
	h.app.Type("id:s1", "7")
	if h.code() != "A7" {
		t.Fatalf("pattern: %q", h.code())
	}
}

func TestOTPPattern(t *testing.T) {
	h := start(t, otpinput.Root{Length: 4, View: core.View{Style: core.Style{Direction: core.Row}}})
	slots := []string{"id:s0", "id:s1", "id:s2", "id:s3"}
	contract.CheckPattern(t, h.app, contract.PatternOTP, contract.PatternOptions{Items: slots, Text: "2468"})
	if h.code() != "2468" || len(h.complete) != 1 {
		t.Fatalf("code %q complete %v", h.code(), h.complete)
	}
	contract.CheckRTL(t, h.app, contract.PatternOptions{Items: slots})
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		SecretLabels: []string{"Code"},
		Components:   []contract.ComponentCheck{{Ref: "Code", Kind: "otpinput", State: map[string]any{"complete": true}}},
	})
}

func TestAgentSecret(t *testing.T) {
	h := start(t, otpinput.Root{Length: 6})
	app := h.app
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		SecretLabels: []string{"Code"},
		Components: []contract.ComponentCheck{{
			Ref:     "Code",
			Kind:    "otpinput",
			Actions: []string{"setValue", "clear"},
			State:   map[string]any{"length": 6, "complete": false},
		}},
	})
	act := func(args ...any) agent.ActResult {
		var res agent.ActResult
		app.Post(func() {
			res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Code", Action: "setValue", Args: args}})
		})
		app.Settle()
		return res
	}
	if res := act("246 810"); !res.OK || h.code() != "246810" || h.shown() != "246810" || len(h.complete) != 1 {
		t.Fatalf("setValue: %+v %q", res, h.code())
	}
	for _, bad := range []string{"12345678", "12ab56"} {
		res := act(bad)
		if res.OK || strings.Contains(res.Error.Message, bad) {
			t.Fatalf("setValue %q should fail without echoing it: %+v", bad, res)
		}
	}
	app.Post(func() {
		c := h.bridge.Snapshot()[0]
		if _, ok := c.State["value"]; ok || c.State["complete"] != true {
			t.Errorf("snapshot state %v", c.State)
		}
	})
	app.Settle()
	for _, c := range h.changes {
		if c.Before != nil || c.After != nil {
			t.Fatalf("observe leaked the code: %+v", c)
		}
	}
	var res agent.ActResult
	app.Post(func() { res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Code", Action: "clear"}}) })
	app.Settle()
	if !res.OK || h.code() != "" {
		t.Fatalf("clear: %+v %q", res, h.code())
	}
}

func TestPublicAndField(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return field.Root{
			Label:    "Backup code",
			Disabled: func() bool { return true },
			View: core.View{Children: []core.Node{
				field.Label{},
				otpinput.Root{Length: 4, Public: true, DefaultValue: "12x34", View: core.View{Children: slots(4)}},
			}},
		}
	}, contract.Desktop)
	if s := app.Find("id:s1"); s.Props.Label != "Backup code" || !s.Props.Disabled {
		t.Fatalf("slot props %+v", s.Props)
	}
	if app.Find("id:s3").Text != "4" {
		t.Fatal("the default value should drop refused characters")
	}
	app.Post(func() {
		if v := bridge.Snapshot()[0].State["value"]; v != "1234" {
			t.Errorf("a public code should be readable, got %v", v)
		}
	})
	app.Settle()
}

func TestTabLeavesTheCode(t *testing.T) {
	var h harness
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			core.Input{TestID: "before", Label: "Before"},
			otpinput.Root{Length: 4, DefaultValue: "1", View: core.View{Label: "Code", Children: slots(4)}},
			core.Input{TestID: "after", Label: "After"},
		}}
	}, contract.Desktop)
	app := h.app
	app.Focus("id:before")
	app.Key("tab")
	if h.focused() != 0 {
		t.Fatalf("Tab into the code focused slot %d", h.focused())
	}
	app.Key("tab")
	if h.focused() != 1 {
		t.Fatalf("Tab to the first empty slot focused slot %d", h.focused())
	}
	app.Key("tab")
	if !app.Find("id:after").Focused {
		t.Fatalf("Tab past the first empty slot should leave the code, focus on slot %d", h.focused())
	}
	app.Key("shift+tab")
	if h.focused() != 1 {
		t.Fatalf("Shift+Tab into the code focused slot %d, want the first empty one", h.focused())
	}
	app.Key("shift+tab")
	app.Key("shift+tab")
	if !app.Find("id:before").Focused {
		t.Fatalf("Shift+Tab should leave the code backwards, focus on slot %d", h.focused())
	}
	// Focusing a later slot from elsewhere still lands on the first empty one.
	app.Focus("id:s1")
	app.Press("id:s3")
	if h.focused() != 1 {
		t.Fatalf("pressing a slot past the code focused slot %d", h.focused())
	}
	app.Focus("id:after")
}
