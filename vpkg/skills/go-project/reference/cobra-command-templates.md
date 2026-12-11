# Cobra command templates

These templates build the cobra interface: the entrypoint, the root command, the three subcommand shapes, the mandatory `version` and `config` subcommands, and `go.mod`.
Strictly follow the order of elements in each template. Do not reorder.

The templates use single-module paths and placeholders.
In a multi-module repository, translate `{{MODULE}}` imports and file paths with [layout.md › Path mapping](layout.md#path-mapping-in-a-multi-module-repository).
The rules behind these templates live in [cli-cobra.md](cli-cobra.md).
The service config source (`<name-without-separator>/config.go`) is in [config-source.md](config-source.md).

## Contents

- [`cmd/{{NAME}}/main.go`](#cmdnamemaingo) — signal wiring + process exit
- [`cmd/{{NAME}}/commands/zz_root.go`](#cmdnamecommandszz_rootgo) — `zzRootCmd()` + `Execute` + `runZzRoot`
- [`cmd/{{NAME}}/commands/<subcmd>.go`](#cmdnamecommandssubcmdgo-flat-leaf) (flat leaf)
- [`cmd/{{NAME}}/commands/<parent>.go`](#cmdnamecommandsparentgo-parent-group--no-rune) (parent group)
- [`cmd/{{NAME}}/commands/<parent>_<child>.go`](#cmdnamecommandsparent_childgo-nested-leaf) (nested leaf)
- [`cmd/{{NAME}}/commands/version.go`](#cmdnamecommandsversiongo) — the `version` subcommand
- [`cmd/{{NAME}}/commands/config.go`](#cmdnamecommandsconfiggo) — the `config` subcommand
- [`go.mod`](#gomod) + version policy

## `cmd/{{NAME}}/main.go`

`main.go` only handles signal wiring and process exit.

It builds the root context with `cmdsignals.NotifyContext` — `atomicsignal.NotifyContext` (from `github.com/ngicks/go-common/atomicsignal`) with the project's `ExitSignals` (`SIGINT` / `SIGTERM`) baked in as the canceling set — which returns the `*cmdsignals.Notifier` (a stable re-export of `atomicsignal.Notifier`), the cancellable `ctx`, and a `cancel(error)`.

`n.Run` is what actually cancels `ctx` on a signal, so it runs in a goroutine via `sync.WaitGroup.Go` (Go 1.25+) for the duration of `Execute`; `cancel(nil)` + `n.Stop()` + `wg.Wait()` then unwind it once `Execute` returns (`n.Stop()` is what makes `Run` return). The advised pattern is `defer cancel(nil)` / `defer n.Stop()`, but `main` calls them explicitly because its `os.Exit(1)` path would skip defers.

Do **not** revert to the stdlib `signal.NotifyContext` in a cobra project — the helper's variant is what lets a subcommand temporarily divert signals to a child process via `n.Swap` / `n.Restore` (see [cli-cobra.md › Signal diversion](cli-cobra.md#signal-diversion)).

When a signal triggered the shutdown, `Execute` returns the bare `context.Canceled` sentinel; `main` recovers the real reason from `context.Cause(ctx)` as a `*cmdsignals.SignalReceivedError` (via `errors.AsType`, Go 1.26+) so the printed message names the signal instead of the opaque `context canceled`. `SignalReceivedError` is a stable re-export (type alias) of `atomicsignal.SignalReceivedError`, so `main.go` does not import atomicsignal directly.

The guard is `errors.Is(err, ctx.Err())`, **not** the bare `context.Canceled` sentinel: `context.Canceled` is a public value any code may return without this context being cancelled, whereas `ctx.Err()` is non-nil only when _this_ ctx was genuinely cancelled.

It is checked **before** `cancel(nil)` — that cleanup call would otherwise set `ctx.Err()` itself and manufacture a false positive.

The error is otherwise written unconditionally to stderr because logging is opt-in via `--log` / `--log-level`.

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"{{MODULE}}/cmd/{{NAME}}/commands"
	"{{MODULE}}/internal/cmdsignals"
)

func main() {
	n, ctx, cancel := cmdsignals.NotifyContext(context.Background())

	var wg sync.WaitGroup
	wg.Go(n.Run)

	err := commands.Execute(ctx)

	// Check before cancel(nil) below — that call would set ctx.Err() and
	// manufacture a false positive.
	if err != nil && errors.Is(err, ctx.Err()) {
		if sigErr, ok := errors.AsType[*cmdsignals.SignalReceivedError](context.Cause(ctx)); ok {
			err = sigErr
		}
	}

	cancel(nil)
	n.Stop()
	wg.Wait()

	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
```

Emit `main.go` verbatim — do **not** add comments beyond the single `// Check before cancel(nil)` one.

- The prose above (goroutine lifetime, guard rationale, cause recovery) is documentation for **you**, the editing agent.
- Restating it as comments in the generated file is redundant noise; the one kept comment marks the only ordering constraint the code cannot show.

The template treats a signal as an error (prints it, exits non-zero).

That is just one policy: **callers may instead treat signal cancellation as a normal exit, per an application-specific decision** — e.g. a graceful shutdown where `SIGINT` / `SIGTERM` is the expected stop button.

In that case, in the `errors.AsType` branch where `sigErr` is recovered, return cleanly (print nothing, or a terse notice, and skip `os.Exit(1)`) rather than falling through to the error report; some tools additionally map the signal to the conventional `128 + signum` exit code (`sigErr.Sig`).

The recovery itself — `ctx.Err()` guard, cause via `context.Cause` — stays the same; only what `main` _does_ with `sigErr` changes.

## `cmd/{{NAME}}/commands/zz_root.go`

Owns the root command and its `runZzRoot`.

The root wrapper delegates persistent log-flag registration to the `loggerfactory` helper and installs a `PersistentPreRun` hook that builds the logger and injects it into `cmd.Context()`.

There is **no** logger glue file under `commands/` — all of it lives in `{{MODULE}}/internal/loggerfactory`.

```go
package commands

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/ngicks/go-common/contextkey"
	"github.com/spf13/cobra"

	"{{MODULE}}/internal/loggerfactory"
)

func Execute(ctx context.Context) error {
	return zzRootCmd().ExecuteContext(ctx)
}

func zzRootCmd() *cobra.Command {
	var (
		logConfig       *loggerfactory.Config
		flagVersion     bool
		flagVersionJSON bool
		flagConfig      string
	)

	cmd := &cobra.Command{
		Use:           "{{NAME}}",
		Short:         "{{SHORT_DESCRIPTION}}",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if err := loggerfactory.ReadEnv(logConfig, "{{NAME}}", os.Environ()); err != nil {
				fmt.Fprintln(os.Stderr, "warning:", err)
			}
			logger := loggerfactory.BuildLogger(logConfig)
			slog.SetDefault(logger)
			cmd.SetContext(contextkey.WithSlogLogger(cmd.Context(), logger))
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagVersion || flagVersionJSON {
				return runVersion(cmd, args, flagVersionJSON)
			}
			return runZzRoot(cmd, args)
		},
	}

	logConfig = loggerfactory.RegisterFlags(cmd)
	cmd.Flags().BoolVar(&flagVersion, "version", false, "alias for the version subcommand")
	cmd.Flags().BoolVar(&flagVersionJSON, "version-json", false, "alias for version --json")
	cmd.MarkFlagsMutuallyExclusive("version", "version-json")
	cmd.PersistentFlags().StringVar(&flagConfig, "config", "", "config file path; overrides the default location")

	versionCmd(cmd)
	configCmd(cmd, &flagConfig)

	// TODO: declare additional root flags inside the `var (...)` block above
	// and bind them with `cmd.PersistentFlags().<Type>Var(&flag, ...)`. Extend
	// the RunE closure to forward captured values into runZzRoot.

	// TODO: wire additional subcommands here, passing &flagConfig to the ones
	// that load config, e.g.:
	//   serveCmd(cmd, &flagConfig)

	// TODO: you may add initialization logic for root internal service construct here.

	return cmd
}

func runZzRoot(cmd *cobra.Command, args []string) error {
	return cmd.Help()
}
```

The TODO comments are markers for the implementor — leave them.

The `versionCmd(cmd)` / `configCmd(cmd, &flagConfig)` calls, the `--version` / `--version-json` flags, and the persistent `--config` flag are **not** TODOs; they are always-present wiring for the two mandatory subcommands — [`version`](#cmdnamecommandsversiongo) and [`config`](#cmdnamecommandsconfiggo).

The root `RunE` closure is the one closure that branches.
It dispatches the two local version flags to `runVersion`, and runs `runZzRoot` otherwise.
Keep that branch and add nothing else to the closure.

`--config` is persistent so every config-loading subcommand shares one flag; its value is threaded into those wrappers as `&flagConfig`.

The `loggerfactory` helper (see [Helper catalog](workflows.md#helper-catalog)) owns logger config, the persistent log flags, the env-var override reader, and the `BuildLogger` constructor.

Logging is **opt-in** via two persistent flags declared with `pflag.BoolFunc` (presence enables, optional `=value` overrides the default):

- `--log[=text|json]` — enables logging; chooses format.

  Default format when `--log` is given without a value: `json`. Values are case-insensitive.

- `--log-level[=trace|debug|info|warn|error|fatal]` — enables logging; chooses level.

  Default level when `--log-level` is given without a value: `info`.

  Levels map to `slog.Level` values: `trace`=-8, `debug`=-4, `info`=0, `warn`=4, `error`=8, `fatal`=12. Values are case-insensitive.

The presence of either flag enables logging.

When both are absent (and no env-var override applies), the logger is `slog.DiscardHandler`.

`loggerfactory.RegisterFlags(cmd)` returns the logger-related `*Config` populated during flag parsing; `zz_root.go` stores it and its `PersistentPreRun` first calls `loggerfactory.ReadEnv(logConfig, "{{NAME}}", os.Environ())` to layer env-var overrides on top of the parsed flag values, then calls `loggerfactory.BuildLogger(logConfig)` to construct the configured logger.

The env-var names are the helper's contract — `commands/` code passes the app name and the env slice and otherwise stays out of it.

## `cmd/{{NAME}}/commands/<subcmd>.go` (flat leaf)

```go
package commands

import "github.com/spf13/cobra"

func {{subCamel}}Cmd(parent *cobra.Command) {
	cmd := &cobra.Command{
		Use:   "{{sub-name}}",
		Short: "{{Sub short description}}",
		Args:  cobra.NoArgs,
		// TODO: set ValidArgsFunction to control positional-argument completion,
		// e.g. cobra.NoFileCompletions to disable the default file completion.
		RunE: run{{SubPascal}},
	}

	// TODO: declare flags inside a `var (...)` block above the literal and bind
	// them with `cmd.Flags().<Type>Var(&flag, ...)`. Switch RunE to a closure
	// adapter that forwards captured values into run{{SubPascal}}.

	parent.AddCommand(cmd)
}

func run{{SubPascal}}(cmd *cobra.Command, args []string) error {
	// TODO: implement {{sub-name}}
	// This function should only wire flags and positional arguments into the
	// configuration of an internal service, then invoke it.
	// Per-call inputs go through the service method's <Method>Option struct.
	// Do not put business logic here.
	return nil
}
```

After scaffolding, add `{{subCamel}}Cmd(cmd)` to `zzRootCmd()` (or the enclosing parent's wrapper if nested).

## `cmd/{{NAME}}/commands/<parent>.go` (parent group — no `RunE`)

```go
package commands

import "github.com/spf13/cobra"

func {{parentCamel}}Cmd(parent *cobra.Command) {
	cmd := &cobra.Command{
		Use:   "{{parent-name}}",
		Short: "{{Parent short description}}",
	}

	// TODO: wire children here, e.g.:
	//   {{parentCamel}}{{ChildPascal}}Cmd(cmd)
	// Persistent flags a child consumes are threaded as extra parameters:
	// `&flagShared` per flag by default; one unexported struct declared in this
	// file once the shared set outgrows ~3 flags.

	parent.AddCommand(cmd)
}

// TODO: you may add initialization logic for sub internal service construct here.
```

## `cmd/{{NAME}}/commands/<parent>_<child>.go` (nested leaf)

```go
package commands

import "github.com/spf13/cobra"

func {{parentCamel}}{{ChildPascal}}Cmd(parent *cobra.Command) {
	cmd := &cobra.Command{
		Use:   "{{child-name}}",
		Short: "{{Child short description}}",
		Args:  cobra.NoArgs,
		// TODO: set ValidArgsFunction to control positional-argument completion,
		// e.g. cobra.NoFileCompletions to disable the default file completion.
		RunE: run{{ParentPascal}}{{ChildPascal}},
	}

	// TODO: declare flags inside a `var (...)` block above the literal and bind
	// them with `cmd.Flags().<Type>Var(&flag, ...)`. Switch RunE to a closure
	// adapter that forwards captured values into run{{ParentPascal}}{{ChildPascal}}.

	parent.AddCommand(cmd)
}

func run{{ParentPascal}}{{ChildPascal}}(cmd *cobra.Command, args []string) error {
	// TODO: implement {{parent-name}} {{child-name}}
	// This function should only wire flags and positional arguments into the
	// configuration of an internal service, then invoke it.
	// Per-call inputs go through the service method's <Method>Option struct.
	// Do not put business logic here.
	return nil
}
```

Differences vs. flat:

- Parent group has no `RunE` / `Args`.
- Child file uses underscore between levels.
- Child wrapper concatenates: `serverStartCmd`.
- Child is wired from the **parent group's wrapper**, not from `zzRootCmd()`. 3-level follows the same pattern (`server_start_foo.go` is wired from inside `serverStartCmd`).

A group may alternatively live as a `commands/<parent>/` subdirectory (its own package, exported `Cmd(parent)` boundary) — an allowed variant used only when the project already nests that way or the user asks. See [cli-cobra.md › Subdirectory-nested subcommands](cli-cobra.md#subdirectory-nested-subcommands-allowed-variant).

## `cmd/{{NAME}}/commands/version.go`

The `version` subcommand is mandatory.
`zzRootCmd()` wires it unconditionally, and the root's `--version` / `--version-json` flags dispatch to the same `runVersion`.
`mytool --version` equals `mytool version`, and `mytool --version-json` equals `mytool version --json`.
The version source (`internal/libver`, the root `version.go`, `internal/versioninfo`) is described in [versioning.md](versioning.md).

```go
package commands

import (
	"github.com/spf13/cobra"

	root "{{MODULE}}"
)

func versionCmd(parent *cobra.Command) {
	var flagJSON bool

	cmd := &cobra.Command{
		Use:               "version",
		Short:             "Print version information",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVersion(cmd, args, flagJSON)
		},
	}

	cmd.Flags().BoolVar(&flagJSON, "json", false, "print version information as JSON")

	parent.AddCommand(cmd)
}

func runVersion(cmd *cobra.Command, args []string, asJSON bool) error {
	detail := root.ReadVersionDetail()
	if asJSON {
		return detail.WriteJSON(cmd.OutOrStdout())
	}
	return detail.WriteText(cmd.OutOrStdout())
}
```

Differences from a regular flat-leaf:

- File name (`version.go`) collides with the canonical `<sub>.go` mapping intentionally — `version` IS the canonical subcommand for that file.
- Wired by `zzRootCmd()` unconditionally; do **not** add a TODO around the `versionCmd(cmd)` call.
- Imports the module root package under the alias `root` for `ReadVersionDetail()`.
  It imports neither `internal/libver`, `internal/versioninfo`, nor the service package.
  The rendering lives in `versioninfo.Info`'s `WriteText` / `WriteJSON`, so `runVersion` only picks one.
- Multi-module: `{{MODULE}}` is the CLI module `<base>/<name>cli`, so the command prints the CLI module's version.
- `version` and `config` together cover the always-present subcommands; [`config.go`](#cmdnamecommandsconfiggo) is the one `commands/` file that imports `{{NAME}}` directly.

## `cmd/{{NAME}}/commands/config.go`

The `config` subcommand is mandatory.
`zzRootCmd()` wires it unconditionally via `configCmd(cmd, &flagConfig)`.
It loads the configuration through `{{NAME}}.LoadConfig` (defaults < file < env) and prints it: indented JSON by default, or a Go `text/template` when `--format` / `-f` is given.

The work splits across three files, keeping presentation out of `./cmd`:

- `cmd/{{NAME}}/commands/config.go` (this template): thin wiring. It owns the hand-written `--format` field-shape doc in its `Long`.
- `{{NAME}}/cli/config.go`: `RenderConfig` and `TemplateFuncHelp`. See [configuration.md › Config rendering](configuration.md#config-rendering-renderconfig-and-templateutil).
- `internal/templateutil/templateutil.go`: the shared template `FuncMap` and `FuncDocs`. Same section.

The `Long` is a `Sprintf` of a hand-written shape block (Go field name → JSON key) and `cli.TemplateFuncHelp()` — so the field list is authored, the func list is generated. The shape block is a site on the [add-a-field checklist](configuration.md#lint-growth-and-adding-a-field).

```go
package commands

import (
	"fmt"

	"github.com/spf13/cobra"

	"{{MODULE}}/{{NAME}}"
	"{{MODULE}}/{{NAME}}/cli"
)

// configLongFmt documents the resolved-config shape so users can write --format
// templates without reading the source. The %s is filled with the shared
// template-helper docs (cli.TemplateFuncHelp). Keep the field list in sync with
// Config — it is a site on the add-a-field checklist.
const configLongFmt = `config loads every layer (defaults < file < environment), applies any
explicitly-set flags on top, and prints the fully-resolved configuration. With
no flags it prints indented JSON; with --format it renders a Go text/template
against the config value instead.

The value passed to --format has this shape (Go field name, type, JSON key);
nesting is shown as a tree so deep configs stay readable:

  Config
  ├─ .Addr    string             # listen address     (addr)
  ├─ .Port    int                # listen port        (port)
  ├─ .Server                     # server sub-config   (server)
  │   ├─ .TLS      bool          #   enable TLS        (server.tls)
  │   └─ .Timeout  int           #   timeout seconds   (server.timeout)
  ├─ .Labels  map[string]string  # labels              (labels)
  └─ .Hosts   []string           # hosts               (hosts)

Use the Go field names in --format (e.g. {{.Addr}}, or {{.Server.TLS}} for a
nested field); the default JSON output uses the lower-case keys shown in
parentheses. The template also sees these helper functions:

%s`

const configExample = `  {{NAME}} config
  {{NAME}} config --format '{{.Addr}}:{{.Port}}'
  {{NAME}} config --format '{{ json .Server }}'`

func configCmd(parent *cobra.Command, flagConfig *string) {
	var flagFormat string

	cmd := &cobra.Command{
		Use:               "config",
		Short:             "Print the resolved configuration",
		Long:              fmt.Sprintf(configLongFmt, cli.TemplateFuncHelp()),
		Example:           configExample,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfig(cmd, args, *flagConfig, flagFormat)
		},
	}

	cmd.Flags().StringVarP(
		&flagFormat,
		"format",
		"f",
		"",
		"Go text/template rendered against the resolved config instead of JSON",
	)

	parent.AddCommand(cmd)
}

func runConfig(cmd *cobra.Command, _ []string, flagConfig, flagFormat string) error {
	cfg, err := {{NAME}}.LoadConfig(flagConfig)
	if err != nil {
		return err
	}
	// Presentation (JSON / template rendering) lives in {{NAME}}/cli; ./cmd
	// only wires it to stdout. cmd.Println would route to stderr.
	return cli.RenderConfig(cmd.OutOrStdout(), cfg, flagFormat)
}
```

Notes:

- **Mandatory**, like `version`: `zzRootCmd()` calls `configCmd(cmd, &flagConfig)` unconditionally — no TODO around it.

  The subcommand owns only the local `--format` flag; the config-path flag is the root's **persistent `--config`**, threaded in as a `*string` (the persistent-flag rule — never read it with `cmd.Flags().Get*`).

- **Flag name.** `--config` is the canonical config-path flag name.

  Implementors MAY rename it (e.g. `--conf`, `--config-file`) when `--config` would collide with a more-local flag name on some subcommand; keep the chosen name consistent across the binary.

- **What it shows**: the `defaults < file < env` layers — _not_ a specific service command's flag overrides, which are applied per-command in that command's run function.
- **Write to `cmd.OutOrStdout()`**, not `cmd.Println`: cobra's `Println` routes to **stderr** (`OutOrStderr`), so config output piped to a file or `jq` would vanish.
- **Two halves of the help, two maintenance models.** The **field shape** tree is hand-written and can drift, so it is a site on the [add-a-field checklist](configuration.md#lint-growth-and-adding-a-field). The **func list** (`%s`) is generated from `templateutil.FuncDocs`, so it cannot drift.
- Multi-module: `{{MODULE}}/{{NAME}}` becomes `<base>/<name>lib` and `{{MODULE}}/{{NAME}}/cli` becomes `<base>/<name>cli/cli`.

## `go.mod`

```
module {{MODULE}}

go {{GO_VERSION}} // latest major with .0, e.g. 1.26.0

require (
	github.com/caarlos0/env/v11 v0.0.0              // env parsing; `go get github.com/caarlos0/env/v11@latest` — confirm /v11 is still the current major
	github.com/ngicks/go-common/atomicsignal v0.0.0 // used by internal/cmdsignals; resolved by `go get @latest`
	github.com/ngicks/go-common/contextkey v0.0.0   // resolved by `go get @latest`
	github.com/spf13/cobra v0.0.0                   // resolved by `go get @latest`
	// YAML-only or both-format projects only — omit for JSON-only:
	go.yaml.in/yaml/v4 v4.0.0-rc.5                  // pinned: v4 is pre-release, so do NOT use @latest
)
```

Multi-module: the template splits across the two modules.

- `<name>lib/go.mod` (`module <base>/<name>lib`) requires only what the service uses: `caarlos0/env/v11`, and `go.yaml.in/yaml/v4` for YAML.
  It never requires cobra, `atomicsignal`, or `contextkey`.
- `<name>cli/go.mod` (`module <base>/<name>cli`) requires cobra, `atomicsignal`, and `contextkey`, plus `<base>/<name>lib` at a tagged version.
  Leave the library out until its first tag exists. See [layout.md › Requiring the library module](layout.md#requiring-the-library-module).
- Neither file holds a `replace` directive.

Version policy:

- **Go version**: latest major with `.0` (e.g. `go 1.26.0`).

  User may override with an explicit version.

- **Direct dependencies**: latest possible.

  Workflow: `go get <module>@latest` for each direct dep, then `go mod tidy`. (Plain `tidy` does not bump already-required modules.)

- **Check the current major version before `go get …@latest`.** Go's `@latest` is scoped to the major version in the import path — it will **not** cross a major boundary.

  `go get github.com/caarlos0/env@latest` resolves to the ancient v0/v1, not `…/env/v11`; you must request the `/vN` path explicitly (`…/env/v11@latest`).

  Before adopting or bumping any module, check pkg.go.dev / the repo for the current highest major and use that `/vN` path. (This is also why a stale local module cache can leave you on an old major without warning.)

- **`caarlos0/env` (core dependency)**: every project uses it for env parsing — current major is `/v11` (verify before bumping, per the rule above).

- **YAML dependency**: add `go.yaml.in/yaml/v4` only for YAML-only / both-format projects (`go.yaml.in/yaml/v3` or `github.com/goccy/go-yaml` are equivalent swaps for the `yaml.Unmarshal` call).

  A JSON-only project needs no YAML dependency.

  **`v4` is pre-release** (`v4.0.0-rc.5` as of mid-2026), so the template **pins** it — `go get go.yaml.in/yaml/v4@v4.0.0-rc.5`, not `@latest` (and check for a newer rc / the GA tag before pinning).

  See [config-source.md](config-source.md) for the YAML support code.
