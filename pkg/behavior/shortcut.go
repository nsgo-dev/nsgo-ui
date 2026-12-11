package behavior

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// ShortcutGuard controls how a shortcut interacts with focused text inputs and
// interactive controls.
type ShortcutGuard uint8

const (
	// GuardNotEditing blocks the shortcut while a text input or web view has
	// focus (core.KeyNotEditing). This is the default.
	GuardNotEditing ShortcutGuard = iota
	// GuardAlways fires the shortcut even while editing text (core.KeyAlways).
	GuardAlways
	// GuardAuto yields to any focused control that handles the key itself
	// (core.KeyAuto).
	GuardAuto
)

// ShortcutOptions configures a scope-owned keyboard shortcut.
type ShortcutOptions struct {
	// Key is the shortcut chord (e.g. "mod+k", "Ctrl+Shift+P", "Escape").
	// Modifier aliases, ordering, whitespace, and casing are normalized.
	Key string
	// OnTrigger runs when the shortcut fires.
	OnTrigger func()
	// Scope restricts this shortcut to a named scope activated via
	// Shortcuts.SetScope(name, true). Empty means active in every scope.
	Scope string
	// Layer binds this shortcut to a Layer: it runs only while the layer is
	// active and stays runnable above modal layers of equal or lower order.
	Layer *Layer
	// Enabled dynamically gates whether the shortcut runs on each press.
	Enabled func() bool
	// AllowInInput overrides the default editing guard (GuardNotEditing) so
	// the shortcut fires while editing text (equivalent to GuardAlways).
	AllowInInput bool
	// Guard chooses the underlying core.KeyWhen editing/control guard.
	// Ignored when AllowInInput is true (which selects GuardAlways).
	Guard ShortcutGuard
	// Repeat fires again on held-key auto-repeats.
	Repeat bool
	// OverModals keeps the shortcut active even while a modal/blocking layer is
	// open above it.
	OverModals bool
	// YieldsToMenu yields to an enabled application menu item with the same key.
	YieldsToMenu bool
	// Description describes the shortcut for help UIs.
	Description string
	// Title and Group expose the shortcut in platform keyboard shortcut menus.
	Title func() string
	Group func() string
	// Shortcuts overrides the scope tree's Shortcuts registry when non-nil.
	Shortcuts *Shortcuts
}

// ShortcutInfo describes one currently runnable shortcut for help screens.
type ShortcutInfo struct {
	Key         string
	Label       string
	Description string
	Scope       string
}

var shortcutsKey = core.NewKey[*Shortcuts]("nsgo-ui/behavior.shortcuts", nil)

// Shortcuts manages scope-owned keyboard shortcuts for a scope tree, handling
// modifier normalization, named scopes, layer blocking, editing guards, and
// automatic cleanup.
type Shortcuts struct {
	owner     *core.Scope
	layers    *LayerStack
	version   *core.Signal[int]
	scopes    map[string]bool
	entries   []*Shortcut
	nextID    uint64
	bindScope *core.Scope
}

// NewShortcuts creates an isolated Shortcuts registry owned by cx and provides
// it to cx's subtree.
func NewShortcuts(cx *core.Scope) *Shortcuts {
	s := newShortcuts(cx, LayersOf(cx))
	shortcutsKey.Provide(cx, s)
	return s
}

// ShortcutsOf returns the Shortcuts registry active for cx's scope tree, lazily
// creating and providing one on the tree's root scope if none exists yet.
func ShortcutsOf(cx *core.Scope) *Shortcuts {
	if cx == nil {
		return nil
	}
	if s := shortcutsKey.Use(cx); s != nil {
		return s
	}
	root, _, _ := core.FrameState(cx)
	if root == nil {
		root = cx
	}
	var s *Shortcuts
	root.Run(func() {
		if existing := shortcutsKey.Use(root); existing != nil {
			s = existing
			return
		}
		s = newShortcuts(root, LayersOf(root))
		shortcutsKey.Provide(root, s)
	})
	return s
}

func newShortcuts(owner *core.Scope, layers *LayerStack) *Shortcuts {
	s := &Shortcuts{
		owner:   owner,
		layers:  layers,
		version: core.NewSignal(owner, 0),
		scopes:  map[string]bool{},
	}
	owner.Effect(func() {
		s.version.Get()
		if s.layers != nil {
			s.layers.version.Get()
		}
		s.syncBindings()
	})
	owner.Cleanup(func() {
		if s.bindScope != nil {
			bs := s.bindScope
			s.bindScope = nil
			bs.Dispose()
		}
		s.entries = nil
		clear(s.scopes)
	})
	return s
}

func (s *Shortcuts) bump() {
	if s == nil || s.owner == nil || s.owner.Disposed() {
		return
	}
	s.owner.Untrack(func() {
		s.version.Update(func(n int) int { return n + 1 })
	})
}

