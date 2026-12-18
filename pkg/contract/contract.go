// Package contract provides headless WAI-ARIA pattern, RTL direction and
// agent-readiness verification helpers built on NSGo's public nsgotest API.
//
// CheckPattern drives a mounted component with the keyboard and pointer the
// way its WAI-ARIA authoring practice describes and reports every invariant
// it breaks; CheckRTL verifies horizontal composites mirror their arrow keys
// and layout; CheckAgentReady verifies what an agent.Bridge exposes: names,
// component shapes, redaction, hiding, confirmation and Reveals.
package contract

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Desktop starts an nsgotest.App in a macOS desktop environment, the one
// CheckRTL restores by default.
var Desktop = nsgotest.Environment(desktopEnv)

var desktopEnv = core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}

// Pattern names a standard WAI-ARIA authoring practice verified by CheckPattern.
type Pattern uint8

const (
	// PatternTabs verifies a single-Tab-stop tablist with horizontal arrow,
	// Home/End navigation and disabled-tab skipping; the RoleTabList
	// holding the tabs must be named.
	PatternTabs Pattern = iota + 1
	// PatternRadioGroup verifies a single-Tab-stop radiogroup with arrow
	// navigation and checked state.
	PatternRadioGroup
	// PatternToolbar verifies a single-Tab-stop toolbar with arrow and
	// Home/End focus movement.
	PatternToolbar
	// PatternSwitch verifies a RoleSwitch toggle via Press and checked state.
	PatternSwitch
	// PatternCheckbox verifies a RoleCheckbox toggle via Press and checked state.
	PatternCheckbox
	// PatternDisclosure verifies a Trigger button whose press toggles its
	// Expanded state and shows or hides Content.
	PatternDisclosure
	// PatternAccordion verifies accordion Items (their trigger buttons):
	// Up/Down/Home/End between enabled triggers, disabled skipping, and
	// Space opening a closed item.
	PatternAccordion
	// PatternDialog verifies a modal dialog: the Trigger opens a RoleDialog
	// Content, marked modal, that takes focus and keeps it on Tab, and
	// Escape closes it and returns focus to the Trigger. NSGo marks a view
	// modal for screen readers by its dialog role (RoleDialog or
	// RoleAlertDialog), which keeps them inside it while it shows.
	PatternDialog
	// PatternAlertDialog verifies PatternDialog with a RoleAlertDialog Content.
	PatternAlertDialog
	// PatternPopover verifies a non-modal RoleDialog Content opened by its
	// Trigger, which takes focus and closes on Escape, returning focus.
	PatternPopover
	// PatternMenu verifies a menu button: Down on the Trigger opens a
	// RoleMenu Content with its first enabled item focused, Down/Up/Home/End
	// move between enabled RoleMenuItem Items, and Escape closes it and
	// returns focus.
	PatternMenu
	// PatternListbox verifies a single-Tab-stop RoleListbox (Selector) of
	// RoleOption Items with Up/Down/Home/End navigation, disabled skipping
	// and press selection.
	PatternListbox
	// PatternCombobox verifies a RoleCombobox input (Trigger) whose Down
	// opens Content listing RoleOption Items, Escape closes it with focus
	// kept in the input, and pressing an option selects it.
	PatternCombobox
	// PatternToggleButton verifies a RoleButton (Selector) whose press,
	// Space and Enter flip its Pressed state.
	PatternToggleButton
	// PatternToggleGroup verifies a RoleGroup (Selector) of RoleButton
	// Items behind a single Tab stop: arrow keys and Home/End move the
	// focus without pressing, skipping disabled items, and Enter flips the
	// focused item.
	PatternToggleGroup
	// PatternSegmented verifies a RoleRadioGroup (Selector) of RoleRadio
	// Items behind a single Tab stop on the selected one: arrow keys and
	// Home/End move the focus and the selection together, skipping
	// disabled items, and pressing the selected item keeps it.
	PatternSegmented
	// PatternProgress verifies a RoleProgressBar (Selector) that takes no
	// focus and reports a range whose value, unless indeterminate, lies
	// inside it, with a value text.
	PatternProgress
	// PatternMeter verifies PatternProgress for a meter, which always has a
	// value.
	PatternMeter
	// PatternPagination verifies a RoleNavigation (Selector) whose page
	// buttons, Items from page 1 on, are each a Tab stop with exactly one
	// Selected as the current page; pressing a page selects it, Next and
	// Previous step through them and Previous is disabled on page 1.
	PatternPagination
	// PatternSpinButton verifies a RoleSpinButton input (Selector) with a
	// finite range: Home and End go to its bounds and Up and Down step
	// inside it, as do the optional Next (increment) and Previous
	// (decrement) buttons.
	PatternSpinButton
	// PatternOTP verifies one-time code slots (Items) that start empty:
	// focusing a slot past the code moves to the first empty one, typing
	// fills a slot and moves on, Backspace on an empty slot clears the one
	// before, and Left moves back between filled slots. It leaves the
	// slots filled with Text's characters ("1234…" by default).
	PatternOTP
	// PatternTokenInput verifies a token input: its text input (Trigger)
	// commits Text ("token" by default) on Enter as a new RoleOption inside
	// the RoleListbox Content, and Backspace in the empty input selects
	// the last token and then removes it, the focus staying in the input.
	PatternTokenInput
	// PatternTooltip verifies a tooltip: resting the pointer on its
	// Trigger shows Content until the pointer leaves, focusing the Trigger,
	// which the tooltip describes, shows it without moving the focus, and
	// Escape hides it until the pointer leaves the Trigger.
	PatternTooltip
	// PatternHoverCard verifies PatternTooltip for a RoleGroup card that
	// does not describe its Trigger.
	PatternHoverCard
	// PatternDrawer verifies PatternDialog for a drawer, whose Content
	// also closes when swiped toward the side it lies against.
	PatternDrawer
	// PatternToastRegion verifies a RoleRegion (Selector) of RoleStatus
	// toasts (Items, oldest first): the Shortcut (F6 by default) focuses
	// the newest, and the toasts stay while focus is inside the region.
	PatternToastRegion
	// PatternCommand verifies a command palette: a RoleCombobox input
	// (Trigger) keeping the focus while Down, Up, Home and End move the
	// highlighted (Selected) RoleOption among Items inside the RoleListbox
	// Content, skipping disabled ones, and typing an item's label
	// highlights it.
	PatternCommand
	// PatternTree verifies a RoleTree (Selector) whose top-level
	// RoleTreeItem Items, the first a collapsed branch, form one Tab stop:
	// Up/Down/Home/End move between them, Right expands the branch and
	// enters it, Left goes back and collapses it. With Reorder, Space
	// picks the focused item up, Escape puts it back, and Down then Enter
	// moves it, keeping the focus on it.
	PatternTree
	// PatternNestedMenu verifies PatternMenu for a menu inside another
	// overlay, whose open Content (Parent) must be shown: Escape closes the
	// menu alone, the focus going back to the Trigger inside Parent, which
	// stays shown.
	PatternNestedMenu
	// PatternSheetMenu verifies PatternMenu for a menu presented as a
	// sheet: its Content is marked modal (inside a RoleDialog), keeps the
	// focus on Tab, and a swipe down closes it, returning the focus to the
	// Trigger.
	PatternSheetMenu
	// PatternFormControl verifies a named control (Selector) inside a
	// form whose value starts invalid, as an empty required field: it shows
	// valid until a submit, pressing the form's Submit part (Trigger) marks
	// it Invalid and focuses it, and a valid value, Text typed into an
	// input or a press on the first of Items (the control itself when
	// none), clears Invalid without another submit.
	PatternFormControl
	// PatternSubmenu verifies a menu's submenu: inside the menu the
	// Trigger opens, Right on the SubTrigger, one of Items and a
	// RoleMenuItem, opens the RoleMenu SubContent with the first of
	// SubItems focused and marks the SubTrigger Expanded, Down moves
	// through SubItems, Left closes the submenu alone and focuses the
	// SubTrigger, Enter opens it again, and Escape closes it alone, then
	// the menu.
	PatternSubmenu
	// PatternMenuCheckItems verifies a menu's checkbox and radio items:
	// inside the menu the Trigger opens, pressing each of Checkboxes (a
	// RoleMenuItemCheckbox) flips its Checked state and Enter flips it
	// back, and pressing each of Radios (RoleMenuItemRadio items of one
	// group) checks it alone; the menu stays open throughout.
	PatternMenuCheckItems
	// PatternMenubar verifies a RoleMenu menubar (Selector) whose
	// RoleMenuItem triggers (Items) form a single Tab stop remembering the
	// last focused trigger: ForwardKey/BackwardKey (Right/Left by default)
	// and Home/End move between enabled triggers skipping Disabled,
	// Down (or Right when vertical) opens Content (RoleMenu) focusing the
	// first of SubItems, ForwardKey switches to SubContent when provided,
	// and Escape closes the open menu and returns focus to its trigger.
	PatternMenubar
	// PatternNavigationDisclosure verifies a RoleNavigation landmark
	// (Selector) following the disclosure-navigation pattern: every
	// enabled top-level item in Items is a Tab stop, Trigger (RoleButton)
	// starts collapsed with Content hidden, Enter opens Content and marks
	// Trigger Expanded, SubItems inside Content are focusable RoleLinks,
	// Escape closes Content and returns focus to Trigger, and pressing
	// Trigger toggles Content.
	PatternNavigationDisclosure
	// PatternWindowSplitter verifies a window splitter (Selector), a
	// RoleAdjustable Tab stop between two panes whose value, with a value
	// text, is the size of the primary pane before it: ForwardKey ("right"
	// by default, "down" for panes one above the other) raises it and
	// BackwardKey lowers it, Home moves it to its minimum and End to its
	// maximum. With Items, the primary and the secondary pane, the primary
	// pane's size along the keys' axis follows the value and the panes
	// share their room. With Collapsible, Enter at the minimum Home left
	// expands the pane and Enter again collapses it back to the minimum.
	PatternWindowSplitter
	// PatternTriggerMenu verifies a trigger menu: typing Text (a trigger
	// such as "@") at the end of the text input Trigger, a RoleCombobox
	// or RoleTextField, opens Content, a RoleListbox of RoleOption Items
	// with the first enabled one highlighted (Selected) and the input
	// Expanded when it is a combobox; Down moves the highlight past
	// Disabled items while the focus stays in the input; Escape closes
	// Content and Control+Space (Shortcut) reopens it; pressing the first
	// enabled item closes Content and changes the input's text, the
	// focus staying in it.
	PatternTriggerMenu
	// PatternCarousel verifies a carousel: a named RoleRegion (Selector)
	// holding RoleGroup slides (Items) labelled "N of M" where off-screen
	// slides are hidden from assistive technology (ElementsHidden) and
	// ignore pointer events (PointerEventsNone). When Next/Previous
	// (RoleButton) are supplied, pressing Next advances the slide and
	// Previous returns. When Content (a named RoleTabList) and SubItems
	// (RoleTab indicators) are supplied, the indicators form a single Tab
	// stop moving with ForwardKey/BackwardKey (Right/Left by default) and
	// Home/End, selecting their page. When Trigger (a RoleButton play
	// toggle) is supplied, pressing it flips Pressed.
	PatternCarousel
	// PatternFeed verifies a feed (Selector, a named RoleRegion or
	// RoleGroup) of items (Items) sharing a single Tab stop: ForwardKey
	// and BackwardKey (Down/Up by default), Home/End, and PageDown/PageUp
	// move focus across enabled items, skipping Disabled.
	PatternFeed
	// PatternSlider verifies a slider (Selector), a named RoleAdjustable Tab
	// stop with a finite range and value text: Home moves it to its minimum,
	// End to its maximum, ForwardKey ("right" by default, "up" for vertical)
	// raises it and BackwardKey ("left" by default, "down" for vertical)
	// lowers it, and PageUp/PageDown take a larger step.
	PatternSlider
	// PatternDateGrid verifies a calendar's month grid (Selector), a named
	// RoleGrid whose days (Items, RoleButton, at least two weeks in visual
	// order from a week's first day) share a single Tab stop: Right and
	// Left move a day, Down and Up a week, End and Home to the week's
	// edges, and pressing a day selects it. When Next and Previous are
	// supplied, Next names the grid by another month and Previous by the
	// first again; Page Down and Page Up do the same from the keyboard.
	PatternDateGrid
	// PatternMultiThumbSlider verifies a slider of several thumbs (Items,
	// in order from the minimum), each a named RoleAdjustable Tab stop
	// whose range ends at its neighbors' values: Tab moves through them in
	// order, Home and End move a thumb only as far as its neighbors, the
	// arrow keys (ForwardKey and BackwardKey, "right" and "left" by
	// default) move only the focused thumb, and the values stay in order.
	PatternMultiThumbSlider
	// PatternSpinButtonSegments verifies a segmented date or time field: a
	// named RoleGroup (Selector) of segments (Items, in visual order), each
	// a named RoleSpinButton Tab stop with a finite range. Right and Left
	// move between them, Up steps the first and Down steps it back,
	// Backspace empties the last and on the emptied segment moves back,
	// and typing Text from the first fills every segment, the focus
	// following to the last.
	PatternSpinButtonSegments
	// PatternDatePickerDialog verifies a date picker: pressing its Trigger
	// (a named RoleButton) opens a named RoleDialog (Content) with the
	// focus inside, Escape closes it and gives the Trigger back the focus,
	// Alt+Down in the input (Selector) opens it, and pressing a day (the
	// first of Items) closes it, writing the date into the input.
	PatternDatePickerDialog
	// PatternTreeGrid verifies a tree grid: a named RoleTreeGrid
	// (Selector) reporting its row count, whose top-level RoleRow rows
	// (Items, every one in order, at level 1, each reporting its row index
	// and its place among them, the first a collapsed branch) share a
	// single Tab stop with their cells. Down and
	// Up move between rows, Home and End and Mod+Home and Mod+End to the
	// first and last; on the branch Right expands it keeping the focus,
	// Down reaches its first child at level 2 and Left from it goes back,
	// Right on the expanded row enters its first cell (a RoleRowHeader or
	// RoleCell) and Left returns to the row, and Left on the row collapses
	// it.
	PatternTreeGrid
	// PatternSelect verifies a select-only combobox: a named
	// RoleCombobox trigger (Trigger) that starts closed and is a Tab stop;
	// Down, Up, Return and Space each open its popup (Content) of
	// RoleOption items (Items, Disabled marked disabled) and mark the
	// trigger expanded; Escape closes it, keeping the focus on the
	// trigger; pressing an enabled item selects it, closes the popup and
	// gives the trigger the item's label as its value.
	PatternSelect
)

