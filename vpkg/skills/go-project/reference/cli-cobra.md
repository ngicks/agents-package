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
- [Design rules](#design-rules) — errors, positional args, wrappers and wiring, flags
- [Naming conventions](#naming-conventions) — pointer to [cobra-naming.md](cobra-naming.md)
- [Edit operations](#edit-operations) — pointer to [cobra-edit-operations.md](cobra-edit-operations.md)
- [Signal diversion](#signal-diversion)
- [Cobra anti-patterns](#cobra-anti-patterns)

## Layout classification

Edit mode classifies the cobra project before any change:

- **Canonical**: `cmd/<name>/main.go`, `cmd/<name>/commands/`, and `internal/zzscaffolding/cmdsignals/` exist → proceed.
- **Close variant** → proceed, mirror the existing structure, and do not force-migrate existing files. Close variants include:
  - helper packages under an older `cmd/internal/` tree or directly under `internal/`, or `cmdsignals` not yet present;
  - the service package at the legacy `pkg/<name-without-separator>/` instead of the top level;
  - subcommand files nested under subdirectories of `commands/` (see [Subdirectory-nested subcommands](cobra-naming.md#subdirectory-nested-subcommands-allowed-variant));
  - the root command in a legacy `commands/root.go` with `rootCmd()` / `runRoot`, instead of `commands/zz_root.go` with `zzRootCmd()` / `runZzRoot`. Edit it in place and rename it only on explicit user request.
- **Non-canonical** → stop and ask. Examples: `cmd/root.go` at the module root, or `cobra-cli` defaults. These suggest a half-finished migration or accidental drift.

## Command tree layout

```
cmd/
└── <name>/
    ├── main.go
    └── commands/
        ├── zz_root.go               # zzRootCmd() + Execute(ctx) + runZzRoot
        ├── zz_logger.go             # project-owned logger factory and log defaults
        ├── version.go               # mandatory; "version [--json]" + the --version / --version-json aliases
        ├── config.go                # mandatory; "config" subcommand (prints resolved config)
        ├── zz_<helper>.go           # any non-subcommand helper file (prefix zz_)
        ├── <subcmd>.go              # one per flat leaf
        ├── <parent>.go              # one per group (no RunE)
        └── <parent>_<child>.go      # one per nested leaf (zz-prefix a trailing GOOS/GOARCH/test leaf: foo_windows.go → foo_zzwindows.go)
```

The cobra interface makes these pieces mandatory:

- `internal/zzscaffolding/cmdsignals/` (full package; `main.go` calls `NotifyContext`).
- `internal/zzscaffolding/libver/`, `internal/zzscaffolding/versioninfo/`, the module-root `version.go`, the `justfile` release tasks, and `commands/version.go` (see [versioning.md](versioning.md)).
- `internal/zzscaffolding/cobralogger/` and `commands/zz_logger.go`. Logging is mandatory; see [logging.md](logging.md).
- `<name-without-separator>/config.go`, `<name-without-separator>/cli/config.go`, `internal/templateutil/`, and `commands/config.go`.

Why this shape:

- `main.go` handles signal wiring and process exit only.
- `commands/` holds one file per command, so the file → command mapping is unambiguous.
  Any file without the `zz_` prefix is a single subcommand definition.
  The `_` prefix is not usable: `cmd/go` ignores files starting with `_` or `.`.
  - As per Go's file name rule, `<helper>` (the part after `zz_`) cannot be `test`, a `$GOARCH` (e.g. `amd64`), or a `$GOOS` (e.g. `windows`): `zz_windows.go` would compile on Windows only.
    The same rule constrains a subcommand whose **leaf** file segment is such a token. See [Build-constraint suffix collisions](cobra-naming.md#build-constraint-suffix-collisions-in-leaf-file-names).
- `commands/zz_root.go` holds the root command.
  The root command is not a subcommand, so its file takes the `zz_` prefix.
  The name `root.go` stays free for a subcommand named `root`.
- `commands/version.go` is the one canonical-mapping leaf that is also a mandatory piece; `version` is itself a real subcommand, so it needs no `zz_` prefix.

## Design rules

The "thin run function" rule is the cobra-mechanics consequence of the broader "no business logic under `./cmd`" rule.
The rules are grouped by what they govern: error handling, positional args, command construction, and flags.
### Errors & the root command

- **`RunE` only**, never `Run`.

  Return errors; do not `os.Exit` from a command body.

- **Root command**: `SilenceUsage: true`, `SilenceErrors: true`.

  Delegate to a named `runZzRoot`.

- **Always hide the built-in `completion` subcommand.** Set `CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true}` on the root literal.

  Cobra adds `completion` to every root command that has a subcommand. Hidden, it stays out of the command list and of completion suggestions, so `<cli> co<TAB>` completes to a real subcommand.

  `<cli> completion <shell>` still works. Do not set `DisableDefaultCmd`, which removes the command.

- **The root `Long` tells that `completion` exists.** A hidden command appears nowhere else in the help output, so a user cannot find it otherwise.

  Keep the "Shell completion" paragraph of the [root template](cobra-command-templates.md#cmdnamecommandszz_rootgo) as the last paragraph of `Long`.

- **`Execute` reports errors.** It logs each returned error as one record through the logger, and `main` only sets the exit status.

  Commands never print an error themselves. See [logging.md › Error path](logging.md#error-path).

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

  (In the [subdirectory-nested variant](cobra-naming.md#subdirectory-nested-subcommands-allowed-variant), the one wrapper crossing the package boundary is exported — canonically the group's `Cmd(parent *cobra.Command)`; everything else stays unexported.)

- **Every `cobra.Command` field is set inline in the composite literal.** The literal the wrapper builds is the only place command fields are set.

  - No post-construction field assignment — `cmd.Short = ...`, `cmd.Args = ...` are forbidden.
  - No hoisting a non-function field's value into a variable or constant just to name it — write it in place (`Use: "serve"`, `Args: cobra.NoArgs`, `SilenceUsage: true`).
  - **Exception: function-typed fields** (`RunE`, the `*Run`/`*RunE` hooks, `ValidArgsFunction`). They are still *set* inside the literal, but their values follow their own rules — `RunE` per the rule below, hooks and completion per [cobra-edit-operations.md](cobra-edit-operations.md) — so they may reference named package-level functions instead of spelling the body in place.

- **Root is the special case.** `func zzRootCmd() *cobra.Command` (no `parent`).

  It returns the configured root and is invoked from `Execute(ctx)`.

  All top-level subcommands are wired by `zzRootCmd()` calling each subcommand's wrapper function.

  The `zz` in `zzRootCmd` and `runZzRoot` matches the `zz_root.go` file name.
  It leaves `rootCmd` and `runRoot` free for a subcommand named `root`.

- **Group parents**: no `RunE`, no `Args` by default.

  They MAY own persistent flags, aliases, or `PreRun` hooks when intentional.
  They never own a `PersistentPreRun`: it would replace the root hook that builds the logger.

  When a persistent flag must reach a child's run function, declare the flag's `var` in the parent wrapper and pass its address as an extra parameter to the child wrapper (`{{child}}Cmd(cmd, &flagShared)`).
  The persistent `--config` of the root follows this rule: a leaf that loads config takes `flagConfig *string` after the parent and is wired as `{{subCamel}}Cmd(cmd, &flagConfig)` in `zzRootCmd()`, like `configCmd(cmd, &flagConfig)`.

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

File, wrapper-function, and run-function names for every subcommand shape live in [cobra-naming.md](cobra-naming.md).
It covers flat, nested, and subdirectory-nested subcommands, build-constraint suffix collisions in leaf file names, and the `zz_` prefix for non-subcommand files.

## Edit operations

The files and identifiers each edit touches live in [cobra-edit-operations.md](cobra-edit-operations.md).
It covers subcommand structure, flags, command metadata, and completion.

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
Naming anti-patterns live in [cobra-naming.md › Anti-patterns](cobra-naming.md#anti-patterns).
Version output anti-patterns live in [versioning.md › Cobra version output](versioning.md#cobra-version-output).

### Layout & file placement

- **`commands/` at the module root** (i.e. `<root>/commands/...` instead of `<root>/cmd/<name>/commands/...`). A second binary forces a rename of every import path.
- **Flattening a subdirectory-nested command tree — or splitting a flat one into directories — during any edit or re-scaffold.** Directory nesting under `commands/` is an allowed structure preference that must survive; migrate between the two shapes only on explicit user request.

  See [Subdirectory-nested subcommands](cobra-naming.md#subdirectory-nested-subcommands-allowed-variant).
- **Helper packages under `cmd/<name>/commands/`.** Every copied helper — `cmdsignals`, `cobralogger`, `libver`, `versioninfo` — lives under the module-root `internal/zzscaffolding/`.
- **Importing `{{MODULE}}/commands`** anywhere. The only correct import is `{{MODULE}}/cmd/<name>/commands`.
- **Re-implementing logger helper code under `commands/`.** The logger config struct, the flag values, the env reader, and `BuildLogger` live in `<module-root>/internal/zzscaffolding/cobralogger`.

  `commands/zz_logger.go` holds only the project's defaults and the factory functions.
  Do not relocate the helper under `cmd/`: `<name-without-separator>` imports its `Level` constants.
  Multi-module: the library module declares its own level constants instead (see [multi-module.md › Helpers per module](multi-module.md#helpers-per-module)).

### Mandatory pieces — never skip these

- **Skipping `cmdsignals`.** Always generated for scaffold; `main.go` imports it.
- **Skipping `cobralogger` or `zz_logger.go`.** Always generated for scaffold; `zz_root.go` builds the logger through them.
- **Skipping `versioninfo`.** Always generated for scaffold; the module-root `version.go` imports it.
- **Skipping `libver`, the module-root `version.go`, or `commands/version.go`.** All three are mandatory; `zzRootCmd()` wires `versionCmd(cmd)` unconditionally and the `--version` / `--version-json` flags dispatch to `runVersion`.
- **Skipping the `config` subcommand.** `cmd/<name>/commands/config.go` is mandatory alongside `<name-without-separator>/config.go`; `zzRootCmd()` wires `configCmd(cmd, &flagConfig)` unconditionally.

  It prints `LoadConfig` as JSON, or renders `--format` against it — via `cli.RenderConfig` in `<name-without-separator>/cli`, using the `internal/templateutil` func map. All three files (`cmd` wiring, `cli/config.go`, `internal/templateutil`) are part of the mandatory set; see [cobra-command-templates.md](cobra-command-templates.md#cmdnamecommandsconfiggo).
- **Skipping `<name-without-separator>/config.go`.** Every cobra project carries it, even when `Config` starts with a single field.
- **Reverting `main.go` to the stdlib `signal.NotifyContext`.** The `cmdsignals` variant enables [signal diversion](#signal-diversion).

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

  The only allowed env-var consumer reachable from `./cmd` is `cobralogger.ReadEnv`, called from `newLogger` in `zz_logger.go`; it owns the variable names.

  Every other env var lives in `./<name-without-separator>/config.go`.