// SetScope enables or disables a named shortcut scope.
func (s *Shortcuts) SetScope(name string, active bool) {
	if s == nil || name == "" {
		return
	}
	if s.scopes[name] == active {
		return
	}
	if active {
		s.scopes[name] = true
	} else {
		delete(s.scopes, name)
	}
	s.bump()
}

// IsScopeActive reports whether the named shortcut scope is currently enabled.
// Tracked inside reactive computations.
func (s *Shortcuts) IsScopeActive(name string) bool {
	if s == nil {
		return false
	}
	s.version.Get()
	return s.scopes[name]
}

// Shortcut is a handle to one registered keyboard shortcut. It unregisters
// automatically when its owning *core.Scope cleans up.
type Shortcut struct {
	mgr          *Shortcuts
	cx           *core.Scope
	id           uint64
	key          string
	onTrigger    func()
	scopeName    string
	layer        *Layer
	enabled      func() bool
	guard        ShortcutGuard
	repeat       bool
	overModals   bool
	yieldsToMenu bool
	description  string
	title        func() string
	group        func() string
	unregistered bool
}

// NewShortcut registers a keyboard shortcut owned by cx on opts.Shortcuts (or
// ShortcutsOf(cx) when nil) and unregisters it automatically when cx cleans up.
func NewShortcut(cx *core.Scope, opts ShortcutOptions) *Shortcut {
	mgr := opts.Shortcuts
	if mgr == nil {
		mgr = ShortcutsOf(cx)
	}
	return mgr.Register(cx, opts)
}

// Register enrolls a keyboard shortcut owned by cx into s and unregisters it
// automatically when cx cleans up.
func (s *Shortcuts) Register(cx *core.Scope, opts ShortcutOptions) *Shortcut {
	guard := opts.Guard
	if opts.AllowInInput {
		guard = GuardAlways
	}
	norm := NormalizeShortcut(opts.Key)
	sc := &Shortcut{
		mgr:          s,
		cx:           cx,
		key:          norm,
		onTrigger:    opts.OnTrigger,
		scopeName:    opts.Scope,
		layer:        opts.Layer,
		enabled:      opts.Enabled,
		guard:        guard,
		repeat:       opts.Repeat,
		overModals:   opts.OverModals,
		yieldsToMenu: opts.YieldsToMenu,
		description:  opts.Description,
		title:        opts.Title,
		group:        opts.Group,
	}
	if s == nil || sc.key == "" {
		sc.unregistered = true
		return sc
	}
	s.nextID++
	sc.id = s.nextID
	s.entries = append(s.entries, sc)
	s.bump()
	if cx != nil {
		cx.Cleanup(sc.Unregister)
	}
	return sc
}

// Key returns the normalized shortcut string.
func (sc *Shortcut) Key() string { return sc.key }

// Label returns the platform-formatted shortcut hint (e.g. "⌘K" or "Ctrl+K").
func (sc *Shortcut) Label(cx *core.Scope) string {
	return FormatShortcut(cx, sc.key)
}

// Active reports whether this shortcut is currently structurally eligible and
// enabled to run. Tracked inside reactive computations.
func (sc *Shortcut) Active() bool {
	if sc == nil || sc.unregistered || sc.mgr == nil {
		return false
	}
	sc.mgr.version.Get()
	if sc.mgr.layers != nil {
		sc.mgr.layers.version.Get()
	}
	blocking, hasBlocking := 0, false
	if sc.mgr.layers != nil {
		blocking, hasBlocking = sc.mgr.layers.topBlockingOrderUntracked()
	}
	if _, ok := sc.mgr.entryOrder(sc, blocking, hasBlocking); !ok {
		return false
	}
	if sc.enabled != nil {
		return sc.enabled()
	}
	return true
}

// Unregister removes the shortcut immediately. Calling it more than once is a
// no-op.
func (sc *Shortcut) Unregister() {
	if sc == nil || sc.unregistered || sc.mgr == nil {
		return
	}
	sc.unregistered = true
	s := sc.mgr
	s.entries = slices.DeleteFunc(s.entries, func(item *Shortcut) bool { return item == sc })
	s.bump()
}

// List returns the shortcuts that are currently runnable, oldest first,
// formatted for cx's platform environment.
func (s *Shortcuts) List(cx *core.Scope) []ShortcutInfo {
	if s == nil {
		return nil
	}
	s.version.Get()
	blocking, hasBlocking := 0, false
	if s.layers != nil {
		blocking, hasBlocking = s.layers.TopBlockingOrder()
	}
	var out []ShortcutInfo
	for _, sc := range s.entries {
		if _, ok := s.entryOrder(sc, blocking, hasBlocking); !ok {
			continue
		}
		if sc.enabled != nil && !sc.enabled() {
			continue
		}
		out = append(out, ShortcutInfo{
			Key:         sc.key,
			Label:       FormatShortcut(cx, sc.key),
			Description: sc.description,
			Scope:       sc.scopeName,
		})
	}
	return out
}

