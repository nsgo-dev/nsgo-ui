package main

import (
	"fmt"
	stdmaps "maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// manipulateSection shows direct manipulation: notes moved on a zoomable
// board, a photo framed by its handles, mail rows swiped open, a held
// delete, a color picked on two axes, rooms booked on tracks and themes
// tried before they are chosen.
func manipulateSection(t theme) core.Node {
	return agent.Section{
		Label: "Direct Manipulation",
		Style: t.card(),
		Children: []core.Node{
			title("Direct Manipulation"),
			labelled(t, "Board — behavior.MoveItems, Group, Scale, Bounds, Step", core.Func(notesBoard)),
			labelled(t, "Photo — behavior.Resize, eight handles and the body, Min, Max, Aspect", core.Func(photoFrame)),
			labelled(t, "Inbox — behavior.SwipeActions, OnFullSwipe", core.Func(swipeInbox)),
			labelled(t, "Discard — behavior.Hold", core.Func(holdDiscard)),
			labelled(t, "Color — behavior.Area", core.Func(colorArea)),
			labelled(t, "Rooms — behavior.Spans, StackSpans", core.Func(roomBookings)),
			labelled(t, "Theme — behavior.Preview", core.Func(themePreview)),
		},
	}
}

// boardNotes are the notes of the board, in the order they draw.
var boardNotes = []string{"Plan", "Draft", "Review"}

// notesBoard is a 360 by 180 board of notes a pointer drags, landing on a
// 10-unit grid inside the board; selected notes move together, and Alt
// with the arrows nudges the focused one. The zoom scales the board.
func notesBoard(cx *core.Scope) core.Node {
	t := newTheme(cx)
	const w, h, noteW, noteH = 360, 180, 70, 36
	saved := core.NewSignalFunc(cx, map[string]core.Point{"Plan": {X: 10, Y: 10}, "Draft": {X: 120, Y: 30}, "Review": {X: 230, Y: 100}}, stdmaps.Equal[map[string]core.Point, map[string]core.Point])
	selected := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	zoom := core.NewSignal(cx, 1.0)
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "board", Label: "Board", Ref: ref, Role: core.RoleGroup})
	m := behavior.NewMoveItems(cx, behavior.MoveItemsOptions[string]{
		Value: saved.Get,
		Group: func(string) []string { return selected.GetUntracked() },
		Step:  10,
		Scale: zoom.Get,
		Bounds: func(string) (core.Bounds, bool) {
			return core.Bounds{Size: core.Size{Width: w - noteW, Height: h - noteH}}, true
		},
		OnChange: func(c behavior.MoveChange[string]) {
			comp.Emit("positions", saved.GetUntracked(), c.Positions, primitive.NewDetails(cx, c.Reason))
			saved.Set(c.Positions)
		},
	})
	comp.SetState(func() map[string]any { return map[string]any{"positions": m.Positions(), "zoom": zoom.Get()} })
	comp.Action("move", func(args []any) (any, error) {
		if len(args) != 3 {
			return nil, fmt.Errorf("move takes the note, x and y")
		}
		note, err := primitive.ArgString(args[:1], "move")
		if err != nil {
			return nil, err
		}
		x, err := primitive.ArgFloat(args[1:2], "move")
		if err != nil {
			return nil, err
		}
		y, err := primitive.ArgFloat(args[2:], "move")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(boardNotes, note) {
			return nil, fmt.Errorf("no note %q", note)
		}
		m.MoveTo(note, core.Point{X: core.Points(x), Y: core.Points(y)})
		return core.Untracked(cx, m.Positions), nil
	})
	toggle := func(k string) {
		sel := slices.Clone(selected.GetUntracked())
		if i := slices.Index(sel, k); i >= 0 {
			sel = slices.Delete(sel, i, i+1)
		} else {
			sel = append(sel, k)
		}
		selected.Set(sel)
	}
	var notes []core.Node
	for _, k := range boardNotes {
		notes = append(notes, primitive.TrackInput(cx, m.Bind(core.View{
			TestID: "note-" + strings.ToLower(k), Label: k,
			Selected: func() bool { return slices.Contains(selected.Get(), k) },
			OnPress:  func(core.PressEvent) { toggle(k) },
			StyleFunc: func() core.Style {
				p := m.Position(k)
				z := core.Points(zoom.Get())
				s := t.control().Merge(core.Style{
					Position: core.Absolute, Left: core.Pt(p.X * z), Top: core.Pt(p.Y * z),
					Width: core.Pt(noteW * z), Height: core.Pt(noteH * z), JustifyContent: core.JustifyCenter,
				})
				if m.IsDragging(k) {
					s.Opacity = core.Alpha(0.7)
				}
				return s
			},
			Children: []core.Node{core.Text{Content: k, Style: ui.TypeCaption}},
		}, k)))
	}
	notes = append(notes, m.Keys())
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		hstack(6,
			core.View{TestID: "board-zoom", Role: core.RoleButton, Label: "Zoom",
				OnPress: func(core.PressEvent) {
					zoom.Update(func(z float64) float64 { return map[bool]float64{true: 1, false: 1.5}[z != 1] })
				},
				Style:    t.control(),
				Children: []core.Node{core.Text{ContentFunc: func() string { return fmt.Sprintf("Zoom %g×", zoom.Get()) }, Style: ui.TypeCaption}},
			},
			core.Text{Content: "Press notes to select them; Alt and the arrows nudge.", Style: t.caption()},
		),
		comp.Root(core.View{
			Ref: ref, TestID: "board", Label: "Board",
			StyleFunc: func() core.Style {
				z := core.Points(zoom.Get())
				return core.Style{Width: core.Pt(w * z), Height: core.Pt(h * z), BorderWidth: 1, BorderColor: t.Border(), CornerRadius: 8, Background: t.Background()}
			},
			Children: notes,
		}),
	}}
}

