package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestNormalizeAndFormatShortcut(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"mod+k", "mod+k"},
		{"Shift + Ctrl + P", "ctrl+shift+p"},
		{"Command+Option+Return", "alt+meta+enter"},
		{"cmd + super + win + ctrl + control + k", "ctrl+meta+k"},
		{"ESC", "escape"},
		{"Del", "delete"},
		{"Spacebar", "space"},
		{" ", "space"},
		{"Alt+ArrowLeft", "alt+left"},
		{"mod++", "mod++"},
		{"+", "+"},
		{"   ", ""},
	}
	for _, tc := range cases {
		if got := behavior.NormalizeShortcut(tc.in); got != tc.want {
			t.Errorf("NormalizeShortcut(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	macRoot := core.NewRoot(core.RootOptions{})
	defer macRoot.Dispose()
	if got := behavior.FormatShortcut(nil, "Ctrl+Shift+K"); got != "Ctrl+Shift+K" {
		t.Fatalf("FormatShortcut(nil, Ctrl+Shift+K) = %q, want Ctrl+Shift+K", got)
	}

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		if got := behavior.FormatShortcut(cx, "mod+k"); got != "⌘K" {
			t.Errorf("macOS FormatShortcut(mod+k) = %q, want ⌘K", got)
		}
		return core.Text{Content: "ok"}
	}, desktopEnv)
	_ = app
}

// A shortcut's label follows the platform: Command glyphs on Apple
// platforms, Ctrl and plus signs elsewhere.
func TestShortcutLabelPerPlatform(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		sc := behavior.NewShortcut(cx, behavior.ShortcutOptions{Key: "mod+shift+p", OnTrigger: func() {}})
		return core.Text{TestID: "hint", ContentFunc: func() string { return sc.Label(cx) }}
	}, contract.Desktop)
	hint := func() string { return app.Find("id:hint").Text }
	if got := hint(); got != "⇧⌘P" {
		t.Fatalf("Apple label = %q, want ⇧⌘P", got)
	}
	contract.SetPlatform(app, contract.PlatformOther)
	if got := hint(); got != "Ctrl+Shift+P" {
		t.Fatalf("other label = %q, want Ctrl+Shift+P", got)
	}
	contract.SetPlatform(app, contract.PlatformApple)
	if got := hint(); got != "⇧⌘P" {
		t.Fatalf("label back on Apple = %q, want ⇧⌘P", got)
	}
}

func TestShortcutScopeLifetimeAndEditingGuards(t *testing.T) {
	var (
		mounted     *core.Signal[bool]
		hitsNormal  int
		hitsAlways  int
		hitsScoped  int
		enabledFlag bool
		hitsEnabled int
		mgr         *behavior.Shortcuts
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		mgr = behavior.ShortcutsOf(cx)
		mounted = core.NewSignal(cx, true)

		// Default guard is GuardNotEditing (core.KeyNotEditing).
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:         "J",
			Description: "Next item",
			OnTrigger:   func() { hitsNormal++ },
		})

		// Opt-in override fires even while editing text.
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:          "Mod+K",
			AllowInInput: true,
			Description:  "Command palette",
			OnTrigger:    func() { hitsAlways++ },
		})

		// Dynamic Enabled predicate (plain Go variable).
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:       "g",
			Enabled:   func() bool { return enabledFlag },
			OnTrigger: func() { hitsEnabled++ },
		})

		return core.View{
			Children: []core.Node{
				core.Input{
					TestID: "editor",
				},
				core.View{
					Role:     core.RoleButton,
					TestID:   "other",
					OnPress:  func(core.PressEvent) {},
					Children: []core.Node{core.Text{Content: "Other"}},
				},
				core.Show{
					When: mounted.Get,
					Then: func(cx *core.Scope) core.Node {
						behavior.NewShortcut(cx, behavior.ShortcutOptions{
							Key:         "Shift + Mod + P",
							Scope:       "editor-mode",
							Description: "Scoped command",
							OnTrigger:   func() { hitsScoped++ },
						})
						return core.Text{Content: "Mounted"}
					},
				},
			},
		}
	}, desktopEnv)

	// Outside text input: default shortcut fires.
	app.Key("j")
	if hitsNormal != 1 {
		t.Fatalf("hitsNormal = %d, want 1", hitsNormal)
	}

	// Dynamic Enabled predicate blocks until true.
	app.Key("g")
	if hitsEnabled != 0 {
		t.Fatalf("disabled shortcut fired: hitsEnabled=%d", hitsEnabled)
	}
	enabledFlag = true
	app.Key("g")
	if hitsEnabled != 1 {
		t.Fatalf("enabled shortcut did not fire: hitsEnabled=%d", hitsEnabled)
	}

	// Focus text input: GuardNotEditing ("j") is blocked, AllowInInput ("mod+k") fires.
	app.Focus("id:editor")
	app.Key("j")
	app.Key("mod+k")
	if hitsNormal != 1 {
		t.Fatalf("GuardNotEditing should not fire in input: hitsNormal=%d, want 1", hitsNormal)
	}
	if hitsAlways != 1 {
		t.Fatalf("AllowInInput should fire in input: hitsAlways=%d, want 1", hitsAlways)
	}

	// Named scope must be activated before scoped shortcut runs.
	app.Focus("id:other")
	app.Post(func() { mgr.SetScope("editor-mode", false) })
	app.Settle()
	app.Key("mod+shift+p")
	if hitsScoped != 0 {
		t.Fatalf("inactive named scope fired: hitsScoped=%d", hitsScoped)
	}
	app.Post(func() { mgr.SetScope("editor-mode", true) })
	app.Settle()
	if !mgr.IsScopeActive("editor-mode") {
		t.Fatal("expected editor-mode scope active")
	}
	app.Key("mod+shift+p")
	if hitsScoped != 1 {
		t.Fatalf("active named scope did not fire: hitsScoped=%d", hitsScoped)
	}

	// Unmounting the scope cleans up the shortcut cleanly.
	app.Post(func() { mounted.Set(false) })
	app.Settle()
	app.Key("mod+shift+p")
	if hitsScoped != 1 {
		t.Fatalf("unmounted shortcut still fired: hitsScoped=%d", hitsScoped)
	}
}

