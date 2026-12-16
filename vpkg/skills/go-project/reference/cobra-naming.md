# `cobra` command naming

A cobra command tree maps each command to one file, one wrapper function, and one run function under `cmd/<name>/commands/`.
This file gives the names for flat, nested, and subdirectory-nested subcommands, the build-constraint suffix rule for leaf files, and the `zz_` prefix for non-subcommand files.
Read it before adding, renaming, or moving a subcommand.
The design rules live in [cli-cobra.md](cli-cobra.md) and the edit operations in [cobra-edit-operations.md](cobra-edit-operations.md).

## Contents

- [File naming in `commands/`](#file-naming-in-commands)
- [Flat subcommands](#flat-subcommands)
- [Nested subcommands](#nested-subcommands)
- [Subdirectory-nested subcommands (allowed variant)](#subdirectory-nested-subcommands-allowed-variant)
- [Build-constraint suffix collisions in leaf file names](#build-constraint-suffix-collisions-in-leaf-file-names)
- [Non-subcommand files](#non-subcommand-files)
- [Anti-patterns](#anti-patterns)

## File naming in `commands/`

- **Non-subcommand files inside `commands/` MUST be prefixed with `zz_`** (e.g. `zz_helpers.go`, `zz_validation.go`).

  Files without the `zz_` prefix are reserved for the canonical subcommand mapping (`<name>.go` for flat leaves and group parents, `<parent>_<child>.go` for nested leaves).

  (A leading single `_` cannot be used: `cmd/go` ignores any file whose name starts with `_` or `.`. The `zz_` form is Go-compatible and sorts last in directory listings, mirroring the `zz_generated_*.go` convention.)

- **A leaf file name must not end in an implicit build-constraint suffix.** Fix it by `zz`-prefixing the offending **trailing** segment in the file name only — `foo_windows.go` → `foo_zzwindows.go`. Full rule: [Build-constraint suffix collisions](#build-constraint-suffix-collisions-in-leaf-file-names).

## Flat subcommands

- **Wrapper function**: `{{camelCase}}Cmd` — e.g. `serve` → `serveCmd`, `dry-run` → `dryRunCmd`.

  Signature: `func {{camelCase}}Cmd(parent *cobra.Command)`.
- **Run function**: `run{{PascalCase}}` — e.g. `runServe`, `runDryRun`.
- **File name**: `commands/<subcmd>.go` preserving hyphens — `commands/serve.go`, `commands/dry-run.go`.
- **Wiring**: `zzRootCmd()` calls `{{camelCase}}Cmd(cmd)` once.

## Nested subcommands

- **File name**: `commands/{{parent}}_{{child}}.go` — underscore-joined, hyphens preserved per segment.

  `server start` → `commands/server_start.go`. 3-level: `commands/db_migrate_up.go`.

- **Wrapper function**: concatenate camelCase — `serverStartCmd`, `dbMigrateUpCmd`.

  Same signature shape as flat.
- **Run function**: concatenate PascalCase — `runServerStart`, `runDbMigrateUp`.
- **Parent group**: no `RunE`, no `Args` by default.
- **Wiring**: parent's wrapper calls `{{parentCamel}}{{ChildPascal}}Cmd(cmd)`.

  3-level follows the same chain (`server_start_foo.go` is wired from inside `serverStartCmd`).

## Subdirectory-nested subcommands (allowed variant)

A group MAY live as a subdirectory of `commands/` instead of underscore-joined files — one directory per group, one Go package per directory.

This variant is **allowed, not preferred**: it exists so a project that organizes its command tree in directories keeps that shape through skill edits and re-scaffolding.

- **Preserve, never migrate.** When the project already nests, keep nesting: new children of a directory-shaped group go into its directory; new children of a flat group stay flat.

  Do not flatten a nested tree into `<parent>_<child>.go` files, and do not split a flat tree into directories, unless the user explicitly asks.
- **Scaffold default stays flat.** Generate directories only when the user asks for them — or when re-scaffolding a project whose previous layout used them.
- **Mirror in-project precedent first.** An existing project may wire its subpackages differently (e.g. exported per-child wrappers like `server.StartCmd`); follow whatever pattern its other subdirectories use.

  The canonical shape below applies when there is no precedent — the project's first directory-shaped group.

Canonical shape:

- **Directory**: `commands/<parent>/`, keeping the verbatim group name.
- **Package clause**: the sanitized group name — strip `-` / `_`, same rule as [`<name-without-separator>`](layout.md#package-name-name-without-separator) (`dry-run/` → `package dryrun`).
- **Group file**: `commands/<parent>/<parent>.go` exports the subpackage's one boundary symbol, `func Cmd(parent *cobra.Command)`.

  It builds the group's `cobra.Command`, calls the children's (unexported) wrappers, and ends with `parent.AddCommand(cmd)` — the standard group wrapper, exported because it crosses the package boundary.
- **Child files drop the prefix the directory already expresses**: `server start` → `commands/server/start.go`, wrapper `startCmd`, run function `runStart`.

  Inside the subpackage the flat rules apply verbatim — unexported wrappers, `zz_` prefix for non-subcommand files, the [build-constraint suffix rule](#build-constraint-suffix-collisions-in-leaf-file-names) on trailing `_`-segments of file names.
- **Wiring**: the enclosing package imports `{{MODULE}}/cmd/<name>/commands/<parent>` and calls `<parent>.Cmd(cmd)` — from `zzRootCmd()` for a top-level group.

  Persistent-flag threading is unchanged: pass `&flag` as extra parameters on `Cmd`.

  Across the package boundary, thread individual pointers (`*string`, `*bool`, ... — no named type crosses packages).
  A shared set too large for that means the values belong in the service's `PartialConfig`, not flags. Do not escalate to a struct here — crossing the boundary would force exporting it, and the flag bundle must stay unexported.
- **Deeper levels**: inside the subpackage, use underscore-joined files (`start_foo.go`) or a further subdirectory — mirror whichever the project already does.

```go
// commands/server/server.go
package server

import "github.com/spf13/cobra"

// Cmd is the subpackage's one exported symbol; zzRootCmd() calls server.Cmd(cmd).
func Cmd(parent *cobra.Command) {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "manage the server",
	}

	startCmd(cmd)
	stopCmd(cmd)

	parent.AddCommand(cmd)
}
```

## Build-constraint suffix collisions in leaf file names

Go derives an implicit `GOOS` / `GOARCH` / `test` build constraint from the **trailing** `_`-delimited segment(s) of a file name (everything before the first `_` is exempt).

A file whose name ends in `_<GOOS>`, `_<GOARCH>`, `_<GOOS>_<GOARCH>`, or `_test` is silently compiled only on the matching platform (or treated as a test file). A subcommand whose file name lands such a suffix then **vanishes from normal builds** — `go vet` / `go build` pass on your host, and the command is just missing elsewhere.

This bites **nested-leaf file names**, and only when the offending name is in the **trailing** position (i.e. the leaf segment):

- **Leaf segment is a GOOS / GOARCH / `test`** → constrained.

  `foo windows` → `foo_windows.go` compiles on Windows only.

  3-level `db linux amd64` → `db_linux_amd64.go` compiles on linux/amd64 only (the trailing `_linux_amd64` pair).

  `db test` → `db_test.go` is treated as a test file, dropped from the normal build.
- **Flat leaves and group parents are never affected.** A single-segment file has no `_`, so Go exempts it — `windows.go`, `linux.go`, `amd64.go` compile everywhere.
- **A GOOS / GOARCH-named parent is harmless.** It sits before the first `_` (a non-trailing segment), which Go ignores.

  `windows sub` → `windows_sub.go` (trailing `_sub`) compiles everywhere — leave it as is.

**Fix — `zz`-prefix the offending trailing segment in the file name only:**

- `foo_windows.go` → `foo_zzwindows.go`
- `db_linux_amd64.go` → `db_linux_zzamd64.go`
- `db_test.go` → `db_zztest.go`

`zzwindows` / `zzamd64` / `zztest` are not known GOOS / GOARCH / `test` tokens, so the implicit constraint disappears.

Only the **file name** changes. The command's `Use:` string, the wrapper function (`fooWindowsCmd`), and the run function (`runFooWindows`) keep the **real** leaf name — the command tree and wiring are unaffected.

Do **not** over-apply: never mangle a non-trailing segment. `windows_sub.go` stays `windows_sub.go`, never `zzwindows_sub.go`. Only the last `_`-segment can carry the constraint, so only it ever needs the prefix.

This is the same Go rule that constrains a `zz_<helper>` file's `<helper>` part (see [Non-subcommand files](#non-subcommand-files)); only the fix differs — a leaf file keeps its real name with the offending segment `zz`-prefixed in place, rather than gaining a leading `zz_`.

## Non-subcommand files

- **File name prefix**: leading `zz_`.

  Examples: `zz_root.go`, `zz_logger.go`, `zz_helpers.go`, `zz_validation.go`.
- These files contain the root command, helpers, shared types — anything that is part of the `commands` package but is not a single subcommand definition.
- The file name has no other constraint beyond the `zz_` prefix.
- Do **not** use a leading `_`: `cmd/go` silently ignores files (and directories) whose names begin with `_` or `.`, so an `_logger.go` would never be compiled.

## Anti-patterns

- **Non-subcommand files in `commands/` without the `zz_` prefix.** Anything that isn't a single subcommand definition (shared helpers, package-internal types) MUST be `zz_<name>.go`.

  **Never use a leading `_`** — `cmd/go` ignores files starting with `_` or `.`, so they would silently never compile.

- **Writing the root command to `commands/root.go` in a new project.** The root command is not a subcommand: its file is `commands/zz_root.go`, and its functions are `zzRootCmd()` and `runZzRoot`. `root.go`, `rootCmd`, and `runRoot` are reserved for a subcommand named `root`.

- **A leaf file name whose trailing `_`-segment is a GOOS / GOARCH / `test` token** (e.g. `foo_windows.go`, `db_linux_amd64.go`, `db_test.go`). Go gives it an implicit build constraint, so the subcommand silently drops out of builds on other platforms — green on your host, missing elsewhere.

  `zz`-prefix the offending trailing segment in the file name only (`foo_windows.go` → `foo_zzwindows.go`), keeping the command's real name. Do **not** mangle a non-trailing GOOS/GOARCH-named parent — `windows_sub.go` is fine as is. See [Build-constraint suffix collisions](#build-constraint-suffix-collisions-in-leaf-file-names).