// String returns the pattern's lower-case name.
func (p Pattern) String() string {
	if spec, ok := patterns[p]; ok {
		return spec.name
	}
	return fmt.Sprintf("Pattern(%d)", uint8(p))
}

// PatternOptions configures CheckPattern and CheckRTL.
type PatternOptions struct {
	// Selector locates the root or control for toggle patterns, and the
	// listbox of PatternListbox.
	Selector string
	// Trigger locates the button that opens a disclosure, overlay or menu,
	// or the input of a combobox.
	Trigger string
	// Content locates the panel, menu or popup the Trigger shows.
	Content string
	// Items lists selectors for interactive items in visual order: tabs,
	// radios, toolbar items, accordion triggers, menu items or options.
	Items []string
	// Disabled lists selectors among Items that must be skipped by keyboard navigation.
	Disabled []string
	// ForwardKey overrides the forward arrow key ("right" for horizontal
	// composites, "down" for vertical ones).
	ForwardKey string
	// BackwardKey overrides the backward arrow key ("left" or "up").
	BackwardKey string
	// Next and Previous locate a pagination's Next and Previous buttons,
	// or a spin button's increment and decrement buttons.
	Next     string
	Previous string
	// Text is what PatternOTP, PatternTokenInput and PatternFormControl
	// type, a value the component accepts, and the trigger
	// PatternTriggerMenu types.
	Text string
	// Shortcut is the key PatternToastRegion presses to reach the toasts,
	// "f6" when empty, and the key PatternTriggerMenu reopens a dismissed
	// match with, "ctrl+space" when empty.
	Shortcut string
	// Parent locates the open overlay Content holding the menu of
	// PatternNestedMenu.
	Parent string
	// SubTrigger, SubContent and SubItems locate PatternSubmenu's
	// submenu trigger, its content and the items in it.
	SubTrigger string
	SubContent string
	SubItems   []string
	// Checkboxes and Radios locate PatternMenuCheckItems' items;
	// Checkboxes locate the items of a checkable PatternTree, which Space
	// checks and unchecks: visible items one below the other from the
	// first.
	Checkboxes []string
	Radios     []string
	// Reorder makes PatternTree verify keyboard drag reordering too.
	Reorder bool
	// Collapsible makes PatternWindowSplitter verify that Enter collapses
	// and expands the primary pane.
	Collapsible bool
	// LayoutOnly makes CheckRTL verify the mirrored layout without arrow
	// keys, for components whose items are each a Tab stop.
	LayoutOnly bool
	// BaseEnv optionally supplies the desktop environment used by CheckRTL when
	// toggling RTL on and off; defaults to macOS desktop.
	BaseEnv core.Environment
}

