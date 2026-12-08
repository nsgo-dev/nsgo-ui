package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestPlaygroundMotionAndGestures(t *testing.T) {
	app, _ := mount(t, alone(motionSection))

	// Notes: a step waits for the panel's transition, then it reports.
	if app.Exists("id:notes-panel") {
		t.Fatal("closed notes panel is shown")
	}
	app.Press("id:notes-toggle")
	if !app.Exists("id:notes-panel") || app.Find("id:notes-status").Text != "opened" {
		t.Fatalf("opened notes: shown=%v status=%q", app.Exists("id:notes-panel"), app.Find("id:notes-status").Text)
	}
	app.Press("id:notes-toggle")
	if app.Exists("id:notes-panel") || app.Find("id:notes-status").Text != "closed" {
		t.Fatalf("closed notes: shown=%v status=%q", app.Exists("id:notes-panel"), app.Find("id:notes-status").Text)
	}

	// Badge: it leaves once its exit ends and comes back.
	app.Press("id:badge-toggle")
	if app.Exists("id:badge") {
		t.Fatal("badge stayed after its exit")
	}
	app.Press("id:badge-toggle")
	if !app.Exists("id:badge") {
		t.Fatal("badge did not come back")
	}

	// Fling: a fast drag commits with a projected landing; a short slow
	// one snaps back.
	f := app.Touch("id:fling-knob", core.Point{X: 30, Y: 18})
	for x := core.Points(40); x <= 150; x += 10 {
		f.Move(core.Point{X: x, Y: 18})
	}
	f.Lift()
	if got := app.Find("id:fling-result").Text; !strings.HasPrefix(got, "flung right") {
		t.Fatalf("fling result = %q", got)
	}

	// Dial: a drag up from the center picks the top sector, one to the
	// lower left the fifth.
	f = app.Touch("id:dial", core.Point{X: 60, Y: 60})
	for y := core.Points(50); y >= 10; y -= 10 {
		f.Move(core.Point{X: 60, Y: y})
	}
	f.Lift()
	if got := app.Find("id:dial-pick").Text; got != "Copy" {
		t.Fatalf("dial up picked %q", got)
	}
	f = app.Touch("id:dial", core.Point{X: 60, Y: 60})
	for d := core.Points(10); d <= 40; d += 10 {
		f.Move(core.Point{X: 60 - d, Y: 60 + d*0.6})
	}
	f.Lift()
	if got := app.Find("id:dial-pick").Text; got != "Rename" {
		t.Fatalf("dial lower left picked %q", got)
	}

	// Toss: a quick drag right is measured, projected and sprung back.
	f = app.Touch("id:puck", core.Point{X: 22, Y: 22})
	for x := core.Points(42); x <= 142; x += 20 {
		app.Advance(8 * time.Millisecond)
		f.Move(core.Point{X: x, Y: 22})
	}
	f.Lift()
	got := app.Find("id:toss-result").Text
	var speed, coast, back float64
	if _, err := fmt.Sscanf(got, "Released at %f pt/s, would coast %f pt; a spring brings it back to %f pt in 150 ms", &speed, &coast, &back); err != nil {
		t.Fatalf("toss result = %q: %v", got, err)
	}
	if speed <= 0 || coast <= 0 || back <= 0 || back >= 120+coast {
		t.Fatalf("toss result = %q", got)
	}
}
