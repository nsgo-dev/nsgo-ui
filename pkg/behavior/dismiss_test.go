package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDismissNestedLayersEscapeAndCleanup(t *testing.T) {
	var (
		outerOpen *core.Signal[bool]
		innerOpen *core.Signal[bool]
		mountLeaf *core.Signal[bool]
		stack     *behavior.LayerStack
		closed    []string
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		stack = behavior.LayersOf(cx)
		outerOpen = core.NewSignal(cx, false)
		innerOpen = core.NewSignal(cx, false)
		mountLeaf = core.NewSignal(cx, false)

		behavior.NewDismiss(cx, behavior.DismissOptions{
			Open: outerOpen.Get,
			OnDismiss: func(r behavior.Reason) {
				closed = append(closed, "outer:"+r.String())
				outerOpen.Set(false)
			},
		})
		behavior.NewDismiss(cx, behavior.DismissOptions{
			Open: innerOpen.Get,
			OnDismiss: func(r behavior.Reason) {
				closed = append(closed, "inner:"+r.String())
				innerOpen.Set(false)
			},
		})

		return core.View{
			Children: []core.Node{
				core.Text{Content: "Root"},
				core.Show{
					When: mountLeaf.Get,
					Then: func(cx *core.Scope) core.Node {
						behavior.NewDismiss(cx, behavior.DismissOptions{
							OnDismiss: func(r behavior.Reason) {
								closed = append(closed, "leaf:"+r.String())
								mountLeaf.Set(false)
							},
						})
						return core.Text{Content: "Leaf"}
					},
				},
			},
		}
	}, desktopEnv)

	// Open inner first, then outer, then mount a scoped leaf layer.
	// Stack order must reflect open order (inner -> outer -> leaf), not mount order.
	app.Post(func() { innerOpen.Set(true) })
	app.Settle()
	app.Post(func() { outerOpen.Set(true) })
	app.Settle()
	app.Post(func() { mountLeaf.Set(true) })
	app.Settle()

	if got := stack.Len(); got != 3 {
		t.Fatalf("stack.Len() = %d, want 3", got)
	}

	// Unmounting the leaf scope cleans it up from the stack without dismissing others.
	app.Post(func() { mountLeaf.Set(false) })
	app.Settle()
	if got := stack.Len(); got != 2 {
		t.Fatalf("after leaf unmount stack.Len() = %d, want 2", got)
	}

	// First Escape dismisses only outer (opened after inner).
	app.Key("escape")
	if outerOpen.Get() || !innerOpen.Get() {
		t.Fatalf("after 1st escape: outer=%v inner=%v, want false/true", outerOpen.Get(), innerOpen.Get())
	}

	// Back gesture dismisses the remaining inner layer.
	app.Back()
	if innerOpen.Get() || stack.Len() != 0 {
		t.Fatalf("after back: inner=%v stack.Len=%d, want false/0", innerOpen.Get(), stack.Len())
	}

	want := []string{"outer:escapeKey", "inner:escapeKey"}
	if !slices.Equal(closed, want) {
		t.Fatalf("closed = %v, want %v", closed, want)
	}
}