// photoHandles are the photo frame's handles and where each sits.
var photoHandles = []struct {
	handle behavior.ResizeHandle
	label  string
	x, y   float64
}{
	{behavior.ResizeNW, "Resize top left", 0, 0}, {behavior.ResizeN, "Resize top", 0.5, 0}, {behavior.ResizeNE, "Resize top right", 1, 0},
	{behavior.ResizeE, "Resize right", 1, 0.5}, {behavior.ResizeSE, "Resize bottom right", 1, 1}, {behavior.ResizeS, "Resize bottom", 0.5, 1},
	{behavior.ResizeSW, "Resize bottom left", 0, 1}, {behavior.ResizeW, "Resize left", 0, 0.5},
}

// photoFrame is a photo resized by eight handles and moved by its body
// inside a 360 by 200 page, between 60 by 40 and 300 by 180, and locked
// to 3:2 while the lock is on.
func photoFrame(cx *core.Scope) core.Node {
	t := newTheme(cx)
	const w, h = 360, 200
	locked := core.NewSignal(cx, false)
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "frame", Label: "Photo", Ref: ref, Role: core.RoleGroup})
	var r *behavior.Resize[string]
	r = behavior.NewResize(cx, behavior.ResizeOptions[string]{
		Default: map[string]core.Bounds{"photo": {Origin: core.Point{X: 40, Y: 30}, Size: core.Size{Width: 150, Height: 100}}},
		Min:     func(string) core.Size { return core.Size{Width: 60, Height: 40} },
		Max:     func(string) core.Size { return core.Size{Width: 300, Height: 180} },
		Bounds:  func(string) (core.Bounds, bool) { return core.Bounds{Size: core.Size{Width: w, Height: h}}, true },
		Aspect: func(string) float64 {
			if locked.GetUntracked() {
				return 1.5
			}
			return 0
		},
		Step:  5,
		Label: func(string) string { return "Photo" },
		OnChange: func(c behavior.ResizeChange[string]) {
			comp.Emit("box", boxState(c.Before), boxState(c.Box), primitive.NewDetails(cx, c.Reason))
		},
	})
	comp.SetState(func() map[string]any { return map[string]any{"box": boxState(r.Box("photo"))} })
	comp.Action("resize", func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("resize takes the width and the height")
		}
		bw, err := primitive.ArgFloat(args[:1], "resize")
		if err != nil {
			return nil, err
		}
		bh, err := primitive.ArgFloat(args[1:], "resize")
		if err != nil {
			return nil, err
		}
		b := core.Untracked(cx, func() core.Bounds { return r.Box("photo") })
		r.ResizeBy("photo", behavior.ResizeSE, core.Point{X: core.Points(bw) - b.Size.Width, Y: core.Points(bh) - b.Size.Height})
		return boxState(core.Untracked(cx, func() core.Bounds { return r.Box("photo") })), nil
	})
	children := []core.Node{
		primitive.TrackInput(cx, r.Bind(core.View{
			TestID: "photo", Label: "Move photo",
			StyleFunc: func() core.Style {
				b := r.Box("photo")
				return core.Style{
					Position: core.Absolute, Left: core.Pt(b.Origin.X), Top: core.Pt(b.Origin.Y), Width: core.Pt(b.Size.Width), Height: core.Pt(b.Size.Height),
					Background: t.Accent().Faded(0.2), BorderWidth: 1, BorderColor: t.Accent(), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter,
					FocusVisible: t.focusRing(),
				}
			},
			Children: []core.Node{core.Text{ContentFunc: func() string {
				b := r.Box("photo")
				return fmt.Sprintf("%g × %g", float64(b.Size.Width), float64(b.Size.Height))
			}, Style: ui.TypeCaption}},
		}, "photo", behavior.ResizeMove)),
	}
	for _, hd := range photoHandles {
		children = append(children, primitive.TrackInput(cx, r.Bind(core.View{
			TestID: "photo-" + hd.handle.String(), Label: hd.label,
			StyleFunc: func() core.Style {
				b := r.Box("photo")
				return core.Style{
					Position: core.Absolute,
					Left:     core.Pt(b.Origin.X + b.Size.Width*core.Points(hd.x) - 5), Top: core.Pt(b.Origin.Y + b.Size.Height*core.Points(hd.y) - 5),
					Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5, Background: t.Accent(), FocusVisible: t.focusRing(),
				}
			},
		}, "photo", hd.handle)))
	}
	children = append(children, r.Keys())
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		hstack(6, core.View{
			TestID: "photo-lock", Role: core.RoleSwitch, Label: "Keep 3:2", Checked: locked.Get,
			OnPress:  func(core.PressEvent) { locked.Update(func(l bool) bool { return !l }) },
			Style:    t.control(),
			Children: []core.Node{core.Text{Content: "Keep 3:2", Style: ui.TypeCaption}},
		}),
		comp.Root(core.View{
			Ref: ref, TestID: "photo-page", Label: "Photo",
			Style:    core.Style{Width: core.Pt(w), Height: core.Pt(h), BorderWidth: 1, BorderColor: t.Border(), CornerRadius: 8, Background: t.Background()},
			Children: children,
		}),
	}}
}