func (s *Shortcuts) entryOrder(sc *Shortcut, blocking int, hasBlocking bool) (int, bool) {
	if sc == nil || sc.unregistered || sc.key == "" {
		return 0, false
	}
	if sc.scopeName != "" && !s.scopes[sc.scopeName] {
		return 0, false
	}
	order := 0
	if sc.layer != nil {
		if !sc.layer.activeState {
			return 0, false
		}
		if sc.layer.persistent {
			order = math.MaxInt
		} else {
			order = sc.layer.order
		}
	}
	if hasBlocking && !sc.overModals && order < blocking {
		return 0, false
	}
	return order, true
}

type shortcutCandidate struct {
	entry *Shortcut
	order int
}

func (s *Shortcuts) dispatch(normKey string, onlyAlways bool) {
	blocking, hasBlocking := 0, false
	if s.layers != nil {
		blocking, hasBlocking = s.layers.topBlockingOrderUntracked()
	}
	var cands []shortcutCandidate
	for _, sc := range s.entries {
		if sc.key != normKey {
			continue
		}
		if onlyAlways && sc.guard != GuardAlways {
			continue
		}
		order, ok := s.entryOrder(sc, blocking, hasBlocking)
		if !ok {
			continue
		}
		cands = append(cands, shortcutCandidate{entry: sc, order: order})
	}
	if len(cands) == 0 {
		return
	}
	slices.SortStableFunc(cands, func(a, b shortcutCandidate) int {
		if a.order != b.order {
			if a.order > b.order {
				return -1
			}
			return 1
		}
		if a.entry.id > b.entry.id {
			return -1
		}
		if a.entry.id < b.entry.id {
			return 1
		}
		return 0
	})
	for _, c := range cands {
		sc := c.entry
		if sc.enabled != nil {
			owner := sc.cx
			if owner == nil {
				owner = s.owner
			}
			if !core.Untracked(owner, sc.enabled) {
				continue
			}
		}
		if normKey == "escape" && s.layers != nil && s.layers.hasActiveEscapeAboveUntracked(c.order) {
			s.layers.DismissEscape()
			return
		}
		if sc.onTrigger != nil {
			sc.onTrigger()
		}
		return
	}
	if normKey == "escape" && s.layers != nil && s.layers.hasActiveEscapeAboveUntracked(-1) {
		s.layers.DismissEscape()
	}
}

func (s *Shortcuts) syncBindings() {
	if s.bindScope != nil {
		bs := s.bindScope
		s.bindScope = nil
		bs.Dispose()
	}
	if len(s.entries) == 0 || s.owner == nil || s.owner.Disposed() {
		return
	}

	blocking, hasBlocking := 0, false
	if s.layers != nil {
		blocking, hasBlocking = s.layers.topBlockingOrderUntracked()
	}

	type keyGroup struct {
		key        string
		entries    []*Shortcut
		hasAlways  bool
		hasNotEdit bool
		hasAuto    bool
		repeat     bool
		overModals bool
		yieldsMenu bool
		title      func() string
		group      func() string
	}

	var order []string
	groups := map[string]*keyGroup{}
	for _, sc := range s.entries {
		if _, ok := s.entryOrder(sc, blocking, hasBlocking); !ok {
			continue
		}
		g := groups[sc.key]
		if g == nil {
			g = &keyGroup{key: sc.key}
			groups[sc.key] = g
			order = append(order, sc.key)
		}
		g.entries = append(g.entries, sc)
		switch sc.guard {
		case GuardAlways:
			g.hasAlways = true
		case GuardAuto:
			g.hasAuto = true
		default:
			g.hasNotEdit = true
		}
		g.repeat = g.repeat || sc.repeat
		g.overModals = g.overModals || sc.overModals || sc.layer != nil
		g.yieldsMenu = g.yieldsMenu || sc.yieldsToMenu
		if sc.title != nil {
			g.title = sc.title
			g.group = sc.group
		}
	}
	if len(order) == 0 {
		return
	}

	s.owner.Run(func() {
		bs := s.owner.Child()
		bs.Run(func() {
			for _, k := range order {
				g := groups[k]
				key := g.key
				baseOpts := core.KeyOptions{
					Repeat:       g.repeat,
					OverModals:   g.overModals,
					YieldsToMenu: g.yieldsMenu,
					// The registry lives on the root scope, which shows no views:
					// only an all-surface binding fires from there.
					AllSurfaces: true,
					Title:       g.title,
					Group:       g.group,
				}
				switch {
				case g.hasAlways && (g.hasNotEdit || g.hasAuto):
					// Register KeyAlways first so text-input focus falls through to it
					// while non-editing focus hits the newer binding and ranks all candidates.
					alwaysOpts := baseOpts
					alwaysOpts.When = core.KeyAlways
					bs.OnKeyWith(key, alwaysOpts, func() { s.dispatch(key, true) })

					normalOpts := baseOpts
					normalOpts.When = core.KeyNotEditing
					if !g.hasNotEdit && g.hasAuto {
						normalOpts.When = core.KeyAuto
					}
					bs.OnKeyWith(key, normalOpts, func() { s.dispatch(key, false) })
				case g.hasAlways:
					opts := baseOpts
					opts.When = core.KeyAlways
					bs.OnKeyWith(key, opts, func() { s.dispatch(key, true) })
				case g.hasAuto && !g.hasNotEdit:
					opts := baseOpts
					opts.When = core.KeyAuto
					bs.OnKeyWith(key, opts, func() { s.dispatch(key, false) })
				default:
					opts := baseOpts
					opts.When = core.KeyNotEditing
					bs.OnKeyWith(key, opts, func() { s.dispatch(key, false) })
				}
			}
		})
		s.bindScope = bs
	})
}

