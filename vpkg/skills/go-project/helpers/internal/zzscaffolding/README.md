# internal/zzscaffolding

The go-project skill copies the packages in this directory with its helper script `copy_helper.sh`.
Re-running the script overwrites them, so project changes do not belong here.
The two files under [Project-owned files](#project-owned-files) are the exception.
Project code goes in other directories under `internal/`.

## Packages

The script copies a default set or the packages named with `--only`, so a project may lack some of these.

- `cmdsignals`: the signal-cancellable root context for `SIGINT` / `SIGTERM`. Without `--cmdsignals-full`, only `signals.go` is present.
- `cobralogger`: the `--log-format` / `--log-level` flags and the `*slog.Logger` of a cobra CLI.
- `libver`: the module's `const Version`.
- `stdlogger`: the `-log-format` / `-log-level` flags and the `*slog.Logger` of a standard `flag` CLI.
- `userdir`: the per-user data, state, and runtime base directories.
- `versioninfo`: the version with build info, rendered as text or JSON.

## Project-owned files

Two files hold project-owned values.
The script copies each one only when it does not exist yet, so a re-run keeps them.

- `libver/libver.go` holds the module's version. The `just` release tasks rewrite it through `kama bump-libver`.
- `cmdsignals/signals.go` holds the `ExitSignals` set. The project may edit it.