func boxState(b core.Bounds) map[string]float64 {
	return map[string]float64{"x": float64(b.Origin.X), "y": float64(b.Origin.Y), "width": float64(b.Size.Width), "height": float64(b.Size.Height)}
}

// swipeInbox is a list of mail rows: swiped toward the end a row shows
// Pin, toward the start Archive and Delete; a long swipe toward the start
// deletes it. One row is open at a time.
func swipeInbox(cx *core.Scope) core.Node {
	t := newTheme(cx)
	mails := core.NewSignalFunc(cx, []string{"Invoice", "Standup notes", "Lunch?"}, slices.Equal[[]string])
	pinned := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	status := core.NewSignal(cx, "Swipe a row, or focus it and press Left or Right")
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "inbox", Label: "Inbox", Ref: ref, Role: core.RoleGroup})
	var s *behavior.SwipeActions[string]
	remove := func(k string, how string) {
		mails.Set(slices.DeleteFunc(slices.Clone(mails.GetUntracked()), func(x string) bool { return x == k }))
		status.Set(how + " " + k)
	}
	pin := func(k string) {
		if !slices.Contains(pinned.GetUntracked(), k) {
			pinned.Set(append(slices.Clone(pinned.GetUntracked()), k))
		}
		status.Set("Pinned " + k)
	}
	s = behavior.NewSwipeActions(cx, behavior.SwipeActionsOptions[string]{
		OnChange: func(o *behavior.SwipeOpen[string], reason behavior.Reason) {
			comp.Emit("open", nil, openState(o), primitive.NewDetails(cx, reason))
		},
		OnFullSwipe: func(k string, side behavior.SwipeSide) bool {
			if side == behavior.SwipeEnd {
				remove(k, "Deleted")
			} else {
				pin(k)
			}
			return true
		},
	})
	comp.SetState(func() map[string]any {
		k, side, ok := s.Open()
		var open any
		if ok {
			open = openState(&behavior.SwipeOpen[string]{Key: k, Side: side})
		}
		return map[string]any{"mails": mails.Get(), "open": open}
	})
	comp.Action("open", func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("open takes the mail and the side, start or end")
		}
		names, err := primitive.ArgStrings(args, "open")
		if err != nil {
			return nil, err
		}
		side := map[string]behavior.SwipeSide{"start": behavior.SwipeStart, "end": behavior.SwipeEnd}[names[1]]
		if side == 0 || !slices.Contains(core.Untracked(cx, mails.Get), names[0]) {
			return nil, fmt.Errorf("no mail %q or side %q", names[0], names[1])
		}
		s.Show(names[0], side, false)
		return nil, nil
	})
	comp.Action("close", func([]any) (any, error) { s.Close(false); return nil, nil })
	row := func(cx *core.Scope, k string) core.Node {
		id := "mail-" + strings.ToLower(strings.Fields(k)[0])
		id = strings.TrimSuffix(id, "?")
		action := func(name string, side behavior.SwipeSide, color core.Color, run func()) core.Node {
			return primitive.TrackInput(cx, s.BindAction(cx, core.View{
				TestID: id + "-" + strings.ToLower(name), Label: name,
				OnPress:  func(core.PressEvent) { run() },
				Style:    core.Style{Width: core.Pt(72), Background: color, JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, FocusVisible: t.focusRing()},
				Children: []core.Node{core.Text{Content: name, Style: ui.TypeCaption.Merge(core.Style{Color: t.OnAccent()})}},
			}, k, side))
		}
		side := func(start bool) func() core.Style {
			return func() core.Style {
				st := core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Direction: core.Row}
				if start != cx.Env().RTL() {
					st.Left = core.Pt(0)
				} else {
					st.Right = core.Pt(0)
				}
				return st
			}
		}
		return primitive.TrackInput(cx, s.BindRow(cx, core.View{
			TestID: id, Label: k,
			Style: core.Style{Width: core.Pt(320), Height: core.Pt(44), Overflow: core.Hidden, CornerRadius: 6, FocusVisible: t.focusRing()},
			Children: []core.Node{
				s.BindActions(cx, core.View{StyleFunc: side(true), Children: []core.Node{
					action("Pin", behavior.SwipeStart, t.Accent(), func() { pin(k) }),
				}}, k, behavior.SwipeStart),
				s.BindActions(cx, core.View{StyleFunc: side(false), Children: []core.Node{
					action("Archive", behavior.SwipeEnd, core.RGB(0x5b7083), func() { remove(k, "Archived") }),
					action("Delete", behavior.SwipeEnd, t.Danger(), func() { remove(k, "Deleted") }),
				}}, k, behavior.SwipeEnd),
				s.BindContent(core.View{
					TestID: id + "-content",
					Style: core.Style{
						Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0),
						Background: t.Surface(), BorderWidth: 1, BorderColor: t.Border(), CornerRadius: 6,
						Padding: core.Symmetric(0, 12), JustifyContent: core.JustifyCenter,
					},
					Children: []core.Node{core.Text{ContentFunc: func() string {
						if slices.Contains(pinned.Get(), k) {
							return "📌 " + k
						}
						return k
					}, Style: ui.TypeBody}},
				}, k),
			},
		}, k))
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		comp.Root(core.View{Ref: ref, Label: "Inbox", Role: core.RoleGroup, Style: core.Style{Gap: 4}, Children: []core.Node{
			core.Each(mails.Get, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node { return row(cx, k()) }),
		}}),
		core.Text{TestID: "inbox-status", ContentFunc: status.Get, Style: t.caption()},
	}}
}

