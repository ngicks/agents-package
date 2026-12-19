# Cobra command templates

These templates build the cobra interface: the entrypoint, the root command, the three subcommand shapes, the mandatory `version` and `config` subcommands, and `go.mod`.
Strictly follow the order of elements in each template. Do not reorder.

The templates use single-module paths and placeholders.
In a multi-module repository, translate `{{MODULE}}` imports and file paths with [multi-module.md › Path mapping](multi-module.md#path-mapping-in-a-multi-module-repository).
The rules behind these templates live in [cli-cobra.md](cli-cobra.md).
The service config source (`<name-without-separator>/config.go`) is in [config-source.md](config-source.md).
The logger factory `commands/zz_logger.go` is in [logging.md](logging.md#cmdnamecommandszz_loggergo).

## Contents

- [`cmd/{{NAME}}/main.go`](#cmdnamemaingo) — signal wiring + exit status
- [`cmd/{{NAME}}/commands/zz_root.go`](#cmdnamecommandszz_rootgo) — `Execute` (error reporting) + `zzRootCmd()` + `runZzRoot`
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

`commands.Execute` reports every error through the logger. `main` only maps a non-nil error to exit status 1.

```go
package main

import (
	"context"
	"os"
	"sync"

	"{{MODULE}}/cmd/{{NAME}}/commands"
	"{{MODULE}}/internal/zzscaffolding/cmdsignals"
)

func main() {
	n, ctx, cancel := cmdsignals.NotifyContext(context.Background())

	var wg sync.WaitGroup
	wg.Go(n.Run)

	err := commands.Execute(ctx)

	cancel(nil)
	n.Stop()
	wg.Wait()

	if err != nil {
		os.Exit(1)
	}
}
```

Emit `main.go` verbatim and add no comments.
The prose above documents the goroutine lifetime for **you**, the editing agent.

## `cmd/{{NAME}}/commands/zz_root.go`

Owns the root command, `Execute`, and `runZzRoot`.

- `PersistentPreRun` builds the logger with `newLogger` from [`zz_logger.go`](logging.md#cmdnamecommandszz_loggergo) and stores the logger-carrying context on the executed command.
- `Execute` is the one place an error reaches the user.
  It runs the tree with `ExecuteContextC`, recovers the signal cause, and logs the error as one `slog` error record.
  The logger comes from the executed command's context. An error raised before `PersistentPreRun` (flag parse, unknown subcommand, argument validation) finds no logger there and goes through `fallbackLogger`.
  See [logging.md › Error path](logging.md#error-path).

When a signal triggered the shutdown, the command returns the bare `context.Canceled` sentinel.
`Execute` recovers the real reason from `context.Cause(ctx)` as a `*cmdsignals.SignalReceivedError` (via `errors.AsType`, Go 1.26+), so the record names the signal.
`SignalReceivedError` is a stable re-export of `atomicsignal.SignalReceivedError`.

- The guard is `errors.Is(err, ctx.Err())`. `context.Canceled` is a public value any code may return. `ctx.Err()` is non-nil only when _this_ ctx was cancelled.
- `main` calls `cancel(nil)` after `Execute` returns, so the guard never sees a cleanup cancellation.
- The template treats a signal as an error. An application may treat it as a normal exit instead, e.g. when `SIGINT` / `SIGTERM` is the expected stop button.
  Then the `errors.AsType` branch returns `nil` (optionally after an info record). A tool that maps the signal to exit code `128 + signum` returns `sigErr` and lets `main` read `sigErr.Sig`.

```go
package commands

import (
	"context"
	"errors"
	"log/slog"

	"github.com/ngicks/go-common/contextkey"
	"github.com/spf13/cobra"

	"{{MODULE}}/internal/zzscaffolding/cmdsignals"
	"{{MODULE}}/internal/zzscaffolding/cobralogger"
)

func Execute(ctx context.Context) error {
	cmd, err := zzRootCmd().ExecuteContextC(ctx)
	if err == nil {
		return nil
	}

	// main cancels ctx only after Execute returns, so ctx.Err() reports a
	// genuine cancellation here.
	if errors.Is(err, ctx.Err()) {
		if sigErr, ok := errors.AsType[*cmdsignals.SignalReceivedError](context.Cause(ctx)); ok {
			err = sigErr
		}
	}

	logger, ok := contextkey.ValueSlogLogger(cmd.Context())
	if !ok {
		_, logger = fallbackLogger(ctx)
	}
	logger.ErrorContext(ctx, "command failed", slog.Any("error", err))
	return err
}

func zzRootCmd() *cobra.Command {
	var (
		logConfig       *cobralogger.Config
		flagVersion     bool
		flagVersionJSON bool
		flagConfig      string
	)

	cmd := &cobra.Command{
		Use:   "{{NAME}}",
		Short: "{{SHORT_DESCRIPTION}}",
		Long: `{{LONG_DESCRIPTION}}

Shell completion: "{{NAME}} completion bash|zsh|fish|powershell" prints the
completion script of a shell. The completion subcommand is hidden from the
command list below.`,
		SilenceUsage:      true,
		SilenceErrors:     true,
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
		Args:              cobra.NoArgs,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			ctx, _ := newLogger(cmd.Context(), logConfig)
			cmd.SetContext(ctx)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagVersion || flagVersionJSON {
				return runVersion(cmd, args, flagVersionJSON)
			}
			return runZzRoot(cmd, args)
		},
	}

	logConfig = registerLogFlags(cmd)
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

`CompletionOptions` and the "Shell completion" paragraph of `Long` are **not** TODOs either. See [cli-cobra.md › Errors & the root command](cli-cobra.md#errors--the-root-command).

The root `RunE` closure is the one closure that branches.
It dispatches the two local version flags to `runVersion`, and runs `runZzRoot` otherwise.
Keep that branch and add nothing else to the closure.

`--config` is persistent so every config-loading subcommand shares one flag; its value is threaded into those wrappers as `&flagConfig`.

`registerLogFlags(cmd)`, `newLogger`, and `fallbackLogger` live in the project-owned `commands/zz_logger.go`.
The log flags, the env vars, and that file's template are in [logging.md](logging.md).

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

A leaf that loads config receives the persistent `--config` value as a second wrapper parameter, the way `configCmd` does:

- Signature: `func {{subCamel}}Cmd(parent *cobra.Command, flagConfig *string)`.
- Wiring in `zzRootCmd()`: `{{subCamel}}Cmd(cmd, &flagConfig)`. A nested leaf gets the pointer through its parent wrapper, which takes the same parameter.
- `RunE` is a closure that forwards `*flagConfig` at run time, and the run function calls `{{NAME}}.LoadConfig(flagConfig)`.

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

A group may alternatively live as a `commands/<parent>/` subdirectory (its own package, exported `Cmd(parent)` boundary) — an allowed variant used only when the project already nests that way or the user asks. See [cobra-naming.md › Subdirectory-nested subcommands](cobra-naming.md#subdirectory-nested-subcommands-allowed-variant).

## `cmd/{{NAME}}/commands/version.go`

The `version` subcommand is mandatory.
`zzRootCmd()` wires it unconditionally, and the root's `--version` / `--version-json` flags dispatch to the same `runVersion`.
`mytool --version` equals `mytool version`, and `mytool --version-json` equals `mytool version --json`.
The version source (`internal/zzscaffolding/libver`, the root `version.go`, `internal/zzscaffolding/versioninfo`) is described in [versioning.md](versioning.md).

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
  It imports neither `internal/zzscaffolding/libver`, `internal/zzscaffolding/versioninfo`, nor the service package.
  The rendering lives in `versioninfo.Info`'s `WriteText` / `WriteJSON`, so `runVersion` only picks one.
- Multi-module: `{{MODULE}}` is the CLI module `<base>/<name>cli`, so the command prints the CLI module's version.
- `version` and `config` together cover the always-present subcommands; [`config.go`](#cmdnamecommandsconfiggo) is the one `commands/` file that imports `{{NAME}}` directly.

## `cmd/{{NAME}}/commands/config.go`

The `config` subcommand is mandatory.
`zzRootCmd()` wires it unconditionally via `configCmd(cmd, &flagConfig)`.
It loads the configuration through `{{NAME}}.LoadConfig` (defaults < file < env) and prints it: indented JSON by default, or a Go `text/template` when `--format` / `-f` is given.

The work splits across three files, keeping presentation out of `./cmd`:

- `cmd/{{NAME}}/commands/config.go` (this template): thin wiring. It owns the hand-written `--format` field-shape doc in its `Long`.
- `{{NAME}}/cli/config.go`: `RenderConfig` and `TemplateFuncHelp`. See [config-rendering.md](config-rendering.md).
- `internal/templateutil/templateutil.go`: the shared template `FuncMap` and `FuncDocs`. Same file.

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

go {{GO_VERSION}} // the installed toolchain's 1.N with patch 0, e.g. 1.27.0

require (
	github.com/caarlos0/env/v11 v0.0.0              // env parsing; `go get github.com/caarlos0/env/v11@latest` — confirm /v11 is still the current major
	github.com/ngicks/go-common/atomicsignal v0.0.0 // used by internal/zzscaffolding/cmdsignals; resolved by `go get @latest`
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
  Leave the library out until its first tag exists. The first `just tag-release` adds the requirement. See [multi-module.md › Requiring the library module](multi-module.md#requiring-the-library-module).
- Neither file holds a `replace` directive.

Version policy:

- **Go version**: the installed toolchain's `1.N` with patch `0` (e.g. `go 1.27.0` under go1.27.4).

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
