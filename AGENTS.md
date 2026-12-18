# nsgo-ui

An NSGo port of [Vercel's UI SDK](https://github.com/vercel-labs/ui): headless UI components, interaction primitives, an in-process semantic agent bridge, and contract testing helpers. Read [ARCHITECTURE.md](ARCHITECTURE.md) before coding.

## Principles

- Build only on NSGo's public APIs (`core`, `i18n`, `automation`, `nsgotest`, and `nsgo/ui` in `pkg/nsgoui`). Never import `nsgo/base` in non-test code or add third-party runtime dependencies.
- Accept caller elements as named fields (such as `View core.View`) on component parts; never embed `core.View`.
- Keep closed content mounted by default (unless `Lazy: true`) so `agent.Bridge` can reveal and operate hidden controls.
- Follow the styling contract (`data-slot`, `primitive.Data*` states, `primitive.Vars` signals) and keep custom components consistent with `pkg/behavior` and `pkg/primitive`.
- Update `skills/nsgo-ui/` and its executable tests in `internal/skilldocs` whenever basic usage, conventions, or packaging change.

## Working with the user

- Confirm with the user before breaking public APIs, changing module dependencies, or publishing a release.
- Never commit, tag, or push unless explicitly requested. An explicit request to publish a named version covers the release commit, tag, and pushes; requests to prepare a release, edit documents, or record release rules do not.
- Keep changes inside this repository. If a fix belongs in `nsgo` core or another repository, propose a cross-repo change instead of adding workarounds.

## Verification

- Run the commands in [README.md](README.md#development) (`go tool nsgo check` and `go tool nsgo test ./...`) and ensure they pass.
- Add `pkg/contract` tests (`CheckPattern`, `CheckRTL` for horizontal controls, and `CheckAgentReady`) for new or changed components, and keep `TestSnippetsMatchSkill` passing.

## Documentation

- Update a document only when a fact its reader needs changes.
- Avoid secondary labels and descriptions that restate a heading or value; let the layout explain.
- Write only what code and comments cannot show: purpose, boundaries, and reasons, not names, fields, defaults, or step-by-step behavior.
- Keep each document within its budget (`README.md` and `docs/readme/README.zh-CN.md` 16 KiB, `ARCHITECTURE.md` 12 KiB, `AGENTS.md` 4 KiB); check its size after editing and trim before handing off when over budget.
- Record completed user-visible outcomes as one-sentence bullets (at most 120 characters, user impact only) crediting each pull request's author (`(#12 by @alice)`) in kebab-case `changelog.d/` fragments under Keep a Changelog `###` headings, never directly in `CHANGELOG.md`.
- Integrate `changelog.d/` into `CHANGELOG.md` at release time and remove the published section once its GitHub Release is live.
- Do not write or maintain roadmap files in the repository; track planned work and gaps in GitHub Issues.
- Repair documents you touch instead of only appending to them.
- Keep `README.md` at the root and its translations under `docs/readme/` equivalent; all other documents and code comments are English.
- Keep documentation on the code branch and reconcile it during merges.