func openState(o *behavior.SwipeOpen[string]) any {
	if o == nil {
		return nil
	}
	return map[string]string{"mail": o.Key, "side": o.Side.String()}
}

// holdDiscard discards a draft once its button is held for half a
// second; a short press only says to hold it.
func holdDiscard(cx *core.Scope) core.Node {
	t := newTheme(cx)
	status := core.NewSignal(cx, "Draft: Quarterly update")
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "holdbutton", Label: "Discard draft", Ref: ref, Role: core.RoleButton})
	discard := func(reason behavior.Reason) {
		comp.Emit("discarded", false, true, primitive.NewDetails(cx, reason))
		status.Set("Draft discarded")
	}
	h := behavior.NewHold(cx, behavior.HoldOptions{
		OnHold: func(behavior.HoldEvent) bool { discard(behavior.ReasonLongPress); return false },
		OnEnd: func(e behavior.HoldEnd) {
			if e.Canceled {
				status.Set("Canceled")
			}
		},
	})
	comp.Action("hold", func([]any) (any, error) { discard(behavior.ReasonImperative); return nil, nil })
	return hstack(8,
		comp.Root(primitive.TrackInput(cx, h.Bind(core.View{
			Ref: ref, TestID: "discard", Label: "Discard draft", Hint: "Hold to discard",
			OnPress: func(core.PressEvent) { status.Set("Hold the button to discard") },
			StyleFunc: func() core.Style {
				s := t.control()
				if h.Holding() {
					s.Background = t.Danger().Faded(0.25)
				}
				return s
			},
			Children: []core.Node{core.Text{Content: "Hold to discard", Style: ui.TypeCaption}},
		}))),
		core.Text{TestID: "discard-status", ContentFunc: status.Get, Style: t.caption()},
	)
}