func TestShortcutLayerBlockingAndPriority(t *testing.T) {
	var (
		modalOpen  *core.Signal[bool]
		pageEsc    int
		modalEsc   int
		pageSave   int
		modalSave  int
		toastKey   int
		overKey    int
		overrideOn bool
		order      []string
		mgr        *behavior.Shortcuts
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		mgr = behavior.ShortcutsOf(cx)
		modalOpen = core.NewSignal(cx, false)

		toastLayer := behavior.NewPersistentLayer(cx)
		modalLayer := behavior.NewLayer(cx, behavior.LayerOptions{
			Active:   modalOpen.Get,
			Modal:    true,
			OnEscape: func() { modalEsc++; modalOpen.Set(false) },
		})

		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:         "mod+s",
			Description: "Page save",
			OnTrigger:   func() { pageSave++; order = append(order, "page-save") },
		})
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:       "mod+s",
			Enabled:   func() bool { return overrideOn },
			OnTrigger: func() { order = append(order, "override-save") },
		})
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:         "mod+s",
			Layer:       modalLayer,
			Description: "Modal save",
			OnTrigger:   func() { modalSave++; order = append(order, "modal-save") },
		})
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:         "mod+u",
			Layer:       toastLayer,
			Description: "Undo toast",
			OnTrigger:   func() { toastKey++ },
		})
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:        "mod+0",
			OverModals: true,
			OnTrigger:  func() { overKey++ },
		})
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:       "escape",
			OnTrigger: func() { pageEsc++ },
		})

		return core.Text{Content: "Workspace"}
	}, desktopEnv)

	// No modal: page save runs (override is disabled so fallback to older page save works).
	app.Key("mod+s")
	if pageSave != 1 {
		t.Fatalf("pageSave = %d, want 1", pageSave)
	}
	overrideOn = true
	app.Key("mod+s")
	if !slices.Equal(order, []string{"page-save", "override-save"}) {
		t.Fatalf("order = %v, want [page-save override-save]", order)
	}
	overrideOn = false

	// Page escape runs when no layer is open.
	app.Key("escape")
	if pageEsc != 1 {
		t.Fatalf("pageEsc = %d, want 1", pageEsc)
	}

	// Open modal layer: page shortcuts pause; modal layer, persistent layer, and OverModals still run.
	app.Post(func() { modalOpen.Set(true) })
	app.Settle()

	list := mgr.List(nil)
	var keys []string
	for _, info := range list {
		keys = append(keys, info.Key)
	}
	if slices.Contains(keys, "escape") {
		t.Fatalf("page escape should be paused while modal is open: list=%v", keys)
	}

	app.Key("mod+s")
	app.Key("mod+u")
	app.Key("mod+0")
	if modalSave != 1 || pageSave != 1 || toastKey != 1 || overKey != 1 {
		t.Fatalf("during modal: modalSave=%d pageSave=%d toastKey=%d overKey=%d", modalSave, pageSave, toastKey, overKey)
	}

	// Escape closes modal layer instead of running page escape shortcut.
	app.Key("escape")
	if modalEsc != 1 || pageEsc != 1 || modalOpen.Get() {
		t.Fatalf("modal escape: modalEsc=%d pageEsc=%d modalOpen=%v", modalEsc, pageEsc, modalOpen.Get())
	}

	// After modal closes, page save and page escape resume.
	app.Key("mod+s")
	app.Key("escape")
	if pageSave != 2 || pageEsc != 2 {
		t.Fatalf("after modal closed: pageSave=%d pageEsc=%d, want 2/2", pageSave, pageEsc)
	}
}
