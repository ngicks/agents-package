# Logging

Every binary logs through one `*slog.Logger`, in both CLI interfaces.
The logger is configured before the application's main logic runs, and every error reaches the user through it.
A project-owned factory file holds the default format and level, so re-copying a helper never resets them.

## Contents

- [Rules](#rules)
- [Flags and environment variables](#flags-and-environment-variables)
- [Helpers](#helpers)
- [`cmd/{{NAME}}/commands/zz_logger.go`](#cmdnamecommandszz_loggergo) (cobra)
- [`cmd/{{NAME}}/zzlogger.go`](#cmdnamezzloggergo) (std)
- [Error path](#error-path)
- [Anti-patterns](#anti-patterns)

## Rules

- **Logging is mandatory** for the cobra and the std interface. A library-only project has no logger of its own.
- **Configure first.** The logger exists before the main logic runs.
  - Cobra: the root `PersistentPreRun` builds it.
  - Std: `main` builds it right after `flag.Parse()`.
- **Errors go through the logger.** Each failure produces exactly one error record and a nonzero exit status.
  No code prints an error with `fmt` to stderr.
- **The project owns the defaults.** The default format and level are constants in the factory file (`zz_logger.go` or `zzlogger.go`).
  The copied helper takes them as arguments and holds no default of its own.
- **The logger travels in the context.** The factory stores it with `contextkey.WithSlogLogger` (`github.com/ngicks/go-common/contextkey`) and installs it with `slog.SetDefault`.
  Code in the CLI module reads it with `contextkey.ValueSlogLogger(ctx)`.
  A multi-module library module does not require `contextkey`. Its code logs through the `slog` package functions, which use the default logger.
- **Output** goes to stderr, with `AddSource: true`.

## Flags and environment variables

| Cobra flag | Std flag | Environment variable | Values |
| --- | --- | --- | --- |
| `--log-format` | `-log-format` | `<NAME>_LOG_FORMAT` | `text`, `json` |
| `--log-level` | `-log-level` | `<NAME>_LOG_LEVEL` | `trace`, `debug`, `info`, `warn`, `error`, `fatal` |

- Values are case-insensitive. An invalid flag value is a flag parse error.
- `<NAME>` is the verbatim project name, upper-cased with hyphens turned into underscores: `my-tool` → `MY_TOOL_LOG_LEVEL`.
- Precedence: default < flag < environment variable.
  This order is the one exception to the flags-win rule of [configuration.md](configuration.md#service-package--configuration).
- An invalid environment value never aborts the run.
  The factory builds the logger from the valid parts and logs the problem as a warning record.
- The help output shows the project's defaults: `--log-format format ... (default text)`.
- Levels map to `slog.Level`: `trace` = -8, `debug` = -4, `info` = 0, `warn` = 4, `error` = 8, `fatal` = 12.
  The helpers export `LevelTrace` and `LevelFatal`.

## Helpers

Two verbatim helpers implement the flags, the env vars, and the handler.
Each is self-contained and copied by `copy_helper.sh` (see [workflows.md › Helper catalog](workflows.md#helper-catalog)).

- `internal/zzscaffolding/cobralogger` registers persistent pflag flags on a `*cobra.Command`. It imports cobra, so only a cobra module gets it.
- `internal/zzscaffolding/stdlogger` registers flags on a `*flag.FlagSet`. It imports only the standard library.

Both expose the same API apart from the flag set type:

```text
const LevelTrace, LevelFatal slog.Level
const FormatText, FormatJSON = "text", "json"
type Config struct { Format string; Level slog.Level }
func RegisterFlags(cmd *cobra.Command, defaultFormat string, defaultLevel slog.Level) *Config // cobralogger
func RegisterFlags(fs *flag.FlagSet, defaultFormat string, defaultLevel slog.Level) *Config   // stdlogger
func ReadEnv(config *Config, appName string, env []string) error // applies valid vars, joins errors of invalid ones
func BuildLogger(config *Config) *slog.Logger                    // writes to os.Stderr
func BuildLoggerTo(config *Config, w io.Writer) *slog.Logger
```

## `cmd/{{NAME}}/commands/zz_logger.go`

This file is the cobra factory. Its name follows the `zz_` rule of [cobra-naming.md](cobra-naming.md#non-subcommand-files).
`zz_root.go` calls `registerLogFlags` and `newLogger`, and `Execute` calls `fallbackLogger` (see the [`zz_root.go` template](cobra-command-templates.md#cmdnamecommandszz_rootgo)).

```go
package commands

import (
	"context"
	"log/slog"
	"os"

	"github.com/ngicks/go-common/contextkey"
	"github.com/spf13/cobra"

	"{{MODULE}}/internal/zzscaffolding/cobralogger"
)

const (
	defaultLogFormat = cobralogger.FormatText
	defaultLogLevel  = slog.LevelInfo
)

func registerLogFlags(cmd *cobra.Command) *cobralogger.Config {
	return cobralogger.RegisterFlags(cmd, defaultLogFormat, defaultLogLevel)
}

// fallbackLogger serves errors raised before PersistentPreRun, such as flag
// parse errors, when the log flags are not parsed yet.
func fallbackLogger(ctx context.Context) (context.Context, *slog.Logger) {
	return newLogger(ctx, &cobralogger.Config{Format: defaultLogFormat, Level: defaultLogLevel})
}

func newLogger(ctx context.Context, config *cobralogger.Config) (context.Context, *slog.Logger) {
	envErr := cobralogger.ReadEnv(config, "{{NAME}}", os.Environ())
	logger := cobralogger.BuildLogger(config)
	slog.SetDefault(logger)
	// The logger exists only after ReadEnv, so a bad value is reported here
	// and the valid parts still take effect.
	if envErr != nil {
		logger.WarnContext(ctx, "invalid log environment variable", slog.Any("error", envErr))
	}
	return contextkey.WithSlogLogger(ctx, logger), logger
}
```

- Emit it verbatim. Change only the two default constants, and only on the user's request.
- Cobra runs only the nearest `PersistentPreRun`. A subcommand that defines its own hook skips the root's logger setup, so subcommands define none.

## `cmd/{{NAME}}/zzlogger.go`

This file is the std factory. It sits beside `main.go` in `package main`.
`main.go` calls `registerLogFlags` from its flag block and `newLogger` after `flag.Parse()` (see the [std `main.go` template](cli-std.md#cmdnamemaingo-template)).

```go
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"

	"github.com/ngicks/go-common/contextkey"

	"{{MODULE}}/internal/zzscaffolding/stdlogger"
)

const (
	defaultLogFormat = stdlogger.FormatText
	defaultLogLevel  = slog.LevelInfo
)

func registerLogFlags() *stdlogger.Config {
	return stdlogger.RegisterFlags(flag.CommandLine, defaultLogFormat, defaultLogLevel)
}

func newLogger(ctx context.Context, config *stdlogger.Config) (context.Context, *slog.Logger) {
	envErr := stdlogger.ReadEnv(config, "{{NAME}}", os.Environ())
	logger := stdlogger.BuildLogger(config)
	slog.SetDefault(logger)
	// The logger exists only after ReadEnv, so a bad value is reported here
	// and the valid parts still take effect.
	if envErr != nil {
		logger.WarnContext(ctx, "invalid log environment variable", slog.Any("error", envErr))
	}
	return contextkey.WithSlogLogger(ctx, logger), logger
}
```

- Emit it verbatim. Change only the two default constants, and only on the user's request.
- `contextkey` is the one non-standard dependency of a std project. Its module has no dependencies of its own.

## Error path

Errors travel up as return values to one reporting point.
That point logs one error record and decides the exit status.

- **Cobra.** `commands.Execute` logs the error and returns it. `main` exits with status 1 on a non-nil error.
  - `Execute` takes the logger from the context of the command `ExecuteContextC` returns.
  - Flag parse errors, unknown subcommands, and argument validation fail before `PersistentPreRun`. That context then carries no logger.
    `Execute` uses `fallbackLogger`, built from the project defaults and the env vars. The log flags do not apply to this record.
  - A signal-caused error is logged as the recovered `*cmdsignals.SignalReceivedError`.
- **Std.** `main` logs the error returned by `run` and exits with status 1.
  - A flag parse error keeps the `flag` package behavior: usage text and exit status 2.
  - A positional-argument error prints `flag.Usage()` and exits with status 2.

## Anti-patterns

- **Printing an error with `fmt.Fprintln(os.Stderr, ...)`.** Log it through the logger.
- **Logging an error below the reporting point.** Intermediate code returns the error. One failure produces one record.
- **Editing the default format or level inside the copied helper.** The defaults live in the factory file.
- **Copying `cobralogger` into a std module or a library module.** It imports cobra. Copy `stdlogger` into a std module.
- **A `PersistentPreRun` on a subcommand.** It replaces the root hook that builds the logger.
- **A discard logger or a flag that turns logging on.** Logging is always on.
