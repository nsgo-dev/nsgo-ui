package agent_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestChangeSourceNames(t *testing.T) {
	cases := map[agent.ChangeSource]string{
		agent.SourceUser:         "user",
		agent.SourceAgent:        "agent",
		agent.SourceProgrammatic: "programmatic",
		agent.SourceKeyboard:     "keyboard",
		agent.SourceMouse:        "mouse",
		agent.SourceTouch:        "touch",
		agent.SourcePen:          "pen",
		agent.SourceVirtual:      "virtual",
	}
	for src, want := range cases {
		if got := src.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", src, got, want)
		}
	}
	for _, src := range []agent.ChangeSource{agent.SourceUser, agent.SourceKeyboard, agent.SourceMouse, agent.SourceTouch, agent.SourcePen, agent.SourceVirtual} {
		if !src.IsUser() {
			t.Errorf("%v should be a user source", src)
		}
	}
	if agent.SourceAgent.IsUser() || agent.SourceProgrammatic.IsUser() {
		t.Error("agent and programmatic sources are not a person's")
	}
	if !agent.SourcePen.IsPointer() || agent.SourceKeyboard.IsPointer() || agent.SourceVirtual.IsPointer() {
		t.Error("IsPointer mismatch")
	}
}

func TestWithSourceWorksWithoutBridgeAndKeepSourceDefers(t *testing.T) {
	var scope *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		return core.View{}
	})
	var seen []string
	app.Post(func() {
		if got := agent.Source(scope); got != agent.SourceUser {
			t.Errorf("default source = %v", got)
		}
		var later func()
		agent.WithSource(scope, agent.SourceKeyboard, func() {
			seen = append(seen, agent.Source(scope).String())
			agent.WithSource(scope, agent.SourceAgent, func() {
				seen = append(seen, agent.Source(scope).String())
				later = agent.KeepSource(scope, func() { seen = append(seen, "later:"+agent.Source(scope).String()) })
			})
			seen = append(seen, agent.Source(scope).String())
		})
		seen = append(seen, agent.Source(scope).String())
		scope.Post(later)
	})
	app.Settle()
	want := []string{"keyboard", "agent", "keyboard", "user", "later:agent"}
	if !slices.Equal(seen, want) {
		t.Fatalf("sources = %v, want %v", seen, want)
	}
}

func TestObserveSkipsLiveChangesUnlessAsked(t *testing.T) {
	var (
		bridge     *agent.Bridge
		scope      *core.Scope
		all, liveC []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { all = append(all, c) })
		bridge.ObserveWith(agent.ObserveOptions{Live: true}, func(c agent.Change) { liveC = append(liveC, c) })
		return core.View{}
	})
	app.Post(func() {
		agent.EmitChange(scope, agent.ChangeEvent{Kind: "slider", Key: "value", After: 1, Live: true})
		agent.EmitChange(scope, agent.ChangeEvent{Kind: "slider", Key: "value", After: 2, Live: true})
		agent.EmitChange(scope, agent.ChangeEvent{Kind: "slider", Key: "value", Before: 0, After: 2, Source: agent.SourceMouse})
	})
	app.Settle()
	if len(all) != 1 || all[0].Live || all[0].After != 2 || all[0].Source != "mouse" {
		t.Fatalf("committed changes = %+v", all)
	}
	if len(liveC) != 3 || !liveC[0].Live || !liveC[1].Live || liveC[2].Live {
		t.Fatalf("live changes = %+v", liveC)
	}
}
