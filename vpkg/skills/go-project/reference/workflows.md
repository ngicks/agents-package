# Workflows & helper catalog

Scaffolding runs one procedure per Layout and CLI interface pair: library-only, std + single-module, cobra + single-module, or cobra + multi-module.
Edit operations live with each CLI interface ([cli-std.md](cli-std.md#edit-operations), [cobra-edit-operations.md](cobra-edit-operations.md)).
The helper catalog at the end lists every package `copy_helper.sh` copies.

## Contents

- [Scaffold a new project](#scaffold-a-new-project)
  - [Library-only](#library-only)
  - [Std, single-module](#std-single-module)
  - [Cobra, single-module](#cobra-single-module)
  - [Cobra, multi-module](#cobra-multi-module)
- [New entry point (second binary)](#new-entry-point-second-binary)
- [Helper catalog](#helper-catalog) — library packages, external tools, templates

## Scaffold a new project

Interview: extract parameters from the user message and ask only for missing required ones.

| Parameter          | Required | Default                                    | Example                          |
| ------------------ | -------- | ------------------------------------------ | -------------------------------- |
| Project name       | yes      | -                                          | `mytool`                         |
| Repository root    | yes      | -                                          | `tools/mytool`                   |
| CLI interface      | yes      | `none` for a library without a binary; `cobra` when subcommands are requested; otherwise ask | `none` / `std` / `cobra` |
| Layout             | no       | `none`, `std` → single-module; `cobra` → multi-module | `single-module` / `multi-module` |
| Go module path     | no       | `github.com/watage/<name>` (multi-module: the `<base>` prefix) | `github.com/watage/mytool` |
| Short description  | no       | `<name> CLI tool.`; unused for `none`      | `My awesome tool.`               |
| Subcommands        | no       | _(none)_; cobra only                       | `serve`, `migrate`               |
| Config file format | no       | `json`; std: no config unless requested    | `json` / `yaml` / `both`         |

Subcommands accept dot notation (`server.start`) or natural language ("a server group containing start and stop").
Dotted = parent group + child leaf.

Resolve these first, for every pair:

1. **Derive `<name-without-separator>`**: strip hyphens/underscores from the project name (`my-tool` → `mytool`). See [layout.md › Package name](layout.md#package-name-name-without-separator).
   `cmd/<name>/`, the env prefix, the config-dir path, and the cobra `Use:` keep the verbatim project name.
2. The scaffold's binary carries the project's name and is its **main** functionality, so its service package goes top-level without asking.
3. Do **not** scaffold an `api/` directory unless the user asks for a public RPC API (see [layout.md › Public RPC API](layout.md#public-rpc-api-api)).

Use **Write** for every file.
Write creates parent directories — do not run `mkdir` separately.

### Library-only

A library-only project has no binary, so it has no `cmd/` and no CLI interface.

1. Write `go.mod`: `module {{MODULE}}` and the `go` line (latest major with `.0`, e.g. `go 1.26.0`). No `require` block yet.
2. Write the library's root package at the module root: `<name-without-separator>.go` with `package <name-without-separator>`.
   Placement of further packages follows [layout.md › Single-module layout](layout.md#single-module-layout): reusable code not specific to the library goes to `pkg/<pkgname>/`, and unimportable helpers go to `internal/`.
3. Add optional pieces only when the user asked for them: a version, `config.go`, per-user dirs.
   Copy helpers with `"${SKILL-DIR}/copy_helper.sh" <root> --only <pkgs>`.
   A version means `--only libver`, a `version.go` with `Version()` in the existing root package, and the `justfile` with its `kama-tag-rc.yaml` ([versioning.md](versioning.md#module-root-versiongo)).
   Never run the script without `--only` here: the default set includes `cobralogger`, which imports cobra.
4. `go mod tidy` when dependencies were added.
5. Run the post-edit validation chain ([SKILL.md › Post-edit validation](../SKILL.md#post-edit-validation)).
6. Report the generated file list to the user.

### Std, single-module

1. Write `go.mod`: `module {{MODULE}}` and the `go` line (latest major with `.0`, e.g. `go 1.26.0`). No `require` block yet.
2. Write `cmd/<name>/main.go` from the [template](cli-std.md#cmdnamemaingo-template). Keep the element order.
   Write `cmd/<name>/zzlogger.go` from [logging.md](logging.md#cmdnamezzloggergo).
3. Add optional pieces only when the user asked for them: version output, configuration, per-user dirs, signal diversion.
   Follow [cli-std.md › Optional pieces](cli-std.md#optional-pieces).
4. Copy helpers with `"${SKILL-DIR}/copy_helper.sh" <root> --only stdlogger[,<pkgs>]`, adding the optional pieces' packages: `--only stdlogger,libver,versioninfo` for version output.
   Never run the script without `--only` here: the default set includes `cobralogger`, which imports cobra.
5. `go get github.com/ngicks/go-common/contextkey@latest`, the other direct dependencies, then `go mod tidy`.
6. Run the post-edit validation chain ([SKILL.md › Post-edit validation](../SKILL.md#post-edit-validation)).
7. Report the generated file list to the user.

A user who explicitly picks std + multi-module gets the [multi-module steps](#cobra-multi-module).
The CLI module (steps 6–10) then holds the std `main.go` and `zzlogger.go` and copies helpers with `--only stdlogger,...`.

### Cobra, single-module

Generation steps (relative to the module root):

1. Write `go.mod` (placeholder `v0.0.0` lines per the [template](cobra-command-templates.md#gomod), except the pinned `go.yaml.in/yaml/v4 v4.0.0-rc.5`).
2. Write `cmd/<name>/main.go` ([template](cobra-command-templates.md#cmdnamemaingo)).
3. Write `cmd/<name>/commands/zz_root.go` ([template](cobra-command-templates.md#cmdnamecommandszz_rootgo) already wires `versionCmd(cmd)`, `configCmd(cmd, &flagConfig)`, and the `--version` / `--version-json` flags — leave that in place).
   Write `cmd/<name>/commands/zz_logger.go` ([template](logging.md#cmdnamecommandszz_loggergo)).
4. Write `<name-without-separator>/config.go` ([template](config-source.md)).

   Fill in the top `const` block (`ENV_{{NAME_UPPER}}_CONF`, `EnvPrefix`, `defaultConfigDir`), the real `Config` fields + `DefaultConfig`, the mirrored `PartialConfig` + `Apply` (one overlay line per field, by kind — scalar / nested / map / slice), and `LoadConfig` (env layer via caarlos0/env's `ParseWithOptions` + the package-level `envOptions`).

   Give every field `json:`, `yaml:`, and `env:` (or `envPrefix:` for a nested sub-config) tags.

   For the chosen **config file format**: JSON-only uses the template as-is; for `yaml`/`both`, apply the [YAML support block](config-source.md#yaml-support-yaml-only-or-both-formats) (format-aware `unmarshalConfigFile`/`configPath` + the `go.yaml.in/yaml/v4` dep).

   Keep it one file.
5. Write the version pieces:

   - `<root>/version.go`, the root package with `Version()`, `VersionDetail`, and `ReadVersionDetail()` ([template](versioning.md#module-root-versiongo)).
   - `<root>/justfile` and `<root>/kama-tag-rc.yaml` with the release tasks ([blocks](versioning.md#just-tasks)). Add the recipes when a `justfile` already exists.
   - `cmd/<name>/commands/version.go` ([template](cobra-command-templates.md#cmdnamecommandsversiongo)).
6. Write the `config` subcommand — three files:

   - `internal/templateutil/templateutil.go` — the shared `FuncMap` (`json` baseline) + `FuncDocs` / `FuncHelp`, plus its sync test ([source](config-rendering.md#internaltemplateutiltemplateutilgo-shared-template-funcs)).
   - `<name-without-separator>/cli/config.go` — `RenderConfig` (JSON / `--format`) + `TemplateFuncHelp` ([source](config-rendering.md#namecliconfiggo-presentation)).
   - `cmd/<name>/commands/config.go` — thin wiring; hand-write the `configLongFmt` field tree to match the real `Config` ([template](cobra-command-templates.md#cmdnamecommandsconfiggo)).

7. Write one `cmd/<name>/commands/<subcmd>.go` per flat leaf.

   Then edit `zz_root.go` to call `{{subCamel}}Cmd(cmd)` inside `zzRootCmd()` for each.

8. For nested commands, write the parent **before** child files.

   Wire the parent into `zzRootCmd()`.

   Then write children and add `{{parentCamel}}{{ChildPascal}}Cmd(cmd)` calls inside the parent's wrapper function.

   Flat underscore-joined files are the default. Generate a group as a `commands/<parent>/` subdirectory instead only when the user asks for directories — or when re-scaffolding a project whose previous layout used them. Shape and naming: [cobra-naming.md › Subdirectory-nested subcommands](cobra-naming.md#subdirectory-nested-subcommands-allowed-variant).

9. Copy the verbatim helper packages into `<root>` by running `"${SKILL-DIR}/copy_helper.sh" <root> --cmdsignals-full` (`main.go` calls `cmdsignals.NotifyContext`, so cobra scaffolds always pass `--cmdsignals-full`).

   This copies the `libver`, `cobralogger`, `userdir`, and `versioninfo` packages — each package's source **and** tests — plus the full `cmdsignals` package to their mirrored paths under `<root>`.

   `internal/scaffolding/libver/libver.go` arrives with the initial `Version` value `v0.0.0-devel` and the `kama bump-libver` directive. Nothing needs filling in.
   Releases run the external `kama bump-libver` through the `justfile`. No release code is generated into the project.

10. For each direct dep in `go.mod`: `go get <module>@latest` — using the correct `/vN` major path (e.g. `github.com/caarlos0/env/v11@latest`; confirm the current major first, see [Version policy](cobra-command-templates.md#gomod)).

    Exception: pin pre-release YAML with `go get go.yaml.in/yaml/v4@v4.0.0-rc.5` (or omit entirely for a JSON-only project).
11. `go mod tidy`.
12. Run the post-edit validation chain ([SKILL.md › Post-edit validation](../SKILL.md#post-edit-validation)).
13. Report the generated file list to the user.

### Cobra, multi-module

The repository root holds two modules, `<name>lib/` and `<name>cli/` (`<name>` without separators), plus a `go.work`.
Read [layout.md › Multi-module layout](layout.md#multi-module-layout) and [multi-module.md](multi-module.md) first.
The [path mapping](multi-module.md#path-mapping-in-a-multi-module-repository) translates every template below.

Library module (`<name>lib/`):

1. Write `<name>lib/go.mod`: `module <base>/<name>lib`, the `go` line, and only the service's dependencies (`caarlos0/env/v11`; YAML when chosen).
2. Write `<name>lib/config.go` from the [config template](config-source.md) with `package <name>lib`.
   `defaultConfigDir`, `EnvPrefix`, and `ENV_{{NAME_UPPER}}_CONF` keep the verbatim project name.
3. Write `<name>lib/<name>lib.go` with the package doc comment and the service type the CLI will construct.
   Write `<name>lib/version.go` with `Version()` only ([template](versioning.md#module-root-versiongo)).
4. Run `"${SKILL-DIR}/copy_helper.sh" <repo>/<name>lib --only libver,userdir`.
   Never copy a logger helper here (`cobralogger` imports cobra). See [multi-module.md › Helpers per module](multi-module.md#helpers-per-module).
5. `go get` the direct dependencies at their latest major, then `go mod tidy` inside `<name>lib/`.

CLI module (`<name>cli/`):

6. Write `<name>cli/go.mod`: `module <base>/<name>cli`, the `go` line, and the cobra-side dependencies of the [go.mod template](cobra-command-templates.md#gomod).
   Do not add a `require` for the library module yet, and never add a `replace`.
7. Write `cmd/<name>/main.go`, `cmd/<name>/commands/zz_root.go`, `commands/zz_logger.go`, `<name>cli/version.go` (`package <name>cli`), `commands/version.go`, `commands/config.go`, and the subcommand files as in [Cobra, single-module](#cobra-single-module) steps 2–3 and 5–8, inside `<name>cli/`.
   Imports of the service package use `<base>/<name>lib`; imports of copied helpers use `<base>/<name>cli/internal/scaffolding/...`; `commands/version.go` imports `root "<base>/<name>cli"`.
   Skip the `justfile` here. Step 11 writes it at the repository root.
8. Write `<name>cli/cli/config.go` (`RenderConfig`) and `<name>cli/internal/templateutil/templateutil.go`.
9. Run `"${SKILL-DIR}/copy_helper.sh" <repo>/<name>cli --cmdsignals-full`.
10. `go get` the direct dependencies at their latest major inside `<name>cli/`.

Workspace and resolution:

11. At the repository root: `go work init ./<name>lib ./<name>cli`, then `go work edit -go=<go version of the modules>`.
    Write `<repo>/justfile` and `<repo>/kama-tag-rc.yaml` with the release tasks ([blocks](versioning.md#just-tasks)).
12. In `<name>cli/`: run `go mod tidy -e`, because the library module has no release tag yet.
    Accept only the `cannot find module providing package <base>/<name>lib` error in its output.
    Later edits follow the same rule whenever the CLI imports a library package that the required tag lacks.
    After the first library tag, `go get <base>/<name>lib@<version>` and `go mod tidy`. See [multi-module.md › Requiring the library module](multi-module.md#requiring-the-library-module).
13. Run the post-edit validation chain inside **both** modules.
14. Report the generated file list and tell the user the CLI module is not releasable until the library module is tagged.

## New entry point (second binary)

Adding `cmd/<other>/` reuses the scaffold templates of the binary's CLI interface for the wiring layer, but the service package's placement depends on what the binary **is** — see [layout.md › Main vs utility entry points](layout.md#main-vs-utility-entry-points):

- **Main functionality** → top-level `./<other-without-separator>/` (a peer of `./<name-without-separator>/`, part of the module's public API). Multi-module: inside the library module.
- **Utility** (debug console, importer, admin helper, ...) → service code under `internal/` (e.g. `internal/<other-without-separator>/`), never top-level. Multi-module: inside the `internal/` of the module that holds `cmd/<other>/`.

**Ask the user which it is** before writing the service package, unless the request already says so. In a legacy-layout project, a main-functionality package follows the existing `pkg/` placement instead of the top level.

## Helper catalog

Copied helpers live under `internal/scaffolding/`. Project code never goes there.

Brief catalog only — full source lives at `${SKILL-DIR}/helpers/<source-path>/`.
The source path under `helpers/` mirrors the destination path under `<module-root>/`: `helpers/internal/scaffolding/cmdsignals/` → `<module-root>/internal/scaffolding/cmdsignals/`.

`"${SKILL-DIR}/copy_helper.sh" <module-root>` copies the default set (`libver`, `cobralogger`, `userdir`, `versioninfo` — source and tests — plus `cmdsignals/signals.go`).
Every run also copies `internal/scaffolding/README.md`.
A re-run overwrites every copied file except `libver/libver.go` and `cmdsignals/signals.go`. The script keeps those two when they exist, because they hold project values.

- `--cmdsignals-full` also copies the rest of `cmdsignals` (`notify.go` + tests). Cobra scaffolds always pass it.
- `--only <pkg>[,<pkg>...]` copies only the listed packages. Std modules and multi-module library modules always use it, because `cobralogger` imports cobra.
  A std module always lists `stdlogger`.
- `<module-root>` must already exist. In a multi-module repository, run the script once per module.

### Library packages (copied verbatim)

| Helper          | Import path                          | Purpose                                                                                                                                  | Signature(s)                                                                                                                                                                                                                                                                                                        | Use when                                                                                                              |
| --------------- | ------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| `cmdsignals`    | `{{MODULE}}/internal/scaffolding/cmdsignals`     | signal-cancellable root context for `SIGINT` / `SIGTERM`. Split in two: `signals.go` holds only the project-owned `ExitSignals` set (may evolve per project); `notify.go` is `atomicsignal.NotifyContext` (from `github.com/ngicks/go-common/atomicsignal`, external dep) with `ExitSignals` baked in as the canceling set; callers defer `n.Stop()` (and cancel) to release resources | `NotifyContext(ctx, signals ...os.Signal) (n *Notifier, ctx context.Context, cancel context.CancelCauseFunc)`, `CtxValueNotifier(ctx) (*Notifier, bool)` and `NewHandler(buffer, defaultHandler, handlers) *Handler` (stable proxies of the `atomicsignal` functions), `type Notifier = atomicsignal.Notifier` (methods `Run()` / `Stop()` / `Swap(*Handler)` / `Restore()`), `type Handler = atomicsignal.Handler`, `type SignalReceivedError = atomicsignal.SignalReceivedError` (stable re-exports; recover the cancellation cause via `context.Cause` + `errors.AsType`), `var ExitSignals [...]os.Signal` (project-owned) — callers never import `atomicsignal` directly | Cobra: always (`main.go` calls `NotifyContext`; copy with `--cmdsignals-full`). Std: only when a child process needs the terminal ([signal diversion](cli-cobra.md#signal-diversion) shows the pattern). |
| `libver`        | `{{MODULE}}/internal/scaffolding/libver`         | the module-wide, release-controlled `const Version` at a fixed path, tagged with the `//kama:textmod libver, format="ver"` directive; rewritten by `kama bump-libver`. Imported only by the root `version.go` | `Version` (a `const`; declared alone)                                                                                                                                                                                                                                                                               | Cobra: always. Std: with version output. Library-only: with a version. Multi-module: one copy per module. |
| `cobralogger`   | `{{MODULE}}/internal/scaffolding/cobralogger`    | the mandatory `*slog.Logger`: persistent `--log-format` / `--log-level`, `<NAME>_LOG_*` env overrides, caller-supplied defaults; `Level{Trace,Fatal}` constants reusable from `<name-without-separator>`. **Imports `github.com/spf13/cobra`**. See [logging.md](logging.md) | `RegisterFlags(cmd, defaultFormat string, defaultLevel slog.Level) *Config`, `ReadEnv(*Config, appName string, env []string) error`, `BuildLogger(*Config) *slog.Logger`, `BuildLoggerTo(*Config, io.Writer) *slog.Logger`, `type Config`, `Format{Text,JSON}`, `Level{Trace,Fatal}` | Cobra only (`zz_logger.go` imports it). Never in a std module or a multi-module library module. |
| `stdlogger`     | `{{MODULE}}/internal/scaffolding/stdlogger`      | `cobralogger` for the std `flag` package: `-log-format` / `-log-level` on a `*flag.FlagSet`. Standard library only | same as `cobralogger`, with `RegisterFlags(fs *flag.FlagSet, defaultFormat string, defaultLevel slog.Level) *Config` | Std only, always (`zzlogger.go` imports it). |
| `userdir`       | `{{MODULE}}/internal/scaffolding/userdir`        | app-agnostic **base**-dir resolvers for the per-user directories stdlib lacks: data (`$XDG_DATA_HOME`), state (`$XDG_STATE_HOME`), runtime (`$XDG_RUNTIME_DIR` — no spec default). XDG honored on Unix only, platform-native on macOS / Windows, mirroring `os.UserConfigDir`'s per-GOOS structure. The app-specific layer (appending `/<name>`, override merging) lives in scaffolded code — see [user-dirs.md](user-dirs.md). Config / cache need no helper: proxy `os.UserConfigDir` / `os.UserCacheDir` directly | `Data() (string, error)`, `State() (string, error)`, `Runtime() (string, error)` (unset / non-Unix → per-user fallback under `os.TempDir()`, warned in its doc-comment) | Copied with the default set; imported only when code writes a per-user file that is not the config file (see [user-dirs.md](user-dirs.md)). |
| `versioninfo`   | `{{MODULE}}/internal/scaffolding/versioninfo`    | the version data model: the project's `Version` with VCS info and build flags from `runtime/debug.ReadBuildInfo`, rendered as text or JSON. Imported only by the root `version.go` | `ReadVersionInfo(version string) Info`, `type Info` (JSON keys `version`, `commit`, `commit_time`, `modified`, `go_version`, `build_flags`), `type BuildFlag`, `(Info).WriteText(io.Writer) error`, `(Info).WriteJSON(io.Writer) error` | Cobra: always (the root `version.go` imports it). Std: with version output. |

### Cancellable stdio (external — nothing copied)

There is no bundled stdio helper. When code blocks on `os.Stdin` / `os.Stdout` / `os.Stderr` and must unblock on `ctx.Done()`, depend on the external `github.com/ngicks/go-common/iopipe` package (`go get github.com/ngicks/go-common/iopipe@latest` when first used):

- `iopipe.NewReader(os.Stdin)` / `iopipe.NewWriter(os.Stdout)` return pipe controllers; call their `Run(ctx)` in a goroutine (e.g. `sync.WaitGroup.Go`).
- `Pipe(ctx)` derives an `io.ReadCloser` / `io.WriteCloser` plus a channel that reports exactly once how the pipe ended: `nil` when every piped byte was consumed, else `*iopipe.CloseError` (delivered byte count + cause). Cancelling `ctx` closes the derived pipe with the context error.
- Closing a derived pipe pauses forwarding without closing or interrupting the underlying file; `Pipe` can be called again afterwards (at most one derived pipe is active at a time).

### Release tool (external — nothing copied)

Releases use `kama bump-libver`, run with `go run` from the `justfile`. No release code lives in the project.

```sh
just tag-release              # single-module: release, then start the next -devel cycle
just tag-release <name>lib    # multi-module: release one module, tagged <name>lib/vX.Y.Z
just tag-rc                   # tag rc.1, or the next rc.N
just tag-experimental         # tag devel.1 from devel, then devel.2
```

`kama bump-libver` finds the version by its directive, refuses on a dirty tree or an existing tag, rewrites, commits, tags, starts the next `-devel` cycle after a final release, and pushes the branch and tag atomically.
See [versioning.md › `kama bump-libver`](versioning.md#kama-bump-libver) for the flags and [versioning.md › `just` tasks](versioning.md#just-tasks) for the `justfile`.

### Templates (filled per project; not copied verbatim)

| Template | Destination | Purpose |
| --- | --- | --- |
| [`version.go`](versioning.md#module-root-versiongo) | `<root>/version.go` | The root package's version API: `Version()`, plus `VersionDetail` / `ReadVersionDetail()` in a module with a binary. With `libver`. |
| [`justfile`](versioning.md#just-tasks) | `<root>/justfile` (multi-module: repository root) | `tag-release`, `tag-rc`, `tag-experimental`, `bump-libver` over the pinned `kama`. With `libver`. Copied verbatim. |
| [`kama-tag-rc.yaml`](versioning.md#just-tasks) | beside the `justfile` | The `kama run` spec `tag-rc` computes the release candidate version with. With `libver`. Copied verbatim. |
| [`cmd/{{NAME}}/main.go` (std)](cli-std.md#cmdnamemaingo-template) | `<root>/cmd/<name>/main.go` | Std interface: help message, flag block, `main`, `run`. |
| [`{{NAME}}/config.go`](config-source.md) | `<root>/<name-without-separator>/config.go` | Top `const` block, `Config` + `DefaultConfig`, `PartialConfig` + `Apply`, `unmarshalConfigFile`, and `LoadConfig` (defaults < file < env). Cobra: always. Std: optional. |
| [`{{NAME}}/cli/config.go`](config-rendering.md#namecliconfiggo-presentation) | `<root>/<name-without-separator>/cli/config.go` | `RenderConfig` + `TemplateFuncHelp`. Writes to the passed `io.Writer`. |
| [`internal/templateutil/templateutil.go`](config-rendering.md#internaltemplateutiltemplateutilgo-shared-template-funcs) | `<root>/internal/templateutil/templateutil.go` | Shared `text/template` `FuncMap` and `FuncDocs` / `FuncHelp`, kept in lockstep by a test. |
| [`commands/zz_logger.go`](logging.md#cmdnamecommandszz_loggergo) | `<root>/cmd/<name>/commands/zz_logger.go` | Cobra: the project's log defaults, `registerLogFlags`, `newLogger`, `fallbackLogger`. |
| [`zzlogger.go` (std)](logging.md#cmdnamezzloggergo) | `<root>/cmd/<name>/zzlogger.go` | Std: the project's log defaults, `registerLogFlags`, `newLogger`. |
| Cobra command templates | `<root>/cmd/<name>/...` | Cobra interface: `main.go`, `zz_root.go`, leaves, groups, `version.go`, `config.go`. See [cobra-command-templates.md](cobra-command-templates.md). |
