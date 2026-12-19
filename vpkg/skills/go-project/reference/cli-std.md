# `std` CLI interface

A `std` CLI uses the standard library (`flag`, `os`, `fmt`, `os/signal`, `log/slog`) plus `contextkey` for the logger.
It has no subcommand tree.
The command line lives in `cmd/<name>/main.go`, whose order is fixed: help message → flag `var ( ... )` block → `main` → other helpers.
The logger factory `cmd/<name>/zzlogger.go` sits beside it (see [logging.md](logging.md#cmdnamezzloggergo)).

The default Layout for `std` is single-module (see [layout.md](layout.md#single-module-layout)).

## Contents

- [Rules](#rules)
- [`cmd/{{NAME}}/main.go` template](#cmdnamemaingo-template)
- [Splitting `main.go`](#splitting-maingo)
- [When logic leaves `package main`](#when-logic-leaves-package-main)
- [Optional pieces](#optional-pieces)
- [Edit operations](#edit-operations)
- [Anti-patterns](#anti-patterns)

## Rules

- **Almost single file.** `cmd/<name>/main.go` holds the help message, the flags, `main`, and the run function.
  `cmd/<name>/zzlogger.go` holds the project-owned logger defaults and factory.
  Other sibling files in the same `package main` appear only when `main.go` grows (see [Splitting `main.go`](#splitting-maingo)).
- **File order is a rule.** In `main.go`, top to bottom:
  1. The help message: a top-level `const usage` string.
  2. One top-level `var ( ... )` block holding every flag.
  3. `func main()`.
  4. The run function, then other helpers.
- **Help message.** `main` installs `usage` through `flag.Usage`, followed by `flag.PrintDefaults()`.
  The text starts with a `Usage:` line, then a short description.
- **Flags are package-level.** Declare every flag in the one `var ( ... )` block with the pointer-returning API: `flagHost = flag.String("host", "0.0.0.0", "listen host")`.
  - Name each variable `flag<Name>`.
  - Use `flag.Func` / `flag.BoolFunc` for custom parsing. Declare their storage in the same block.
  - The block opens with `flagLog = registerLogFlags()`, which registers `-log-format` and `-log-level` from `zzlogger.go`.
  - Never declare flags inside `main` or in a second `var` block.
- **`main` stays small.** It installs `flag.Usage`, calls `flag.Parse()`, builds the logger with `newLogger`, validates positional arguments, sets up signal handling, calls `run`, and exits.
  - A usage error prints `flag.Usage()` and exits with status 2, matching the `flag` package's own parse errors.
  - `run` returns an error. `main` logs it as one error record and exits with status 1 (see [logging.md › Error path](logging.md#error-path)).
- **`run` takes values.** `main` dereferences the flags and passes them to `run(ctx, ...)` as parameters.
  `run` never reads the flag variables, so tests call it directly.
- **Signals.** `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` is enough.
  Use `internal/zzscaffolding/cmdsignals` only when the tool must divert signals to a child process (see [workflows.md › Helper catalog](workflows.md#helper-catalog)).

## `cmd/{{NAME}}/main.go` template

Replace the example flags and the positional argument with the real ones.
Keep the element order.

```go
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

const usage = `Usage: {{NAME}} [flags] <path>

{{SHORT_DESCRIPTION}}

Flags:
`

var (
	flagLog     = registerLogFlags()
	flagHost    = flag.String("host", "0.0.0.0", "listen host")
	flagPort    = flag.Int("port", 8080, "listen port")
	flagVerbose = flag.Bool("v", false, "print progress to stderr")
)

func main() {
	flag.Usage = func() {
		_, _ = fmt.Fprint(flag.CommandLine.Output(), usage)
		flag.PrintDefaults()
	}
	flag.Parse()

	ctx, logger := newLogger(context.Background(), flagLog)

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	err := run(ctx, flag.Arg(0), *flagHost, *flagPort, *flagVerbose)
	// os.Exit skips deferred calls, so stop runs before the exit decision.
	stop()

	if err != nil {
		logger.ErrorContext(ctx, "run failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context, path, host string, port int, verbose bool) error {
	// TODO: implement {{NAME}}. Pass ctx to every blocking call so a signal
	// cancels the work.
	return nil
}
```

- The `TODO` marks the implementor's work. Leave it until `run` has a real body.
- Write `zzlogger.go` from [logging.md](logging.md#cmdnamezzloggergo) together with `main.go`.
- `run` grows a long parameter list as flags accumulate.
  Past about four flag values, pass the service's `<Method>Option` struct (see [layout.md › Service method options](layout.md#service-method-options-name-without-separator)) or a small unexported options struct.
- A tool without positional arguments checks `flag.NArg() != 0` and drops the `<path>` from the `Usage:` line.

## Splitting `main.go`

`main.go` stays "almost single file".
Split only when a group of helpers has grown large enough to obscure `main`.

- Put the split code in a sibling file of the same `package main`, named for its topic: `output.go`, `walk.go`.
- `main.go` keeps the help message, the flag block, `main`, and `run`. Those never move.
- `zzlogger.go` is the one fixed sibling. It holds only the logger defaults and factory.
- Tests go in `main_test.go` (or `<topic>_test.go`) and call `run` and the helpers directly.
- Do not create sub-packages under `cmd/<name>/`.
  Code that needs its own package belongs in the service package.

## When logic leaves `package main`

Small logic may live in `package main` while the tool is small.
Move it to the service package `<name-without-separator>/` (see [layout.md](layout.md#single-module-layout)) when either holds:

- Another package must import it: a second binary, a test helper, or an external consumer.
- `main.go` and its siblings stop being "almost single file".

After the move, `run` becomes thin wiring: it builds the service from flag values and calls it.

A tool that needs a subcommand tree has outgrown `std`.
Stop and ask the user before switching to the cobra interface ([cli-cobra.md](cli-cobra.md)).

## Optional pieces

The cobra interface makes these mandatory.
Under `std` each one is added only on request.

- **Version output.** `-version` prints the text form and `-version-json` prints the JSON form (see [Version output](#version-output)).
- **Layered configuration.** Add `<name-without-separator>/config.go` from [config-source.md](config-source.md) and a `flagConfig = flag.String("config", "", "config file path")` flag.
  `run` calls `LoadConfig(configPath)`, then overlays explicitly-set flags (see [Flag overlay](#flag-overlay)).
  Printing the resolved config uses `RenderConfig` from [config-rendering.md](config-rendering.md), wired to a `-print-config` flag.
- **Per-user directories.** Copy `userdir` with `--only userdir` and follow [user-dirs.md](user-dirs.md).
- **Signal diversion.** Copy `cmdsignals` with `--only cmdsignals --cmdsignals-full` only when the tool hands the terminal to a child process.

### Version output

Version output brings the whole versioning set (see [versioning.md](versioning.md)):

- Copy `libver` and `versioninfo` with `copy_helper.sh <module-root> --only libver,versioninfo`.
- Write the module-root `version.go` from [versioning.md › Module-root `version.go`](versioning.md#module-root-versiongo).
- Write the `justfile` release tasks from [versioning.md › `just` tasks](versioning.md#just-tasks).
- Add the line `ver.json` to `.gitignore` ([versioning.md › `ver.json`](versioning.md#verjson)).

`main.go` adds two flags to its flag block and checks them right after `newLogger`, before validating positional arguments.
`printVersion` goes with the other helpers below `run`.
Add `io` and `root "{{MODULE}}"` to the imports.

```go
import (
	// ...
	"io"

	root "{{MODULE}}"
)

var (
	// ...
	flagVersion     = flag.Bool("version", false, "print version information and exit")
	flagVersionJSON = flag.Bool("version-json", false, "print version information as JSON and exit")
)

func main() {
	// ... flag.Usage, flag.Parse(), newLogger

	if *flagVersion || *flagVersionJSON {
		if err := printVersion(os.Stdout, *flagVersionJSON); err != nil {
			logger.ErrorContext(ctx, "print version failed", slog.Any("error", err))
			os.Exit(1)
		}
		return
	}

	// ... positional arguments, signals, run
}

func printVersion(w io.Writer, asJSON bool) error {
	detail := root.ReadVersionDetail()
	if asJSON {
		return detail.WriteJSON(w)
	}
	return detail.WriteText(w)
}
```

### Flag overlay

The `flag` package reports explicitly-set flags through `flag.Visit`.
A helper turns them into a `PartialConfig`, and `run` merges it with the same `Apply` the file and env layers use.
`main` calls the helper and passes its result: `err := run(ctx, *flagConfig, flagOverlay())`.
`run` still reads no flag variable, so tests pass any partial they like.

```go
func run(ctx context.Context, configPath string, overlay {{NAME}}.PartialConfig) error {
	cfg, err := {{NAME}}.LoadConfig(configPath)
	if err != nil {
		return err
	}
	cfg = overlay.Apply(cfg)
	// TODO: construct the service from cfg, then run it with ctx.
	_ = cfg
	return nil
}

// flagOverlay reports only explicitly-set flags so a flag's default never
// clobbers the file and env layers.
func flagOverlay() {{NAME}}.PartialConfig {
	var p {{NAME}}.PartialConfig
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "host":
			p.Addr = flagHost
		case "port":
			p.Port = flagPort
		}
	})
	return p
}
```

## Edit operations

| Operation | Files / actions |
| --- | --- |
| Add flag | add one line to the `var ( ... )` block; pass the dereferenced value from `main` to `run`; add the `run` parameter |
| Remove flag | drop the line, the argument in `main`, and the `run` parameter |
| Rename flag | flag-name string, `flag<Name>` identifier, the argument in `main`, the `run` parameter, the help message, tests, READMEs |
| Change default / usage text | the `flag.<Type>(...)` call arguments |
| Change positional arguments | the `flag.NArg()` check in `main`, the `Usage:` line in the help message, the `run` signature |
| Split helpers out | move them to a topic-named sibling file in `package main`; keep the head of `main.go` intact |
| Need a subcommand | stop and ask the user about switching to the cobra interface |

## Anti-patterns

- **Reordering `main.go`.** The help message, the flag block, and `main` come first, in that order. Helpers follow.
- **Flags outside the single top-level `var ( ... )` block**, including flags declared inside `main` or in `init()`.
- **`run` reading flag variables directly.** Pass values as parameters so tests can call `run`.
- **Calling `os.Exit` outside `main`.** Return errors to `main`.
- **Hand-rolled subcommand dispatch** (`switch os.Args[1]`). A subcommand tree means the cobra interface; ask first.
- **Sub-packages under `cmd/<name>/`.** Shared code goes to the service package.
- **Copying the default helper set into a `std` module.** The default set includes `cobralogger`, which pulls in cobra. Use `copy_helper.sh --only stdlogger,...`.
- **Printing an error with `fmt.Fprintln(os.Stderr, ...)`.** `main` logs it through the logger.
