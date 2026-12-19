---
name: go-project
description: "Holds the general preferences for Go projects: libraries, services, and command-line tools. Decides the module layout (single module, or a multi-module mono-repo), package placement and naming, the service package and its method options, layered configuration, per-user directories, wrappers around external commands (internal/commwrap), versioning, and release tags. For projects with a binary it also decides the CLI interface (standard-library flag, or spf13/cobra with a commands/ tree). Use when creating, scaffolding, restructuring, or editing any Go project: adding a package or a module, placing a file, splitting a repository into Go modules, wiring config or user dirs, wrapping or calling an external command from Go code, releasing a version, or editing anything under ./cmd such as subcommands and flags. Trigger phrases: 'new go project', 'scaffold go', 'go project layout', 'add a package', 'split into modules', 'scaffold cli', 'add subcommand', 'add flag to a command', 'edit cmd/', 'wrap a command'."
---

# Go project preferences

This skill applies to every Go project: a library, a service, or a command-line tool.
Every task starts with the pre-flight checks below.
They fix the **Layout** (how the repository splits into Go modules) and, for a project with a binary, the **CLI interface** (how the command line is built).
A project without a binary skips the CLI interface and follows the Layout and the shared references alone.
Read only the reference files the task needs.

## Reference files

- [reference/layout.md](reference/layout.md): single-module and multi-module layouts, main vs utility entry points, external command wrappers (`internal/commwrap/`), `api/`, package naming, service method options, framework-neutral anti-patterns.
- [reference/multi-module.md](reference/multi-module.md): multi-module mechanics. The path mapping from single-module paths, helpers per module, `go.work`, requiring the library module, release order, and multi-module anti-patterns.
- [reference/commwrap.md](reference/commwrap.md): external command wrappers under `internal/commwrap/<command-name>cli/`. The package layout, the copied help text, option structs, the `Checked against` version line, `Added in` comments, and the re-scaffold procedure for a newer command version.
  Read it before running an external command from Go code.
- [reference/cli-std.md](reference/cli-std.md): the `std` interface. The `main.go` template, its file order, flags, splitting, and optional pieces.
- [reference/cli-cobra.md](reference/cli-cobra.md): the `cobra` interface. Layout classification, design rules, signal diversion, cobra anti-patterns.
- [reference/cobra-edit-operations.md](reference/cobra-edit-operations.md): cobra edit operations. The files and identifiers to touch when adding, renaming, moving, or removing a subcommand or a flag, plus command metadata and completion.
- [reference/cobra-naming.md](reference/cobra-naming.md): cobra command naming. File, wrapper-function, and run-function names for flat, nested, and subdirectory-nested subcommands, build-constraint suffix collisions, `zz_` files, and naming anti-patterns.
- [reference/cobra-command-templates.md](reference/cobra-command-templates.md): cobra code templates (`main.go`, `zz_root.go`, leaves, groups, `version`, `config`, `go.mod`).
- [reference/logging.md](reference/logging.md): mandatory logging for both CLI interfaces. The log flags and env vars, the `cobralogger` / `stdlogger` helpers, the project-owned factory templates (`zz_logger.go`, `zzlogger.go`), and the error path.
- [reference/workflows.md](reference/workflows.md): the scaffold procedure per Layout and CLI interface, the new-entry-point procedure, and the helper catalog.
- [reference/configuration.md](reference/configuration.md): the configuration model (layers, `PartialConfig.Apply`, file format, path resolution, flag overlay) and configuration anti-patterns.
- [reference/config-rendering.md](reference/config-rendering.md): config rendering. The `RenderConfig` source in `<name-without-separator>/cli/config.go` and the shared `internal/templateutil` func map.
- [reference/config-source.md](reference/config-source.md): the `<name-without-separator>/config.go` source template.
- [reference/user-dirs.md](reference/user-dirs.md): per-user cache / data / state / runtime directories and the `internal/zzscaffolding/userdir` helper.
  Read it before writing any per-user file that is not the config file.
- [reference/versioning.md](reference/versioning.md): `internal/zzscaffolding/libver`, the module-root `version.go`, `internal/zzscaffolding/versioninfo`, text / JSON version output, the `kama ver` release flow (`kama ver ls`, `kama ver bump`) with its `just` tasks, and per-module tags.

## Pre-flight checks

Run these before any edit, in order.

