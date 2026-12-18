package main

import (
	"context"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPlaygroundShowcase(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return showcaseSection(newTheme(cx))
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternCarousel, contract.PatternOptions{
		Selector: "id:showcase-carousel",
		Previous: "id:carousel-prev",
		Next:     "id:carousel-next",
		Trigger:  "id:carousel-play",
		Content:  "id:carousel-indicators",
		Items:    []string{"id:carousel-slide-0", "id:carousel-slide-1", "id:carousel-slide-2"},
		SubItems: []string{"id:carousel-ind-0", "id:carousel-ind-1", "id:carousel-ind-2"},
	})

	contract.CheckPattern(t, app, contract.PatternFeed, contract.PatternOptions{
		Selector: "id:showcase-timeline",
		Items:    []string{"id:tl-item-spec", "id:tl-item-impl", "id:tl-item-verify"},
	})

	app.Press("id:tl-toggle-busy")
	if !app.Find("id:showcase-timeline").Props.Busy {
		t.Fatal("timeline should become busy after pressing toggle")
	}

	app.Press("id:showcase-scheme-dark")
	if got := app.Find("id:showcase-scheme-status").Text; !strings.Contains(got, "choice=dark") {
		t.Fatalf("scheme status = %q, want choice=dark", got)
	}
	app.Press("id:showcase-scheme-reset")
	if got := app.Find("id:showcase-scheme-status").Text; !strings.Contains(got, "choice=system") {
		t.Fatalf("scheme status after reset = %q, want choice=system", got)
	}

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Showcase > Highlights", Action: "setPage", Args: []any{2}},
			{Ref: "Showcase > Preview scheme", Action: "setValue", Args: []any{"light"}},
		})
		if !res.OK {
			t.Fatalf("agent actions failed: %+v", res.Error)
		}
	})
	app.Settle()
	if got := app.Find("id:showcase-scheme-status").Text; !strings.Contains(got, "choice=light") {
		t.Fatalf("scheme status after agent = %q, want choice=light", got)
	}
}
