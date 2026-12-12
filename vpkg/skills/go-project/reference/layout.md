# Layout, naming & anti-patterns

The Layout fixes how the repository splits into Go modules.
It applies to every Go project, with or without a binary.
A library-only project defaults to the single-module layout and omits `cmd/`.
A `std` CLI defaults to the single-module layout.
A third-party CLI framework (cobra, urfave/cli) defaults to the multi-module layout, so the library module never depends on the framework.
An existing project keeps the layout it already has.

The other references write paths in single-module form (`internal/...`, `cmd/<name>/...`, `<name-without-separator>/config.go`).
[Path mapping in a multi-module repository](#path-mapping-in-a-multi-module-repository) translates them.

## Contents

- [Single-module layout](#single-module-layout)
- [Multi-module layout](#multi-module-layout)
  - [Path mapping in a multi-module repository](#path-mapping-in-a-multi-module-repository)
  - [Helpers per module](#helpers-per-module)
  - [`go.work` and dependency resolution](#gowork-and-dependency-resolution)
  - [Requiring the library module](#requiring-the-library-module)
  - [Release order](#release-order)
  - [Adding more modules](#adding-more-modules)
- [Main vs utility entry points](#main-vs-utility-entry-points)
- [External command wrappers (`internal/commwrap/`)](#external-command-wrappers-internalcommwrap)
- [Public RPC API (`api/`)](#public-rpc-api-api)
- [Package name (`<name-without-separator>/`)](#package-name-name-without-separator)
- [Service method options](#service-method-options-name-without-separator)
- [Anti-patterns](#anti-patterns)

## Single-module layout

```
<module-root>/
├── go.mod
├── justfile                             # with libver: the bump-libver / bump-prerelease / bump-release tasks
├── version.go                           # with libver: the root package; Version(), VersionDetail, ReadVersionDetail()
├── cmd/
│   └── <name>/                          # contents depend on the CLI interface
│       ├── main.go                      # std: almost the whole CLI; cobra: signal wiring only
│       └── commands/                    # cobra only; see cli-cobra.md
├── internal/
│   ├── cmdsignals/                      # cobra: always; std: optional
│   ├── commwrap/                        # only when the project runs external commands
│   │   └── <command-name>cli/           # one package per wrapped command (skopeo → skopeocli/)
│   ├── libver/                          # cobra: always; std: when the tool prints a version
│   ├── loggerfactory/                   # cobra only (imports cobra)
│   ├── templateutil/                    # with the config subcommand / config rendering
│   ├── userdir/                         # copied with the default helper set; imported on demand
│   └── versioninfo/                     # with libver in a module with a binary
├── api/                                 # only when the project exposes a public RPC API
├── pkg/                                 # every Go package NOT specific to <name-without-separator>
│   └── <pkgname>/
└── <name-without-separator>/            # the service package: the project's MAIN functionality
    ├── config.go                        # cobra: always; std: optional
    ├── <service>.go
    └── cli/                             # CLI-presentation code (printing, prompts, tables, colors)
        └── config.go                    # RenderConfig, with the config subcommand
```

The CLI interface fills `cmd/<name>/`: see [cli-std.md](cli-std.md) and [cli-cobra.md › Command tree layout](cli-cobra.md#command-tree-layout).

The placeholder `<name-without-separator>` names an importable Go package directory.
It follows Go package-name convention: the project name with every `-` / `_` stripped (see [Package name](#package-name-name-without-separator)).
`cmd/<name>/` keeps the verbatim project name.

Why this shape:

- `cmd/<name>/` lets a second binary arrive as `cmd/<other>/` with no churn.
- `internal/` holds every internal helper package in one module-root tree.
  Both `./cmd` and `./<name-without-separator>` can import it, and Go's `internal/` rule blocks other modules.
- `internal/loggerfactory/` is shared code: `<name-without-separator>` imports its level constants (`LevelTrace`, `LevelFatal`).
  That cross-package use is why the logger glue is a library under `internal/`.
- `<name-without-separator>/` holds the actual service as a top-level package at the module root.
  `./cmd` is wiring: flags, positional args, and logger-only env vars feed a service built from `<name-without-separator>`.
  - The top level is reserved for **main** functionality. See [Main vs utility entry points](#main-vs-utility-entry-points).
  - Std interface: logic may live in `package main` while the tool is small. [cli-std.md](cli-std.md#when-logic-leaves-package-main) says when it moves here.
  - An older revision placed the service at `pkg/<name-without-separator>/`. That **legacy variant** stays where it is; migrate to the top level only on explicit user request.
- `pkg/` holds every other Go package: code not specific to the service (a generic parser, a reusable client).
  - The placement rule in full: main functionality → top level; not specific to the service → `pkg/<pkgname>/`; must stay unimportable from other modules → `internal/`; a wrapper around an external command → `internal/commwrap/<command-name>cli/`.
  - `<pkgname>` follows the same no-separator rule as `<name-without-separator>`.
- `api/` holds the public RPC API schema and its generated code. See [Public RPC API](#public-rpc-api-api).
- `<name-without-separator>/cli/` holds CLI-presentation code. Run functions call into it and return its error.
- The version splits across `internal/libver` (the constant), the root package `version.go` (the public version API), and `internal/versioninfo` (build info and rendering). See [versioning.md](versioning.md).
  - The root package at `<module-root>/` holds only `version.go`. Its package name is the module path's last element without separators, so it usually equals `<name-without-separator>`.
  - `commands/version.go` and a std `main.go` import it as `root "{{MODULE}}"` to keep it apart from the service package.
  - A library-only project has no separate service directory, so `version.go` joins its existing root package.

## Multi-module layout

One repository holds several Go modules.
The default split separates the library from the CLI:

```
<repo-root>/
├── go.work                              # committed; lists every module
├── justfile                             # release tasks for every module
├── <name>lib/                           # module <base>/<name>lib
│   ├── go.mod
│   ├── <name>lib.go                     # package <name>lib: the service package
│   ├── version.go                       # Version()
│   ├── config.go                        # Config, PartialConfig, LoadConfig
│   ├── internal/
│   │   ├── libver/                      # the library module's own version
│   │   └── userdir/                     # when the service resolves per-user dirs
│   ├── pkg/
│   │   └── <pkgname>/
│   └── api/                             # only with a public RPC API
└── <name>cli/                           # module <base>/<name>cli
    ├── go.mod                           # requires <base>/<name>lib at a tagged version
    ├── version.go                       # package <name>cli: Version(), VersionDetail, ReadVersionDetail()
    ├── cmd/
    │   └── <name>/
    │       ├── main.go
    │       └── commands/                # cobra interface
    ├── cli/                             # package cli: CLI presentation
    │   └── config.go
    └── internal/
        ├── cmdsignals/
        ├── libver/                      # the CLI module's own version
        ├── loggerfactory/
        ├── templateutil/
        ├── userdir/
        └── versioninfo/
```

- `<name>` in `<name>lib` and `<name>cli` is the no-separator form, because both are importable path segments (`my-tool` → `mytoollib/`, `mytoolcli/`).
  `cmd/<name>/` keeps the verbatim project name.
- `<base>` is the repository's module path prefix (`github.com/watage/mytool`), so the modules are `github.com/watage/mytool/mytoollib` and `github.com/watage/mytool/mytoolcli`.
- The library module's root package `<name>lib` is the service package. It replaces the single-module `<name-without-separator>/` directory.
- The CLI module holds no business logic. Its `cli/` package renders output and imports `<name>lib` for types.
- The CLI module's root package `<name>cli` holds only `version.go`.
- No `go.mod` sits at the repository root.

### Path mapping in a multi-module repository

The shared references (configuration, config source, user dirs, versioning, workflows) and the cobra templates use single-module paths.
Translate them with this table:

| Single-module path or placeholder | Multi-module location |
| --- | --- |
| `<name-without-separator>/` (service package) | `<name>lib/` module root, `package <name>lib` |
| `<name-without-separator>/config.go` | `<name>lib/config.go` |
| `<name-without-separator>/cli/` | `<name>cli/cli/` |
| `cmd/<name>/...` | `<name>cli/cmd/<name>/...` |
| `pkg/<pkgname>/`, `api/` | inside `<name>lib/` |
| `internal/<helper>/` | `internal/<helper>/` of the module whose code imports it |
| `{{MODULE}}/{{NAME}}` import | `<base>/<name>lib` |
| `{{MODULE}}/{{NAME}}/cli` import | `<base>/<name>cli/cli` |
| `{{MODULE}}/cmd/{{NAME}}/commands` import | `<base>/<name>cli/cmd/<name>/commands` |
| `{{MODULE}}/internal/<helper>` import | `<base>/<name>lib/internal/<helper>` or `<base>/<name>cli/internal/<helper>`, matching the importing file's module |
| `version.go` at the module root | `<name>lib/version.go` (`Version()` only) and `<name>cli/version.go` (`package <name>cli`) |
| `root "{{MODULE}}"` import | `root "<base>/<name>cli"` from the CLI module |
| `justfile` at the module root | `justfile` at the repository root |
| `package {{NAME}}`, `{{NAME}}.LoadConfig` | `package <name>lib`, `<name>lib.LoadConfig` |

These keep the verbatim project name in both layouts: `defaultConfigDir`, `EnvPrefix`, the `{{NAME_UPPER}}_CONF` variable, the cobra `Use:` string, and the `/<name>` user-dir suffix.

### Helpers per module

Go's `internal/` rule stops at module boundaries.
The CLI module cannot import `<name>lib/internal/...`, and the library module cannot import `<name>cli/internal/...`.
Each module therefore carries its own copy of the helpers it uses.

Run `copy_helper.sh` once per module, passing that module's root:

- CLI module: `copy_helper.sh <repo>/<name>cli --cmdsignals-full` (cobra interface) copies `cmdsignals`, `libver`, `loggerfactory`, `userdir`, and `versioninfo`.
  Write `internal/templateutil` there by hand with the config subcommand.
- Library module: `copy_helper.sh <repo>/<name>lib --only libver,userdir`.
  Drop `userdir` from the list when the service resolves no per-user directory.
- Never copy `loggerfactory` into the library module.
  It imports `github.com/spf13/cobra`, and `go mod tidy` would add cobra to the library's `go.mod`.
  When library code logs at the trace or fatal level, declare the two levels in `<name>lib/internal/loglevel/loglevel.go`:
  `LevelTrace = slog.Level(-8)` and `LevelFatal = slog.Level(12)`.
  `loggerfactory` in the CLI module renders the same numeric values.

Each module owns its `internal/libver/libver.go`, its root `version.go`, and its own version.
See [versioning.md › Multi-module versions](versioning.md#multi-module-versions).

### `go.work` and dependency resolution

- Commit a `go.work` at the repository root that lists every module (`go work init ./<name>lib ./<name>cli`).
  - `go work init` writes the running toolchain's version into the `go` line. Align it with the modules: `go work edit -go=<go version of go.mod>`.
  - Inside the workspace, the CLI module compiles against the library module's working tree, so cross-module changes build and test together before any release.
- Never add `replace` directives to a module's `go.mod`.
  `go install <base>/<name>cli/cmd/<name>@<version>` refuses a module whose `go.mod` holds a `replace`.
- `go install ...@<version>` ignores `go.work`, so a published CLI module resolves the library from its `require` line alone.
- `go vet ./...` and `go test ./...` run inside one module.
  From the repository root, `./...` matches no package; list the modules instead (`go vet ./<name>lib/... ./<name>cli/...`).

### Requiring the library module

The CLI module `require`s a real tagged version of the library module.

Even in workspace mode the go command fetches the `go.mod` of every required version.
A placeholder such as `require <base>/<name>lib v0.0.0` therefore breaks `go build` inside the workspace.

Before the library module has its first tag:

- Leave the library out of the CLI module's `go.mod`.
- `go build`, `go vet`, and `go test` succeed in workspace mode.
- `go mod tidy` in the CLI module fails with `cannot find module providing package <base>/<name>lib`.
- Run `go mod tidy -e` instead. It records every other dependency and leaves the library unrequired.
  `-e` hides every error, so read its output and accept only the library-resolution error.
- `GOWORK=off go build ./...` fails until the requirement exists. The CLI module is not releasable yet.

After the library module is tagged and pushed:

1. In the CLI module: `go get <base>/<name>lib@<name>lib-version` (the bare `vX.Y.Z` of the tag).
2. `go mod tidy` now succeeds without `-e`, as long as the CLI imports only library packages that the required tag contains.
3. Before releasing the CLI module, check it against the tagged library: `GOWORK=off go build ./... && GOWORK=off go test ./...`.
   A CLI change that relies on unreleased library code passes in the workspace and fails here.

The same tidy failure returns whenever the CLI imports a library package that the required tag lacks.
Tidy reports `module <base>/<name>lib@latest found (vX.Y.Z), but does not contain package ...`.
Use `go mod tidy -e` with the same output check until the next library release, then bump the requirement.
A new function in an existing package does not trigger this. Tidy only resolves packages.

### Release order

Release the library module first, then the CLI module, from the repository root.
Each run of `just bump-release <module-dir>` releases one module with a prefixed tag (`<name>lib/v0.2.0`, `<name>cli/v0.2.0`).

1. Release the library module: `just bump-release <name>lib`.
2. In the CLI module, bump the requirement: `go get <base>/<name>lib@v0.2.0`, `go mod tidy`, run the `GOWORK=off` check, commit.
3. Release the CLI module: `just bump-release <name>cli`.

Run the steps one by one. A recipe that chains both releases skips step 2.
See [versioning.md › Submodule tags](versioning.md#submodule-tags) for how `kama bump-libver` handles prefixes.

### Adding more modules

Split off another module only when a part's dependencies or release cadence differ from its neighbours.

- Examples: generated RPC code with its own toolchain dependencies, or a heavy optional integration (a cloud SDK, a database driver) that most consumers do not need.
- Each new module gets its own `go.mod`, its own entry in `go.work`, its own `internal/`, and its own prefixed tags.
- Ask the user before splitting. Do not split speculatively.

## Main vs utility entry points

`cmd/<name>/` maps to the top-level service package `./<name-without-separator>/` only when that binary is a **main functionality** of the project.

A project may grow additional binaries (`cmd/<other>/`) that are merely utilities: a debug console, a data importer, an admin helper. Those do **not** earn a top-level package.

- **Main functionality** → service code lives at the top level: `./<other-without-separator>/`.
  The project then has two peer service packages at the module root, both part of its public Go API surface.
  Multi-module: the new service package goes into the library module (`<name>lib/<other-without-separator>/`).
- **Utility** → service code lives under `internal/` (e.g. `internal/<other-without-separator>/`), keeping the module's importable surface to the main package(s).
  Multi-module: use the `internal/` of the module that holds the utility's `cmd/<other>/`.
- The `cmd/<other>/` wiring layer is identical either way. Only the service package's placement changes.
- **When adding a new entry point, ask the user which it is**, unless the request already says so.
  The top level is a public-API statement, not a dumping ground.
- The scaffold's first binary needs no ask: it carries the project's name and is the main functionality by definition.
- If a would-be top-level package name collides with a reserved directory (`cmd`, `internal`, `api`, or `pkg`), stop and ask the user for an alternative name.

## External command wrappers (`internal/commwrap/`)

Every wrapper around an external command-line tool lives at `internal/commwrap/<command-name>cli/`.
The project calls the external command only through that package.

- One package wraps one command: `skopeo` → `internal/commwrap/skopeocli/`, `package skopeocli`.
- `<command-name>` follows the no-separator rule of [Package name](#package-name-name-without-separator): `docker-compose` → `dockercomposecli/`.
- The wrapper package owns the argument construction and the output parsing for its command.
- Other packages import the wrapper. They never call `os/exec` for that command themselves.
- Create `internal/commwrap/` only when the project runs an external command.
- Multi-module: use the `internal/commwrap/` of the module whose code runs the command.

The package contents follow [commwrap.md](commwrap.md): one file per wrapped subcommand, the copied help text, the option structs, and the version tracking.
Read it before writing or updating a wrapper.

## Public RPC API (`api/`)

Optional top-level directory holding the project's **public RPC API**: the schema sources and the code generated from them.
Multi-module: `api/` lives in the library module, or in its own module when its generated code's dependencies differ (see [Adding more modules](#adding-more-modules)).

Create it only when the project actually exposes an RPC API — never speculatively.

```
<module-root>/api/
├── buf.yaml                     # buf module config — lives here, not at the module root
├── gen/                         # generated code, committed
│   ├── proto/
│   │   ├── go/                  # Go stubs — imported by <name-without-separator>/, never called directly from ./cmd
│   │   └── <lang>/              # one directory per additional target language
│   └── <schema format>/         # generated code for a non-proto schema format
└── schema/
    └── proto/                   # or another schema format's directory (openapi/, jsonschema/, ...)
        └── <prefix>/<name-without-separator>/v1/<name-without-separator>.proto
```

Rules:

- **Prefer `buf`.** Consequently write **`proto3` only** — never `proto2` — for protocol buffers.

  `buf.yaml` lives under `./api` (alongside `buf.gen.yaml` when code is generated), with `api/schema/proto` as the module's proto root.
- **Always prefix the proto package/service path** with `<username>` or `<organizationname>` (or both) so it cannot collide with other projects' schemas.

  `<prefix>` in the tree above is that segment — e.g. `watage/mytool/v1/mytool.proto` with `package watage.mytool.v1;`.
- **Resolving the prefix convention**, in order:
  1. An explicit user instruction for the name — use it verbatim.
  2. A convention already present in the repo (existing `api/schema` paths, proto `package` lines) — follow it.
  3. Neither — **ask the user** which prefix (username, organization, or both) to use before writing any schema.
- Generated code lands under `api/gen/<format>/<lang>/` and is committed; regenerate rather than hand-edit.

  The service package `<name-without-separator>/` implements the generated interfaces; `./cmd` stays wiring-only, as always.

## Package name (`<name-without-separator>/`)

The top-level `<name-without-separator>/` is an importable Go package, so the **name part must follow Go convention: no hyphens (`-`), no underscores (`_`)** — the placeholder is spelled `-without-separator` to keep that rule in view.

Derive it from the project name by stripping those characters — `my-tool` → `mytool/` with `package mytool`.

The binary directory `cmd/<name>/`, the env prefix, and the `os.UserConfigDir()/<name>/` path keep the verbatim project name.
Cobra interface: the `Use:` string keeps it too.
Multi-module: the module directories `<name>lib/` and `<name>cli/` use the stripped form.

- In the templates, `{{NAME}}` resolves to this sanitized form wherever it appears as a **Go package identifier or inside the service import path** — `package {{NAME}}`, `{{NAME}}/config.go`, `import "{{MODULE}}/{{NAME}}"`, `{{NAME}}.LoadConfig`.

  When the project name is already a valid identifier (the common case, e.g. `mytool`), the sanitized and verbatim forms coincide and there is nothing to strip.
- Because the directory name, the `package` clause, and the import path now all agree, the import needs **no alias**: write `import "{{MODULE}}/mytool"`, not `import mytool "{{MODULE}}/my-tool"`.
- In a legacy-layout project the same rules apply at `pkg/<name-without-separator>/` — keep the `pkg/` placement there.

## Service method options (`<name-without-separator>`)

Exported service methods take their per-call options as a **single option struct named `<Method>Option`** — the method name plus the singular `Option` suffix.

- **Always emit the option struct.** A method's optional/tunable inputs go in one `<Method>Option` value parameter, placed after `ctx` and the required target arguments — not as a tail of positional parameters.

  `Serve` → `ServeOption`, `Fetch` → `FetchOption`, `DryRun` → `DryRunOption`.
- **The suffix is singular `Option`**, never `Options`, `Params`, `Config`, or an `Opt` abbreviation.

  (The service's layered `Config` is a different thing — process-wide configuration, not per-call options; see [configuration.md](configuration.md).)
- **Facade methods embed, never re-define.** When a method `XX` is merely a facade that calls other exported methods, `XXOption` does **not** re-declare fields for those callees.

  Instead it **embeds** each callee's option struct (`YYOption` for every exported `YY` the facade calls), plus only the fields the facade itself consumes.

  The facade then passes each embedded value through verbatim: `s.YY(ctx, target, opt.YYOption)`.

```go
type FetchOption struct {
	Depth int
	Force bool
}

func (s *Service) Fetch(ctx context.Context, repo string, opt FetchOption) error { /* ... */ }

type CheckoutOption struct {
	Branch string
}

func (s *Service) Checkout(ctx context.Context, repo string, opt CheckoutOption) error { /* ... */ }

// Sync is a facade over Fetch + Checkout: SyncOption embeds their option
// structs instead of re-declaring Depth / Force / Branch.
type SyncOption struct {
	FetchOption
	CheckoutOption
}

func (s *Service) Sync(ctx context.Context, repo string, opt SyncOption) error {
	if err := s.Fetch(ctx, repo, opt.FetchOption); err != nil {
		return err
	}
	return s.Checkout(ctx, repo, opt.CheckoutOption)
}
```

Why:

- The run functions under `./cmd` construct one literal per call; embedding keeps the facade's flag wiring in sync with the callees' options automatically.
- Adding a field to `FetchOption` reaches every facade that embeds it — no drift, no field-by-field copying inside the facade.

## Anti-patterns

These apply to both CLI interfaces.
Cobra-specific anti-patterns live in [cli-cobra.md › Cobra anti-patterns](cli-cobra.md#cobra-anti-patterns).

### Layout & file placement

- **`main.go` at the module root.** The entrypoint lives at `cmd/<name>/main.go`, so a second binary needs no import-path churn.
- **Helper packages under `cmd/<name>/` or a separate `cmd/internal/` tree.** Every internal helper lives under the module-root `internal/`.
- **Vendoring release code into the project.** The release flow is the external `kama bump-libver`, run through the `justfile` tasks (see [versioning.md › `just` tasks](versioning.md#just-tasks)).
  Do not add release code, release shell scripts, or a Makefile to the project.
- **Vendoring a stdio-pipe helper into the project (e.g. a legacy `internal/stdiopipe/`).** Cancellable `os.Stdin` / `os.Stdout` / `os.Stderr` comes from the external `github.com/ngicks/go-common/iopipe` package — see [workflows.md › Cancellable stdio](workflows.md#cancellable-stdio-external--nothing-copied). Add the dependency only when concrete code needs it. (A project scaffolded by an older skill revision may still carry `internal/stdiopipe/` — leave it; migrate only on explicit user request.)
- **Placing a new service package under `pkg/` in a top-level-layout project — or migrating a legacy `pkg/<name-without-separator>/` to the top level unprompted.** The service package lives at the module root (`./<name-without-separator>/`); for the **service** package, `pkg/` is only the legacy placement — its current role is housing non-service packages.

  Whichever shape a project already has must survive edits and re-scaffolding: new files follow the existing placement, and migration between the two happens only on explicit user request.
- **Putting a general-purpose package anywhere but `pkg/`.** A Go package not specific to `<name-without-separator>` goes under `pkg/<pkgname>/` — not at the module root (a public-API statement reserved for main functionality), not inside the service package, and not under `internal/` unless it genuinely must be unimportable from other modules.
  External command wrappers are the exception: they go under `internal/commwrap/`.
- **Calling an external command from scattered packages, or placing its wrapper outside `internal/commwrap/`.** One package per command, `internal/commwrap/<command-name>cli/`, holds every invocation. See [External command wrappers](#external-command-wrappers-internalcommwrap).
- **Giving a utility binary a top-level service package.** Only a **main** functionality earns `./<other-without-separator>/`; a utility's service code goes under `internal/`.

  When it is not clear which kind a new entry point is, ask — see [Main vs utility entry points](#main-vs-utility-entry-points).
- **Generating `api/` speculatively, using `proto2`, or writing an unprefixed proto package path.** See [Public RPC API](#public-rpc-api-api).
- **Hyphens or underscores in the `<name-without-separator>` directory.** It is an importable package: `mytool/`, never `my-tool/` or `my_tool/`. See [Package name](#package-name-name-without-separator).
- **Putting CLI-presentation code under `./cmd`** once the project has a service package. Printing, prompts, tables, color, and spinners live in `<name-without-separator>/cli/`.

### Multi-module

- **`replace` directives in a module's `go.mod`.** They break `go install <module>/cmd/<name>@<version>`. Use the committed `go.work`.
- **A placeholder `require <base>/<name>lib v0.0.0` in the CLI module.** The go command fetches the required version's `go.mod` even in workspace mode, so the placeholder breaks the build. See [Requiring the library module](#requiring-the-library-module).
- **Copying `loggerfactory` into the library module.** It imports cobra. See [Helpers per module](#helpers-per-module).
- **Importing another module's `internal/` package.** Go rejects it. Copy the helper into each module that needs it.
- **Running the validation chain only at the repository root.** `./...` stops at module boundaries. Run it in every touched module.
- **Splitting modules speculatively.** Split only for different dependencies or release cadence, and ask first.
- **Releasing the CLI module before the library module it needs.** Release the library, bump the requirement, then release the CLI.

### Service method options

- **Passing a service method's options as positional parameters** (a tail of `depth int, force bool, ...` after the target args). Per-call options go in a single struct named `<Method>Option` — see [Service method options](#service-method-options-name-without-separator).
- **Naming the option struct anything other than `<Method>Option`.** Not `ServeOptions`, `ServeParams`, `ServeConfig`, `ServeOpt` — the singular `Option` suffix on the method name is the convention.
- **Re-declaring callee option fields in a facade's option struct.** When method `XX` merely calls other exported methods, `XXOption` must **embed** each callee's `YYOption` (passing it through as `opt.YYOption`), not copy its fields.

  Copied fields drift the moment a callee's option grows.

### Versioning

- **Hand-editing `const Version = "..."` outside a release.** Use the `just bump-*` tasks. Manual edits drift from the tag and commit pair the tool produces.
- **Renaming `Version`, switching it to `var`, or dropping the `//kama:textmod libver, format="ver"` directive.** `kama bump-libver` finds the version by the directive above a single `const Version = "..."`.

  A `var` buys nothing: `-ldflags=-X` is redundant under the rewrite-and-commit flow, and tests do not need to swap the value.

- **Adding anything beyond `const Version` to `internal/libver/libver.go`.** The package pins one constant at one fixed path, with no imports and no other symbols.

  Build info and rendering live in `internal/versioninfo`. The public API lives in the root `version.go`.
- **Importing `internal/libver` or `internal/versioninfo` outside the root `version.go`.** Every other package reads the version through `root.Version()` or `root.ReadVersionDetail()`.
- **Putting the version API in the service package of a single-module project.** It goes in the module-root `version.go`, which never imports the service package.
- **Importing the module root package without the `root` alias in `commands/version.go` or a std `main.go`.** The alias keeps it apart from the service package of the same name.
- **Chaining several module releases in one `just` recipe.** Release one module per run, following [Release order](#release-order).
- **Pinning kama in more than one place.** The `kama` variable of the `justfile` holds the only pin.
- **Sharing one `libver` across modules.** Each module has its own `internal/libver/libver.go`, its own root `version.go`, and its own tags.

### Configuration model

- **Decoding the config file (or env) into a defaults-populated struct.** Decode into a **fresh zero `PartialConfig`** (all `nil`) and let `Apply` do the merge.

  Unmarshaling JSON into an already-populated struct hits the v1 `encoding/json` merge edge cases; keep `unmarshalConfigFile` decode-only.

- **Decoding the file straight into `Config`, or hand-rolling per-layer overlay code.** The file and env both decode/build into `PartialConfig` and merge through the one `Apply` method.

  Do not write separate `if x != "" { cfg.X = x }` overlay loops per layer — that is the duplicated, drift-prone ceremony `Apply` exists to replace.

  `Config` is materialized-only; nothing decodes into it.

- **Getting the merge kind wrong in `Apply`.** Scalars and slices **overwrite** (a non-nil incoming value replaces); nested structs and maps **deep-merge** (recurse / key-union).

  Do not element-wise-merge a slice, and do not blind-overwrite a nested sub-config or map (that silently clears the user's other keys).

  Allocate a fresh map when merging so `Apply` does not mutate its base.
- **Putting pointers on `Config` fields.** `Config` is the materialized type — value fields only; it always holds a concrete, fully-merged value.

  The present/absent distinction lives in `PartialConfig` (`*T`, `*PartialSub`, nil map/slice), never in `Config`.

  (Sole exception: a field the _service_ genuinely needs as three-state at runtime, with no sensible default.)

- **Letting `Config` and `PartialConfig` drift.** They mirror each other field-for-field with identical json tags (and each nested `Sub` / `PartialSub` pair likewise).

  Adding a field means touching both, plus the `Apply` line and the env read — see the add-a-field checklist in [configuration.md](configuration.md#lint-growth-and-adding-a-field).

- **Using `,omitempty` on `PartialConfig`'s JSON tag.** The JSON tag uses `,omitzero` (Go 1.24+): `,omitempty` drops a non-nil empty slice/map on marshal — erasing the "present, overwrite with empty" signal — and an untagged field serializes every absent field as explicit `null`.

  `,omitzero` drops only true absence (nil) and keeps explicit zeros.

  (The YAML tag _must_ use `,omitempty` because YAML has no `omitzero`; that's an accepted limitation — JSON is the faithful medium for serializing a partial. `Config` itself takes no omit option on either tag, since config rendering prints the full resolved config.)
- **Giving config fields only one format's tags.** Every `Config` / `PartialConfig` field carries **both** `json:` and `yaml:` tags, even in a single-format project, so adopting or switching format never touches the field set.

  Omitting the `yaml:` tag makes a YAML key silently fall back to Go's field-name casing.

- **Loading and blending more than one config file.** There is exactly one config file per run.

  In _both_ mode, `configPath` returns the first existing of `config.yaml` → `config.yml` → `config.json` (YAML wins) and stops; do **not** read several and merge them.

  The layering is `defaults < (one) file < env < flags`, never `defaults < json-file < yaml-file`.

- **Binding service-config flags directly into `Config` (`&cfg.Field`).** That lets a flag's default clobber file/env values, inverting the `defaults < file < env < flags` order.

  Bind to locals and overlay only the explicitly-set ones — see [configuration.md › Flag overlay](configuration.md#flag-overlay-the-flags-win-step-in-cmd). (`loggerfactory` is the lone env-over-flags exception, and only for logger config.)

- **Hand-building the config path as `$HOME/.config/...`.** Use `os.UserConfigDir()` — it honors `$XDG_CONFIG_HOME` and is platform-native on macOS / Windows.

  Resolution order: `--config` flag, then `$<NAME>_CONF`, then `os.UserConfigDir()`.

- **Writing app files into a `~/.<name>/` home-dir dotdir, or hand-building any other XDG path (`$HOME/.cache/...`, `$HOME/.local/share/...`).** The home directory takes no per-app subdirectory at all — `~/.<name>` is the legacy layout the XDG spec replaces.

  Resolve cache via `os.UserCacheDir()`, and data / state / runtime via the `internal/userdir` helper, appending `/<name>` in the app-specific layer — see [user-dirs.md](user-dirs.md).