1. **Mode detection.** List every `go.mod` under the repository root (skip `vendor/` and `testdata/`).
   - No `go.mod` and no Go source → **Scaffold mode**.
     Skip the remaining checks and follow [Scaffold a new project](reference/workflows.md#scaffold-a-new-project).
   - Otherwise → **Edit mode**. Continue.
2. **Entry point detection.** Look for `package main` files in every module.
   - A populated `cmd/` holds them → the project has binaries. Run every check below.
   - No `package main` file exists → the project is a **library-only project**.
     Skip checks 4 and 5. The CLI interface rules do not apply.
     When the task adds the first binary, choose the CLI interface as in scaffold mode and follow [New entry point](reference/workflows.md#new-entry-point-second-binary).
   - A `package main` file sits outside `cmd/` (for example `main.go` at the module root) → **stop and ask the user**.
     The project keeps its entry point in a non-canonical place, and writing `cmd/<name>/` would add a second one beside it.
3. **Layout detection.**
   - One `go.mod` and no `go.work` → **single-module**.
   - Several `go.mod` files, or a `go.work` → **multi-module**.
     The module holding `cmd/` is the CLI module.
     The module it imports for the service package is the library module.
     When the roles are unclear, stop and ask the user.
   - An existing layout is valid as is. Mirror it and never migrate between layouts unprompted.
4. **CLI interface detection**, per binary under `cmd/`.
   - `github.com/spf13/cobra` in the CLI module's `go.mod` or imports → **cobra**.
   - Only the standard library parses the command line (`flag`, `os.Args`) → **std**.
   - Another CLI framework (urfave/cli, kong, kingpin, ...) → **stop and ask the user**.
     This skill has no rules for it.
5. **Cobra layout classification** (cobra only).
   Paths are relative to the CLI module root.
   - **Canonical**: `cmd/<name>/main.go`, `cmd/<name>/commands/`, and `internal/zzscaffolding/cmdsignals/` exist → proceed.
   - **Close variant**: helpers sit elsewhere, the service package sits at legacy `pkg/<name-without-separator>/`, or groups nest as subdirectories of `commands/` → proceed, mirror the existing structure, and never force-migrate.
     See [cli-cobra.md › Layout classification](reference/cli-cobra.md#layout-classification).
   - **Non-canonical**: `cmd/root.go` at the module root, `cobra-cli` defaults, and similar → **stop and ask**.

## Layout

The Layout decides how many Go modules the repository holds.

- **Single-module**: one `go.mod` at the root.
  The tree holds `cmd/<name>/`, `internal/`, `pkg/`, the top-level service package `<name-without-separator>/`, and an optional `api/`.
  Wrappers around external commands live at `internal/commwrap/<command-name>cli/` (`skopeo` → `internal/commwrap/skopeocli/`).
- **Multi-module mono-repo**: one repository with several Go modules.
  The default split is a `<name>lib/` module (service package, config, `pkg/`, optional `api/`) and a `<name>cli/` module (`cmd/`, the `cli/` presentation package).
  A committed `go.work` ties the modules together during development.
  Each module carries its own `internal/`, its own `internal/zzscaffolding/libver`, and its own prefixed release tags.

Defaults in scaffold mode:

- A library-only project → single-module.
- `std` CLI interface → single-module.
- A third-party CLI framework (cobra, urfave/cli) → multi-module.
  The split keeps the CLI framework out of the library module's dependency graph.
- An explicit user choice overrides either default.

Split off more modules only for a part whose dependencies or release cadence differ from the rest.
Details and the anti-patterns live in [reference/layout.md](reference/layout.md).
The path mapping for multi-module repositories lives in [reference/multi-module.md](reference/multi-module.md).

## CLI interface

The CLI interface decides how `cmd/<name>/` parses the command line.
It applies only to a project with a binary.

- **`std`**: standard library plus `contextkey` for the logger. No subcommand tree.
  - `cmd/<name>/main.go` holds almost everything; `zzlogger.go` holds the logger factory, and other sibling files in `package main` appear only when it grows.
  - `main.go` order is fixed: help message → one top-level flag `var ( ... )` block → `main` → other helpers.
  - Logging through `stdlogger` is mandatory. The `config` and `version` output, `config.go`, and the other helpers are optional.
  - Rules and template: [reference/cli-std.md](reference/cli-std.md).
- **`cobra`**: spf13/cobra with a `commands/` package under `cmd/<name>/`.
  - One wrapper function per command, `RunE` only, thin run functions, and the `zz_` file prefix.
  - `commands.Execute` reports every error through the logger ([reference/logging.md](reference/logging.md)).
  - The `config` and `version` subcommands, `config.go`, and the helper packages are mandatory.
  - Rules: [reference/cli-cobra.md](reference/cli-cobra.md). Templates: [reference/cobra-command-templates.md](reference/cobra-command-templates.md).

Choose in scaffold mode:

1. The user's explicit choice wins.
2. The request needs subcommands → `cobra`.
3. Otherwise ask the user.

A `std` tool that needs a subcommand tree has outgrown its interface.
Stop and ask the user before switching it to `cobra`.

## Post-edit validation

Run after every edit and after scaffolding.
In a multi-module repository, run the chain inside every module the edit touched.
`./...` stops at module boundaries, so one run at the repository root misses modules.

1. `go mod tidy`, only when imports or dependencies changed.
   Multi-module: when the CLI module imports a library package that its required library tag lacks (always true before the first tag), use `go mod tidy -e`.
   See [multi-module.md › Requiring the library module](reference/multi-module.md#requiring-the-library-module).
2. Format and lint with the project's tooling.
   - An existing project keeps the formatter and linter its configuration shows, such as `.golangci.{yaml,yml,toml,json}`.
   - When no formatter or linter configuration exists (a scaffold, or an unconfigured project), ask the user once which tooling to use.
     Offer `golangci-lint fmt <changed_files>` and `golangci-lint run ./...` as the default choice.
   - When the chosen tool is missing, report it. Do not install it.
3. `go vet ./...` for the whole module.
   Cobra interface: the wrapper chain crosses package boundaries on `parent.AddCommand`, so package-scoped vet is unsafe.
4. `go test ./...` for the whole module.

Edits under this skill are textual.
Vet and test are the safety net for renames and moves that touch identifiers across many files.

## Out of scope

- Migrating a project between layouts, between CLI interfaces, or from a non-canonical shape. The skill detects and asks; the user drives the migration.
- CLI frameworks other than spf13/cobra, including urfave/cli.
- `cobra-cli` code generation.
- AST-based rewriting (`go/ast`, `dst`). Use plain Edit / Write.