func TestDismissOutsidePressParentChildShieldAndPersistent(t *testing.T) {
	var (
		stack   *behavior.LayerStack
		events  []string
		toastIn bool
	)

	root := core.NewRoot(core.RootOptions{})
	defer root.Dispose()

	stack = behavior.LayersOf(root)

	// Persistent toast region at x=[400, 500].
	behavior.NewLayer(root, behavior.LayerOptions{
		Persistent: true,
		Contains: func(pt core.Point) bool {
			return toastIn && pt.X >= 400 && pt.X <= 500
		},
	})

	// Modal base dialog at x=[0, 100].
	base := behavior.NewLayer(root, behavior.LayerOptions{
		Modal: true,
		Contains: func(pt core.Point) bool {
			return pt.X >= 0 && pt.X <= 100
		},
		OnOutsidePress: func(core.Point) {
			events = append(events, "base")
		},
	})

	// Non-modal child popover nested under base at x=[120, 220].
	child := behavior.NewLayer(root, behavior.LayerOptions{
		Parent: base,
		Contains: func(pt core.Point) bool {
			return pt.X >= 120 && pt.X <= 220
		},
		OnOutsidePress: func(core.Point) {
			events = append(events, "child")
		},
	})

	// Nested submenu under child at x=[240, 320].
	behavior.NewLayer(root, behavior.LayerOptions{
		Parent: child,
		Contains: func(pt core.Point) bool {
			return pt.X >= 240 && pt.X <= 320
		},
		OnOutsidePress: func(core.Point) {
			events = append(events, "sub")
		},
	})

	// Press inside submenu must not dismiss sub, child, or base.
	stack.DismissOutside(core.Point{X: 260, Y: 10})
	if len(events) != 0 {
		t.Fatalf("press inside submenu dismissed %v, want none", events)
	}

	// Press inside child must dismiss only submenu, leaving child and base open.
	stack.DismissOutside(core.Point{X: 150, Y: 10})
	if !slices.Equal(events, []string{"sub"}) {
		t.Fatalf("press inside child dismissed %v, want [sub]", events)
	}
	events = nil

	// Press inside persistent toast region must dismiss nothing.
	toastIn = true
	if stack.DismissOutside(core.Point{X: 450, Y: 10}) {
		t.Fatal("press inside persistent layer should not dismiss or consume")
	}
	if len(events) != 0 {
		t.Fatalf("press inside persistent layer dismissed %v, want none", events)
	}
	toastIn = false

	// Press outside everything walks top-down (sub, child, base) and stops at modal base.
	stack.DismissOutside(core.Point{X: 900, Y: 10})
	if !slices.Equal(events, []string{"sub", "child", "base"}) {
		t.Fatalf("outside press dismissed %v, want [sub child base]", events)
	}

	// Add a lower layer under a separate shielding stack to confirm shield stops propagation.
	events = nil
	isolated := core.NewRoot(core.RootOptions{})
	defer isolated.Dispose()
	isoStack := behavior.LayersOf(isolated)
	behavior.NewLayer(isolated, behavior.LayerOptions{
		OnOutsidePress: func(core.Point) { events = append(events, "lower") },
	})
	behavior.NewLayer(isolated, behavior.LayerOptions{
		Shield:         true,
		OnOutsidePress: func(core.Point) { events = append(events, "shield") },
	})
	isoStack.DismissOutside(core.Point{X: 999, Y: 999})
	if !slices.Equal(events, []string{"shield"}) {
		t.Fatalf("shielded outside press dismissed %v, want [shield]", events)
	}
}

