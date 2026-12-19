# Layout, naming & anti-patterns

The Layout fixes how the repository splits into Go modules.
It applies to every Go project, with or without a binary.
A library-only project defaults to the single-module layout and omits `cmd/`.
A `std` CLI defaults to the single-module layout.
A third-party CLI framework (cobra, urfave/cli) defaults to the multi-module layout, so the library module never depends on the framework.
An existing project keeps the layout it already has.

The other references write paths in single-module form (`internal/...`, `cmd/<name>/...`, `<name-without-separator>/config.go`).
[multi-module.md › Path mapping in a multi-module repository](multi-module.md#path-mapping-in-a-multi-module-repository) translates them.

## Contents

- [Single-module layout](#single-module-layout)
- [Multi-module layout](#multi-module-layout)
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
├── .gitignore                           # with libver: ignores ver.json, the version document of kama ver
├── justfile                             # with libver: the tag-release / tag-rc / tag-experimental / ver tasks
├── version.go                           # with libver: the root package; Version(), VersionDetail, ReadVersionDetail()
├── cmd/
│   └── <name>/                          # contents depend on the CLI interface
│       ├── main.go                      # std: almost the whole CLI; cobra: signal wiring only
│       ├── zzlogger.go                  # std only: logger defaults and factory
│       └── commands/                    # cobra only; see cli-cobra.md
├── internal/
│   ├── commwrap/                        # only when the project runs external commands
│   │   └── <command-name>cli/           # one package per wrapped command (skopeo → skopeocli/)
│   ├── templateutil/                    # with the config subcommand / config rendering
│   └── zzscaffolding/                   # copied helpers only; copy_helper.sh overwrites them
│       ├── README.md                    # copied on every run
│       ├── cmdsignals/                  # cobra: always; std: optional
│       ├── cobralogger/                 # cobra only (imports cobra)
│       ├── libver/                      # cobra: always; std: when the tool prints a version
│       ├── stdlogger/                   # std only
│       ├── userdir/                     # copied with the default helper set; imported on demand
│       └── versioninfo/                 # with libver in a module with a binary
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
- `internal/zzscaffolding/` holds only the helpers that `copy_helper.sh` copies. Project code never goes there.
  A re-run of the script overwrites the copied files there and leaves project packages untouched.
  It keeps an existing `libver/libver.go` and `cmdsignals/signals.go`, because those two hold project values.
- The logger helper is shared code: `<name-without-separator>` imports its level constants (`LevelTrace`, `LevelFatal`).
  A cobra project imports them from `internal/zzscaffolding/cobralogger`, and a std project from `internal/zzscaffolding/stdlogger`.
  That cross-package use is why the logger helper is a library under `internal/zzscaffolding/`. See [logging.md](logging.md).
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
- The version splits across `internal/zzscaffolding/libver` (the constant), the root package `version.go` (the public version API), and `internal/zzscaffolding/versioninfo` (build info and rendering). See [versioning.md](versioning.md).
  - The root package at `<module-root>/` holds only `version.go`. Its package name is the module path's last element without separators, so it usually equals `<name-without-separator>`.
  - `commands/version.go` and a std `main.go` import it as `root "{{MODULE}}"` to keep it apart from the service package.
  - A library-only project has no separate service directory, so `version.go` joins the root package beside `go.mod`, or starts it there (see [versioning.md › Module-root `version.go`](versioning.md#module-root-versiongo)).

## Multi-module layout

One repository holds several Go modules.
The default split separates the library from the CLI:

```
<repo-root>/
├── go.work                              # committed; lists every module
├── .gitignore                           # ignores ver.json, the version document of kama ver
├── justfile                             # release tasks: every changed module in dependency order
├── <name>lib/                           # module <base>/<name>lib
│   ├── go.mod
│   ├── <name>lib.go                     # package <name>lib: the service package
│   ├── version.go                       # Version()
│   ├── config.go                        # Config, PartialConfig, LoadConfig
│   ├── internal/
│   │   └── zzscaffolding/
│   │       ├── README.md                # copied on every run
│   │       ├── libver/                  # the library module's own version
│   │       └── userdir/                 # when the service resolves per-user dirs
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
        ├── templateutil/
        └── zzscaffolding/
            ├── README.md                # copied on every run
            ├── cmdsignals/
            ├── cobralogger/
            ├── libver/                  # the CLI module's own version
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

[multi-module.md](multi-module.md) covers the path mapping, the helpers per module, `go.work`, the library requirement, the release order, and when to add more modules.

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
Multi-module: `api/` lives in the library module, or in its own module when its generated code's dependencies differ (see [multi-module.md › Adding more modules](multi-module.md#adding-more-modules)).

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
Multi-module anti-patterns live in [multi-module.md › Anti-patterns](multi-module.md#anti-patterns).
Versioning anti-patterns live in [versioning.md › Anti-patterns](versioning.md#anti-patterns).
Configuration-model anti-patterns live in [configuration.md › Anti-patterns](configuration.md#anti-patterns).

### Layout & file placement

- **`main.go` at the module root.** The entrypoint lives at `cmd/<name>/main.go`, so a second binary needs no import-path churn.
- **Helper packages under `cmd/<name>/` or a separate `cmd/internal/` tree.** Every internal helper lives under the module-root `internal/`, and every copied helper under `internal/zzscaffolding/`.
- **Project code under `internal/zzscaffolding/`.** The directory holds only what `copy_helper.sh` copies, and a re-run overwrites it. Project packages go elsewhere under `internal/`.
- **Vendoring release code into the project.** The release flow is the external `kama ver`, run through the `justfile` tasks (see [versioning.md › `just` tasks](versioning.md#just-tasks)).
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

### Service method options

- **Passing a service method's options as positional parameters** (a tail of `depth int, force bool, ...` after the target args). Per-call options go in a single struct named `<Method>Option` — see [Service method options](#service-method-options-name-without-separator).
- **Naming the option struct anything other than `<Method>Option`.** Not `ServeOptions`, `ServeParams`, `ServeConfig`, `ServeOpt` — the singular `Option` suffix on the method name is the convention.
- **Re-declaring callee option fields in a facade's option struct.** When method `XX` merely calls other exported methods, `XXOption` must **embed** each callee's `YYOption` (passing it through as `opt.YYOption`), not copy its fields.

  Copied fields drift the moment a callee's option grows.