// colorArea picks a color's saturation and brightness on a square, its
// hue fixed.
func colorArea(cx *core.Scope) core.Node {
	t := newTheme(cx)
	const size = 160
	value := core.NewSignal(cx, behavior.AreaValue{X: 0.6, Y: 0.8})
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "area", Label: "Color", Ref: ref, Role: core.RoleGroup})
	var a *behavior.Area
	a = behavior.NewArea(cx, behavior.AreaOptions{
		Value:    value.Get,
		OnChange: func(v behavior.AreaValue, _ behavior.Reason) { value.Set(v) },
		OnCommit: func(v behavior.AreaValue, reason behavior.Reason) {
			comp.Emit("value", nil, areaState(v), primitive.NewDetails(cx, reason))
		},
		XLabel: "Saturation", YLabel: "Brightness",
	})
	comp.SetState(func() map[string]any { return map[string]any{"value": areaState(a.Value())} })
	comp.Action("setValue", func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("setValue takes the saturation and the brightness, 0 to 1")
		}
		x, err := primitive.ArgFloat(args[:1], "setValue")
		if err != nil {
			return nil, err
		}
		y, err := primitive.ArgFloat(args[1:], "setValue")
		if err != nil {
			return nil, err
		}
		before := core.Untracked(cx, a.Value)
		if a.Set(behavior.AreaValue{X: x, Y: y}, behavior.ReasonImperative) {
			comp.Emit("value", areaState(before), areaState(core.Untracked(cx, a.Value)), primitive.NewDetails(cx, behavior.ReasonImperative))
		}
		return areaState(core.Untracked(cx, a.Value)), nil
	})
	swatch := func() core.Color {
		v := a.Value()
		return hsv(210, v.X, v.Y)
	}
	return hstack(12,
		comp.Root(a.BindSurface(core.View{
			Ref: ref, TestID: "color-area", Label: "Color",
			Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 6, Background: hsv(210, 1, 1)},
			Children: []core.Node{
				core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), CornerRadius: 6,
					Background: core.RGBA(0xffffff, 0.5)}},
				primitive.TrackInput(cx, a.BindThumb(core.View{
					TestID: "color-thumb", Label: "Saturation and brightness",
					StyleFunc: func() core.Style {
						x, y := a.ThumbAt()
						return core.Style{
							Position: core.Absolute, Left: core.Pt(core.Points(x*size) - 8), Top: core.Pt(core.Points(y*size) - 8),
							Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 8, BorderWidth: 2, BorderColor: core.RGB(0xffffff),
							Background: swatch(), FocusVisible: &core.Style{BorderColor: t.Accent()},
						}
					},
				})),
			},
		})),
		core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(48), Height: core.Pt(48), CornerRadius: 6, Background: swatch()}
			}},
			core.Text{TestID: "color-value", ContentFunc: a.ValueText, Style: t.caption()},
		}},
	)
}

func areaState(v behavior.AreaValue) map[string]float64 {
	return map[string]float64{"saturation": v.X, "brightness": v.Y}
}

// hsv is the color of hue h in degrees, saturation s and value v.
func hsv(h, s, v float64) core.Color {
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	to := func(f float64) uint32 { return uint32(math.Round((f + m) * 255)) }
	return core.RGB(to(r)<<16 | to(g)<<8 | to(b))
}

// roomNames are the rooms booked on tracks.
var roomNames = []string{"Atlas", "Borealis"}