func TestDismissRefusalAndPopupIntegrationFocusReturn(t *testing.T) {
	var (
		pop         *behavior.Popup
		dismiss     *behavior.Dismiss
		dismissible *core.Signal[bool]
		attempts    []behavior.Reason
		cancels     int
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		dismissible = core.NewSignal(cx, false)
		triggerRef := new(core.Ref)
		panelRef := new(core.Ref)
		actionRef := new(core.Ref)

		pop = behavior.NewPopup(cx, behavior.PopupOptions{
			OnCancel: func() { cancels++ },
		})
		dismiss = behavior.NewDismiss(cx, behavior.DismissOptions{
			Popup:       pop,
			Trigger:     triggerRef,
			Panel:       panelRef,
			Dismissible: dismissible.Get,
			InitialFocus: func() *core.Ref {
				return actionRef
			},
			OnDismissAttempt: func(r behavior.Reason) {
				attempts = append(attempts, r)
			},
		})

		return core.View{
			Children: []core.Node{
				dismiss.BindTrigger(core.View{
					Role:    core.RoleButton,
					TestID:  "trigger",
					OnPress: func(core.PressEvent) { pop.Toggle(behavior.ReasonTriggerPress) },
					Children: []core.Node{
						core.Text{Content: "Open"},
					},
				}),
				core.Show{
					When: pop.Open,
					Then: func(cx *core.Scope) core.Node {
						return dismiss.BindPanel(cx, core.View{
							Role:   core.RoleDialog,
							TestID: "panel",
							Children: []core.Node{
								core.View{
									Ref:     actionRef,
									Role:    core.RoleButton,
									TestID:  "panel-action",
									OnPress: func(core.PressEvent) {},
									Children: []core.Node{
										core.Text{Content: "Inside"},
									},
								},
							},
						})
					},
				},
			},
		}
	}, desktopEnv)

	app.Focus("id:trigger")
	app.Press("id:trigger")
	if !pop.Open() {
		t.Fatal("expected popup open")
	}
	if !app.Find("id:panel-action").Focused {
		t.Fatal("expected InitialFocus to move focus to panel-action")
	}

	// Dismissible is false: Escape is refused, OnDismissAttempt and Popup.OnCancel fire.
	app.Key("escape")
	if !pop.Open() {
		t.Fatal("expected popup to stay open when Dismissible is false")
	}
	if !slices.Equal(attempts, []behavior.Reason{behavior.ReasonCancel}) || cancels != 1 {
		t.Fatalf("refused escape: attempts=%v cancels=%d", attempts, cancels)
	}

	// Allow dismissal: Escape closes popup and returns focus to trigger.
	app.Post(func() { dismissible.Set(true) })
	app.Settle()
	app.Key("escape")
	if pop.Open() {
		t.Fatal("expected popup closed after Escape")
	}
	if !app.Find("id:trigger").Focused {
		t.Fatal("expected focus returned to trigger on Escape close")
	}

	// Re-open and close via outside press: focus must NOT be pulled back to trigger.
	app.Press("id:trigger")
	if !pop.Open() || !app.Find("id:panel-action").Focused {
		t.Fatalf("expected reopened popup with focused action: open=%v", pop.Open())
	}
	app.Post(func() { dismiss.Dismiss(behavior.ReasonPressOutside) })
	app.Settle()
	if pop.Open() {
		t.Fatal("expected popup closed on outside press")
	}
	if app.Find("id:trigger").Focused {
		t.Fatal("outside press should not return focus to trigger")
	}
}

func TestDismissModalFocusContainment(t *testing.T) {
	var open *core.Signal[bool]

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, true)
		insideRef := new(core.Ref)
		dismiss := behavior.NewDismiss(cx, behavior.DismissOptions{
			Open:         open.Get,
			Modal:        true,
			InitialFocus: func() *core.Ref { return insideRef },
			OnDismiss:    func(behavior.Reason) { open.Set(false) },
		})

		return core.View{
			Children: []core.Node{
				core.View{
					Role:    core.RoleButton,
					TestID:  "outside-btn",
					OnPress: func(core.PressEvent) {},
					Children: []core.Node{
						core.Text{Content: "Outside"},
					},
				},
				core.Show{
					When: open.Get,
					Then: func(cx *core.Scope) core.Node {
						return dismiss.BindPanel(cx, core.View{
							Role:   core.RoleDialog,
							TestID: "modal-panel",
							Children: []core.Node{
								core.View{
									Ref:     insideRef,
									Role:    core.RoleButton,
									TestID:  "inside-btn",
									OnPress: func(core.PressEvent) {},
									Children: []core.Node{
										core.Text{Content: "Inside"},
									},
								},
							},
						})
					},
				},
			},
		}
	}, desktopEnv)

	if !app.Find("id:inside-btn").Focused {
		t.Fatal("expected inside-btn initially focused")
	}

	// Attempting to move focus outside the modal panel should snap focus back inside.
	app.Key("tab")
	app.Key("shift+tab")
	if !app.Find("id:inside-btn").Focused {
		t.Fatal("expected modal focus containment to keep focus inside modal panel")
	}

	// Once dismissed, outside button can freely receive focus.
	app.Key("escape")
	if open.Get() {
		t.Fatal("expected modal dismissed on Escape")
	}
	app.Focus("id:outside-btn")
	if !app.Find("id:outside-btn").Focused {
		t.Fatal("expected outside-btn focusable after modal closes")
	}
}