func (o PatternOptions) keys(fwd, bwd string) (string, string) {
	if o.ForwardKey != "" {
		fwd = o.ForwardKey
	}
	if o.BackwardKey != "" {
		bwd = o.BackwardKey
	}
	return fwd, bwd
}

func (o PatternOptions) enabled() []string {
	var out []string
	for _, sel := range o.Items {
		if !slices.Contains(o.Disabled, sel) {
			out = append(out, sel)
		}
	}
	return out
}

func isFocusable(v *nsgotest.View) bool {
	if v == nil || v.Props.Disabled || v.Props.NoFocus {
		return false
	}
	if v.Kind == nsgotest.KindInput {
		return !v.Input.Readonly
	}
	return v.Props.Focusable || v.Events.Has(nsgotest.EventPress) || v.Events.Has(nsgotest.EventPressDown)
}

// hasFocus reports whether v or a view inside it holds the focus.
func hasFocus(v *nsgotest.View) bool {
	if v == nil {
		return false
	}
	if v.Focused {
		return true
	}
	return slices.ContainsFunc(v.Children, hasFocus)
}

// firstFocusable returns the index of the first of sels that is a Tab stop,
// or 0.
func firstFocusable(app *nsgotest.App, sels []string) int {
	for i, sel := range sels {
		if isFocusable(app.Find(sel)) {
			return i
		}
	}
	return 0
}

