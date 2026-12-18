# Changelog fragments

Add one kebab-case `.md` file per pull request or task with a user-visible change (for example, `changelog.d/add-color-picker.md`). Do not edit `CHANGELOG.md` directly outside a release.

```markdown
### Added

- Add `pkg/colorpicker` for 2D gamut selection and swatch palettes. (#42 by @alice)
```

## Rules

- Use only Keep a Changelog `###` headings: `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, or `Security`.
- Write one sentence per single-line `- ` bullet (at most 120 characters before references), starting with a verb.
- End bullets with issue or pull request numbers and author credits when applicable, such as `(#12 by @alice)`.
- Prefix breaking changes with `Breaking:` under `### Changed` or `### Removed`.
- Record only user-visible outcomes; omit refactors, tests, tooling, docs, and internal changes.
- Record an NSGo upgrade consumers must match as the required version alone.
