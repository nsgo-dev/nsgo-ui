package contract

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// patternSpec is how CheckPattern names and checks one pattern. A new
// pattern is one constant and one entry in patterns.
type patternSpec struct {
	name  string
	check func(t testing.TB, app *nsgotest.App, opts PatternOptions)
}

// is adapts a check that also takes its pattern.
func is(p Pattern, check func(testing.TB, *nsgotest.App, Pattern, PatternOptions)) func(testing.TB, *nsgotest.App, PatternOptions) {
	return func(t testing.TB, app *nsgotest.App, opts PatternOptions) { check(t, app, p, opts) }
}

func dialogOf(p Pattern, role core.Role, modal bool) func(testing.TB, *nsgotest.App, PatternOptions) {
	return func(t testing.TB, app *nsgotest.App, opts PatternOptions) { checkDialog(t, app, p, role, modal, opts) }
}

func toggleOf(role core.Role) func(testing.TB, *nsgotest.App, PatternOptions) {
	return func(t testing.TB, app *nsgotest.App, opts PatternOptions) { checkToggle(t, app, role, opts) }
}

var patterns map[Pattern]patternSpec

func init() {
	patterns = map[Pattern]patternSpec{
		PatternTabs:                 {"tabs", is(PatternTabs, checkComposite)},
		PatternRadioGroup:           {"radiogroup", is(PatternRadioGroup, checkComposite)},
		PatternToolbar:              {"toolbar", is(PatternToolbar, checkComposite)},
		PatternSwitch:               {"switch", toggleOf(core.RoleSwitch)},
		PatternCheckbox:             {"checkbox", toggleOf(core.RoleCheckbox)},
		PatternDisclosure:           {"disclosure", checkDisclosure},
		PatternAccordion:            {"accordion", checkAccordion},
		PatternDialog:               {"dialog", dialogOf(PatternDialog, core.RoleDialog, true)},
		PatternAlertDialog:          {"alertdialog", dialogOf(PatternAlertDialog, core.RoleAlertDialog, true)},
		PatternPopover:              {"popover", dialogOf(PatternPopover, core.RoleDialog, false)},
		PatternMenu:                 {"menu", checkMenu},
		PatternListbox:              {"listbox", checkListbox},
		PatternCombobox:             {"combobox", checkCombobox},
		PatternToggleButton:         {"togglebutton", checkToggleButton},
		PatternToggleGroup:          {"togglegroup", checkToggleGroup},
		PatternSegmented:            {"segmented", checkSegmented},
		PatternProgress:             {"progress", is(PatternProgress, checkRange)},
		PatternMeter:                {"meter", is(PatternMeter, checkRange)},
		PatternPagination:           {"pagination", checkPagination},
		PatternSpinButton:           {"spinbutton", checkSpinButton},
		PatternOTP:                  {"otp", checkOTP},
		PatternTokenInput:           {"tokeninput", checkTokenInput},
		PatternTooltip:              {"tooltip", is(PatternTooltip, checkHoverOverlay)},
		PatternHoverCard:            {"hovercard", is(PatternHoverCard, checkHoverOverlay)},
		PatternDrawer:               {"drawer", checkDrawer},
		PatternToastRegion:          {"toastregion", checkToastRegion},
		PatternCommand:              {"command", checkCommand},
		PatternTree:                 {"tree", checkTree},
		PatternNestedMenu:           {"nestedmenu", checkNestedMenu},
		PatternSheetMenu:            {"sheetmenu", checkSheetMenu},
		PatternFormControl:          {"formcontrol", checkFormControl},
		PatternSubmenu:              {"submenu", checkSubmenu},
		PatternMenuCheckItems:       {"menucheckitems", checkMenuCheckItems},
		PatternMenubar:              {"menubar", checkMenubar},
		PatternNavigationDisclosure: {"navigation-disclosure", checkNavigationDisclosure},
		PatternWindowSplitter:       {"window-splitter", checkWindowSplitter},
		PatternTriggerMenu:          {"triggermenu", checkTriggerMenu},
		PatternCarousel:             {"carousel", checkCarousel},
		PatternFeed:                 {"feed", checkFeed},
		PatternSlider:               {"slider", checkSlider},
		PatternDateGrid:             {"date-grid", checkDateGrid},
		PatternMultiThumbSlider:     {"slider-multithumb", checkMultiThumbSlider},
		PatternSpinButtonSegments:   {"spinbutton-segments", checkSpinButtonSegments},
		PatternDatePickerDialog:     {"date-picker-dialog", checkDatePickerDialog},
		PatternTreeGrid:             {"treegrid", checkTreeGrid},
		PatternSelect:               {"select", checkSelect},
	}
}
