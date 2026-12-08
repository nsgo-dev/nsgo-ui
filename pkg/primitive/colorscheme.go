package primitive

import "github.com/nsgo-dev/nsgo/core"

// ColorSchemeValue is a color scheme: the app's choice of
// ColorSchemeSystem, ColorSchemeLight or ColorSchemeDark, or the light
// or dark one the platform shows.
type ColorSchemeValue string

const (
	// ColorSchemeSystem follows the platform's appearance.
	ColorSchemeSystem ColorSchemeValue = "system"
	// ColorSchemeLight and ColorSchemeDark are the two schemes.
	ColorSchemeLight ColorSchemeValue = "light"
	ColorSchemeDark  ColorSchemeValue = "dark"
	// ColorSchemeUnknown is the platform's scheme before the app has seen
	// it: when another part of the app forced the appearance from the
	// start.
	ColorSchemeUnknown ColorSchemeValue = ""
)

// ColorSchemeOptions configures a ColorScheme.
type ColorSchemeOptions struct {
	// Default is the choice before anything is stored; ColorSchemeSystem
	// when empty.
	Default ColorSchemeValue
	// Key is the storage entry keeping the choice, as Preference's; ""
	// keeps it in memory.
	Key string
	// OnValueChange runs before the choice changes, as Preference's.
	OnValueChange func(next ColorSchemeValue, details *Details)
	// OnSystemChange runs as the platform's appearance changes, with
	// ColorSchemeLight or ColorSchemeDark. It cannot be canceled.
	OnSystemChange func(system ColorSchemeValue)
	// Apply shows the whole app, the platform's own title bars, menus and
	// alerts included, in the scheme chosen (Scope.SetAppearance), and
	// lets it follow the platform again for ColorSchemeSystem. Without it
	// the app reads Resolved and styles itself.
	Apply bool
}

// ColorScheme is the app's light or dark choice, a Preference of
// ColorSchemeSystem, ColorSchemeLight and ColorSchemeDark that defaults
// to the system's, with the platform's appearance (System) and the
// scheme to show (Resolved): the choice, or the platform's while it is
// ColorSchemeSystem. A light or dark choice stays as the platform
// changes.
type ColorScheme struct {
	*Preference[ColorSchemeValue]
	cx     *core.Scope
	system *core.Signal[ColorSchemeValue]
}

// NewColorScheme creates a ColorScheme owned by cx.
func NewColorScheme(cx *core.Scope, opts ColorSchemeOptions) *ColorScheme {
	if opts.Default == "" {
		opts.Default = ColorSchemeSystem
	}
	c := &ColorScheme{cx: cx, system: core.NewSignal(cx, ColorSchemeUnknown)}
	// Read the platform's appearance before Apply forces one, which hides
	// it.
	cx.Effect(func() {
		env := cx.Env()
		if env.Appearance() != core.AppearanceSystem {
			return // forced: the platform's own is hidden; keep the last seen
		}
		now := ColorSchemeLight
		if env.Dark() {
			now = ColorSchemeDark
		}
		cx.Untrack(func() {
			was := c.system.Get()
			if was == now {
				return
			}
			c.system.Set(now)
			if was != ColorSchemeUnknown && opts.OnSystemChange != nil {
				opts.OnSystemChange(now)
			}
		})
	})
	c.Preference = NewPreference(cx, PreferenceOptions[ColorSchemeValue]{
		Values:        []ColorSchemeValue{ColorSchemeSystem, ColorSchemeLight, ColorSchemeDark},
		Default:       opts.Default,
		Key:           opts.Key,
		OnValueChange: opts.OnValueChange,
	})
	if opts.Apply {
		cx.Effect(func() {
			a := core.AppearanceSystem
			switch c.Get() {
			case ColorSchemeLight:
				a = core.AppearanceLight
			case ColorSchemeDark:
				a = core.AppearanceDark
			}
			cx.Untrack(func() { cx.SetAppearance(a) })
		})
	}
	return c
}

// System returns the platform's appearance, ColorSchemeLight or
// ColorSchemeDark. While the app forces one (Apply, or
// Scope.SetAppearance elsewhere) the platform's is hidden, so it is the
// last one seen, or ColorSchemeUnknown when there was none. Tracked.
func (c *ColorScheme) System() ColorSchemeValue { return c.system.Get() }

// Resolved returns the scheme to show, ColorSchemeLight or
// ColorSchemeDark: the choice, or the platform's while the choice is
// ColorSchemeSystem. Tracked.
func (c *ColorScheme) Resolved() ColorSchemeValue {
	if v := c.Get(); v != ColorSchemeSystem {
		return v
	}
	if s := c.System(); s != ColorSchemeUnknown {
		return s
	}
	if c.cx.Env().Dark() {
		return ColorSchemeDark
	}
	return ColorSchemeLight
}

// Dark reports whether the scheme to show is dark. Tracked.
func (c *ColorScheme) Dark() bool { return c.Resolved() == ColorSchemeDark }