// CheckFocus reports an error unless the view selector locates holds the
// focus.
func CheckFocus(t testing.TB, app *nsgotest.App, selector string) {
	t.Helper()
	if !app.Find(selector).Focused {
		t.Errorf("CheckFocus: expected %q focused\n%s", selector, app.Dump())
	}
}

// CheckPattern verifies keyboard focus, role and state invariants for pattern
// on a headless nsgotest.App. It drives the component, so it leaves state
// changed; overlay patterns leave their overlay closed.
func CheckPattern(t testing.TB, app *nsgotest.App, pattern Pattern, opts PatternOptions) {
	t.Helper()
	spec, ok := patterns[pattern]
	if !ok {
		t.Fatalf("contract.CheckPattern: unknown pattern %d", pattern)
	}
	spec.check(t, app, opts)
}

func require(t testing.TB, pattern Pattern, field, value string) {
	t.Helper()
	if value == "" {
		t.Fatalf("CheckPattern(%s): %s is required", pattern, field)
	}
}

func checkRoles(t testing.TB, app *nsgotest.App, pattern Pattern, sels []string, want core.Role) {
	t.Helper()
	for _, sel := range sels {
		if r := app.Find(sel).Props.Role; r != want {
			t.Errorf("CheckPattern(%s): %q has role %v, want %v", pattern, sel, r, want)
		}
	}
}

func checkDisabledItems(t testing.TB, app *nsgotest.App, pattern Pattern, opts PatternOptions) {
	t.Helper()
	for _, dis := range opts.Disabled {
		v := app.Find(dis)
		if !v.Props.Disabled {
			t.Errorf("CheckPattern(%s): %q is listed as disabled but is not", pattern, dis)
		}
		if v.Focused {
			t.Errorf("CheckPattern(%s): disabled item %q must not receive focus", pattern, dis)
		}
	}
}

// checkTabStops reports an error unless exactly one of items is a Tab stop
// and returns the index in enabled of that stop.
func checkTabStops(t testing.TB, app *nsgotest.App, pattern Pattern, items, enabled []string) int {
	t.Helper()
	stops, start := 0, 0
	for _, sel := range items {
		if isFocusable(app.Find(sel)) {
			stops++
			if idx := slices.Index(enabled, sel); idx >= 0 {
				start = idx
			}
		}
	}
	if stops != 1 {
		t.Errorf("CheckPattern(%s): composite has %d Tab stops among items, want exactly 1", pattern, stops)
	}
	return start
}

