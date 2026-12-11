### Changed

- Breaking: require NSGo v0.6.0 and Go 1.27.5. (by @houko)
- Localize named keys such as "space" in `behavior.FormatShortcut` labels in the app's language. (by @houko)

### Fixed

- Keep the caret where an edit left it when a controlled `input.Root` or `textarea.Root` rewrites the typed text, such as upper-casing it, instead of moving it back. (by @houko)