// roomBookings books two rooms from 8 to 18 by the half-hour: drag an
// empty stretch to book it, a press books an hour, drag a booking to move
// it to another time or room and its lower edge to change its length.
// Bookings never overlap; the keys move them and Delete cancels one.
func roomBookings(cx *core.Scope) core.Node {
	t := newTheme(cx)
	const trackH, trackW = 300, 140
	saved := core.NewSignalFunc(cx, []behavior.Span[string]{
		{Key: "Standup", Track: "Atlas", Start: 9, End: 9.5},
		{Key: "Design review", Track: "Atlas", Start: 11, End: 12.5},
		{Key: "Interviews", Track: "Borealis", Start: 13, End: 15},
	}, slices.Equal[[]behavior.Span[string]])
	n := 0
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "spans", Label: "Rooms", Ref: ref, Role: core.RoleGroup})
	hour := func(v float64) string { return fmt.Sprintf("%d:%02d", int(v), int(math.Round((v-math.Floor(v))*60))) }
	label := func(x behavior.Span[string]) string {
		return fmt.Sprintf("%s, %s to %s in %s", x.Key, hour(x.Start), hour(x.End), x.Track)
	}
	s := behavior.NewSpans(cx, behavior.SpansOptions[string]{
		Value: saved.Get,
		Min:   8, Max: 18, Step: 0.5, MaxSize: 4,
		Size: 1,
		Create: func(x behavior.Span[string]) (behavior.Span[string], bool) {
			n++
			x.Key = fmt.Sprintf("Booking %d", n)
			return x, true
		},
		Disabled: func(x behavior.Span[string]) bool { return x.Key == "Interviews" },
		Label:    label,
		OnChange: func(c behavior.SpansChange[string]) {
			comp.Emit("bookings", nil, bookingState(c.Spans), primitive.NewDetails(cx, c.Reason))
			saved.Set(c.Spans)
		},
	})
	comp.SetState(func() map[string]any { return map[string]any{"bookings": bookingState(s.All())} })
	comp.Action("book", func(args []any) (any, error) {
		if len(args) != 3 {
			return nil, fmt.Errorf("book takes the room, the start and the end hour")
		}
		room, err := primitive.ArgString(args[:1], "book")
		if err != nil {
			return nil, err
		}
		start, err := primitive.ArgFloat(args[1:2], "book")
		if err != nil {
			return nil, err
		}
		end, err := primitive.ArgFloat(args[2:], "book")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(roomNames, room) {
			return nil, fmt.Errorf("no room %q", room)
		}
		x := behavior.Span[string]{Track: room, Start: start, End: end}
		spans := core.Untracked(cx, s.All)
		if !behavior.IsSpanFree(spans, x) || start < 8 || end > 18 || end <= start {
			return nil, fmt.Errorf("%s is not free from %s to %s", room, hour(start), hour(end))
		}
		n++
		x.Key = fmt.Sprintf("Booking %d", n)
		after := append(slices.Clone(spans), x)
		comp.Emit("bookings", nil, bookingState(after), primitive.NewDetails(cx, behavior.ReasonImperative))
		saved.Set(after)
		return x.Key, nil
	})
	comp.Action("cancel", func(args []any) (any, error) {
		key, err := primitive.ArgString(args, "cancel")
		if err != nil {
			return nil, err
		}
		if !s.Remove(key) {
			return nil, fmt.Errorf("no booking %q", key)
		}
		return nil, nil
	})
	track := func(room string) core.Node {
		return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
			core.Text{Content: room, Style: t.caption()},
			s.BindTrack(cx, core.View{
				TestID: "room-" + strings.ToLower(room), Label: room,
				Style: core.Style{Width: core.Pt(trackW), Height: core.Pt(trackH), BorderWidth: 1, BorderColor: t.Border(), CornerRadius: 6, Background: t.Background()},
				Children: []core.Node{core.Each(func() []behavior.Span[string] { return s.On(room) }, func(x behavior.Span[string]) string { return x.Key },
					func(cx *core.Scope, x func() behavior.Span[string], _ func() int) core.Node {
						key := x().Key
						id := "booking-" + strings.ToLower(strings.ReplaceAll(key, " ", "-"))
						return primitive.TrackInput(cx, s.BindSpan(cx, core.View{
							TestID: id, LabelFunc: func() string { return label(x()) },
							StyleFunc: func() core.Style {
								at, size := s.Extent(x())
								lanes := behavior.StackSpans(s.On(room))[key]
								lw := core.Points(trackW-8) / core.Points(max(lanes.Lanes, 1))
								st := core.Style{
									Position: core.Absolute, Left: core.Pt(4 + lw*core.Points(lanes.Lane)), Width: core.Pt(lw),
									Top: core.Pt(core.Points(at * trackH)), Height: core.Pt(core.Points(size * trackH)),
									Background: t.Accent().Faded(0.25), BorderWidth: 1, BorderColor: t.Accent(), CornerRadius: 4,
									Padding: core.Symmetric(2, 6), FocusVisible: t.focusRing(),
									Transform: core.Transform{TranslateX: s.Offset(key).X},
								}
								if key == "Interviews" {
									st.Background = t.Surface3()
									st.BorderColor = t.Border()
								}
								return st
							},
							Children: []core.Node{
								core.Text{Content: key, Style: ui.TypeCaption},
								s.BindEdge(core.View{TestID: id + "-end", Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Height: core.Pt(6)}}, key, behavior.SpanEdgeEnd),
							},
						}, key))
					})},
			}, room),
		}}
	}
	return comp.Root(core.View{Ref: ref, Label: "Rooms", Style: core.Style{Direction: core.Row, Gap: 12}, Children: []core.Node{
		track("Atlas"), track("Borealis"), s.Keys(),
	}})
}

