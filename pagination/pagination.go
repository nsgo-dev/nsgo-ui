// Package pagination is a headless, unstyled page navigator: a Root holding
// the current page, Pages listing the page buttons and ellipses that
// behavior.PageRange picks, and buttons stepping through them.
//
//	pagination.Root{Count: pages.Get, View: core.View{Label: "Results pages", Children: ...}}
//	  pagination.Previous{View: core.View{Children: ...}}
//	  pagination.Pages{Item: func(cx *core.Scope, item behavior.PageItem) core.Node {
//	    if item.Ellipsis {
//	      return pagination.Ellipsis{View: ...}
//	    }
//	    return pagination.Page{Page: item.Page, View: ...}
//	  }}
//	  pagination.Next{View: core.View{Children: ...}}
//
// Every button is its own Tab stop. Previous and First are disabled on the
// first page, Next and Last on the last; ellipses are hidden from assistive
// technology.
//
// Root renders base.Pagination with its parts placed by the app, which
// gives it its role, label, hooks and a row of its children, and every
// button and Ellipsis base.PaginationControl, which presses it and
// disables it at the end it moves to; the page range of Pages, with
// Siblings, stays nsgo-ui's. Every part shows its slot
// ("pagination", "pagination-previous", "pagination-next",
// "pagination-first", "pagination-last", "pagination-page",
// "pagination-ellipsis"); a button shows "disabled" while disabled and a
// Page "current" while its page is.
//
// Root registers a "pagination" component with the active agent.Bridge
// exposing "page" and "count" with the "setPage" (a page number), "next",
// "previous", "first" and "last" actions.
package pagination

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

const defaultPageSize = 10

type rootCtx struct {
	comp                 *primitive.Component
	state                *primitive.State[int]
	count                func() int
	siblings, boundaries int
	link                 bool
	pageRefs             map[int]*core.Ref
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/pagination.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("pagination." + part + " must be rendered inside pagination.Root")
	}
	return r
}

// Root owns the current page. Its View defaults to RoleNavigation;
// View.Label names it for agents ("Pagination" when empty) and
// View.Disabled disables every button.
type Root struct {
	View core.View
	// Page makes the current page controlled; OnPageChange must store it.
	// A page outside 1 to Count shows as the nearest one.
	Page func() int
	// DefaultPage is the initial page when Page is nil; 0 is 1.
	DefaultPage int
	// OnPageChange runs before each change; Details.Cancel keeps the current
	// page.
	OnPageChange func(page int, details *primitive.Details)
	// OnPageCommit reports each page change once it is applied; it cannot
	// cancel it.
	OnPageCommit func(page int, details *primitive.Details)
	// OnNavigate, when set, makes Page, First, Previous, Next and Last
	// link-like controls (defaulting to RoleLink instead of RoleButton) and
	// runs with the target page once a page change commits.
	OnNavigate func(page int, details *primitive.Details)
	// Controller, when set, reads and moves the page from outside.
	Controller *Controller
	// Count returns the number of pages, at least 1. When nil, Total and
	// PageSize determine the page count (or 1 when Total is also nil).
	Count func() int
	// Total returns the total number of items when Count is nil; PageSize
	// items fill each page through behavior.PageCount.
	Total func() int
	// PageSize is the items per page when Total is used; 0 or less is 10.
	PageSize int
	// Siblings is the pages shown on each side of the current one and
	// Boundaries those at each end, as behavior.PageRange takes them; 0 is
	// 1 and a negative value none.
	Siblings, Boundaries int
}