func needEnabled(t testing.TB, pattern Pattern, enabled []string) {
	t.Helper()
	if len(enabled) < 2 {
		t.Fatalf("CheckPattern(%s): need at least 2 enabled items, got %d", pattern, len(enabled))
	}
}

func expectFocus(t testing.TB, app *nsgotest.App, pattern Pattern, sel, after string) {
	t.Helper()
	if !app.Find(sel).Focused {
		t.Errorf("CheckPattern(%s): expected %q focused after %s", pattern, sel, after)
	}
}

// checkLinear moves with Home, the forward and backward keys and End across
// enabled, which must hold the focus already, checking each move and that
// no disabled item takes focus.
func checkLinear(t testing.TB, app *nsgotest.App, pattern Pattern, opts PatternOptions, enabled []string, fwd, bwd string) {
	t.Helper()
	app.Key("home")
	expectFocus(t, app, pattern, enabled[0], "home")
	app.Key(fwd)
	expectFocus(t, app, pattern, enabled[1], fwd)
	checkDisabledItems(t, app, pattern, opts)
	app.Key(bwd)
	expectFocus(t, app, pattern, enabled[0], bwd)
	app.Key("end")
	expectFocus(t, app, pattern, enabled[len(enabled)-1], "end")
	checkDisabledItems(t, app, pattern, opts)
}

func checkComposite(t testing.TB, app *nsgotest.App, pattern Pattern, opts PatternOptions) {
	t.Helper()
	fwd, bwd := opts.keys("right", "left")
	switch pattern {
	case PatternTabs:
		checkRoles(t, app, pattern, opts.Items, core.RoleTab)
	case PatternRadioGroup:
		checkRoles(t, app, pattern, opts.Items, core.RoleRadio)
	}
	enabled := opts.enabled()
	needEnabled(t, pattern, enabled)
	startIdx := checkTabStops(t, app, pattern, opts.Items, enabled)

	nextIdx := (startIdx + 1) % len(enabled)
	app.Focus(enabled[startIdx])
	if !app.Find(enabled[startIdx]).Focused {
		t.Errorf("CheckPattern(%s): expected %q focused", pattern, enabled[startIdx])
	}
	app.Key(fwd)
	expectFocus(t, app, pattern, enabled[nextIdx], fwd)
	checkDisabledItems(t, app, pattern, opts)
	app.Key(bwd)
	expectFocus(t, app, pattern, enabled[startIdx], bwd)
	if pattern == PatternTabs || pattern == PatternToolbar {
		app.Key("end")
		expectFocus(t, app, pattern, enabled[len(enabled)-1], "end")
		app.Key("home")
		expectFocus(t, app, pattern, enabled[0], "home")
	}
	if pattern == PatternTabs {
		checkTabListName(t, app, opts.Items[0])
	}
}

// checkTabListName reports an error unless the tab tab lies in a named
// RoleTabList.
func checkTabListName(t testing.TB, app *nsgotest.App, tab string) {
	t.Helper()
	list := app.Find(tab).Parent
	for list != nil && list.Props.Role != core.RoleTabList {
		list = list.Parent
	}
	switch {
	case list == nil:
		t.Errorf("CheckPattern(%s): %q is not inside a tab list", PatternTabs, tab)
	case strings.TrimSpace(list.Props.Label) == "":
		t.Errorf("CheckPattern(%s): the tab list holding %q has no name", PatternTabs, tab)
	}
}

// modalMarked reports whether v, or a view holding it, has a dialog role,
// which NSGo marks modal for screen readers.
func modalMarked(v *nsgotest.View) bool {
	for ; v != nil; v = v.Parent {
		if v.Props.Role == core.RoleDialog || v.Props.Role == core.RoleAlertDialog {
			return true
		}
	}
	return false
}

func checkToggle(t testing.TB, app *nsgotest.App, wantRole core.Role, opts PatternOptions) {
	t.Helper()
	sel := opts.Selector
	if sel == "" {
		t.Fatal("CheckPattern: Selector is required for toggle patterns")
	}
	v := app.Find(sel)
	if v.Props.Role != wantRole {
		t.Errorf("CheckPattern: %q has role %v, want %v", sel, v.Props.Role, wantRole)
	}
	before := v.Props.Checked
	app.Press(sel)
	after := app.Find(sel).Props.Checked
	if after == before {
		t.Errorf("CheckPattern: pressing %q did not toggle Checked (remained %v)", sel, before)
	}
}

func checkDisclosure(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternDisclosure
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	checkRoles(t, app, p, []string{opts.Trigger}, core.RoleButton)
	for range 2 {
		open := app.Find(opts.Trigger).Props.Expanded
		if app.Exists(opts.Content) != open {
			t.Errorf("CheckPattern(%s): Content shown=%v while Trigger expanded=%v", p, !open, open)
		}
		app.Press(opts.Trigger)
		if got := app.Find(opts.Trigger).Props.Expanded; got == open {
			t.Errorf("CheckPattern(%s): pressing %q left Expanded at %v", p, opts.Trigger, open)
		}
		if app.Exists(opts.Content) == open {
			t.Errorf("CheckPattern(%s): pressing %q did not toggle %q", p, opts.Trigger, opts.Content)
		}
	}
}