func bookingState(spans []behavior.Span[string]) []map[string]any {
	out := make([]map[string]any, len(spans))
	for i, x := range spans {
		out[i] = map[string]any{"name": x.Key, "room": x.Track, "start": x.Start, "end": x.End}
	}
	return out
}

// themeNames are the themes a preview tries.
var themeNames = []string{"Paper", "Ocean", "Forest", "Night"}

var themeColors = map[string]core.Color{
	"Paper": core.RGB(0xf4efe6), "Ocean": core.RGB(0x2b6cb0), "Forest": core.RGB(0x2f855a), "Night": core.RGB(0x1a202c),
}

// themePreview shows a theme on the sample card while the pointer rests
// on its swatch, the keys move through the swatches or a press slides
// over them; a press or Enter chooses it.
func themePreview(cx *core.Scope) core.Node {
	t := newTheme(cx)
	chosen := core.NewSignal(cx, "Paper")
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "preview", Label: "Theme", Ref: ref, Role: core.RoleGroup})
	p := behavior.NewPreview(cx, behavior.PreviewOptions[string]{
		Value: chosen.Get,
		OnChoose: func(k string, reason behavior.Reason) bool {
			comp.Emit("value", chosen.GetUntracked(), k, primitive.NewDetails(cx, reason))
			chosen.Set(k)
			return true
		},
	})
	comp.SetState(func() map[string]any {
		previewing, _ := p.Previewing()
		return map[string]any{"value": chosen.Get(), "previewing": previewing}
	})
	comp.Action("choose", func(args []any) (any, error) {
		k, err := primitive.ArgString(args, "choose")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(themeNames, k) {
			return nil, fmt.Errorf("no theme %q", k)
		}
		p.Choose(k, behavior.ReasonImperative)
		return k, nil
	})
	var swatches []core.Node
	for _, k := range themeNames {
		swatches = append(swatches, primitive.TrackInput(cx, p.Bind(cx, core.View{
			TestID: "theme-" + strings.ToLower(k), Label: k, Role: core.RoleButton,
			Selected: func() bool { return chosen.Get() == k },
			Style: core.Style{
				Width: core.Pt(56), Height: core.Pt(32), CornerRadius: 6, BorderWidth: 2, BorderColor: t.Border(),
				Background: themeColors[k], Selected: &core.Style{BorderColor: t.Accent()}, FocusVisible: t.focusRing(),
			},
		}, k)))
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		comp.Root(p.BindSurface(core.View{Ref: ref, TestID: "themes", Label: "Theme", Style: core.Style{Direction: core.Row, Gap: 8}, Children: swatches})),
		core.View{
			TestID: "theme-sample",
			StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(256), Padding: core.All(12), CornerRadius: 8, Background: themeColors[p.Current()]}
			},
			Children: []core.Node{core.Text{TestID: "theme-current", ContentFunc: func() string {
				if k, ok := p.Previewing(); ok {
					return "Previewing " + k
				}
				return "Theme: " + chosen.Get()
			}, StyleFunc: func() core.Style {
				c := core.RGB(0xffffff)
				if p.Current() == "Paper" {
					c = core.RGB(0x1a202c)
				}
				return ui.TypeBody.Merge(core.Style{Color: c})
			}}},
		},
	}}
}