// NormalizeShortcut returns a canonical shortcut string with lowercased key
// aliases and deduplicated modifiers ordered as mod, ctrl, alt, shift, meta.
// Common aliases are normalized: cmd/command/super/win -> meta, control -> ctrl,
// opt/option -> alt, return -> enter, esc -> escape, del -> delete,
// spacebar -> space, arrow{up,down,left,right} -> {up,down,left,right}.
func NormalizeShortcut(keys string) string {
	if keys == " " {
		return "space"
	}
	trimmed := strings.TrimSpace(keys)
	if trimmed == "" {
		return ""
	}
	if trimmed == "+" {
		return "+"
	}

	var tokens []string
	raw := strings.ToLower(trimmed)
	for len(raw) > 0 {
		raw = strings.TrimLeft(raw, " \t")
		if raw == "" {
			break
		}
		if raw == "+" {
			tokens = append(tokens, "+")
			break
		}
		idx := strings.IndexByte(raw, '+')
		if idx < 0 {
			tokens = append(tokens, strings.TrimSpace(raw))
			break
		}
		tok := strings.TrimSpace(raw[:idx])
		if tok != "" {
			tokens = append(tokens, tok)
		}
		raw = raw[idx+1:]
		if strings.TrimSpace(raw) == "+" {
			tokens = append(tokens, "+")
			break
		}
	}
	if len(tokens) == 0 {
		return ""
	}

	key := normalizeKeyName(tokens[len(tokens)-1])
	if key == "" {
		return ""
	}

	modAlias := map[string]string{
		"mod":     "mod",
		"ctrl":    "ctrl",
		"control": "ctrl",
		"alt":     "alt",
		"opt":     "alt",
		"option":  "alt",
		"shift":   "shift",
		"meta":    "meta",
		"cmd":     "meta",
		"command": "meta",
		"super":   "meta",
		"win":     "meta",
	}
	seen := map[string]bool{}
	for _, tok := range tokens[:len(tokens)-1] {
		if m, ok := modAlias[tok]; ok {
			seen[m] = true
		}
	}
	var out []string
	for _, m := range []string{"mod", "ctrl", "alt", "shift", "meta"} {
		if seen[m] {
			out = append(out, m)
		}
	}
	out = append(out, key)
	return strings.Join(out, "+")
}

func normalizeKeyName(name string) string {
	switch name {
	case "return":
		return "enter"
	case "esc":
		return "escape"
	case "del":
		return "delete"
	case "spacebar", " ":
		return "space"
	case "plus":
		return "+"
	case "arrowup":
		return "up"
	case "arrowdown":
		return "down"
	case "arrowleft":
		return "left"
	case "arrowright":
		return "right"
	default:
		return name
	}
}

// FormatShortcut formats keys as a platform-appropriate keyboard hint (for example "⌘K" on Apple platforms and "Ctrl+K" elsewhere), with named keys such as "space" localized in the app's language. It tracks cx's environment, so a label rendered from it follows a change of platform, keyboard or language.
func FormatShortcut(cx *core.Scope, keys string) string {
	norm := NormalizeShortcut(keys)
	if norm == "" {
		return ""
	}
	if cx != nil {
		env := cx.Env()
		return core.KeyLabel(norm, env.OS(), env.AppleKeys(), env.Language())
	}
	return core.KeyLabel(norm, core.OSLinux, false, "")
}
