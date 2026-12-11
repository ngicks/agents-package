# `cobra` CLI interface

A cobra CLI builds its command tree in `cmd/<name>/commands/`, one wrapper function per command.
`RunE` only, thin run functions, the `zz_` prefix for non-subcommand files, and the mandatory `version` and `config` subcommands are the core rules.
The code templates live in [cobra-command-templates.md](cobra-command-templates.md).

The default Layout for cobra is multi-module (see [layout.md › Multi-module layout](layout.md#multi-module-layout)).
An existing single-module cobra project is valid: mirror it and never force-migrate.
Every path in this file is relative to the module that holds `cmd/` (the CLI module in a multi-module repository).

## Contents

- [Layout classification](#layout-classification)
- [Command tree layout](#command-tree-layout)
- [Design rules](#design-rules) — errors, positional args, wrappers and wiring, file naming, flags
- [Naming conventions](#naming-conventions) — flat, nested, the subdirectory variant, build-constraint collisions, non-subcommand files
- [Edit operations](#edit-operations) — subcommand structure, flags, metadata, completion
- [Signal diversion](#signal-diversion)
- [Cobra anti-patterns](#cobra-anti-patterns)

## Layout classification

Edit mode classifies the cobra project before any change:

- **Canonical**: `cmd/<name>/main.go`, `cmd/<name>/commands/`, and `internal/cmdsignals/` exist → proceed.
- **Close variant** → proceed, mirror the existing structure, and do not force-migrate existing files. Close variants include:
  - helper packages under an older `cmd/internal/` tree, or `cmdsignals` not yet present;
  - the service package at the legacy `pkg/<name-without-separator>/` instead of the top level;
  - subcommand files nested under subdirectories of `commands/` (see [Subdirectory-nested subcommands](#subdirectory-nested-subcommands-allowed-variant));
  - the root command in a legacy `commands/root.go` with `rootCmd()` / `runRoot`, instead of `commands/zz_root.go` with `zzRootCmd()` / `runZzRoot`. Edit it in place and rename it only on explicit user request.
- **Non-canonical** → stop and ask. Examples: `cmd/root.go` at the module root, or `cobra-cli` defaults. These suggest a half-finished migration or accidental drift.

## Command tree layout

```
cmd/
└── <name>/
    ├── main.go
    └── commands/
        ├── zz_root.go               # zzRootCmd() + Execute(ctx) + runZzRoot
        ├── version.go               # mandatory; "version [--json]" + the --version / --version-json aliases
        ├── config.go                # mandatory; "config" subcommand (prints resolved config)
        ├── zz_<helper>.go           # any non-subcommand helper file (prefix zz_)
        ├── <subcmd>.go              # one per flat leaf
        ├── <parent>.go              # one per group (no RunE)
        └── <parent>_<child>.go      # one per nested leaf (zz-prefix a trailing GOOS/GOARCH/test leaf: foo_windows.go → foo_zzwindows.go)
```

The cobra interface makes these pieces mandatory:

- `internal/cmdsignals/` (full package; `main.go` calls `NotifyContext`).
- `internal/libver/`, `internal/versioninfo/`, the module-root `version.go`, the `justfile` release tasks, and `commands/version.go` (see [versioning.md](versioning.md)).
- `internal/loggerfactory/` (`zz_root.go` wires `--log` / `--log-level`).
- `<name-without-separator>/config.go`, `<name-without-separator>/cli/config.go`, `internal/templateutil/`, and `commands/config.go`.

Why this shape:

- `main.go` handles signal wiring and process exit only.
- `commands/` holds one file per command, so the file → command mapping is unambiguous.
  Any file without the `zz_` prefix is a single subcommand definition.
  The `_` prefix is not usable: `cmd/go` ignores files starting with `_` or `.`.
  - As per Go's file name rule, `<helper>` (the part after `zz_`) cannot be `test`, a `$GOARCH` (e.g. `amd64`), or a `$GOOS` (e.g. `windows`): `zz_windows.go` would compile on Windows only.
    The same rule constrains a subcommand whose **leaf** file segment is such a token. See [Build-constraint suffix collisions](#build-constraint-suffix-collisions-in-leaf-file-names).
- `commands/zz_root.go` holds the root command.
  The root command is not a subcommand, so its file takes the `zz_` prefix.
  The name `root.go` stays free for a subcommand named `root`.
- `commands/version.go` is the one canonical-mapping leaf that is also a mandatory piece; `version` is itself a real subcommand, so it needs no `zz_` prefix.

## Design rules

The "thin run function" rule is the cobra-mechanics consequence of the broader "no business logic under `./cmd`" rule.
The rules are grouped by what they govern: error handling, positional args, command construction, file naming, and flags.

### Errors & the root command

- **`RunE` only**, never `Run`.

  Return errors; do not `os.Exit` from a command body.

- **Root command**: `SilenceUsage: true`, `SilenceErrors: true`.

  Delegate to a named `runZzRoot`.

### Positional arguments & completion

- **Default `Args`**: `cobra.NoArgs`.

  **Change it** when positional arguments fit the command better — e.g. `cobra.ExactArgs(1)`, `cobra.MinimumNArgs(1)`, `cobra.MaximumNArgs(2)`, `cobra.RangeArgs(1, 3)`, `cobra.MatchAll(cobra.ExactArgs(1), customValidator)`.

  Treat positional args as the natural shape when the command operates on a target (`mytool inspect <path>`, `mytool delete <id>...`); flags are for options on top of that target.

  The templates set `cobra.NoArgs` as a safe placeholder, not a recommendation.

- **Positional-argument completion (`ValidArgsFunction`)**: fill `ValidArgsFunction` on a leaf command's literal to control shell completion of its positional args.

  The stub leaf templates ship this as a TODO — fill it to match `Args`.

  When the command takes no completable positional args (the `cobra.NoArgs` default), set `cobra.NoFileCompletions` so the shell does not fall back to file completion.

  When it does take them, assign a dynamic completion function, a static `ValidArgs` slice, or `cobra.FixedCompletions(...)`.

  `ValidArgs` and `ValidArgsFunction` are mutually exclusive — set at most one (Cobra reports an error when both are present).

### Wrappers, run functions & wiring

- **One wrapper function per command.** Every Cobra construction lives inside an unexported `func {{name}}Cmd(parent *cobra.Command)`.

  The function builds the `cobra.Command` literal, declares flag variables in a local `var (...)` block, binds them via `cmd.Flags().<Type>Var(...)`, calls children's wrapper functions on the new `cmd`, and ends with `parent.AddCommand(cmd)`.

  There are **no package-level `*Cmd` variables**, **no package-level flag variables**, and **no `init()` functions** for wiring.

  (In the [subdirectory-nested variant](#subdirectory-nested-subcommands-allowed-variant), the one wrapper crossing the package boundary is exported — canonically the group's `Cmd(parent *cobra.Command)`; everything else stays unexported.)

- **Every `cobra.Command` field is set inline in the composite literal.** The literal the wrapper builds is the only place command fields are set.

  - No post-construction field assignment — `cmd.Short = ...`, `cmd.Args = ...` are forbidden.
  - No hoisting a non-function field's value into a variable or constant just to name it — write it in place (`Use: "serve"`, `Args: cobra.NoArgs`, `SilenceUsage: true`).
  - **Exception: function-typed fields** (`RunE`, the `*Run`/`*RunE` hooks, `ValidArgsFunction`). They are still *set* inside the literal, but their values follow their own rules — `RunE` per the rule below, hooks and completion per [Edit operations](#edit-operations) — so they may reference named package-level functions instead of spelling the body in place.

- **Root is the special case.** `func zzRootCmd() *cobra.Command` (no `parent`).

  It returns the configured root and is invoked from `Execute(ctx)`.

  All top-level subcommands are wired by `zzRootCmd()` calling each subcommand's wrapper function.

  The `zz` in `zzRootCmd` and `runZzRoot` matches the `zz_root.go` file name.
  It leaves `rootCmd` and `runRoot` free for a subcommand named `root`.

- **Group parents**: no `RunE`, no `Args` by default.

  They MAY own persistent flags, aliases, or pre-run hooks when intentional.

  When a persistent flag must reach a child's run function, declare the flag's `var` in the parent wrapper and pass its address as an extra parameter to the child wrapper (`{{child}}Cmd(cmd, &flagShared)`).

- **Parent→child flag threading is an unexported internal detail.** The flag `var`s, the child wrappers, and any bundling struct all stay unexported inside the `commands` package, so the threading shape is free to change as the shared-flag count changes — switching forms is a local refactor, never an API change. Pick by size:

  - **Default (up to ~3 shared flags): individual pointer arguments** — `{{child}}Cmd(cmd, &flagConfig)`.
    Each child receives only the flags it actually consumes; the wrapper signature documents the dependency.
  - **Escalation (more than ~3, or two same-typed pointers traveling together): one unexported struct** declared in the parent's file (e.g. `type serveFlags struct { host string; port int }`), passed as `{{child}}Cmd(cmd, &shared)`.
    Named fields remove the swapped-same-type-argument hazard.
  - Reaching the threshold is a smell: before bundling, check whether those values belong in the service's `PartialConfig` (file/env layers) rather than flags at all.
  - **Never** have a child re-read a parent's flag via `cmd.InheritedFlags().Get*` / `cmd.Flags().Get*` — stringly-typed lookups compile fine and break silently on flag renames.

- **Run functions are named** (`run{{Name}}`) and live at package level.

  **Run functions are thin wiring**: read positional args, call a service, return its error.

  Business logic is forbidden under `./cmd`.

- **`RunE` is either a direct reference (`RunE: run{{Name}}`) or a thin closure adapter** that forwards captured flag values: `RunE: func(cmd *cobra.Command, args []string) error { return run{{Name}}(cmd, args, flagFoo, flagBar) }`.

  The closure body must contain only that single forwarding call — no logic.
  The root command's `RunE` is the one exception: it dispatches `--version` / `--version-json` to `runVersion` and everything else to `runZzRoot`.

### File naming in `commands/`

- **Non-subcommand files inside `commands/` MUST be prefixed with `zz_`** (e.g. `zz_helpers.go`, `zz_validation.go`).

  Files without the `zz_` prefix are reserved for the canonical subcommand mapping (`<name>.go` for flat leaves and group parents, `<parent>_<child>.go` for nested leaves).

  (A leading single `_` cannot be used: `cmd/go` ignores any file whose name starts with `_` or `.`. The `zz_` form is Go-compatible and sorts last in directory listings, mirroring the `zz_generated_*.go` convention.)

- **A leaf file name must not end in an implicit build-constraint suffix.** Fix it by `zz`-prefixing the offending **trailing** segment in the file name only — `foo_windows.go` → `foo_zzwindows.go`. Full rule: [Build-constraint suffix collisions](#build-constraint-suffix-collisions-in-leaf-file-names).

### Canonical flag pattern

Inside the wrapper function, declare every flag as a local in a single `var (...)` block at the top, then bind it with the `*Var` family (`StringVar`, `IntVar`, `BoolVarP`, ...) — **never** the pointer-returning form (`String`, `Int`, ...).

This keeps the binding API uniform with `BoolFunc` (which never returns a pointer) and concentrates storage declarations in one block.

```go
func serveCmd(parent *cobra.Command) {
	var (
		flagHost string
		flagPort int
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "run the HTTP server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServe(cmd, args, flagHost, flagPort)
		},
	}

	cmd.Flags().StringVar(&flagHost, "host", "0.0.0.0", "listen host")
	cmd.Flags().IntVar(&flagPort, "port", 8080, "listen port")

	parent.AddCommand(cmd)
}

func runServe(cmd *cobra.Command, args []string, host string, port int) error {
	// ...
}
```

Exception: when a flag must bind into an external configuration struct, pass the struct field's address to `*Var`. The local `var` form is the default.

**Caveat:** the service's layered `Config` (see [configuration.md](configuration.md)) is **not** such a struct — do not bind flags into it with `&cfg.Field`, or a flag's default value will clobber the file/env layers.

Bind those to locals and overlay only the explicitly-set ones via `cmd.Flags().Changed(...)`.

## Naming conventions

### Flat subcommands

- **Wrapper function**: `{{camelCase}}Cmd` — e.g. `serve` → `serveCmd`, `dry-run` → `dryRunCmd`.

  Signature: `func {{camelCase}}Cmd(parent *cobra.Command)`.
- **Run function**: `run{{PascalCase}}` — e.g. `runServe`, `runDryRun`.
- **File name**: `commands/<subcmd>.go` preserving hyphens — `commands/serve.go`, `commands/dry-run.go`.
- **Wiring**: `zzRootCmd()` calls `{{camelCase}}Cmd(cmd)` once.

### Nested subcommands

- **File name**: `commands/{{parent}}_{{child}}.go` — underscore-joined, hyphens preserved per segment.

  `server start` → `commands/server_start.go`. 3-level: `commands/db_migrate_up.go`.

- **Wrapper function**: concatenate camelCase — `serverStartCmd`, `dbMigrateUpCmd`.

  Same signature shape as flat.
- **Run function**: concatenate PascalCase — `runServerStart`, `runDbMigrateUp`.
- **Parent group**: no `RunE`, no `Args` by default.
- **Wiring**: parent's wrapper calls `{{parentCamel}}{{ChildPascal}}Cmd(cmd)`.

  3-level follows the same chain (`server_start_foo.go` is wired from inside `serverStartCmd`).

### Subdirectory-nested subcommands (allowed variant)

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

### Build-constraint suffix collisions in leaf file names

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

### Non-subcommand files

- **File name prefix**: leading `zz_`.

  Examples: `zz_root.go`, `zz_helpers.go`, `zz_validation.go`.
- These files contain the root command, helpers, shared types — anything that is part of the `commands` package but is not a single subcommand definition.
- The file name has no other constraint beyond the `zz_` prefix.
- Do **not** use a leading `_`: `cmd/go` silently ignores files (and directories) whose names begin with `_` or `.`, so an `_logger.go` would never be compiled.

## Edit operations

Run the pre-flight checks first, then pick the operation.
Each entry lists what to touch.

### Subcommand structure

The table below is written for the flat layout. When the target group lives as a `commands/<parent>/` subdirectory (the [subdirectory variant](#subdirectory-nested-subcommands-allowed-variant)), apply the same operations inside that directory with the subpackage naming — child file `<child>.go`, unexported wrapper `{{childCamel}}Cmd`, run function `run{{ChildPascal}}`, wiring inside the group's exported `Cmd` — and mirror the project's existing export pattern.

Preserve the existing shape: never flatten a directory-shaped group or split a flat one into directories unless the user explicitly asks.

| Operation                           | Files / actions                                                                                                                                                                                                          | Ask the user when                                                                                                                     |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------- |
| Add flat subcommand                 | new `commands/<subcmd>.go` (flat-leaf template); add `{{subCamel}}Cmd(cmd)` call inside `zzRootCmd()` in `commands/zz_root.go`                                                                                                | Name starts with `co` → [Completion › built-in `completion` prefix collision](#completion)                                            |
| Add nested subcommand               | new `commands/<parent>_<child>.go`; add `{{parentCamel}}{{ChildPascal}}Cmd(cmd)` call inside the parent's wrapper. If parent missing, also write `commands/<parent>.go` and add `{{parentCamel}}Cmd(cmd)` to `zzRootCmd()` | A newly created root-level parent's name starts with `co` → [Completion › built-in `completion` prefix collision](#completion)        |
| Rename subcommand                   | rename file; rename wrapper `{{old}}Cmd` → `{{new}}Cmd`; rename `run{{Old}}` → `run{{New}}`; update the wiring call in the parent wrapper. Search for any external reference (tests, docs, completion)                   | New root-level name starts with `co` → [Completion › built-in `completion` prefix collision](#completion)                             |
| Remove leaf                         | delete file; remove its wiring call from the parent wrapper                                                                                                                                                              | —                                                                                                                                     |
| Remove group                        | delete file + all children; remove the group's wiring call from `zzRootCmd()`                                                                                                                                              | If children exist (cascade vs refuse)                                                                                                 |
| Promote leaf → group                | drop `RunE` from leaf cmd literal; split logic into a new child file; add the new child's wiring call inside the (now-promoted) wrapper                                                                                  | Where original `RunE` body, `Args`, `Aliases`, `Example`, `PreRunE`, `PostRunE`, and flags go (parent persistent / new child / split) |
| Demote group → leaf                 | inline child wiring into parent wrapper; give the cmd a `RunE`                                                                                                                                                           | If children exist (merge / refuse)                                                                                                   |
| Move leaf under different parent    | rename file (`<old-parent>_<name>.go` → `<new-parent>_<name>.go`); rename wrapper and run func; remove the wiring call from the old parent wrapper and add it to the new one                                             | If new parent missing                                                                                                                 |
| Move subtree under different parent | rename every descendant file / wrapper / run func; move every affected wiring call to the appropriate parent wrapper                                                                                                     | If new parent missing                                                                                                                 |

When any of these adds, renames, or moves a nested-leaf file, check its **trailing** segment: if the leaf name is a GOOS / GOARCH / `test` token (`foo_windows.go`, `db_linux_amd64.go`, `db_test.go`) the file picks up an implicit build constraint and the command silently drops out of other-platform builds. `zz`-prefix the offending trailing segment in the file name only — `foo_windows.go` → `foo_zzwindows.go` — keeping the wrapper / run-func / `Use:` names intact. See [Build-constraint suffix collisions](#build-constraint-suffix-collisions-in-leaf-file-names).

### Flag

| Operation                               | Files / actions                                                                                                                                                                                                                                                                               |
| --------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Add                                     | extend the local `var (...)` block in the target wrapper; bind via `cmd.Flags().<Type>Var(&flag, ...)` or `cmd.PersistentFlags().<Type>Var(...)`; if `run{{Name}}` consumes it, switch `RunE` to a closure adapter and add the parameter to `run{{Name}}`                                     |
| Remove                                  | drop from the `var` block; remove the binding call; remove the parameter from `run{{Name}}` and update the closure adapter (revert to direct reference if no flags remain)                                                                                                                    |
| Rename                                  | flag-name string + Go identifier in `var` block; binding call; closure adapter (if any); `run{{Name}}` parameter. Check `Flags().Lookup`, `Flag(name)`, `LocalFlags()`, `InheritedFlags()`, `BindPFlag`/Viper bindings, env-var names, `RegisterFlagCompletionFunc`, tests, READMEs, examples |
| Change type                             | update the `var` declaration; switch the binding to the corresponding `<Type>Var`; update the `run{{Name}}` parameter type                                                                                                                                                                    |
| Change default / shorthand / usage text | update the binding call arguments                                                                                                                                                                                                                                                             |
| Move scope (persistent ↔ local)         | move both the `var` declaration and the binding call to the appropriate command's wrapper, and use `Flags()` vs `PersistentFlags()`. When a parent's persistent flag must reach a child's run func, pass `&flag` as an extra parameter to the child wrapper; bundle into one unexported struct in the parent's file once the shared set outgrows ~3 flags (see [Wrappers, run functions & wiring](#wrappers-run-functions--wiring)) |
| Mark required / hidden / deprecated     | call `cmd.MarkFlagRequired(name)` / `cmd.Flags().MarkHidden(name)` / `cmd.Flags().MarkDeprecated(name, "msg")` inside the wrapper, after binding the flag                                                                                                                                     |

### Command metadata

`Use`, `Short`, `Long`, `Example`, `Aliases`, `Annotations`, `SuggestFor`, `Hidden`, `Deprecated` — edit the `cobra.Command` literal inside the wrapper.

`PreRunE`, `PostRunE`, `PersistentPreRunE`, `PersistentPostRunE` — set on the `cobra.Command` literal; assign a named function (`preRun{{Name}}`, `postRun{{Name}}`) defined in the same file.

Use a closure adapter to forward captured flag values when needed, mirroring the `RunE` rule.

### Completion

- **Positional-argument completion**: set `ValidArgsFunction` (dynamic), `ValidArgs` (static slice), or `cobra.FixedCompletions(...)` on the `cobra.Command` literal inside the wrapper.

  The stub leaf templates leave this as a TODO — fill it to match the command's `Args`: use `cobra.NoFileCompletions` when the command takes no completable positional args (so the shell does not fall back to file completion), otherwise supply real completions.

  `ValidArgs` and `ValidArgsFunction` are mutually exclusive; Cobra reports an error when both are set.
- **Flag-value completion**: call `cmd.RegisterFlagCompletionFunc(name, fn)` inside the wrapper, after binding the flag.
- **Built-in `completion` prefix collision**: when an operation gives the **root** command a subcommand whose name starts with `co`, shell completion of that name now competes with the auto-generated `completion` subcommand (typing `<cli> co<TAB>` no longer completes uniquely).

  Ask the user whether to hide the built-in command from help and completion — use `AskUserQuestion` when the tool is available, otherwise ask as a plain question in the response.

  Hiding means setting on the root literal in `commands/zz_root.go`:

  ```go
  CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
  ```

  `<cli> completion <shell>` still works; the command is only dropped from help output and completion suggestions.

  **Skip the question** when the root literal already sets `CompletionOptions.HiddenDefaultCmd` or `CompletionOptions.DisableDefaultCmd`.

## Signal diversion

`main.go` builds the root context with `cmdsignals.NotifyContext`, which stores its `Notifier` in the context.
There are no bespoke pause/resume wrappers — divert signals with `atomicsignal`'s own `Notifier.Swap` / `Restore`.

Do that only in a leaf's `run{{Name}}` that hands the terminal to a child process — exec'ing an editor, an interactive REPL, a `less` pager — where `SIGINT` should reach the child instead of cancelling the CLI. Fetch the `Notifier` from `cmd.Context()`:

```go
n, ok := cmdsignals.CtxValueNotifier(cmd.Context())
if ok {
	h := cmdsignals.NewHandler(1, forwardToChild, nil) // func(os.Signal)
	go h.Run()
	defer h.Stop()
	n.Swap(h)         // divert signals to h instead of cancelling ctx
	defer n.Restore() // route back to the canceling handler
}
```

The relay underneath keeps its one channel registered with `os/signal` across swaps, so the process never falls back to the default `SIGINT` / `SIGTERM` behavior mid-swap. The registered signal set is fixed up front — pass extra non-canceling signals to `cmdsignals.NotifyContext(ctx, extraSigs...)` at startup when a swapped-in handler will need them (e.g. `SIGWINCH` for a terminal app).

The default scaffold needs none of this — `NotifyContext` + `n.Run` alone give the standard "signal cancels `ctx`" behavior.

## Cobra anti-patterns

Do not generate any of these — they look superficially shorter but break the layout contract.
Framework-neutral anti-patterns live in [layout.md › Anti-patterns](layout.md#anti-patterns).

### Layout & file placement

- **`commands/` at the module root** (i.e. `<root>/commands/...` instead of `<root>/cmd/<name>/commands/...`). A second binary forces a rename of every import path.
- **Flattening a subdirectory-nested command tree — or splitting a flat one into directories — during any edit or re-scaffold.** Directory nesting under `commands/` is an allowed structure preference that must survive; migrate between the two shapes only on explicit user request.

  See [Subdirectory-nested subcommands](#subdirectory-nested-subcommands-allowed-variant).
- **Helper packages under `cmd/<name>/commands/`.** Every internal helper — `cmdsignals`, `libver`, `loggerfactory`, `versioninfo` — lives under the module-root `internal/`.
- **Importing `{{MODULE}}/commands`** anywhere. The only correct import is `{{MODULE}}/cmd/<name>/commands`.
- **Re-implementing logger glue under `commands/`.** The logger config struct, the `--log` / `--log-level` flag callbacks, and `BuildLogger` MUST live in `<module-root>/internal/loggerfactory`.

  Do not copy them back into a `zz_logger.go` or any file under `commands/`, and do not relocate the package anywhere under `cmd/` — `<name-without-separator>` needs to import its `Level` constants, so it must stay at the module-root `internal/loggerfactory`.
  Multi-module: the library module declares its own level constants instead (see [layout.md › Helpers per module](layout.md#helpers-per-module)).

### Mandatory pieces — never skip these

- **Skipping `cmdsignals`.** Always generated for scaffold; `main.go` imports it.
- **Skipping `loggerfactory`.** Always generated for scaffold; `zz_root.go` imports it for `--log` / `--log-level` wiring.
- **Skipping `versioninfo`.** Always generated for scaffold; the module-root `version.go` imports it.
- **Skipping `libver`, the module-root `version.go`, or `commands/version.go`.** All three are mandatory; `zzRootCmd()` wires `versionCmd(cmd)` unconditionally and the `--version` / `--version-json` flags dispatch to `runVersion`.
- **Skipping the `config` subcommand.** `cmd/<name>/commands/config.go` is mandatory alongside `<name-without-separator>/config.go`; `zzRootCmd()` wires `configCmd(cmd, &flagConfig)` unconditionally.

  It prints `LoadConfig` as JSON, or renders `--format` against it — via `cli.RenderConfig` in `<name-without-separator>/cli`, using the `internal/templateutil` func map. All three files (`cmd` wiring, `cli/config.go`, `internal/templateutil`) are part of the mandatory set; see [cobra-command-templates.md](cobra-command-templates.md#cmdnamecommandsconfiggo).
- **Skipping `<name-without-separator>/config.go`.** Every cobra project carries it, even when `Config` starts with a single field.
- **Reverting `main.go` to the stdlib `signal.NotifyContext`.** The `cmdsignals` variant enables [signal diversion](#signal-diversion).

### Naming

- **Non-subcommand files in `commands/` without the `zz_` prefix.** Anything that isn't a single subcommand definition (shared helpers, package-internal types) MUST be `zz_<name>.go`.

  **Never use a leading `_`** — `cmd/go` ignores files starting with `_` or `.`, so they would silently never compile.

- **Writing the root command to `commands/root.go` in a new project.** The root command is not a subcommand: its file is `commands/zz_root.go`, and its functions are `zzRootCmd()` and `runZzRoot`. `root.go`, `rootCmd`, and `runRoot` are reserved for a subcommand named `root`.

- **A leaf file name whose trailing `_`-segment is a GOOS / GOARCH / `test` token** (e.g. `foo_windows.go`, `db_linux_amd64.go`, `db_test.go`). Go gives it an implicit build constraint, so the subcommand silently drops out of builds on other platforms — green on your host, missing elsewhere.

  `zz`-prefix the offending trailing segment in the file name only (`foo_windows.go` → `foo_zzwindows.go`), keeping the command's real name. Do **not** mangle a non-trailing GOOS/GOARCH-named parent — `windows_sub.go` is fine as is. See [Build-constraint suffix collisions](#build-constraint-suffix-collisions-in-leaf-file-names).

### Command construction & wiring

- **Package-level `var xxxCmd = &cobra.Command{...}`** or any `init()` that calls `AddCommand`.

  All Cobra construction lives inside the wrapper function `{{name}}Cmd(parent)`; wiring happens via the parent calling its children's wrappers.
- **Pointer-returning flag APIs (`Flags().String(...)`, `Flags().Int(...)`)** at any scope. Always use the `*Var` family with a local declared in the wrapper's `var (...)` block.

  This keeps the binding shape uniform with `pflag.BoolFunc`.
- **Reading flags via `cmd.Flags().Get*` or `cmd.InheritedFlags().Get*`.** Use the captured flag variable from the wrapper's `var (...)` block; pass it into `run{{Name}}` via a `RunE` closure adapter when needed.

  This includes a child re-reading a parent's persistent flag by name — thread `&flag` (or the parent's unexported flag struct) into the child wrapper instead; string lookups break silently on flag renames.
- **Exporting the parent→child flag bundle** — an exported `ServeFlags` type, or package-level shared flag state.

  Threading is an internal detail of the `commands` package: flag `var`s, child wrappers, and any bundling struct stay unexported so the shape (pointer arguments ↔ one struct) can change freely with the flag count. See [Wrappers, run functions & wiring](#wrappers-run-functions--wiring).

### Run functions & the `./cmd` boundary

- **Putting business logic inside `RunE`.** Business logic lives outside `./cmd`; `RunE` is wiring only — either a direct `run{{Name}}` reference or a thin closure adapter that forwards captured flag values.
- **Putting CLI-presentation code inside `RunE` or anywhere under `./cmd`.** Printing, prompts, table rendering, color, terminal capability detection, spinners — these live in `<root>/<name-without-separator>/cli/`.

  `RunE` calls into that package and returns its error.

- **Reading env vars under `./cmd`.** No `os.Getenv`, no `os.LookupEnv`, no manual scanning of `os.Environ()`.

  The only allowed env-var consumer reachable from `./cmd` is `loggerfactory.ReadEnv`, called from `zz_root.go`'s `PersistentPreRun`; it owns the variable names.

  Every other env var lives in `./<name-without-separator>/config.go`.

### Version output

- **Putting version printing under any other subcommand or in `main.go`.** Version output lives in `runVersion` only.

  The root `--version` and `--version-json` flags dispatch into `runVersion` from the root `RunE` closure. They are not copies.

- **Formatting version fields in `commands/`.** `runVersion` calls `WriteText` or `WriteJSON` on `root.ReadVersionDetail()`; the format belongs to `internal/versioninfo`.
- **Importing `internal/libver` or `internal/versioninfo` from `commands/`.** Read the version through the module root package, imported as `root "{{MODULE}}"`.
- **Making `--version` or `--version-json` persistent.** Both are local flags on the root command.

  `mytool serve --version` is intentionally an unknown-flag error; only `mytool --version`, `mytool --version-json`, and `mytool version [--json]` print the version.