func checkAccordion(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternAccordion
	fwd, bwd := opts.keys("down", "up")
	checkRoles(t, app, p, opts.Items, core.RoleButton)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	app.Focus(enabled[firstFocusable(app, enabled)])
	checkLinear(t, app, p, opts, enabled, fwd, bwd)

	app.Key("home")
	for i, sel := range enabled {
		if i > 0 {
			app.Key(fwd)
		}
		if app.Find(sel).Props.Expanded {
			continue
		}
		app.Key("space")
		if !app.Find(sel).Props.Expanded {
			t.Errorf("CheckPattern(%s): Space on %q did not open its item", p, sel)
		}
		break
	}
}

func checkDialog(t testing.TB, app *nsgotest.App, p Pattern, role core.Role, modal bool, opts PatternOptions) {
	t.Helper()
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	trigger := app.Find(opts.Trigger)
	if trigger.Props.Role != core.RoleButton {
		t.Errorf("CheckPattern(%s): trigger %q has role %v, want %v", p, opts.Trigger, trigger.Props.Role, core.RoleButton)
	}
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	app.Focus(opts.Trigger)
	app.Press(opts.Trigger)
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): pressing %q did not show %q", p, opts.Trigger, opts.Content)
	}
	if !app.Find(opts.Trigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): open trigger %q is not Expanded", p, opts.Trigger)
	}
	checkRoles(t, app, p, []string{opts.Content}, role)
	if !hasFocus(app.Find(opts.Content)) {
		t.Errorf("CheckPattern(%s): focus did not move into %q", p, opts.Content)
	}
	if modal {
		if !modalMarked(app.Find(opts.Content)) {
			t.Errorf("CheckPattern(%s): the modal %q is not marked modal (no dialog role on or around it)", p, opts.Content)
		}
		for range 3 {
			app.Key("tab")
		}
		if !hasFocus(app.Find(opts.Content)) {
			t.Errorf("CheckPattern(%s): Tab moved focus out of the modal %q", p, opts.Content)
		}
	}
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
	if !app.Find(opts.Trigger).Focused {
		t.Errorf("CheckPattern(%s): focus did not return to %q", p, opts.Trigger)
	}
}

func checkMenu(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	checkMenuAs(t, app, PatternMenu, opts)
}

// checkMenuAs runs PatternMenu's checks, reporting them as p's.
func checkMenuAs(t testing.TB, app *nsgotest.App, p Pattern, opts PatternOptions) {
	t.Helper()
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	fwd, bwd := opts.keys("down", "up")
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	checkRoles(t, app, p, []string{opts.Trigger}, core.RoleButton)
	app.Focus(opts.Trigger)
	app.Key("down")
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): Down on %q did not open %q", p, opts.Trigger, opts.Content)
	}
	if !app.Find(opts.Trigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): open trigger %q is not Expanded", p, opts.Trigger)
	}
	checkRoles(t, app, p, []string{opts.Content}, core.RoleMenu)
	checkMenuItemRoles(t, app, p, opts.Items)
	expectFocus(t, app, p, enabled[0], "opening")
	checkLinear(t, app, p, opts, enabled, fwd, bwd)
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
	if !app.Find(opts.Trigger).Focused {
		t.Errorf("CheckPattern(%s): focus did not return to %q", p, opts.Trigger)
	}
}

func checkListbox(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternListbox
	require(t, p, "Selector", opts.Selector)
	fwd, bwd := opts.keys("down", "up")
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleListbox)
	checkRoles(t, app, p, opts.Items, core.RoleOption)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	start := checkTabStops(t, app, p, opts.Items, enabled)
	app.Focus(enabled[start])
	checkLinear(t, app, p, opts, enabled, fwd, bwd)
	app.Press(enabled[0])
	if !app.Find(enabled[0]).Props.Selected {
		t.Errorf("CheckPattern(%s): pressing %q did not select it", p, enabled[0])
	}
}

func checkCombobox(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternCombobox
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	enabled := opts.enabled()
	if len(enabled) == 0 {
		t.Fatalf("CheckPattern(%s): need an enabled item", p)
	}
	checkRoles(t, app, p, []string{opts.Trigger}, core.RoleCombobox)
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	app.Focus(opts.Trigger)
	app.Key("down")
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): Down on %q did not open %q", p, opts.Trigger, opts.Content)
	}
	if !app.Find(opts.Trigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): open input %q is not Expanded", p, opts.Trigger)
	}
	checkRoles(t, app, p, opts.Items, core.RoleOption)
	checkDisabledItems(t, app, p, opts)
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
	if !app.Find(opts.Trigger).Focused {
		t.Errorf("CheckPattern(%s): focus left the input %q", p, opts.Trigger)
	}
	app.Key("down")
	app.Press(enabled[0])
	if !app.Exists(opts.Content) {
		app.Key("down")
	}
	if !app.Find(enabled[0]).Props.Selected {
		t.Errorf("CheckPattern(%s): pressing %q did not select it", p, enabled[0])
	}
	app.Key("escape")
}

