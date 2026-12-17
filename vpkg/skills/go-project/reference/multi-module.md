# Multi-module mechanics

A multi-module repository holds several Go modules with one `go.work`.
This file covers how the modules work together: path translation, helper copies, `go.work`, the library requirement, and the release order.
Read it before scaffolding, editing, or releasing a multi-module repository.
The directory tree lives in [layout.md › Multi-module layout](layout.md#multi-module-layout).

## Contents

- [Path mapping in a multi-module repository](#path-mapping-in-a-multi-module-repository)
- [Helpers per module](#helpers-per-module)
- [`go.work` and dependency resolution](#gowork-and-dependency-resolution)
- [Requiring the library module](#requiring-the-library-module)
- [Release order](#release-order)
- [Adding more modules](#adding-more-modules)
- [Anti-patterns](#anti-patterns)

## Path mapping in a multi-module repository

The shared references (configuration, config source, user dirs, versioning, workflows) and the cobra templates use single-module paths.
Translate them with this table:

| Single-module path or placeholder | Multi-module location |
| --- | --- |
| `<name-without-separator>/` (service package) | `<name>lib/` module root, `package <name>lib` |
| `<name-without-separator>/config.go` | `<name>lib/config.go` |
| `<name-without-separator>/cli/` | `<name>cli/cli/` |
| `cmd/<name>/...` | `<name>cli/cmd/<name>/...` |
| `pkg/<pkgname>/`, `api/` | inside `<name>lib/` |
| `internal/...` | the same path in the module whose code imports it |
| `{{MODULE}}/{{NAME}}` import | `<base>/<name>lib` |
| `{{MODULE}}/{{NAME}}/cli` import | `<base>/<name>cli/cli` |
| `{{MODULE}}/cmd/{{NAME}}/commands` import | `<base>/<name>cli/cmd/<name>/commands` |
| `{{MODULE}}/internal/...` import | `<base>/<name>lib/internal/...` or `<base>/<name>cli/internal/...`, matching the importing file's module |
| `version.go` at the module root | `<name>lib/version.go` (`Version()` only) and `<name>cli/version.go` (`package <name>cli`) |
| `root "{{MODULE}}"` import | `root "<base>/<name>cli"` from the CLI module |
| `justfile` at the module root | `justfile` at the repository root |
| `package {{NAME}}`, `{{NAME}}.LoadConfig` | `package <name>lib`, `<name>lib.LoadConfig` |

These keep the verbatim project name in both layouts: `defaultConfigDir`, `EnvPrefix`, the `{{NAME_UPPER}}_CONF` variable, the cobra `Use:` string, and the `/<name>` user-dir suffix.

## Helpers per module

Go's `internal/` rule stops at module boundaries.
The CLI module cannot import `<name>lib/internal/...`, and the library module cannot import `<name>cli/internal/...`.
Each module therefore carries its own copy of the helpers it uses.

Run `copy_helper.sh` once per module, passing that module's root:

- CLI module: `copy_helper.sh <repo>/<name>cli --cmdsignals-full` (cobra interface) copies `cmdsignals`, `cobralogger`, `libver`, `userdir`, and `versioninfo`.
  A std CLI module uses `--only stdlogger,...` instead.
  Write `internal/templateutil` there by hand with the config subcommand.
- Library module: `copy_helper.sh <repo>/<name>lib --only libver,userdir`.
  Drop `userdir` from the list when the service resolves no per-user directory.
- Never copy a logger helper into the library module.
  `cobralogger` imports `github.com/spf13/cobra`, and `go mod tidy` would add cobra to the library's `go.mod`.
  Logger configuration belongs to the binary.
  When library code logs at the trace or fatal level, declare the two levels in `<name>lib/internal/loglevel/loglevel.go`:
  `LevelTrace = slog.Level(-8)` and `LevelFatal = slog.Level(12)`.
  The logger helper in the CLI module uses the same numeric values.

Each module owns its `internal/zzscaffolding/libver/libver.go`, its root `version.go`, and its own version.
See [versioning.md › Multi-module versions](versioning.md#multi-module-versions).

## `go.work` and dependency resolution

- Commit a `go.work` at the repository root that lists every module (`go work init ./<name>lib ./<name>cli`).
  - `go work init` writes the running toolchain's version into the `go` line. Align it with the modules: `go work edit -go=<go version of go.mod>`.
  - Inside the workspace, the CLI module compiles against the library module's working tree, so cross-module changes build and test together before any release.
- Never add `replace` directives to a module's `go.mod`.
  `go install <base>/<name>cli/cmd/<name>@<version>` refuses a module whose `go.mod` holds a `replace`.
- `go install ...@<version>` ignores `go.work`, so a published CLI module resolves the library from its `require` line alone.
- `go vet ./...` and `go test ./...` run inside one module.
  From the repository root, `./...` matches no package; list the modules instead (`go vet ./<name>lib/... ./<name>cli/...`).

## Requiring the library module

The CLI module `require`s a real tagged version of the library module.

Even in workspace mode the go command fetches the `go.mod` of every required version.
A placeholder such as `require <base>/<name>lib v0.0.0` therefore breaks `go build` inside the workspace.

Before the library module has its first tag:

- Leave the library out of the CLI module's `go.mod`.
- `go build`, `go vet`, and `go test` succeed in workspace mode.
- `go mod tidy` in the CLI module fails with `cannot find module providing package <base>/<name>lib`.
- Run `go mod tidy -e` instead. It records every other dependency and leaves the library unrequired.
  `-e` hides every error, so read its output and accept only the library-resolution error.
- `GOWORK=off go build ./...` fails until the requirement exists. The first `just tag-release` adds the requirement before it releases the CLI module.

The [release tasks](#release-order) run these steps after they tag and push the library module:

1. In the CLI module: `go get <base>/<name>lib@<name>lib-version` (the bare `vX.Y.Z` of the tag).
2. `go mod tidy` succeeds without `-e`, as long as the CLI imports only library packages that the required tag contains.
3. Before releasing the CLI module, check it against the tagged library: `GOWORK=off go build ./... && GOWORK=off go test ./...`.
   A CLI change that relies on unreleased library code passes in the workspace and fails here.

The same tidy failure returns whenever the CLI imports a library package that the required tag lacks.
Tidy reports `module <base>/<name>lib@latest found (vX.Y.Z), but does not contain package ...`.
Use `go mod tidy -e` with the same output check until the next release task tags the library and bumps the requirement.
A new function in an existing package does not trigger this. Tidy only resolves packages.

## Release order

Run the release tasks from the repository root: `just tag-release`, `just tag-rc`, or `just tag-experimental`.
One run releases every module listed in the `modules` variable of the `justfile`, in that order, with prefixed tags (`<name>lib/v0.2.0`, `<name>cli/v0.2.0`).
The recipe lives in [versioning.md › Multi-module block](versioning.md#multi-module-block).

With the default `modules := "<name>lib <name>cli"`, the recipe:

1. Releases the library module with `kama bump-libver`, which tags and pushes it.
2. In the CLI module, runs `go get <base>/<name>lib@<new version>` and `go mod tidy`.
3. Checks the CLI module against the tagged library: `GOWORK=off go build ./...` and `GOWORK=off go test ./...`.
4. Commits `go.mod` and `go.sum` alone as `📦(<name>cli): pin <name>lib at <new version>`, when they changed.
5. Releases the CLI module. Its push carries the pin commit.

The first release of a repository works the same way.
The CLI module has no library requirement yet, and step 2 adds it.

When the CLI check fails, the library module is already tagged and pushed.
Do not run the release task again, because it would release the library module again.
Fix the CLI module, run steps 2–4 by hand, then release the CLI module alone: `just bump-libver --release <name>cli`.
Use the `bump-libver` flags that match the failed task (`--target rc` for `tag-rc`, `--target prerelease` for `tag-experimental`).

See [versioning.md › Submodule tags](versioning.md#submodule-tags) for how `kama bump-libver` handles prefixes.

## Adding more modules

Split off another module only when a part's dependencies or release cadence differ from its neighbours.

- Examples: generated RPC code with its own toolchain dependencies, or a heavy optional integration (a cloud SDK, a database driver) that most consumers do not need.
- Each new module gets its own `go.mod`, its own entry in `go.work`, its own `internal/`, and its own prefixed tags.
- Ask the user before splitting. Do not split speculatively.

## Anti-patterns

- **`replace` directives in a module's `go.mod`.** They break `go install <module>/cmd/<name>@<version>`. Use the committed `go.work`.
- **A placeholder `require <base>/<name>lib v0.0.0` in the CLI module.** The go command fetches the required version's `go.mod` even in workspace mode, so the placeholder breaks the build. See [Requiring the library module](#requiring-the-library-module).
- **Copying a logger helper into the library module.** `cobralogger` imports cobra. See [Helpers per module](#helpers-per-module).
- **Importing another module's `internal/` package.** Go rejects it. Copy the helper into each module that needs it.
- **Running the validation chain only at the repository root.** `./...` stops at module boundaries. Run it in every touched module.
- **Splitting modules speculatively.** Split only for different dependencies or release cadence, and ask first.
- **Releasing the modules one by one with `just bump-libver`.** The hand-run chain skips or misorders the pin step. Run `just tag-release`, which releases the library, pins it, then releases the CLI.
