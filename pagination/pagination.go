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
// Root registers a "pagination" component with the active agent.Bridge
// exposing "page" and "count" with the "setPage" (a page number), "next"
// and "previous" actions.
package pagination

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type rootCtx struct {
	comp                 *primitive.Component
	state                *primitive.State[int]
	count                func() int
	siblings, boundaries int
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
	// Controller, when set, reads and sets the page from outside.
	Controller *primitive.StateController[int]
	// Count returns the number of pages, at least 1; nil is 1.
	// behavior.PageCount turns an item total into one.
	Count func() int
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
	r := &rootCtx{siblings: orOne(p.Siblings), boundaries: orOne(p.Boundaries)}
	r.count = func() int {
		if p.Count == nil {
			return 1
		}
		return max(p.Count(), 1)
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "pagination",
		Label:     label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleNavigation,
		Disabled:  v.Disabled,
	})
	r.state = primitive.NewState(cx, primitive.StateOptions[int]{
		Value:    p.Page,
		Default:  max(p.DefaultPage, 1),
		Disabled: r.comp.Disabled,
		OnChange: p.OnPageChange,
		OnCommit: p.OnPageCommit,
	})
	p.Controller.Attach(cx, r.state)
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
	rootKey.Provide(cx, r)
	return r.comp.Root(v)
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

// step binds a button moving to the page target returns, disabled while
// target gives the current page.
func (r *rootCtx) step(v core.View, label string, target func() int) core.View {
	return primitive.Part{
		Scope:    r.comp.Scope(),
		Role:     core.RoleButton,
		Label:    label,
		Disabled: primitive.Any(r.comp.Disabled, func() bool { return target() == r.page() }),
		OnPress: func(core.PressEvent) {
			r.goTo(core.Untracked(r.comp.Scope(), target), behavior.ReasonItemPress)
		},
	}.Bind(v)
}

// Previous moves to the previous page. Its View defaults to RoleButton
// labelled "Previous page".
type Previous struct {
	View core.View
}

// Render implements core.Node.
func (b Previous) Render(cx *core.Scope) core.Node {
	r := use(cx, "Previous")
	return r.step(b.View, "Previous page", func() int { return max(r.page()-1, 1) })
}

// Next moves to the next page. Its View defaults to RoleButton labelled
// "Next page".
type Next struct {
	View core.View
}

// Render implements core.Node.
func (b Next) Render(cx *core.Scope) core.Node {
	r := use(cx, "Next")
	return r.step(b.View, "Next page", func() int { return min(r.page()+1, r.count()) })
}

// First moves to the first page. Its View defaults to RoleButton labelled
// "First page".
type First struct {
	View core.View
}

// Render implements core.Node.
func (b First) Render(cx *core.Scope) core.Node {
	return use(cx, "First").step(b.View, "First page", func() int { return 1 })
}

// Last moves to the last page. Its View defaults to RoleButton labelled
// "Last page".
type Last struct {
	View core.View
}

// Render implements core.Node.
func (b Last) Render(cx *core.Scope) core.Node {
	r := use(cx, "Last")
	return r.step(b.View, "Last page", r.count)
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

// Page moves to its page when pressed. Its View defaults to RoleButton
// labelled "Page N" and reports the current page as selected.
type Page struct {
	View core.View
	// Page is the 1-based page number.
	Page int
}

// Render implements core.Node.
func (b Page) Render(cx *core.Scope) core.Node {
	r := use(cx, "Page")
	return primitive.Part{
		Scope:    cx,
		Role:     core.RoleButton,
		Label:    fmt.Sprintf("Page %d", b.Page),
		Selected: func() bool { return r.page() == b.Page },
		Disabled: r.comp.Disabled,
		OnPress:  func(core.PressEvent) { r.goTo(b.Page, behavior.ReasonItemPress) },
	}.Bind(b.View)
}

// Ellipsis stands for the pages hidden in a gap. It takes no focus and is
// hidden from assistive technology.
type Ellipsis struct {
	View core.View
}

// Render implements core.Node.
func (e Ellipsis) Render(*core.Scope) core.Node {
	v := e.View
	v.ImportantForAccessibility = core.ImportantNoHideDescendants
	return primitive.Part{NoFocus: true, Hidden: func() bool { return true }}.Bind(v)
}