// CheckRTL switches app to RTL layout, verifies the horizontal items in
// opts.Items lay out mirrored and Left moves focus forward across them
// (mirroring LTR Right), and restores LTR before returning. With
// LayoutOnly it verifies the layout alone. With a window splitter
// (Selector, a RoleAdjustable) between the panes in Items it verifies the
// panes mirror and Left, toward the secondary pane, raises the splitter's
// value while Right lowers it. With Content and no Items it
// verifies that the shown Content, such as a drawer's panel against its
// start or end side or a tooltip beside its trigger, mirrors across the
// window.
func CheckRTL(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	enabled := opts.enabled()
	side := opts.Content != "" && len(opts.Items) == 0
	adjustable := opts.Selector != "" && len(opts.Items) == 0 && !side && app.Find(opts.Selector).Props.Role == core.RoleAdjustable
	if !side && !adjustable && len(enabled) < 2 {
		t.Fatalf("CheckRTL: need at least 2 enabled items, got %d", len(enabled))
	}
	env := opts.BaseEnv
	if env.OS == "" && env.Idiom == 0 {
		env = desktopEnv
	}
	var ltrX, ltrW, winW core.Points
	if side {
		if !app.Exists(opts.Content) {
			t.Fatalf("CheckRTL: %q must be shown", opts.Content)
		}
		v := app.Find(opts.Content)
		ltrX, ltrW, winW = windowX(v), v.Frame.Size.Width, windowWidth(v)
	}
	var first, second string
	var ltrFirst bool
	if !side && !adjustable {
		first, second = enabled[0], enabled[1]
		ltrFirst = app.Find(first).Frame.Origin.X < app.Find(second).Frame.Origin.X
	}

	rtlEnv := env
	rtlEnv.RTL = true
	rtlEnv.Locale = i18n.PseudoBidi
	app.SetEnvironment(rtlEnv)
	defer func() {
		ltrEnv := env
		ltrEnv.RTL = false
		app.SetEnvironment(ltrEnv)
	}()

	if side {
		v := app.Find(opts.Content)
		if x, want := windowX(v), winW-ltrX-ltrW; abs(x-want) > 0.5 || v.Frame.Size.Width != ltrW {
			t.Errorf("CheckRTL: %q at x %v width %v in RTL, want x %v width %v", opts.Content, x, v.Frame.Size.Width, want, ltrW)
		}
		return
	}
	if adjustable {
		checkSplitterRTL(t, app, opts.Selector)
		return
	}
	if a, b := app.Find(first), app.Find(second); ltrFirst && a.Parent == b.Parent && !(a.Frame.Origin.X > b.Frame.Origin.X) {
		t.Errorf("CheckRTL: %q should lay out right of %q in RTL (x %v vs %v)", first, second, a.Frame.Origin.X, b.Frame.Origin.X)
	}
	if opts.LayoutOnly {
		return
	}
	if opts.Selector != "" && app.Find(opts.Selector).Props.Role == core.RoleAdjustable {
		checkSplitterRTL(t, app, opts.Selector)
		return
	}

	startIdx := firstFocusable(app, enabled)
	nextIdx := (startIdx + 1) % len(enabled)
	app.Focus(enabled[startIdx])
	if !app.Find(enabled[startIdx]).Focused {
		t.Errorf("CheckRTL: expected %q focused", enabled[startIdx])
	}
	app.Key("left")
	if !app.Find(enabled[nextIdx]).Focused {
		t.Errorf("CheckRTL: expected Left in RTL to move focus from %q to %q", enabled[startIdx], enabled[nextIdx])
	}
	app.Key("right")
	if !app.Find(enabled[startIdx]).Focused {
		t.Errorf("CheckRTL: expected Right in RTL to move focus back to %q", enabled[startIdx])
	}
}

// windowX is v's left edge in the window, its frames being relative to
// their parents'.
func windowX(v *nsgotest.View) core.Points {
	var x core.Points
	for ; v != nil; v = v.Parent {
		x += v.Frame.Origin.X
	}
	return x
}

// windowWidth is the width of the outermost view holding v.
func windowWidth(v *nsgotest.View) core.Points {
	for v.Parent != nil {
		v = v.Parent
	}
	return v.Frame.Size.Width
}

func abs(v core.Points) core.Points {
	if v < 0 {
		return -v
	}
	return v
}

// ComponentCheck describes a component an agent must see, as
// CheckAgentReady compares it with the bridge's Snapshot.
type ComponentCheck struct {
	// Ref is the component's label, or "Section > Label".
	Ref string
	// Kind, when set, is the component kind: the package name of a
	// headless component, "button", "input", ...
	Kind string
	// Actions, when non-nil, are every action listed, in any order.
	Actions []string
	// State lists state values the component must expose, compared by
	// their fmt.Sprint text.
	State map[string]any
	// Items, when non-nil, are the values of the component's items in order.
	Items []string
}

// RevealCheck is an agent step on a control inside a closed container
// (a tab panel, a collapsed item, a closed overlay, ...).
type RevealCheck struct {
	Step agent.Step
	// Shown lists selectors the container must show after the step.
	Shown []string
}

// AgentReadyOptions configures CheckAgentReady.
type AgentReadyOptions struct {
	// RequiredLabels must each name a visible component.
	RequiredLabels []string
	// SecretLabels name visible components that must not expose a value.
	SecretLabels []string
	// HiddenLabels name components agents must not see.
	HiddenLabels []string
	// ConfirmSteps must each be refused with needs_confirmation by a bridge
	// that approves nothing.
	ConfirmSteps []agent.Step
	// Components describe the shape of visible components.
	Components []ComponentCheck
	// Reveals run, in order and after every other check, through bridge:
	// each target must be hidden from the snapshot beforehand, the step
	// must succeed, and the target and every Shown selector must be shown
	// afterwards.
	Reveals []RevealCheck
}

