### Changed

- Breaking: Require NSGo 0.8.0 and Go 1.27.5. (#171, #172, #179 by @houko, @oneo-me)
- Localize named keys such as "space" in `behavior.FormatShortcut` labels in the app's language. (#171 by @houko)

### Fixed

- Keep the caret in place when a controlled `input.Root` or `textarea.Root` rewrites the typed text. (#171 by @houko)
- Keep the `imagecropper` R key rotating on Cyrillic, Hebrew and other non-Latin keyboard layouts. (#179 by @oneo-me)