func orOne(n int) int {
	switch {
	case n == 0:
		return 1
	case n < 0:
		return 0
	}
	return n
}

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	v := p.View
	label := v.Label
	if label == "" && v.LabelFunc == nil {
		label = "Pagination"
	}
	pageSize := p.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	r := &rootCtx{
		siblings:   orOne(p.Siblings),
		boundaries: orOne(p.Boundaries),
		link:       p.OnNavigate != nil,
		pageRefs:   make(map[int]*core.Ref),
	}
	r.count = func() int {
		switch {
		case p.Count != nil:
			return max(p.Count(), 1)
		case p.Total != nil:
			return behavior.PageCount(p.Total(), pageSize)
		default:
			return 1
		}
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "pagination",
		Slot:      primitive.Slot("pagination", ""),
		Label:     label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleNavigation,
		Disabled:  v.Disabled,
	})
	var onCommit func(int, *primitive.Details)
	if p.OnPageCommit != nil || p.OnNavigate != nil {
		onCommit = func(page int, d *primitive.Details) {
			if p.OnPageCommit != nil {
				p.OnPageCommit(page, d)
			}
			if p.OnNavigate != nil {
				p.OnNavigate(page, d)
			}
		}
	}
	r.state = primitive.NewState(cx, primitive.StateOptions[int]{
		Value:    p.Page,
		Default:  max(p.DefaultPage, 1),
		Disabled: r.comp.Disabled,
		OnChange: p.OnPageChange,
		OnCommit: onCommit,
	})
	p.Controller.attach(cx, r)
	primitive.ExposeAs(r.comp, "page", r.state, func(page int) any {
		return min(max(page, 1), core.Untracked(cx, r.count))
	})
	r.comp.SetState(func() map[string]any { return map[string]any{"count": r.count()} })
	r.comp.Action("setPage", func(args []any) (any, error) {
		page, err := argPage(args)
		if err != nil {
			return nil, err
		}
		if n := core.Untracked(cx, r.count); page < 1 || page > n {
			return nil, fmt.Errorf("pagination %q has no page %d of %d", r.comp.Label(), page, n)
		}
		return r.act(page)
	})
	r.comp.Action("next", func([]any) (any, error) {
		page := core.Untracked(cx, r.page)
		if page >= core.Untracked(cx, r.count) {
			return nil, fmt.Errorf("pagination %q is on its last page", r.comp.Label())
		}
		return r.act(page + 1)
	})
	r.comp.Action("previous", func([]any) (any, error) {
		page := core.Untracked(cx, r.page)
		if page <= 1 {
			return nil, fmt.Errorf("pagination %q is on its first page", r.comp.Label())
		}
		return r.act(page - 1)
	})
	r.comp.Action("first", func([]any) (any, error) {
		return r.act(1)
	})
	r.comp.Action("last", func([]any) (any, error) {
		return r.act(core.Untracked(cx, r.count))
	})
	rootKey.Provide(cx, r)
	out := primitive.Adopt(cx, base.Pagination{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Parts: true,
		Page: r.page, TotalPages: r.count, Disabled: r.comp.Disabled,
		OnChange: func(page int) { r.goTo(page, behavior.ReasonItemPress) },
		Class:    v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		Label: v.Label, TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	return r.comp.Root(out)
}

// argPage reads a whole page number given as a number or numeric text.
func argPage(args []any) (int, error) {
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				return 0, fmt.Errorf("setPage argument must be a page number")
			}
			return n, nil
		}
	}
	f, err := primitive.ArgFloat(args, "setPage")
	if err != nil {
		return 0, err
	}
	if f != math.Trunc(f) {
		return 0, fmt.Errorf("setPage argument must be a whole page number")
	}
	return int(f), nil
}

// page returns the current page clamped to 1..count, tracked inside reactive
// computations.
func (r *rootCtx) page() int { return min(max(r.state.Get(), 1), r.count()) }

// goTo requests page for reason.
func (r *rootCtx) goTo(page int, reason behavior.Reason) bool {
	if page == core.Untracked(r.comp.Scope(), r.page) {
		return false
	}
	return r.state.Set(page, reason)
}

// act is goTo for an agent action.
func (r *rootCtx) act(page int) (any, error) {
	cx := r.comp.Scope()
	if !r.goTo(page, behavior.ReasonImperative) && core.Untracked(cx, r.page) != page {
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return nil, primitive.ErrCanceled
	}
	return page, nil
}

func (r *rootCtx) itemRole() core.Role {
	if r.link {
		return core.RoleLink
	}
	return core.RoleButton
}

// control renders v, the part named part, as a base.PaginationControl of
// kind, labelled label unless v says otherwise: base presses it, moving to
// its page through Root's OnChange, and disables it at the end it moves
// to. It shows "disabled" while disabled and the data states more returns;
// onPress runs before base's press.
func (r *rootCtx) control(cx *core.Scope, v core.View, kind base.PaginationItemKind, page int, part, label string, more func() []string, onPress func(core.PressEvent)) core.View {
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = label
	}
	out := primitive.Adopt(cx, base.PaginationControl{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Kind: kind, Page: page,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		Label: v.Label, TestID: v.TestID,
	}, v)
	switch {
	case v.Role != core.RoleNone:
		out.Role = v.Role
	case kind != base.PaginationEllipsis:
		out.Role = r.itemRole()
	}
	out = primitive.Part{
		Slot:     primitive.Slot("pagination", part),
		Scope:    cx,
		Disabled: v.Disabled,
		OnPress:  onPress,
	}.Bind(out)
	if kind != base.PaginationEllipsis {
		out.PartStates = primitive.MergeStates(out.PartStates, states(out.Disabled, more))
	}
	return out
}