func matches(c agent.Component, ref string) bool {
	if c.Label == ref {
		return true
	}
	section, label, ok := strings.Cut(ref, ">")
	return ok && strings.TrimSpace(label) == c.Label &&
		(c.Section == strings.TrimSpace(section) || strings.HasSuffix(c.Section, "> "+strings.TrimSpace(section)))
}

func visible(snap []agent.Component, ref string) []agent.Component {
	var out []agent.Component
	for _, c := range snap {
		if c.Component != "more" && !c.OffPage && matches(c, ref) {
			out = append(out, c)
		}
	}
	return out
}

func checkComponent(t testing.TB, snap []agent.Component, want ComponentCheck) {
	t.Helper()
	found := visible(snap, want.Ref)
	if want.Kind != "" {
		found = slices.DeleteFunc(found, func(c agent.Component) bool { return c.Component != want.Kind })
	}
	if len(found) != 1 {
		t.Errorf("CheckAgentReady: want one %s component %q in snapshot, found %d", cmp(want.Kind, "visible"), want.Ref, len(found))
		return
	}
	c := found[0]
	if want.Actions != nil {
		got, exp := slices.Sorted(slices.Values(c.Actions)), slices.Sorted(slices.Values(want.Actions))
		if !slices.Equal(got, exp) {
			t.Errorf("CheckAgentReady: %q actions = %v, want %v", want.Ref, got, exp)
		}
	}
	for key, exp := range want.State {
		got, ok := c.State[key]
		if !ok || fmt.Sprint(got) != fmt.Sprint(exp) {
			t.Errorf("CheckAgentReady: %q state %s = %v, want %v", want.Ref, key, got, exp)
		}
	}
	if want.Items != nil {
		var got []string
		for _, it := range c.Items {
			got = append(got, it.Value)
		}
		if !slices.Equal(got, want.Items) {
			t.Errorf("CheckAgentReady: %q items = %v, want %v", want.Ref, got, want.Items)
		}
	}
}

func cmp(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// CheckAgentReady verifies that mounted semantic components are named, expose
// required controls in the expected shapes, redact secrets, hide excluded
// subtrees, refuse unapproved confirmed actions and reveal controls inside
// closed containers.
func CheckAgentReady(t testing.TB, app *nsgotest.App, bridge *agent.Bridge, opts AgentReadyOptions) {
	t.Helper()
	app.Post(func() {
		snap := bridge.Snapshot()
		byLabel := map[string]agent.Component{}
		for _, c := range snap {
			if c.Component == "more" || c.OffPage {
				continue
			}
			if strings.TrimSpace(c.Label) == "" {
				t.Errorf("CheckAgentReady: %s %s has no accessible label", c.Component, c.Ref)
				continue
			}
			if slices.Contains(opts.HiddenLabels, c.Label) {
				t.Errorf("CheckAgentReady: hidden component %q appeared in snapshot", c.Label)
			}
			byLabel[c.Label] = c
		}
		for _, req := range opts.RequiredLabels {
			if len(visible(snap, req)) == 0 {
				t.Errorf("CheckAgentReady: required label %q missing from snapshot", req)
			}
		}
		for _, sec := range opts.SecretLabels {
			c, ok := byLabel[sec]
			if !ok {
				t.Errorf("CheckAgentReady: secret component %q missing from snapshot", sec)
				continue
			}
			if _, leaked := c.State["value"]; leaked {
				t.Errorf("CheckAgentReady: secret component %q leaked value in snapshot", sec)
			}
		}
		for _, want := range opts.Components {
			checkComponent(t, snap, want)
		}
		if len(opts.ConfirmSteps) > 0 {
			strict := agent.New(bridge.Scope(), agent.Options{})
			for _, step := range opts.ConfirmSteps {
				res := strict.Act(context.Background(), []agent.Step{step})
				if res.OK || res.Error == nil || res.Error.Code != "needs_confirmation" {
					t.Errorf("CheckAgentReady: step %+v was not refused with needs_confirmation (got %+v)", step, res)
				}
			}
		}
	})
	app.Settle()

	for _, rv := range opts.Reveals {
		app.Post(func() {
			if len(visible(bridge.Snapshot(), rv.Step.Ref)) > 0 {
				t.Errorf("CheckAgentReady: reveal target %q is already visible to agents", rv.Step.Ref)
			}
			if res := bridge.Act(context.Background(), []agent.Step{rv.Step}); !res.OK {
				t.Errorf("CheckAgentReady: reveal step %+v failed: %+v", rv.Step, res.Error)
			}
		})
		app.Settle()
		app.Post(func() {
			if len(visible(bridge.Snapshot(), rv.Step.Ref)) == 0 {
				t.Errorf("CheckAgentReady: %q is still hidden from agents after %s", rv.Step.Ref, rv.Step.Action)
			}
		})
		app.Settle()
		for _, sel := range rv.Shown {
			if !app.Exists(sel) {
				t.Errorf("CheckAgentReady: %q not shown after revealing %q", sel, rv.Step.Ref)
			}
		}
	}
}