func TestDismissReturnsFocusAfterFocusLeftForNothing(t *testing.T) {
	var (
		pop     *behavior.Popup
		insideR = new(core.Ref)
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pop = behavior.NewPopup(cx, behavior.PopupOptions{})
		dismiss := behavior.NewDismiss(cx, behavior.DismissOptions{Popup: pop})
		return core.View{Children: []core.Node{
			dismiss.BindTrigger(core.View{Role: core.RoleButton, TestID: "trigger",
				OnPress: func(core.PressEvent) { pop.Toggle(behavior.ReasonTriggerPress) }, Children: []core.Node{core.Text{Content: "Open"}}}),
			core.View{Role: core.RoleButton, TestID: "other", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Other"}}},
			core.Show{When: pop.Open, Then: func(cx *core.Scope) core.Node {
				return dismiss.BindPanel(cx, core.View{TestID: "panel", Children: []core.Node{
					core.View{Ref: insideR, Role: core.RoleButton, TestID: "inside", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Inside"}}},
				}})
			}},
		}}
	}, desktopEnv)

	// Focus leaves the panel for no element, then the popup closes: it
	// still returns to the trigger.
	app.Press("id:trigger")
	app.Focus("id:inside")
	app.Post(func() { insideR.Blur() })
	app.Settle()
	app.Post(func() { pop.Set(false, behavior.ReasonCancel) })
	app.Settle()
	if !app.Find("id:trigger").Focused {
		t.Fatal("focus did not return to the trigger")
	}

	// Focus moved to another element outside stays there.
	app.Press("id:trigger")
	app.Focus("id:inside")
	app.Focus("id:other")
	app.Post(func() { pop.Set(false, behavior.ReasonCancel) })
	app.Settle()
	if !app.Find("id:other").Focused {
		t.Fatal("closing pulled focus back from an element outside the popup")
	}
}

func TestDismissModalFocusContainmentSkipsTrigger(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		insideRef := new(core.Ref)
		dismiss := behavior.NewDismiss(cx, behavior.DismissOptions{
			Open:         func() bool { return true },
			Modal:        true,
			InitialFocus: func() *core.Ref { return insideRef },
		})
		button := func(id string, ref *core.Ref) core.View {
			return core.View{Ref: ref, Role: core.RoleButton, TestID: id, OnPress: func(core.PressEvent) {},
				Children: []core.Node{core.Text{Content: id}}}
		}
		return core.View{Children: []core.Node{
			// Tab from the last panel button wraps to the trigger.
			dismiss.BindTrigger(button("trigger", nil)),
			button("page", nil),
			dismiss.BindPanel(cx, core.View{Role: core.RoleDialog, Children: []core.Node{button("inside", insideRef)}}),
		}}
	}, desktopEnv)

	if !app.Find("id:inside").Focused {
		t.Fatal("expected the inside button focused")
	}
	for range 3 {
		app.Key("tab")
		if !app.Find("id:inside").Focused {
			t.Fatalf("Tab moved focus out of the modal panel\n%s", app.Dump())
		}
	}
}

func TestDismissFocusOutDoesNotReturnFocus(t *testing.T) {
	var pop *behavior.Popup
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pop = behavior.NewPopup(cx, behavior.PopupOptions{})
		dismiss := behavior.NewDismiss(cx, behavior.DismissOptions{Popup: pop})
		return core.View{Children: []core.Node{
			dismiss.BindTrigger(core.View{Role: core.RoleButton, TestID: "trigger",
				OnPress: func(core.PressEvent) { pop.Toggle(behavior.ReasonTriggerPress) }, Children: []core.Node{core.Text{Content: "Open"}}}),
			core.Show{When: pop.Open, Then: func(cx *core.Scope) core.Node {
				return dismiss.BindPanel(cx, core.View{TestID: "panel", Children: []core.Node{
					core.View{Role: core.RoleButton, TestID: "inside", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Inside"}}},
				}})
			}},
		}}
	}, desktopEnv)

	app.Press("id:trigger")
	app.Focus("id:inside")
	app.Post(func() { pop.Set(false, behavior.ReasonFocusOut) })
	app.Settle()
	if app.Find("id:trigger").Focused {
		t.Fatal("closing for ReasonFocusOut must not return focus to trigger")
	}
}