// states returns the part states of a button showing "disabled" while
// disabled is true, and the data states more returns.
func states(disabled func() bool, more func() []string) func() core.PartStates {
	return primitive.DataStates(func() []string {
		var data []string
		if disabled != nil && disabled() {
			data = append(data, primitive.DataDisabled)
		}
		if more != nil {
			data = append(data, more()...)
		}
		return data
	})
}

// Previous moves to the previous page. Its View defaults to RoleButton
// labelled "Previous page".
type Previous struct {
	View core.View
}

// Render implements core.Node.
func (b Previous) Render(cx *core.Scope) core.Node {
	r := use(cx, "Previous")
	return r.control(cx, b.View, base.PaginationPrevious, 0, "previous", "Previous page", nil, nil)
}

// Next moves to the next page. Its View defaults to RoleButton labelled
// "Next page".
type Next struct {
	View core.View
}

// Render implements core.Node.
func (b Next) Render(cx *core.Scope) core.Node {
	r := use(cx, "Next")
	return r.control(cx, b.View, base.PaginationNext, 0, "next", "Next page", nil, nil)
}

// First moves to the first page. Its View defaults to RoleButton labelled
// "First page".
type First struct {
	View core.View
}

// Render implements core.Node.
func (b First) Render(cx *core.Scope) core.Node {
	return use(cx, "First").control(cx, b.View, base.PaginationFirst, 0, "first", "First page", nil, nil)
}

// Last moves to the last page. Its View defaults to RoleButton labelled
// "Last page".
type Last struct {
	View core.View
}

// Render implements core.Node.
func (b Last) Render(cx *core.Scope) core.Node {
	r := use(cx, "Last")
	return r.control(cx, b.View, base.PaginationLast, 0, "last", "Last page", nil, nil)
}

// Pages renders the entries behavior.PageRange gives for the current page,
// each through Item, and re-renders them as the page or count changes.
type Pages struct {
	// Item returns the node of one entry, a Page or an Ellipsis.
	Item func(cx *core.Scope, item behavior.PageItem) core.Node
}

// Render implements core.Node.
func (l Pages) Render(cx *core.Scope) core.Node {
	r := use(cx, "Pages")
	items := func() []behavior.PageItem {
		return behavior.PageRange(r.page(), r.count(), r.siblings, r.boundaries)
	}
	key := func(it behavior.PageItem) int {
		switch {
		case !it.Ellipsis:
			return it.Page
		case it.Start:
			return -1
		}
		return -2
	}
	return core.Each(items, key, func(cx *core.Scope, item func() behavior.PageItem, _ func() int) core.Node {
		return l.Item(cx, core.Untracked(cx, item))
	})
}

// Page moves to its page when pressed. Its View defaults to RoleButton (or
// RoleLink when Root.OnNavigate is set) labelled "Page N" and reports the
// current page as selected. When moving to this page shifts the visible range,
// focus stays on this page's view.
type Page struct {
	View core.View
	// Page is the 1-based page number.
	Page int
}

// Render implements core.Node.
func (b Page) Render(cx *core.Scope) core.Node {
	r := use(cx, "Page")
	v := b.View
	ref := primitive.RefOr(v.Ref)
	v.Ref = ref
	r.pageRefs[b.Page] = ref
	cx.Cleanup(func() {
		if r.pageRefs[b.Page] == ref {
			delete(r.pageRefs, b.Page)
		}
	})
	return r.control(cx, v, base.PaginationPage, b.Page, "page", fmt.Sprintf("Page %d", b.Page), func() []string {
		if r.page() == b.Page {
			return []string{primitive.DataCurrent}
		}
		return nil
	}, func(core.PressEvent) {
		behavior.KeepFocus(r.comp.Scope(), func() *core.Ref { return r.pageRefs[b.Page] })
	})
}

// Ellipsis stands for the pages hidden in a gap. It takes no focus and is
// hidden from assistive technology.
type Ellipsis struct {
	View core.View
}

// Render implements core.Node.
func (e Ellipsis) Render(cx *core.Scope) core.Node {
	v := e.View
	v.ImportantForAccessibility = core.ImportantNoHideDescendants
	v.NoFocus = true
	return use(cx, "Ellipsis").control(cx, v, base.PaginationEllipsis, 0, "ellipsis", "", nil, nil)
}
